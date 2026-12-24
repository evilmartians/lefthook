package telemetry_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/evilmartians/lefthook/v2/internal/run/result"
	"github.com/evilmartians/lefthook/v2/internal/telemetry"
)

var otelEnvs = []string{
	"LEFTHOOK_OTEL_METRICS",
	"OTEL_SDK_DISABLED",
	"OTEL_EXPORTER_OTLP_ENDPOINT",
	"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT",
	"OTEL_EXPORTER_OTLP_HEADERS",
	"OTEL_EXPORTER_OTLP_METRICS_HEADERS",
	"OTEL_EXPORTER_OTLP_TIMEOUT",
	"OTEL_EXPORTER_OTLP_METRICS_TIMEOUT",
	"OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE",
	"OTEL_SERVICE_NAME",
	"OTEL_RESOURCE_ATTRIBUTES",
}

// point flattens one exported data point so tests can compare it with cmp.
type point struct {
	Metric string
	Attrs  string
	Count  string
	Sum    float64
}

type request struct {
	Path    string
	Headers http.Header
	Body    []byte
}

type collector struct {
	url    string
	status int

	mu   sync.Mutex
	reqs []request
}

func newCollector(t *testing.T, status int) *collector {
	t.Helper()

	c := &collector{status: status}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		c.mu.Lock()
		c.reqs = append(c.reqs, request{Path: r.URL.Path, Headers: r.Header.Clone(), Body: body})
		c.mu.Unlock()
		w.WriteHeader(c.status)
		_, _ = w.Write([]byte(`{"error":"nope"}`))
	}))
	t.Cleanup(server.Close)
	c.url = server.URL

	return c
}

func (c *collector) requests() []request {
	c.mu.Lock()
	defer c.mu.Unlock()

	return slices.Clone(c.reqs)
}

// payload is the subset of the OTLP JSON export request the tests inspect.
type payload struct {
	ResourceMetrics []struct {
		Resource struct {
			Attributes []attr `json:"attributes"`
		} `json:"resource"`
		ScopeMetrics []struct {
			Scope struct {
				Name string `json:"name"`
			} `json:"scope"`
			Metrics []struct {
				Name      string `json:"name"`
				Unit      string `json:"unit"`
				Histogram struct {
					AggregationTemporality int `json:"aggregationTemporality"`
					DataPoints             []struct {
						Attributes   []attr    `json:"attributes"`
						Count        string    `json:"count"`
						Sum          float64   `json:"sum"`
						BucketCounts []string  `json:"bucketCounts"`
						Bounds       []float64 `json:"explicitBounds"`
					} `json:"dataPoints"`
				} `json:"histogram"`
			} `json:"metrics"`
		} `json:"scopeMetrics"`
	} `json:"resourceMetrics"`
}

type attr struct {
	Key   string `json:"key"`
	Value struct {
		StringValue string `json:"stringValue"`
	} `json:"value"`
}

func attrString(attrs []attr) string {
	parts := make([]string, len(attrs))
	for i, a := range attrs {
		parts[i] = a.Key + "=" + a.Value.StringValue
	}

	return strings.Join(parts, ",")
}

func decode(t *testing.T, body []byte) payload {
	t.Helper()

	var p payload
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("json.Unmarshal(export body) error = %v", err)
	}
	if len(p.ResourceMetrics) != 1 || len(p.ResourceMetrics[0].ScopeMetrics) != 1 {
		t.Fatalf("export body has %d resources, want exactly 1 resource with 1 scope", len(p.ResourceMetrics))
	}

	return p
}

func points(t *testing.T, body []byte) []point {
	t.Helper()

	var got []point
	for _, m := range decode(t, body).ResourceMetrics[0].ScopeMetrics[0].Metrics {
		for _, dp := range m.Histogram.DataPoints {
			got = append(got, point{Metric: m.Name, Attrs: attrString(dp.Attributes), Count: dp.Count, Sum: dp.Sum})
		}
	}

	return got
}

