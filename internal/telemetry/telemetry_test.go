package telemetry_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	collectorpb "go.opentelemetry.io/proto/slim/otlp/collector/metrics/v1"
	metricspb "go.opentelemetry.io/proto/slim/otlp/metrics/v1"
	"google.golang.org/protobuf/proto"

	"github.com/evilmartians/lefthook/v2/internal/run/result"
	"github.com/evilmartians/lefthook/v2/internal/telemetry"
)

// point flattens one collected data point so tests can compare it with cmp.
type point struct {
	Metric string
	Unit   string
	Attrs  string
	Count  uint64
	Sum    float64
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
			want: []point{
				hookPoint("success"),
				jobDurationPoint("lint", "success", 1),
				jobDurationPoint("test", "success", 0.5),
				jobRunsPoint("lint", "success"),
				jobRunsPoint("test", "success"),
			},
		},
		"skip-not-in-histogram": {
			outcome: telemetry.OutcomeFailure,
			results: []result.Result{
				result.Failure("lint", "boom", 250*time.Millisecond),
				result.Skip("test"),
			},
			want: []point{
				hookPoint("failure"),
				jobDurationPoint("lint", "failure", 0.25),
				jobRunsPoint("lint", "failure"),
				jobRunsPoint("test", "skip"),
			},
		},
		"nested-groups": {
			outcome: telemetry.OutcomeFailure,
			results: []result.Result{
				result.Group("group", []result.Result{
					result.Success("a", time.Second),
					result.Group("inner", []result.Result{
						result.Failure("b", "boom", 2*time.Second),
					}),
				}),
			},
			want: []point{
				hookPoint("failure"),
				jobDurationPoint("group/a", "success", 1),
				jobDurationPoint("group/inner/b", "failure", 2),
				jobRunsPoint("group/a", "success"),
				jobRunsPoint("group/inner/b", "failure"),
			},
		},
		"interrupted": {
			outcome: telemetry.OutcomeInterrupted,
			results: []result.Result{
				result.Success("lint", time.Second),
				result.Failure("test", "signal: interrupt", time.Second),
			},
			want: []point{
				hookPoint("interrupted"),
				jobDurationPoint("lint", "success", 1),
				jobDurationPoint("test", "interrupted", 1),
				jobRunsPoint("lint", "success"),
				jobRunsPoint("test", "interrupted"),
			},
		},
		"skipped-hook": {
			outcome: telemetry.OutcomeSkip,
			results: []result.Result{result.Skip("lint")},
			want:    []point{jobRunsPoint("lint", "skip")},
		},
	} {
		t.Run(name, func(t *testing.T) {
			reader := sdkmetric.NewManualReader()
			rec, err := telemetry.NewRecorder(t.Context(), telemetry.WithReader(telemetry.Options{Enabled: true}, reader))
			if err != nil {
				t.Fatalf("telemetry.NewRecorder() error = %v", err)
			}
			t.Cleanup(func() { _ = rec.Shutdown(context.Background()) })

			rec.RecordHook(t.Context(), "pre-commit", 3*time.Second, tt.outcome, tt.results)

			got := collect(t, reader)
			if !cmp.Equal(got, tt.want) {
				t.Errorf("collected points mismatch (-got +want):\n%s", cmp.Diff(got, tt.want))
			}
		})
	}
}

func TestNewRecorder(t *testing.T) {
	for name, tt := range map[string]struct {
		enabled      bool
		wantNoop     bool
		wantRequests int
	}{
		"disabled": {enabled: false, wantNoop: true, wantRequests: 0},
		"enabled":  {enabled: true, wantNoop: false, wantRequests: 1},
	} {
		t.Run(name, func(t *testing.T) {
			collector := newCollector(t)
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.url)

			rec, err := telemetry.NewRecorder(t.Context(), telemetry.Options{Enabled: tt.enabled})
			if err != nil {
				t.Fatalf("telemetry.NewRecorder() error = %v", err)
			}
			if rec.IsNoop() != tt.wantNoop {
				t.Errorf("rec.IsNoop() = %v, want %v", rec.IsNoop(), tt.wantNoop)
			}

			rec.RecordHook(t.Context(), "pre-commit", time.Second, telemetry.OutcomeSuccess,
				[]result.Result{result.Success("lint", time.Second)})
			if err := rec.Shutdown(t.Context()); err != nil {
				t.Errorf("rec.Shutdown() error = %v", err)
			}

			if got := len(collector.requests()); got != tt.wantRequests {
				t.Errorf("collector requests = %d, want %d", got, tt.wantRequests)
			}
		})
	}
}

