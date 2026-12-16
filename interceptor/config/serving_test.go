package config

import (
	"strings"
	"testing"
)

func setRequiredServingEnv(t *testing.T) {
	t.Helper()
	t.Setenv("KEDA_HTTP_PROXY_PORT", "8080")
	t.Setenv("KEDA_HTTP_ADMIN_PORT", "9090")
}

func TestParseServing_WatchNamespaceAlignment(t *testing.T) {
	t.Run("inherits KEDA_HTTP_OPERATOR_WATCH_NAMESPACE when interceptor env var is unset", func(t *testing.T) {
		setRequiredServingEnv(t)
		t.Setenv("KEDA_HTTP_OPERATOR_WATCH_NAMESPACE", "team-a")

		cfg, err := ParseServing()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.WatchNamespace != "team-a" {
			t.Errorf("WatchNamespace = %q, want %q", cfg.WatchNamespace, "team-a")
		}
	})

	t.Run("accepts matching interceptor and operator watch namespaces", func(t *testing.T) {
		setRequiredServingEnv(t)
		t.Setenv("KEDA_HTTP_WATCH_NAMESPACE", "team-a")
		t.Setenv("KEDA_HTTP_OPERATOR_WATCH_NAMESPACE", "team-a")

		cfg, err := ParseServing()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.WatchNamespace != "team-a" {
			t.Errorf("WatchNamespace = %q, want %q", cfg.WatchNamespace, "team-a")
		}
	})

	t.Run("rejects mismatched interceptor and operator watch namespaces", func(t *testing.T) {
		setRequiredServingEnv(t)
		t.Setenv("KEDA_HTTP_WATCH_NAMESPACE", "")
		t.Setenv("KEDA_HTTP_OPERATOR_WATCH_NAMESPACE", "team-a")

		_, err := ParseServing()
		if err == nil {
			t.Fatal("expected error for mismatched watch namespaces, got nil")
		}
		if !strings.Contains(err.Error(), "KEDA_HTTP_WATCH_NAMESPACE") {
			t.Errorf("unexpected error message: %v", err)
		}
	})
}
