package command

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/run/result"
	"github.com/evilmartians/lefthook/v2/internal/telemetry"
	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/gittest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

// The job is skipped so the run doesn't depend on executing anything, yet it
// still produces a lefthook.job.runs data point to export.
const telemetryHook = `
pre-commit:
  jobs:
    - name: lint
      run: echo lint
      skip: true
`

type otlpCollector struct {
	mu     sync.Mutex
	bodies [][]byte
}

func (c *otlpCollector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)

	c.mu.Lock()
	if r.URL.Path == "/v1/metrics" {
		c.bodies = append(c.bodies, body)
	}
	c.mu.Unlock()

	w.Header().Set("Content-Type", "application/x-protobuf")
	w.WriteHeader(http.StatusOK)
}

func (c *otlpCollector) exported() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, body := range c.bodies {
		if bytes.Contains(body, []byte("lefthook.job.runs")) {
			return true
		}
	}

	return false
}

func runTelemetryHook(t *testing.T, config, endpoint string, envs map[string]string) error {
	t.Helper()

	root, err := filepath.Abs("src")
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	fs := afero.NewMemMapFs()
	lefthook := &Lefthook{
		logger: loggertest.New(),
		fs:     fs,
		repo:   gittest.NewRepositoryBuilder().Cmd(cmdtest.NewStubCmd()).Fs(fs).Root(root).Build(),
	}
	lefthook.repo.Cache.Reset()

	if err := afero.WriteFile(fs, filepath.Join(root, "lefthook.yml"), []byte(config), 0o644); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	// Clear the ambient OpenTelemetry settings so only the case's own apply.
	for _, env := range []string{
		"LEFTHOOK_OTEL_METRICS",
		"OTEL_SDK_DISABLED",
		"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
		"OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE",
	} {
		t.Setenv(env, "")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", endpoint)
	for env, value := range envs {
		t.Setenv(env, value)
	}

	return lefthook.Run(t.Context(), RunArgs{Hook: "pre-commit"})
}

func TestLefthook_Run_telemetry(t *testing.T) {
	for name, tt := range map[string]struct {
		config string
		envs   map[string]string
		want   bool
	}{
		"enabled-in-config": {
			config: telemetryHook + "telemetry:\n  metrics: true\n",
			want:   true,
		},
		"enabled-by-env": {
			config: telemetryHook,
			envs:   map[string]string{"LEFTHOOK_OTEL_METRICS": "1"},
			want:   true,
		},
		"disabled-by-default": {
			config: telemetryHook,
		},
		"env-overrides-config": {
			config: telemetryHook + "telemetry:\n  metrics: true\n",
			envs:   map[string]string{"LEFTHOOK_OTEL_METRICS": "0"},
		},
		"sdk-disabled": {
			config: telemetryHook + "telemetry:\n  metrics: true\n",
			envs:   map[string]string{"OTEL_SDK_DISABLED": "true"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			collector := &otlpCollector{}
			server := httptest.NewServer(collector)
			defer server.Close()

			if err := runTelemetryHook(t, tt.config, server.URL, tt.envs); err != nil {
				t.Errorf("Run() = %v, want nil", err)
			}

			if got := collector.exported(); got != tt.want {
				t.Errorf("metrics exported = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestLefthook_Run_telemetryUnreachable(t *testing.T) {
	start := time.Now()
	err := runTelemetryHook(t, telemetryHook+"telemetry:\n  metrics: true\n", "http://127.0.0.1:1", nil)
	elapsed := time.Since(start)

	if err != nil {
		t.Errorf("Run() = %v, want nil", err)
	}
	// The flush is capped at 2s; the rest is slack for slow CI machines.
	if elapsed > 4*time.Second {
		t.Errorf("Run() took %s, want at most ~2s", elapsed)
	}
}

func Test_metricResults(t *testing.T) {
	for name, tt := range map[string]struct {
		jobs    []*config.Job
		results []result.Result
		want    []result.Result
	}{
		"named-job": {
			jobs:    []*config.Job{{Name: "lint", Run: "eslint ."}},
			results: []result.Result{result.Success("lint", time.Second)},
			want:    []result.Result{result.Success("lint", time.Second)},
		},
		"unnamed-job": {
			jobs:    []*config.Job{{Name: "lint"}, {Run: "TOKEN=abc ./check"}},
			results: []result.Result{result.Skip("lint"), result.Failure("TOKEN=abc ./check", "boom", time.Second)},
			want:    []result.Result{result.Skip("lint"), result.Failure("[1]", "boom", time.Second)},
		},
		"unnamed-in-group": {
			jobs: []*config.Job{{Group: &config.Group{Jobs: []*config.Job{{Run: "TOKEN=abc ./check"}}}}},
			results: []result.Result{
				result.Group("group (0)", []result.Result{result.Success("TOKEN=abc ./check", time.Second)}),
			},
			want: []result.Result{
				result.Group("group (0)", []result.Result{result.Success("[0]", time.Second)}),
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := metricResults(tt.jobs, tt.results)

			if !cmp.Equal(got, tt.want, cmp.AllowUnexported(result.Result{})) {
				t.Errorf("metricResults() = %v, want %v", got, tt.want)
			}
		})
	}
}

func Test_hookOutcome(t *testing.T) {
	errRun := errors.New("run failed")

	for name, tt := range map[string]struct {
		interrupted bool
		err         error
		results     []result.Result
		want        telemetry.Outcome
	}{
		"all-success": {
			results: []result.Result{result.Success("a", 0), result.Skip("b")},
			want:    telemetry.OutcomeSuccess,
		},
		"one-failure": {
			results: []result.Result{result.Success("a", 0), result.Failure("b", "", 0)},
			want:    telemetry.OutcomeFailure,
		},
		"nested-failure": {
			results: []result.Result{result.Group("g", []result.Result{result.Failure("a", "", 0)})},
			want:    telemetry.OutcomeFailure,
		},
		"all-skipped": {
			results: []result.Result{result.Skip("a"), result.Skip("b")},
			want:    telemetry.OutcomeSkip,
		},
		"no-results": {
			want: telemetry.OutcomeSkip,
		},
		"run-error": {
			err:     errRun,
			results: []result.Result{result.Success("a", 0)},
			want:    telemetry.OutcomeFailure,
		},
		"interrupted": {
			interrupted: true,
			err:         errRun,
			results:     []result.Result{result.Failure("a", "", 0)},
			want:        telemetry.OutcomeInterrupted,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := hookOutcome(tt.interrupted, tt.err, tt.results)

			if got != tt.want {
				t.Errorf("hookOutcome() = %q, want %q", got, tt.want)
			}
		})
	}
}
