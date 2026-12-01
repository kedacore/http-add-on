// The HTTP Scaler is the standard implementation for a KEDA external scaler
// which can be found at https://keda.sh/docs/2.0/concepts/external-scalers/
// This scaler has the implementation of an HTTP request counter and informs
// KEDA of the current request number for the queue in order to scale the app
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	_ "net/http/pprof" //nolint:gosec // G108: pprof intentionally exposed, gated by --profiling-addr
	"os"
	"time"

	"github.com/go-logr/logr"
	"github.com/kedacore/keda/v2/pkg/scalers/externalscaler"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/instrumentation/google.golang.org/grpc/otelgrpc"
	"golang.org/x/sync/errgroup"
	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/reflection"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/types"
	toolscache "k8s.io/client-go/tools/cache"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"

	httpv1beta1 "github.com/kedacore/http-add-on/operator/apis/http/v1beta1"
	"github.com/kedacore/http-add-on/pkg/build"
	kedacache "github.com/kedacore/http-add-on/pkg/cache"
	kedahttp "github.com/kedacore/http-add-on/pkg/http"
	"github.com/kedacore/http-add-on/pkg/k8s"
	"github.com/kedacore/http-add-on/pkg/observability"
	"github.com/kedacore/http-add-on/pkg/util"
	"github.com/kedacore/http-add-on/scaler/metrics"
)

var setupLog = ctrl.Log.WithName("setup")

// +kubebuilder:rbac:groups=discovery.k8s.io,resources=endpointslices,verbs=get;list;watch
// +kubebuilder:rbac:groups=http.keda.sh,resources=interceptorroutes,verbs=get;list;watch

func main() {
	if err := run(); err != nil {
		setupLog.Error(err, "fatal error")
		os.Exit(1)
	}
}