// export records one pre-commit run and returns the collector's requests.
func export(t *testing.T, envs map[string]string, o telemetry.Outcome, results []result.Result) ([]request, error) {
	t.Helper()

	c := newCollector(t, http.StatusOK)
	for _, env := range otelEnvs {
		t.Setenv(env, "")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", c.url)
	for env, value := range envs {
		t.Setenv(env, value)
	}

	rec, err := telemetry.NewRecorder(t.Context(), telemetry.Options{Enabled: true, ServiceVersion: "2.0.0"})
	if err != nil {
		t.Fatalf("telemetry.NewRecorder() error = %v", err)
	}
	rec.RecordHook("pre-commit", 3*time.Second, o, results)
	err = rec.Shutdown(t.Context())

	return c.requests(), err
}

func TestMetricsEnabled(t *testing.T) {
	for name, tt := range map[string]struct {
		metrics     string
		sdkDisabled string
		fromConfig  bool
		want        bool
	}{
		"unset-config-on":       {fromConfig: true, want: true},
		"unset-config-off":      {fromConfig: false, want: false},
		"env-one":               {metrics: "1", want: true},
		"env-true":              {metrics: "TRUE", want: true},
		"env-zero":              {metrics: "0", fromConfig: true, want: false},
		"env-false":             {metrics: "false", fromConfig: true, want: false},
		"env-unknown":           {metrics: "yes", fromConfig: true, want: true},
		"sdk-disabled":          {sdkDisabled: "true", metrics: "1", fromConfig: true, want: false},
		"sdk-disabled-mixed":    {sdkDisabled: "True", fromConfig: true, want: false},
		"sdk-disabled-false":    {sdkDisabled: "false", metrics: "1", want: true},
		"sdk-disabled-non-bool": {sdkDisabled: "1", fromConfig: true, want: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("LEFTHOOK_OTEL_METRICS", tt.metrics)
			t.Setenv("OTEL_SDK_DISABLED", tt.sdkDisabled)

			if got := telemetry.MetricsEnabled(tt.fromConfig); got != tt.want {
				t.Errorf("telemetry.MetricsEnabled(%v) = %v, want %v", tt.fromConfig, got, tt.want)
			}
		})
	}
}

func TestRecorder_RecordHook(t *testing.T) {
	hook := func(outcome string) point {
		return point{"lefthook.hook.duration", "lefthook.hook.name=pre-commit,lefthook.outcome=" + outcome, "1", 3}
	}
	job := func(name, outcome, count string, sum float64) point {
		return point{"lefthook.job.duration", "lefthook.hook.name=pre-commit,lefthook.job.name=" + name + ",lefthook.outcome=" + outcome, count, sum}
	}

	for name, tt := range map[string]struct {
		outcome telemetry.Outcome
		results []result.Result
		want    []point
	}{
		"all-success": {
			outcome: telemetry.OutcomeSuccess,
			results: []result.Result{
				result.Success("lint", time.Second),
				result.Success("test", 500*time.Millisecond),
			},
			want: []point{hook("success"), job("lint", "success", "1", 1), job("test", "success", "1", 0.5)},
		},
		"skip-not-exported": {
			outcome: telemetry.OutcomeFailure,
			results: []result.Result{
				result.Failure("lint", "boom", 250*time.Millisecond),
				result.Skip("test", ""),
			},
			want: []point{hook("failure"), job("lint", "failure", "1", 0.25)},
		},
		"warning": {
			outcome: telemetry.OutcomeSuccess,
			results: []result.Result{result.Warning("lint", "boom", time.Second)},
			want:    []point{hook("success"), job("lint", "failure", "1", 1)},
		},
		"nested-groups": {
			outcome: telemetry.OutcomeFailure,
			results: []result.Result{
				result.Group("group", []result.Result{
					result.Success("a", time.Second),
					result.Group("inner", []result.Result{
						result.Failure("b", "boom", 2*time.Second),
					}, 2*time.Second),
				}, 3*time.Second),
			},
			want: []point{hook("failure"), job("group/a", "success", "1", 1), job("group/inner/b", "failure", "1", 2)},
		},
		"interrupted": {
			outcome: telemetry.OutcomeInterrupted,
			results: []result.Result{
				result.Success("lint", time.Second),
				result.Failure("test", "signal: interrupt", time.Second),
			},
			want: []point{hook("interrupted"), job("lint", "success", "1", 1), job("test", "interrupted", "1", 1)},
		},
		"duplicate-names": {
			outcome: telemetry.OutcomeSuccess,
			results: []result.Result{
				result.Success("lint", time.Second),
				result.Success("lint", 2*time.Second),
			},
			want: []point{hook("success"), job("lint", "success", "2", 3)},
		},
	} {
		t.Run(name, func(t *testing.T) {
			reqs, err := export(t, nil, tt.outcome, tt.results)
			if err != nil {
				t.Fatalf("rec.Shutdown() error = %v", err)
			}
			if len(reqs) != 1 {
				t.Fatalf("collector requests = %d, want 1", len(reqs))
			}

			if got := points(t, reqs[0].Body); !cmp.Equal(got, tt.want) {
				t.Errorf("exported points mismatch (-got +want):\n%s", cmp.Diff(got, tt.want))
			}
		})
	}
}