func TestRecorder_Shutdown_temporality(t *testing.T) {
	for name, tt := range map[string]struct {
		preference string
		want       metricspb.AggregationTemporality
	}{
		"default-delta": {
			want: metricspb.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA,
		},
		"env-cumulative": {
			preference: "cumulative",
			want:       metricspb.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE,
		},
		"env-invalid": {
			preference: "bogus",
			want:       metricspb.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA,
		},
	} {
		t.Run(name, func(t *testing.T) {
			collector := newCollector(t)
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.url)
			t.Setenv("OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE", tt.preference)

			rec, err := telemetry.NewRecorder(t.Context(), telemetry.Options{Enabled: true, ServiceVersion: "1.2.3"})
			if err != nil {
				t.Fatalf("telemetry.NewRecorder() error = %v", err)
			}
			rec.RecordHook(t.Context(), "pre-commit", time.Second, telemetry.OutcomeSuccess,
				[]result.Result{result.Success("lint", time.Second)})
			if err := rec.Shutdown(t.Context()); err != nil {
				t.Fatalf("rec.Shutdown() error = %v", err)
			}

			requests := collector.requests()
			if len(requests) != 1 {
				t.Fatalf("collector requests = %d, want 1", len(requests))
			}

			var req collectorpb.ExportMetricsServiceRequest
			if err := proto.Unmarshal(requests[0], &req); err != nil {
				t.Fatalf("proto.Unmarshal() error = %v", err)
			}

			for _, rm := range req.GetResourceMetrics() {
				for _, sm := range rm.GetScopeMetrics() {
					for _, m := range sm.GetMetrics() {
						got := m.GetHistogram().GetAggregationTemporality()
						if m.GetSum() != nil {
							got = m.GetSum().GetAggregationTemporality()
						}
						if got != tt.want {
							t.Errorf("%s temporality = %v, want %v", m.GetName(), got, tt.want)
						}
					}
				}
			}
		})
	}
}

func TestRecorder_Shutdown_resource(t *testing.T) {
	for name, tt := range map[string]struct {
		serviceName string
		attributes  string
		want        map[string]string
	}{
		"default": {
			want: map[string]string{"service.name": "lefthook", "service.version": "1.2.3"},
		},
		"env-service-name": {
			serviceName: "my-hooks",
			want:        map[string]string{"service.name": "my-hooks", "service.version": "1.2.3"},
		},
		"malformed-env-attribute": {
			attributes: "team=web,repo",
			want:       map[string]string{"service.name": "lefthook", "service.version": "1.2.3", "team": "web"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			collector := newCollector(t)
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.url)
			t.Setenv("OTEL_SERVICE_NAME", tt.serviceName)
			t.Setenv("OTEL_RESOURCE_ATTRIBUTES", tt.attributes)

			rec, err := telemetry.NewRecorder(t.Context(), telemetry.Options{Enabled: true, ServiceVersion: "1.2.3"})
			if err != nil {
				t.Fatalf("telemetry.NewRecorder() error = %v", err)
			}
			rec.RecordHook(t.Context(), "pre-commit", time.Second, telemetry.OutcomeSuccess, nil)
			if err := rec.Shutdown(t.Context()); err != nil {
				t.Fatalf("rec.Shutdown() error = %v", err)
			}

			requests := collector.requests()
			if len(requests) != 1 {
				t.Fatalf("collector requests = %d, want 1", len(requests))
			}
			var req collectorpb.ExportMetricsServiceRequest
			if err := proto.Unmarshal(requests[0], &req); err != nil {
				t.Fatalf("proto.Unmarshal() error = %v", err)
			}

			got := map[string]string{}
			for _, attr := range req.GetResourceMetrics()[0].GetResource().GetAttributes() {
				got[attr.GetKey()] = attr.GetValue().GetStringValue()
			}
			if !cmp.Equal(got, tt.want) {
				t.Errorf("resource attributes = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRecorder_Shutdown_bound(t *testing.T) {
	release := make(chan struct{})
	hanging := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		<-release
	}))
	// Cleanups run last-in first-out, so the handler is released before Close
	// waits for it.
	t.Cleanup(hanging.Close)
	t.Cleanup(func() { close(release) })

	for name, tt := range map[string]struct {
		endpoint string
		timeout  time.Duration
		maxWait  time.Duration
	}{
		"unreachable-default": {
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
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", tt.endpoint)

			rec, err := telemetry.NewRecorder(t.Context(), telemetry.Options{Enabled: true, ShutdownTimeout: tt.timeout})
			if err != nil {
				t.Fatalf("telemetry.NewRecorder() error = %v", err)
			}
			rec.RecordHook(t.Context(), "pre-commit", time.Second, telemetry.OutcomeSuccess,
				[]result.Result{result.Success("lint", time.Second)})

			start := time.Now()
			err = rec.Shutdown(t.Context())
			elapsed := time.Since(start)

			if err == nil {
				t.Errorf("rec.Shutdown() error = nil, want an export error")
			}
			if elapsed > tt.maxWait {
				t.Errorf("rec.Shutdown() took %v, want at most %v", elapsed, tt.maxWait)
			}
		})
	}
}

