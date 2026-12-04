// Package telemetry exports opt-in OpenTelemetry metrics about hook and job runs.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/go-logr/logr/funcr"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"

	"github.com/evilmartians/lefthook/v2/internal/run/result"
)

// Outcome is the value of the lefthook.outcome attribute.
type Outcome string

const (
	OutcomeSuccess     Outcome = "success"
	OutcomeFailure     Outcome = "failure"
	OutcomeSkip        Outcome = "skip"
	OutcomeInterrupted Outcome = "interrupted"
)

const (
	envMetrics             = "LEFTHOOK_OTEL_METRICS"
	envSDKDisabled         = "OTEL_SDK_DISABLED"
	envTemporalityPref     = "OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE"
	meterName              = "github.com/evilmartians/lefthook"
	serviceName            = "lefthook"
	defaultShutdownTimeout = 2 * time.Second

	attrHookName = attribute.Key("lefthook.hook.name")
	attrJobName  = attribute.Key("lefthook.job.name")
	attrOutcome  = attribute.Key("lefthook.outcome")
)

// The SDK's default boundaries assume milliseconds; these cover a hook or job
// taking from a few milliseconds to several minutes.
var durationBuckets = []float64{
	0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60, 120, 300,
}

// DebugLogger receives telemetry setup and export errors. They never reach the
// normal output, so a broken collector can't change what a hook prints.
type DebugLogger interface {
	Debugf(format string, args ...any)
}

// MetricsEnabled applies LEFTHOOK_OTEL_METRICS and OTEL_SDK_DISABLED on top of
// the config value. OTEL_SDK_DISABLED=true always wins, and an unrecognized
// LEFTHOOK_OTEL_METRICS value defers to the config.
func MetricsEnabled(fromConfig bool) bool {
	if strings.EqualFold(strings.TrimSpace(os.Getenv(envSDKDisabled)), "true") {
		return false
	}

	switch strings.ToLower(strings.TrimSpace(os.Getenv(envMetrics))) {
	case "1", "true":
		return true
	case "0", "false":
		return false
	default:
		return fromConfig
	}
}

// Options configures a Recorder. The exporter itself is configured by the
// standard OTEL_EXPORTER_OTLP_* environment variables.
type Options struct {
	Enabled         bool
	ServiceVersion  string
	ShutdownTimeout time.Duration // 0 means the 2s default.
	Logger          DebugLogger   // nil discards debug output.

	// reader replaces the OTLP exporter in tests.
	reader sdkmetric.Reader
}

// Recorder records hook and job metrics. A disabled Recorder is a no-op that
// never initializes the SDK.
type Recorder struct {
	provider        *sdkmetric.MeterProvider
	shutdownTimeout time.Duration
	hookDuration    metric.Float64Histogram
	jobDuration     metric.Float64Histogram
	jobRuns         metric.Int64Counter
}

// NewRecorder returns a no-op Recorder when !opts.Enabled. It never returns a
// nil Recorder: on error the returned Recorder is a no-op, so callers can log
// the error and carry on.
//
// An enabled Recorder must be shut down with Shutdown to flush its metrics.
func NewRecorder(ctx context.Context, opts Options) (*Recorder, error) {
	noop := &Recorder{}
	if !opts.Enabled {
		return noop, nil
	}

	routeSDKDiagnostics(opts.Logger)

	// The resource comes first: once the reader exists, every error path
	// would have to shut it down to stop its goroutine.
	res, err := newResource(ctx, opts.ServiceVersion, opts.Logger)
	if err != nil {
		return noop, err
	}

	reader := opts.reader
	if reader == nil {
		exporter, exportErr := otlpmetrichttp.New(ctx, exporterOptions()...)
		if exportErr != nil {
			return noop, fmt.Errorf("create OTLP metrics exporter: %w", exportErr)
		}
		// The interval is long because lefthook records only after the run;
		// Shutdown does the one export that matters.
		reader = sdkmetric.NewPeriodicReader(exporter, sdkmetric.WithInterval(time.Hour))
	}

	provider := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(reader),
		sdkmetric.WithResource(res),
	)

	r, err := newInstruments(provider, opts.ServiceVersion)
	if err != nil {
		return noop, errors.Join(err, provider.Shutdown(ctx))
	}

	r.shutdownTimeout = opts.ShutdownTimeout
	if r.shutdownTimeout <= 0 {
		r.shutdownTimeout = defaultShutdownTimeout
	}

	return r, nil
}

// RecordHook records the hook's duration and, for each leaf job in results,
// its run count and duration. Jobs inside groups are named by their
// "/"-joined group path. Skipped jobs only count as runs.
func (r *Recorder) RecordHook(ctx context.Context, hook string, d time.Duration, o Outcome, results []result.Result) {
	if r.provider == nil {
		return
	}

	if o != OutcomeSkip {
		r.hookDuration.Record(ctx, d.Seconds(), metric.WithAttributes(
			attrHookName.String(hook),
			attrOutcome.String(string(o)),
		))
	}

	r.recordJobs(ctx, hook, "", o, results)
}

