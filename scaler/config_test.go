package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestMustParseConfig(t *testing.T) {
	cases := map[string]struct {
		intervalMS string
		want       int
		wantPanic  string
	}{
		"default":     {want: 200},
		"valid value": {intervalMS: "200", want: 200},
		"zero":        {intervalMS: "0", wantPanic: "KEDA_HTTP_SCALER_STREAM_INTERVAL_MS must be at least 1 millisecond, got 0"},
		"negative":    {intervalMS: "-1", wantPanic: "KEDA_HTTP_SCALER_STREAM_INTERVAL_MS must be at least 1 millisecond, got -1"},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Setenv("KEDA_HTTP_SCALER_TARGET_ADMIN_NAMESPACE", "keda")
			t.Setenv("KEDA_HTTP_SCALER_TARGET_ADMIN_SERVICE", "svc")
			t.Setenv("KEDA_HTTP_SCALER_TARGET_ADMIN_DEPLOYMENT", "depl")
			t.Setenv("KEDA_HTTP_SCALER_TARGET_ADMIN_PORT", "9090")
			// Set the variable even when empty, so an exported value in the
			// caller's environment cannot leak into the default case.
			t.Setenv("KEDA_HTTP_SCALER_STREAM_INTERVAL_MS", tc.intervalMS)

			if tc.wantPanic == "" {
				if got := mustParseConfig().StreamIntervalMS; got != tc.want {
					t.Fatalf("StreamIntervalMS = %d, want %d", got, tc.want)
				}
				return
			}

			defer func() {
				if r := recover(); r == nil {
					t.Fatal("expected mustParseConfig to panic")
				} else if msg := fmt.Sprint(r); !strings.Contains(msg, tc.wantPanic) {
					t.Fatalf("panic message = %q, want it to contain %q", msg, tc.wantPanic)
				}
			}()
			mustParseConfig()
		})
	}
}
