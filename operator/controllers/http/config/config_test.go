package config

import (
	"strings"
	"testing"
)

func TestNewBaseFromEnv_WatchNamespaceAlignment(t *testing.T) {
	t.Run("defaults to empty cluster-wide watch scope", func(t *testing.T) {
		cfg, err := NewBaseFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.WatchNamespace != "" {
			t.Errorf("WatchNamespace = %q, want empty", cfg.WatchNamespace)
		}
	})

	t.Run("inherits KEDA_HTTP_WATCH_NAMESPACE when operator env var is unset", func(t *testing.T) {
		t.Setenv("KEDA_HTTP_WATCH_NAMESPACE", "team-a")

		cfg, err := NewBaseFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.WatchNamespace != "team-a" {
			t.Errorf("WatchNamespace = %q, want %q", cfg.WatchNamespace, "team-a")
		}
	})

	t.Run("accepts matching operator and interceptor watch namespaces", func(t *testing.T) {
		t.Setenv("KEDA_HTTP_OPERATOR_WATCH_NAMESPACE", "team-a")
		t.Setenv("KEDA_HTTP_WATCH_NAMESPACE", "team-a")

		cfg, err := NewBaseFromEnv()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.WatchNamespace != "team-a" {
			t.Errorf("WatchNamespace = %q, want %q", cfg.WatchNamespace, "team-a")
		}
	})

	t.Run("rejects mismatched operator and interceptor watch namespaces", func(t *testing.T) {
		t.Setenv("KEDA_HTTP_OPERATOR_WATCH_NAMESPACE", "team-a")
		t.Setenv("KEDA_HTTP_WATCH_NAMESPACE", "")

		_, err := NewBaseFromEnv()
		if err == nil {
			t.Fatal("expected error for mismatched watch namespaces, got nil")
		}
		if !strings.Contains(err.Error(), "KEDA_HTTP_OPERATOR_WATCH_NAMESPACE") {
			t.Errorf("unexpected error message: %v", err)
		}
	})
}