// Shutdown flushes recorded metrics and stops the SDK. It waits at most the
// configured timeout so that an unreachable collector can't stall a commit.
func (r *Recorder) Shutdown(ctx context.Context) error {
	if r.provider == nil {
		return nil
	}

	// An interrupted run cancels ctx, but its metrics are still worth sending.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.shutdownTimeout)
	defer cancel()

	if err := r.provider.Shutdown(ctx); err != nil {
		return fmt.Errorf("flush telemetry: %w", err)
	}

	return nil
}

func (r *Recorder) recordJobs(ctx context.Context, hook, prefix string, hookOutcome Outcome, results []result.Result) {
	for _, res := range results {
		name := res.Name
		if prefix != "" {
			name = prefix + "/" + name
		}

		if len(res.Sub) > 0 {
			r.recordJobs(ctx, hook, name, hookOutcome, res.Sub)
			continue
		}

		o := jobOutcome(res, hookOutcome)
		attrs := metric.WithAttributes(
			attrHookName.String(hook),
			attrJobName.String(name),
			attrOutcome.String(string(o)),
		)

		r.jobRuns.Add(ctx, 1, attrs)
		if o != OutcomeSkip {
			r.jobDuration.Record(ctx, res.Duration.Seconds(), attrs)
		}
	}
}

// jobOutcome reports a failed job of an interrupted hook as interrupted: the
// failure is almost always the signal killing the job, not a real failure.
func jobOutcome(res result.Result, hookOutcome Outcome) Outcome {
	switch {
	case res.Skip():
		return OutcomeSkip
	case res.Success():
		return OutcomeSuccess
	case hookOutcome == OutcomeInterrupted:
		return OutcomeInterrupted
	default:
		return OutcomeFailure
	}
}

func newInstruments(provider *sdkmetric.MeterProvider, version string) (*Recorder, error) {
	meter := provider.Meter(meterName, metric.WithInstrumentationVersion(version))

	hookDuration, err := meter.Float64Histogram(
		"lefthook.hook.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of a lefthook hook run."),
		metric.WithExplicitBucketBoundaries(durationBuckets...),
	)
	if err != nil {
		return nil, fmt.Errorf("create lefthook.hook.duration: %w", err)
	}

	jobDuration, err := meter.Float64Histogram(
		"lefthook.job.duration",
		metric.WithUnit("s"),
		metric.WithDescription("Duration of a lefthook job run. Skipped jobs are not recorded."),
		metric.WithExplicitBucketBoundaries(durationBuckets...),
	)
	if err != nil {
		return nil, fmt.Errorf("create lefthook.job.duration: %w", err)
	}

	jobRuns, err := meter.Int64Counter(
		"lefthook.job.runs",
		metric.WithUnit("{run}"),
		metric.WithDescription("Number of lefthook job runs, including skipped ones."),
	)
	if err != nil {
		return nil, fmt.Errorf("create lefthook.job.runs: %w", err)
	}

	return &Recorder{
		provider:     provider,
		hookDuration: hookDuration,
		jobDuration:  jobDuration,
		jobRuns:      jobRuns,
	}, nil
}

// newResource lists the default attributes first so that OTEL_SERVICE_NAME
// and OTEL_RESOURCE_ATTRIBUTES, applied after them, take precedence. A
// malformed OTEL_RESOURCE_ATTRIBUTES pair only drops that pair.
func newResource(ctx context.Context, version string, l DebugLogger) (*resource.Resource, error) {
	attrs := []attribute.KeyValue{attribute.String("service.name", serviceName)}
	if version != "" {
		attrs = append(attrs, attribute.String("service.version", version))
	}

	res, err := resource.New(ctx, resource.WithAttributes(attrs...), resource.WithFromEnv())
	if errors.Is(err, resource.ErrPartialResource) && res != nil {
		if l != nil {
			l.Debugf("[lefthook] telemetry: %v", err)
		}
		return res, nil
	}
	if err != nil {
		return nil, fmt.Errorf("build telemetry resource: %w", err)
	}

	return res, nil
}

// exporterOptions defaults to delta temporality: every lefthook process is
// short-lived, so cumulative series from separate processes would collide.
// Explicit options override the environment in the exporter, so the default
// is only set when the user hasn't picked a valid temporality themselves.
func exporterOptions() []otlpmetrichttp.Option {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(envTemporalityPref))) {
	case "cumulative", "delta", "lowmemory":
		return nil
	default:
		return []otlpmetrichttp.Option{
			otlpmetrichttp.WithTemporalitySelector(sdkmetric.DeltaTemporalitySelector),
		}
	}
}

// routeSDKDiagnostics sends the SDK's errors and warnings to the debug log.
// By default the SDK prints export errors to stderr, which would change
// lefthook's output whenever the collector is down.
func routeSDKDiagnostics(l DebugLogger) {
	debugf := func(string, ...any) {}
	if l != nil {
		debugf = l.Debugf
	}

	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) {
		debugf("[lefthook] telemetry: %v", err)
	}))
	otel.SetLogger(funcr.New(func(prefix, args string) {
		if prefix == "" {
			debugf("[lefthook] telemetry: %s", args)
			return
		}
		debugf("[lefthook] telemetry: %s %s", prefix, args)
	}, funcr.Options{Verbosity: 1}))
}