func TestRecorder_Shutdown_nothingRan(t *testing.T) {
	reqs, err := export(t, nil, telemetry.OutcomeSkip, []result.Result{result.Skip("lint", "")})
	if err != nil {
		t.Errorf("rec.Shutdown() error = %v", err)
	}
	if len(reqs) != 0 {
		t.Errorf("collector requests = %d, want 0", len(reqs))
	}
}

func TestRecorder_Shutdown_request(t *testing.T) {
	reqs, err := export(t, map[string]string{
		"OTEL_EXPORTER_OTLP_HEADERS": "x-team=abc%3D, x-dataset = lefthook,broken",
	}, telemetry.OutcomeSuccess, []result.Result{result.Success("lint", 40*time.Millisecond)})
	if err != nil {
		t.Fatalf("rec.Shutdown() error = %v", err)
	}
	if len(reqs) != 1 {
		t.Fatalf("collector requests = %d, want 1", len(reqs))
	}

	req := reqs[0]
	for header, want := range map[string]string{
		"Content-Type": "application/json",
		"User-Agent":   "lefthook/2.0.0",
		"X-Team":       "abc=",
		"X-Dataset":    "lefthook",
	} {
		if got := req.Headers.Get(header); got != want {
			t.Errorf("request header %s = %q, want %q", header, got, want)
		}
	}
	if req.Path != "/v1/metrics" {
		t.Errorf("request path = %q, want %q", req.Path, "/v1/metrics")
	}

	m := decode(t, req.Body).ResourceMetrics[0].ScopeMetrics[0].Metrics[1]
	dp := m.Histogram.DataPoints[0]
	wantBuckets := []string{"0", "0", "0", "1", "0", "0", "0", "0", "0", "0", "0", "0", "0", "0", "0", "0"}
	if m.Unit != "s" {
		t.Errorf("metric unit = %q, want %q", m.Unit, "s")
	}
	if !cmp.Equal(dp.BucketCounts, wantBuckets) {
		t.Errorf("bucketCounts = %v, want %v", dp.BucketCounts, wantBuckets)
	}
	if len(dp.Bounds) != len(dp.BucketCounts)-1 {
		t.Errorf("explicitBounds has %d values, want %d", len(dp.Bounds), len(dp.BucketCounts)-1)
	}
}

