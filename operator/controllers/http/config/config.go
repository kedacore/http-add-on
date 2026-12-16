package config

import (
	"fmt"
	"os"
	"time"

	"github.com/caarlos0/env/v11"
)

type Base struct {
	// The current namespace in which the operator is running.
	CurrentNamespace string `env:"KEDA_HTTP_OPERATOR_NAMESPACE" envDefault:""`
	// The namespace the operator should watch. Leave blank to watch all
	// namespaces. Must match the interceptor's KEDA_HTTP_WATCH_NAMESPACE so
	// Ready conflict status reflects the same route population served by the
	// interceptor.
	WatchNamespace string `env:"KEDA_HTTP_OPERATOR_WATCH_NAMESPACE" envDefault:""`
	// Leader election durations. Nil means use controller-runtime defaults.
	LeaseDuration *time.Duration `env:"KEDA_HTTP_OPERATOR_LEADER_ELECTION_LEASE_DURATION"`
	RenewDeadline *time.Duration `env:"KEDA_HTTP_OPERATOR_LEADER_ELECTION_RENEW_DEADLINE"`
	RetryPeriod   *time.Duration `env:"KEDA_HTTP_OPERATOR_LEADER_ELECTION_RETRY_PERIOD"`
}

func NewBaseFromEnv() (Base, error) {
	cfg, err := env.ParseAs[Base]()
	if err != nil {
		return Base{}, err
	}

	opNS, opSet := os.LookupEnv("KEDA_HTTP_OPERATOR_WATCH_NAMESPACE")
	proxyNS, proxySet := os.LookupEnv("KEDA_HTTP_WATCH_NAMESPACE")
	if opSet && proxySet && opNS != proxyNS {
		return Base{}, fmt.Errorf(
			"mismatched watch namespaces: KEDA_HTTP_OPERATOR_WATCH_NAMESPACE=%q does not match KEDA_HTTP_WATCH_NAMESPACE=%q",
			opNS, proxyNS,
		)
	}
	if !opSet && proxySet {
		cfg.WatchNamespace = proxyNS
	}

	return cfg, nil
}
