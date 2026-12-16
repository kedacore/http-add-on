package config

import (
	"fmt"
	"os"
	"time"

	"github.com/caarlos0/env/v11"
)

// Serving is configuration for how the interceptor serves the proxy
// and admin server
type Serving struct {
	// WatchNamespace is the namespace to watch for new InterceptorRoutes.
	// Leave this empty to watch InterceptorRoutes in all namespaces. Must
	// match the operator's KEDA_HTTP_OPERATOR_WATCH_NAMESPACE so conflict
	// resolution and Ready status evaluate the same route population.
	WatchNamespace string `env:"KEDA_HTTP_WATCH_NAMESPACE" envDefault:""`
	// ProxyPort is the port that the public proxy should run on
	ProxyPort int `env:"KEDA_HTTP_PROXY_PORT,required"`
	// AdminPort is the port that the internal admin server should run on.
	// This is the server that the external scaler will issue metrics
	// requests to
	AdminPort int `env:"KEDA_HTTP_ADMIN_PORT,required"`
	// CacheSyncPeriod is the time interval for the controller-runtime cache to resync.
	// TODO: consider removing this to use the default value, otherwise align the env var name
	CacheSyncPeriod time.Duration `env:"KEDA_HTTP_SCALER_CONFIG_MAP_INFORMER_RSYNC_PERIOD" envDefault:"60m"`

	// ProxyTLSEnabled is a flag to specify whether the interceptor proxy should
	// be running using a TLS enabled server
	ProxyTLSEnabled bool `env:"KEDA_HTTP_PROXY_TLS_ENABLED" envDefault:"false"`
	// TLSCertPath is the path to read the certificate file from for the TLS server
	TLSCertPath string `env:"KEDA_HTTP_PROXY_TLS_CERT_PATH" envDefault:"/certs/tls.crt"`
	// TLSKeyPath is the path to read the private key file from for the TLS server
	TLSKeyPath string `env:"KEDA_HTTP_PROXY_TLS_KEY_PATH" envDefault:"/certs/tls.key"`
	// TLSCertStorePaths is a comma separated list of paths to read the certificate/key pairs for the TLS server
	TLSCertStorePaths string `env:"KEDA_HTTP_PROXY_TLS_CERT_STORE_PATHS" envDefault:""`
	// TLSPort is the port that the server should serve on if TLS is enabled
	TLSPort int `env:"KEDA_HTTP_PROXY_TLS_PORT" envDefault:"8443"`

	// ProfilingAddr if not empty, pprof will be available on this address, assuming host:port here
	ProfilingAddr string `env:"PROFILING_BIND_ADDRESS" envDefault:""`
	// EnableColdStartHeader enables/disables the X-KEDA-HTTP-Cold-Start response header
	EnableColdStartHeader bool `env:"KEDA_HTTP_ENABLE_COLD_START_HEADER" envDefault:"true"`
	// LogRequests enables/disables logging of incoming requests
	LogRequests bool `env:"KEDA_HTTP_LOG_REQUESTS" envDefault:"false"`

	// DrainTimeout is the maximum time to wait for in-flight requests to
	// complete after the proxy listener is closed. If 0, waits indefinitely
	// (bounded only by terminationGracePeriodSeconds).
	DrainTimeout time.Duration `env:"KEDA_HTTP_DRAIN_TIMEOUT" envDefault:"30s"`
	// ShutdownDelay is the time between receiving SIGTERM and closing the proxy
	// listener. During this window the readiness probe returns 503 while the
	// server continues serving in-flight and new requests, giving Kubernetes
	// time to propagate endpoint removal.
	ShutdownDelay time.Duration `env:"KEDA_HTTP_SHUTDOWN_DELAY" envDefault:"5s"`
	// DirectPodRouting routes requests to a ready pod IP instead of the Service
	// ClusterIP, bypassing kube-proxy and other Service-layer features
	// (NetworkPolicy, session affinity, topology-aware routing).
	DirectPodRouting bool `env:"KEDA_HTTP_DIRECT_POD_ROUTING" envDefault:"true"`

	// ColdStartMaxPendingRequests is the default limit on requests held per
	// route while its backend has no ready endpoints (e.g. during
	// scale-from-zero). Additional requests are rejected with 503 or served
	// the route's placeholder response, per the route's coldStart.overflow.
	// Routes override this default via coldStart.maxPendingRequests.
	// 0 means unlimited. The limit applies per interceptor replica: the
	// effective cluster-wide capacity is this value multiplied by the
	// number of interceptor replicas.
	ColdStartMaxPendingRequests int `env:"KEDA_HTTP_COLD_START_MAX_PENDING_REQUESTS" envDefault:"0"`
}

// ParseServing parses standard serving configuration from environment variables.
func ParseServing() (Serving, error) {
	cfg, err := env.ParseAs[Serving]()
	if err != nil {
		return Serving{}, err
	}

	proxyNS, proxySet := os.LookupEnv("KEDA_HTTP_WATCH_NAMESPACE")
	opNS, opSet := os.LookupEnv("KEDA_HTTP_OPERATOR_WATCH_NAMESPACE")
	if proxySet && opSet && proxyNS != opNS {
		return Serving{}, fmt.Errorf(
			"mismatched watch namespaces: KEDA_HTTP_WATCH_NAMESPACE=%q does not match KEDA_HTTP_OPERATOR_WATCH_NAMESPACE=%q",
			proxyNS, opNS,
		)
	}
	if !proxySet && opSet {
		cfg.WatchNamespace = opNS
	}

	return cfg, nil
}

// MustParseServing parses standard configs and returns the
// newly created config. It panics if parsing fails.
func MustParseServing() Serving {
	return env.Must(ParseServing())
}