func TestRecorder_Shutdown_endpoint(t *testing.T) {
	c := newCollector(t, http.StatusOK)

	for name, tt := range map[string]struct {
		envs     map[string]string
		wantPath string
	}{
		"generic-base": {
			envs:     map[string]string{"OTEL_EXPORTER_OTLP_ENDPOINT": c.url + "/otlp/"},
			wantPath: "/otlp/v1/metrics",
		},
		"signal-full-url": {
			envs: map[string]string{
				"OTEL_EXPORTER_OTLP_ENDPOINT":         "http://127.0.0.1:1",
				"OTEL_EXPORTER_OTLP_METRICS_ENDPOINT": c.url + "/custom",
			},
			wantPath: "/custom",
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, env := range otelEnvs {
				t.Setenv(env, "")
			}
			for env, value := range tt.envs {
				t.Setenv(env, value)
			}
			before := len(c.requests())

			rec, err := telemetry.NewRecorder(t.Context(), telemetry.Options{Enabled: true})
			if err != nil {
				t.Fatalf("telemetry.NewRecorder() error = %v", err)
			}
			rec.RecordHook("pre-commit", time.Second, telemetry.OutcomeSuccess, nil)
			if err := rec.Shutdown(t.Context()); err != nil {
				t.Fatalf("rec.Shutdown() error = %v", err)
			}

			reqs := c.requests()
			if len(reqs) != before+1 {
				t.Fatalf("collector requests = %d, want %d", len(reqs), before+1)
			}
			if got := reqs[len(reqs)-1].Path; got != tt.wantPath {
				t.Errorf("request path = %q, want %q", got, tt.wantPath)
			}
		})
	}
}

func TestNewRecorder(t *testing.T) {
	for name, tt := range map[string]struct {
		enabled  bool
		endpoint string
		wantErr  bool
	}{
		"disabled-ignores-env": {enabled: false, endpoint: "ftp://bad"},
		"enabled":              {enabled: true, endpoint: "http://localhost:4318"},
		"bad-scheme":           {enabled: true, endpoint: "ftp://collector", wantErr: true},
		"unparsable-host":      {enabled: true, endpoint: "http://[::1", wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "")
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tt.endpoint)

			rec, err := telemetry.NewRecorder(t.Context(), telemetry.Options{Enabled: tt.enabled})
			if (err != nil) != tt.wantErr {
				t.Errorf("telemetry.NewRecorder() error = %v, want error %v", err, tt.wantErr)
			}
			if rec == nil {
				t.Fatal("telemetry.NewRecorder() = nil, want a Recorder")
			}
		})
	}
}