func run() error {
	cfg := mustParseConfig()
	namespace := cfg.TargetNamespace
	svcName := cfg.TargetService
	deplName := cfg.TargetDeployment
	targetPortStr := fmt.Sprintf("%d", cfg.TargetPort)
	profilingAddr := cfg.ProfilingAddr

	opts := zap.Options{}
	opts.BindFlags(flag.CommandLine)
	flag.Parse()

	ctrl.SetLogger(zap.New(zap.UseFlagOptions(&opts)))

	setupLog.Info(
		"starting scaler",
		"metricsConfig", cfg.Metrics,
		"tracingConfig", cfg.Tracing,
	)

	provider, err := observability.NewMeterProvider(metrics.ServiceName, cfg.Metrics)
	if err != nil {
		return fmt.Errorf("creating meter provider: %w", err)
	}
	defer func() {
		if err := provider.Shutdown(context.Background()); err != nil {
			setupLog.Error(err, "error shutting down meter provider")
		}
	}()

	instruments, err := metrics.NewInstruments(provider)
	if err != nil {
		return fmt.Errorf("creating metric instruments: %w", err)
	}

	k8sCfg, err := ctrl.GetConfig()
	if err != nil {
		return fmt.Errorf("getting Kubernetes client config: %w", err)
	}

	ctrlCache, err := cache.New(k8sCfg, cache.Options{
		DefaultTransform: cache.TransformStripManagedFields(),
		Scheme:           kedacache.NewScheme(),
		SyncPeriod:       &cfg.CacheSyncPeriod,
	})
	if err != nil {
		return fmt.Errorf("creating cache: %w", err)
	}

	pinger := newQueuePinger(ctrl.Log, k8s.EndpointsFuncForControllerClient(ctrlCache), namespace, svcName, deplName, targetPortStr, cfg.QueueTickDuration, instruments)

	ctx := delayCancel(ctrl.SetupSignalHandler(), cfg.ShutdownDelay)
	ctx = util.ContextWithLogger(ctx, setupLog)

	eg, ctx := errgroup.WithContext(ctx)

	handler := newScalerHandler(ctrl.Log, pinger, ctrlCache, time.Duration(cfg.StreamIntervalMS)*time.Millisecond)

	if err := watchScalingMetricSources(ctx, ctrlCache, handler); err != nil {
		return err
	}

	if cfg.Tracing.Enabled {
		shutdown, err := observability.SetupTracing(ctx, metrics.ServiceName, cfg.Tracing)
		if err != nil {
			return fmt.Errorf("setting up tracer: %w", err)
		}
		defer func() {
			if shutdownErr := shutdown(context.Background()); shutdownErr != nil {
				setupLog.Error(shutdownErr, "error during tracer shutdown")
			}
		}()
	}

	// start the controller-runtime cache
	eg.Go(func() error {
		setupLog.Info("starting the controller-runtime cache")
		return ctrlCache.Start(ctx)
	})

	if len(profilingAddr) > 0 {
		eg.Go(func() error {
			setupLog.Info("enabling pprof for profiling", "address", profilingAddr)
			if err := kedahttp.ServeContext(ctx, kedahttp.ServerConfig{
				Addr:    profilingAddr,
				Handler: http.DefaultServeMux,
			}); !util.IsIgnoredErr(err) {
				return fmt.Errorf("pprof server: %w", err)
			}
			return nil
		})
	}

	// Wait for cache to sync before starting components that depend on it
	if !ctrlCache.WaitForCacheSync(ctx) {
		return fmt.Errorf("cache failed to sync")
	}

	eg.Go(func() error {
		setupLog.Info("starting the queue pinger")

		if err := pinger.start(ctx, time.NewTicker(cfg.QueueTickDuration)); !util.IsIgnoredErr(err) {
			return fmt.Errorf("queue pinger: %w", err)
		}

		return nil
	})

	eg.Go(func() error {
		setupLog.Info("starting the grpc server")

		lis, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", cfg.GRPCPort))
		if err != nil {
			return fmt.Errorf("grpc server: %w", err)
		}

		if err := startGrpcServer(ctx, lis, cfg, ctrl.Log, pinger, handler); !util.IsIgnoredErr(err) {
			return fmt.Errorf("grpc server: %w", err)
		}

		return nil
	})

	if cfg.Metrics.OtelPrometheusExporterEnabled {
		eg.Go(func() error {
			if err := runMetricsServer(ctx, ctrl.Log, cfg.Metrics); !util.IsIgnoredErr(err) {
				return fmt.Errorf("metrics server: %w", err)
			}
			return nil
		})
	}

	build.PrintComponentInfo(ctrl.Log, "Scaler")

	if err := eg.Wait(); err != nil && !util.IsIgnoredErr(err) {
		return err
	}

	setupLog.Info("Bye!")
	return nil
}

// delayCancel returns a context that is done delay after parent is done.
func delayCancel(parent context.Context, delay time.Duration) context.Context {
	ctx, cancel := context.WithCancel(context.WithoutCancel(parent))

	go func() {
		<-parent.Done()
		if delay > 0 {
			setupLog.Info("shutdown: delaying shutdown while still serving", "delay", delay)
			time.Sleep(delay)
		}
		cancel()
	}()

	return ctx
}

// watchScalingMetricSources notifies the handler whenever a resource holding
// scaling metrics changes, so that the open StreamMetricSpec streams can push
// the new target values to KEDA.
func watchScalingMetricSources(ctx context.Context, ctrlCache cache.Cache, handler *scalerHandler) error {
	obj := &httpv1beta1.InterceptorRoute{}
	informer, err := ctrlCache.GetInformer(ctx, obj)
	if err != nil {
		return fmt.Errorf("getting informer for %T: %w", obj, err)
	}

	notify := func(obj any) {
		key, err := objectNamespacedName(obj)
		if err != nil {
			setupLog.Error(err, "unable to identify InterceptorRoute metric source")
			return
		}
		handler.notifySpecChange(key)
	}

	_, err = informer.AddEventHandler(toolscache.ResourceEventHandlerFuncs{
		AddFunc: notify,
		UpdateFunc: func(oldObj, newObj any) {
			if !scalingMetricChanged(oldObj, newObj) {
				return
			}
			notify(newObj)
		},
		DeleteFunc: notify,
	})
	if err != nil {
		return fmt.Errorf("adding event handler for %T: %w", obj, err)
	}

	return nil
}

