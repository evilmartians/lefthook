package command

import (
	"bytes"
	"io"
	"net/http"
	"path/filepath"
	"sync"
	"testing"

	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/gittest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

const telemetryHook = `
manual:
  jobs:
    - name: lint
      run: echo lint
`

type otlpCollector struct {
	mu       sync.Mutex
	bodies   [][]byte
	requests int
}

func (c *otlpCollector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)

	c.mu.Lock()
	if r.URL.Path == "/v1/metrics" {
		c.requests++
		c.bodies = append(c.bodies, body)
	}
	c.mu.Unlock()

	w.WriteHeader(http.StatusOK)
}

func (c *otlpCollector) exported() bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, body := range c.bodies {
		if bytes.Contains(body, []byte(`"lefthook.job.name","value":{"stringValue":"lint"}`)) {
			return true
		}
	}

	return false
}

func (c *otlpCollector) requestCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()

	return c.requests
}

func runTelemetryHook(t *testing.T, config, endpoint string, envs map[string]string) error {
	t.Helper()

	root := t.TempDir()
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

	return lefthook.Run(t.Context(), RunArgs{Hook: "manual"})
}