func TestRecorder_Shutdown_temporality(t *testing.T) {
	for name, tt := range map[string]struct {
		pref string
		want int
	}{
		"default-delta":  {want: 1},
		"env-cumulative": {pref: "Cumulative", want: 2},
		"env-lowmemory":  {pref: "lowmemory", want: 1},
		"env-invalid":    {pref: "bogus", want: 1},
	} {
		t.Run(name, func(t *testing.T) {
			reqs, err := export(t, map[string]string{
				"OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE": tt.pref,
			}, telemetry.OutcomeSuccess, nil)
			if err != nil || len(reqs) != 1 {
				t.Fatalf("export: requests = %d, error = %v", len(reqs), err)
			}

			m := decode(t, reqs[0].Body).ResourceMetrics[0].ScopeMetrics[0].Metrics[0]
			if got := m.Histogram.AggregationTemporality; got != tt.want {
				t.Errorf("aggregationTemporality = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestRecorder_Shutdown_resource(t *testing.T) {
	for name, tt := range map[string]struct {
		envs map[string]string
		want string
	}{
		"default": {
			want: "service.name=lefthook,service.version=2.0.0",
		},
		"env-attributes": {
			envs: map[string]string{"OTEL_RESOURCE_ATTRIBUTES": "team=web,service.version=9,repo=a%2Cb"},
			want: "service.name=lefthook,service.version=9,team=web,repo=a,b",
		},
		"service-name-wins": {
			envs: map[string]string{"OTEL_SERVICE_NAME": "hooks", "OTEL_RESOURCE_ATTRIBUTES": "service.name=other"},
			want: "service.name=hooks,service.version=2.0.0",
		},
		"malformed-pair": {
			envs: map[string]string{"OTEL_RESOURCE_ATTRIBUTES": "team=web,oops,=x"},
			want: "service.name=lefthook,service.version=2.0.0,team=web",
		},
	} {
		t.Run(name, func(t *testing.T) {
			reqs, err := export(t, tt.envs, telemetry.OutcomeSuccess, nil)
			if err != nil || len(reqs) != 1 {
				t.Fatalf("export: requests = %d, error = %v", len(reqs), err)
			}

			got := attrString(decode(t, reqs[0].Body).ResourceMetrics[0].Resource.Attributes)
			if got != tt.want {
				t.Errorf("resource attributes = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRecorder_Shutdown_errors(t *testing.T) {
	release := make(chan struct{})
	hanging := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		<-release
	}))
	// Cleanups run last-in first-out, so the handler is released before Close
	// waits for it.
	t.Cleanup(hanging.Close)
	t.Cleanup(func() { close(release) })
	rejecting := newCollector(t, http.StatusUnauthorized)

	for name, tt := range map[string]struct {
		endpoint string
		timeout  time.Duration
		envs     map[string]string
		maxWait  time.Duration
		wantText string
	}{
		"unreachable": {
			endpoint: "http://127.0.0.1:1",
			maxWait:  3 * time.Second,
		},
		"hanging-default": {
			endpoint: hanging.URL,
			maxWait:  3 * time.Second,
		},
		"hanging-custom": {
			endpoint: hanging.URL,
			timeout:  200 * time.Millisecond,
			maxWait:  time.Second,
		},
		"hanging-env-timeout": {
			endpoint: hanging.URL,
			envs:     map[string]string{"OTEL_EXPORTER_OTLP_TIMEOUT": "200"},
			maxWait:  time.Second,
		},
		"rejected": {
			endpoint: rejecting.url,
			maxWait:  time.Second,
			wantText: `401 Unauthorized: {"error":"nope"}`,
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, env := range otelEnvs {
				t.Setenv(env, "")
			}
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tt.endpoint)
			for env, value := range tt.envs {
				t.Setenv(env, value)
			}

			rec, err := telemetry.NewRecorder(t.Context(), telemetry.Options{Enabled: true, FlushTimeout: tt.timeout})
			if err != nil {
				t.Fatalf("telemetry.NewRecorder() error = %v", err)
			}
			rec.RecordHook("pre-commit", time.Second, telemetry.OutcomeSuccess, nil)

			start := time.Now()
			err = rec.Shutdown(t.Context())
			elapsed := time.Since(start)

			if err == nil {
				t.Fatal("rec.Shutdown() error = nil, want an export error")
			}
			if !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("rec.Shutdown() error = %q, want it to contain %q", err, tt.wantText)
			}
			if elapsed > tt.maxWait {
				t.Errorf("rec.Shutdown() took %v, want at most %v", elapsed, tt.maxWait)
			}
		})
	}
}

func TestRecorder_Shutdown_canceledContext(t *testing.T) {
	c := newCollector(t, http.StatusOK)
	for _, env := range otelEnvs {
		t.Setenv(env, "")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", c.url)

	rec, err := telemetry.NewRecorder(t.Context(), telemetry.Options{Enabled: true})
	if err != nil {
		t.Fatalf("telemetry.NewRecorder() error = %v", err)
	}
	rec.RecordHook("pre-commit", time.Second, telemetry.OutcomeInterrupted, nil)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := rec.Shutdown(ctx); err != nil {
		t.Errorf("rec.Shutdown() error = %v", err)
	}

	if got := len(c.requests()); got != 1 {
		t.Errorf("collector requests = %d, want 1", got)
	}
}
