//go:build no_telemetry

package command

import (
	"net/http/httptest"
	"testing"
)

func TestLefthook_Run_telemetryDisabled(t *testing.T) {
	for name, tt := range map[string]struct {
		config string
		envs   map[string]string
	}{
		"enabled-in-config": {
			config: telemetryHook + "telemetry:\n  metrics: true\n",
		},
		"enabled-by-env": {
			config: telemetryHook,
			envs:   map[string]string{"LEFTHOOK_OTEL_METRICS": "1"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			collector := &otlpCollector{}
			server := httptest.NewServer(collector)
			defer server.Close()

			if err := runTelemetryHook(t, tt.config, server.URL, tt.envs); err != nil {
				t.Errorf("Run() = %v, want nil", err)
			}

			if got := collector.requestCount(); got != 0 {
				t.Errorf("metrics requests = %d, want 0", got)
			}
		})
	}
}