func TestRecorder_Shutdown_canceledContext(t *testing.T) {
	collector := newCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", collector.url)

	rec, err := telemetry.NewRecorder(t.Context(), telemetry.Options{Enabled: true})
	if err != nil {
		t.Fatalf("telemetry.NewRecorder() error = %v", err)
	}
	rec.RecordHook(t.Context(), "pre-commit", time.Second, telemetry.OutcomeInterrupted, nil)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := rec.Shutdown(ctx); err != nil {
		t.Errorf("rec.Shutdown() error = %v", err)
	}

	if got := len(collector.requests()); got != 1 {
		t.Errorf("collector requests = %d, want 1", got)
	}
}

func hookPoint(outcome string) point {
	return point{
		Metric: "lefthook.hook.duration",
		Unit:   "s",
		Attrs:  "lefthook.hook.name=pre-commit,lefthook.outcome=" + outcome,
		Count:  1,
		Sum:    3,
	}
}

func jobDurationPoint(job, outcome string, seconds float64) point {
	return point{
		Metric: "lefthook.job.duration",
		Unit:   "s",
		Attrs:  jobAttrs(job, outcome),
		Count:  1,
		Sum:    seconds,
	}
}

func jobRunsPoint(job, outcome string) point {
	return point{
		Metric: "lefthook.job.runs",
		Unit:   "{run}",
		Attrs:  jobAttrs(job, outcome),
		Sum:    1,
	}
}

func jobAttrs(job, outcome string) string {
	return "lefthook.hook.name=pre-commit,lefthook.job.name=" + job + ",lefthook.outcome=" + outcome
}

func collect(t *testing.T, reader sdkmetric.Reader) []point {
	t.Helper()

	var rm metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &rm); err != nil {
		t.Fatalf("reader.Collect() error = %v", err)
	}

	var points []point
	for _, sm := range rm.ScopeMetrics {
		for _, m := range sm.Metrics {
			switch data := m.Data.(type) {
			case metricdata.Histogram[float64]:
				for _, dp := range data.DataPoints {
					points = append(points, point{m.Name, m.Unit, attrString(dp.Attributes), dp.Count, dp.Sum})
				}
			case metricdata.Sum[int64]:
				for _, dp := range data.DataPoints {
					points = append(points, point{m.Name, m.Unit, attrString(dp.Attributes), 0, float64(dp.Value)})
				}
			default:
				t.Fatalf("unexpected data type %T for %s", data, m.Name)
			}
		}
	}

	slices.SortFunc(points, func(a, b point) int {
		return strings.Compare(a.Metric+a.Attrs, b.Metric+b.Attrs)
	})

	return points
}

func attrString(set attribute.Set) string {
	parts := make([]string, 0, set.Len())
	for _, kv := range set.ToSlice() {
		parts = append(parts, string(kv.Key)+"="+kv.Value.String())
	}

	return strings.Join(parts, ",")
}

type collector struct {
	url    string
	mu     sync.Mutex
	bodies [][]byte
}

func newCollector(t *testing.T) *collector {
	t.Helper()

	c := &collector{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		c.mu.Lock()
		c.bodies = append(c.bodies, body)
		c.mu.Unlock()
		w.Header().Set("Content-Type", "application/x-protobuf")
	}))
	t.Cleanup(server.Close)
	c.url = server.URL

	return c
}

func (c *collector) requests() [][]byte {
	c.mu.Lock()
	defer c.mu.Unlock()

	return slices.Clone(c.bodies)
}