func scalingMetricChanged(oldObj, newObj any) bool {
	oldRoute, ok := oldObj.(*httpv1beta1.InterceptorRoute)
	if !ok {
		return true
	}

	newRoute, ok := newObj.(*httpv1beta1.InterceptorRoute)
	if !ok {
		return true
	}

	return !apiequality.Semantic.DeepEqual(oldRoute.Spec.ScalingMetric, newRoute.Spec.ScalingMetric)
}

func objectNamespacedName(obj any) (types.NamespacedName, error) {
	key, err := toolscache.DeletionHandlingMetaNamespaceKeyFunc(obj)
	if err != nil {
		return types.NamespacedName{}, fmt.Errorf("getting object key: %w", err)
	}

	namespace, name, err := toolscache.SplitMetaNamespaceKey(key)
	if err != nil {
		return types.NamespacedName{}, fmt.Errorf("splitting object key %q: %w", key, err)
	}
	if name == "" {
		return types.NamespacedName{}, fmt.Errorf("object key %q has an empty name", key)
	}

	return types.NamespacedName{Namespace: namespace, Name: name}, nil
}

func startGrpcServer(ctx context.Context, lis net.Listener, cfg config, lggr logr.Logger, pinger *queuePinger, handler *scalerHandler) error {
	lggr.Info("starting grpc server", "address", lis.Addr().String())

	var grpcOpts []grpc.ServerOption
	if cfg.Tracing.Enabled {
		grpcOpts = append(grpcOpts, grpc.StatsHandler(otelgrpc.NewServerHandler()))
	}

	grpcServer := grpc.NewServer(grpcOpts...)
	reflection.Register(grpcServer)

	hs := health.NewServer()
	go func() {
		lggr.Info("starting healthchecks loop")
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			// handle cancellations/timeout
			case <-ctx.Done():
				hs.SetServingStatus("liveness", grpc_health_v1.HealthCheckResponse_NOT_SERVING)
				hs.SetServingStatus("readiness", grpc_health_v1.HealthCheckResponse_NOT_SERVING)
				return
			// do our regularly scheduled work
			case <-ticker.C:
				// if we haven't updated the endpoints in twice QueueTickDuration we drop the check
				if time.Now().After(pinger.lastPingTime.Add(cfg.QueueTickDuration * 2)) {
					hs.SetServingStatus("liveness", grpc_health_v1.HealthCheckResponse_NOT_SERVING)
					hs.SetServingStatus("readiness", grpc_health_v1.HealthCheckResponse_NOT_SERVING)
				} else {
					// we propagate pinger status as scaler status
					hs.SetServingStatus("liveness", grpc_health_v1.HealthCheckResponse_ServingStatus(pinger.status))
					hs.SetServingStatus("readiness", grpc_health_v1.HealthCheckResponse_ServingStatus(pinger.status))
				}
			}
		}
	}()

	grpc_health_v1.RegisterHealthServer(grpcServer, hs)

	externalscaler.RegisterExternalScalerServer(grpcServer, handler)

	go func() {
		<-ctx.Done()
		handler.endStreams()
		grpcServer.GracefulStop()
	}()

	return grpcServer.Serve(lis)
}

func runMetricsServer(ctx context.Context, lggr logr.Logger, metricsCfg observability.MetricsConfig) error {
	lggr.Info("starting the prometheus metrics server", "port", metricsCfg.OtelPrometheusExporterPort, "path", "/metrics")
	addr := fmt.Sprintf("0.0.0.0:%d", metricsCfg.OtelPrometheusExporterPort)
	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.Handler())
	return kedahttp.ServeContext(ctx, kedahttp.ServerConfig{
		Addr:    addr,
		Handler: mux,
	})
}
