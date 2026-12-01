package main

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-logr/logr"
	"github.com/kedacore/keda/v2/pkg/scalers/externalscaler"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	toolscache "k8s.io/client-go/tools/cache"

	httpv1beta1 "github.com/kedacore/http-add-on/operator/apis/http/v1beta1"
)

func TestDelayCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const delay = 5 * time.Second
		parent, cancel := context.WithCancel(t.Context())
		ctx := delayCancel(parent, delay)

		time.Sleep(time.Minute)
		if ctx.Err() != nil {
			t.Fatal("context done before its parent")
		}

		cancel()
		canceledAt := time.Now()
		<-ctx.Done()

		if got := time.Since(canceledAt); got != delay {
			t.Errorf("context done %v after its parent, want %v", got, delay)
		}
	})
}

func TestScalingMetricChanged(t *testing.T) {
	newObj := func(target int32) *httpv1beta1.InterceptorRoute {
		return &httpv1beta1.InterceptorRoute{
			Spec: httpv1beta1.InterceptorRouteSpec{
				ScalingMetric: httpv1beta1.ScalingMetricSpec{
					Concurrency: &httpv1beta1.ConcurrencyTargetSpec{TargetValue: target},
				},
			},
		}
	}

	tests := map[string]struct {
		oldObj any
		newObj any
		want   bool
	}{
		"same scaling metric": {
			oldObj: newObj(5),
			newObj: newObj(5),
			want:   false,
		},
		"changed scaling metric": {
			oldObj: newObj(5),
			newObj: newObj(10),
			want:   true,
		},
		"unknown old object": {
			oldObj: toolscache.DeletedFinalStateUnknown{},
			newObj: newObj(5),
			want:   true,
		},
		"unknown new object": {
			oldObj: newObj(5),
			newObj: toolscache.DeletedFinalStateUnknown{},
			want:   true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if got := scalingMetricChanged(tc.oldObj, tc.newObj); got != tc.want {
				t.Errorf("scalingMetricChanged() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestObjectNamespacedName(t *testing.T) {
	route := &httpv1beta1.InterceptorRoute{
		ObjectMeta: metav1.ObjectMeta{Name: "test", Namespace: "test-ns"},
	}
	want := types.NamespacedName{Name: route.Name, Namespace: route.Namespace}

	tests := map[string]struct {
		obj     any
		wantErr bool
	}{
		"object": {
			obj: route,
		},
		"delete tombstone": {
			obj: toolscache.DeletedFinalStateUnknown{Key: "test-ns/test", Obj: route},
		},
		"unknown object": {
			obj:     struct{}{},
			wantErr: true,
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := objectNamespacedName(tc.obj)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != want {
				t.Errorf("objectNamespacedName() = %v, want %v", got, want)
			}
		})
	}
}

func TestStartGrpcServerServesDuringShutdownDelay(t *testing.T) {
	signalCtx, signal := context.WithCancel(t.Context())
	client, _ := startTestGrpcServer(delayCancel(signalCtx, 500*time.Millisecond), t)

	signal()
	// A server without the delay has closed its listener by now.
	time.Sleep(50 * time.Millisecond)

	// The first call opens the connection.
	if _, err := client.GetMetricSpec(t.Context(), testScaledObjectRef); err != nil {
		t.Fatalf("GetMetricSpec during the shutdown delay: %v", err)
	}
}

func TestStartGrpcServerEndsStreamsOnShutdown(t *testing.T) {
	ctx, shutdown := context.WithCancel(t.Context())
	client, served := startTestGrpcServer(ctx, t)

	// The deadline turns a stream that stays open into a failure.
	streamCtx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	isActive, err := client.StreamIsActive(streamCtx, testScaledObjectRef)
	if err != nil {
		t.Fatalf("StreamIsActive: %v", err)
	}
	metricSpec, err := client.StreamMetricSpec(streamCtx, testScaledObjectRef)
	if err != nil {
		t.Fatalf("StreamMetricSpec: %v", err)
	}

	// The handlers are running once they sent their first message.
	if _, err := isActive.Recv(); err != nil {
		t.Fatalf("receiving the active event: %v", err)
	}
	if _, err := metricSpec.Recv(); err != nil {
		t.Fatalf("receiving the metric spec: %v", err)
	}

	shutdown()

	if _, err := isActive.Recv(); !errors.Is(err, io.EOF) {
		t.Errorf("StreamIsActive ended with %v, want io.EOF", err)
	}
	if _, err := metricSpec.Recv(); !errors.Is(err, io.EOF) {
		t.Errorf("StreamMetricSpec ended with %v, want io.EOF", err)
	}

	select {
	case err := <-served:
		if err != nil {
			t.Errorf("startGrpcServer returned error: %v", err)
		}
	case <-streamCtx.Done():
		t.Error("server did not stop after shutdown")
	}
}

// startTestGrpcServer serves an active route until ctx is done and returns a
// lazily connecting client and the result of startGrpcServer.
func startTestGrpcServer(ctx context.Context, t *testing.T) (externalscaler.ExternalScalerClient, <-chan error) {
	t.Helper()

	hdl := newTestScalerHandler(t, newTestInterceptorRoute(httpv1beta1.ScalingMetricSpec{
		Concurrency: &httpv1beta1.ConcurrencyTargetSpec{TargetValue: 100},
	}), aggregatedCount{Concurrency: 3})
	hdl.streamInterval = 10 * time.Millisecond

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listening: %v", err)
	}

	served := make(chan error, 1)
	go func() {
		served <- startGrpcServer(ctx, lis, config{QueueTickDuration: time.Hour}, logr.Discard(), hdl.pinger, hdl)
	}()

	conn, err := grpc.NewClient(lis.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatalf("creating client: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	return externalscaler.NewExternalScalerClient(conn), served
}
