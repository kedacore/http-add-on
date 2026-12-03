package main

import (
	"testing"
	"time"
)

func TestMustParseConfig_IdleTimeout(t *testing.T) {
	t.Setenv("KEDA_HTTP_SCALER_TARGET_ADMIN_NAMESPACE", "keda")
	t.Setenv("KEDA_HTTP_SCALER_TARGET_ADMIN_SERVICE", "svc")
	t.Setenv("KEDA_HTTP_SCALER_TARGET_ADMIN_DEPLOYMENT", "depl")
	t.Setenv("KEDA_HTTP_SCALER_TARGET_ADMIN_PORT", "9090")
	// Keep an exported value from the caller's environment out of the default.
	t.Setenv("KEDA_HTTP_SCALER_IDLE_TIMEOUT", "")

	cfg := mustParseConfig()
	if got, want := cfg.IdleTimeout, 5*time.Minute; got != want {
		t.Errorf("default IdleTimeout = %v, want %v", got, want)
	}

	t.Setenv("KEDA_HTTP_SCALER_IDLE_TIMEOUT", "30s")
	cfg = mustParseConfig()
	if got, want := cfg.IdleTimeout, 30*time.Second; got != want {
		t.Errorf("overridden IdleTimeout = %v, want %v", got, want)
	}

	// 0 keeps the previous behavior of never closing idle connections.
	t.Setenv("KEDA_HTTP_SCALER_IDLE_TIMEOUT", "0s")
	cfg = mustParseConfig()
	if got := cfg.IdleTimeout; got != 0 {
		t.Errorf("IdleTimeout = %v, want 0 to disable the idle timeout", got)
	}
}
