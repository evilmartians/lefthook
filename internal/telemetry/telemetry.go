// Package telemetry exports opt-in OpenTelemetry metrics about hook and job
// runs. It writes OTLP/HTTP JSON itself instead of using the OpenTelemetry
// SDK, which would add several megabytes to the binary for one request per run.
package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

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
	envMetrics          = "LEFTHOOK_OTEL_METRICS"
	envSDKDisabled      = "OTEL_SDK_DISABLED"
	envEndpoint         = "OTEL_EXPORTER_OTLP_ENDPOINT"
	envMetricsEndpoint  = "OTEL_EXPORTER_OTLP_METRICS_ENDPOINT"
	envHeaders          = "OTEL_EXPORTER_OTLP_HEADERS"
	envMetricsHeaders   = "OTEL_EXPORTER_OTLP_METRICS_HEADERS"
	envTimeout          = "OTEL_EXPORTER_OTLP_TIMEOUT"
	envMetricsTimeout   = "OTEL_EXPORTER_OTLP_METRICS_TIMEOUT"
	envTemporalityPref  = "OTEL_EXPORTER_OTLP_METRICS_TEMPORALITY_PREFERENCE"
	envServiceName      = "OTEL_SERVICE_NAME"
	envResourceAttrs    = "OTEL_RESOURCE_ATTRIBUTES"
	defaultEndpoint     = "http://localhost:4318"
	metricsPath         = "/v1/metrics"
	scopeName           = "github.com/evilmartians/lefthook"
	serviceName         = "lefthook"
	defaultFlushTimeout = 2 * time.Second
	maxErrorBody        = 256

	attrHookName = "lefthook.hook.name"
	attrJobName  = "lefthook.job.name"
	attrOutcome  = "lefthook.outcome"
)

// Values of the OTLP AggregationTemporality enum.
const (
	temporalityDelta      = 1
	temporalityCumulative = 2
)

// Bucket boundaries in seconds, covering a hook or job taking from a few
// milliseconds to several minutes.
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

// Options configures a Recorder. The export itself is configured by the
// standard OTEL_EXPORTER_OTLP_* environment variables.
type Options struct {
	Enabled        bool
	ServiceVersion string
	FlushTimeout   time.Duration // 0 means the 2s default.
	Logger         DebugLogger   // nil discards debug output.
}

// Recorder collects hook and job metrics and exports them in one request on
// Shutdown. A disabled Recorder is a no-op that never touches the network.
type Recorder struct {
	enabled      bool
	version      string
	logger       DebugLogger
	endpoint     string
	headers      [][2]string
	timeout      time.Duration
	temporality  int
	resource     []keyValue
	startTime    time.Time
	hookPoints   []histogramPoint
	jobPoints    []histogramPoint
	jobPointByID map[string]int
}

// NewRecorder returns a no-op Recorder when !opts.Enabled. It never returns a
// nil Recorder: on error the returned Recorder is a no-op, so callers can log
// the error and carry on.
func NewRecorder(_ context.Context, opts Options) (*Recorder, error) {
	noop := &Recorder{}
	if !opts.Enabled {
		return noop, nil
	}

	endpoint, err := metricsEndpoint()
	if err != nil {
		return noop, err
	}

	r := &Recorder{
		enabled:      true,
		version:      opts.ServiceVersion,
		logger:       opts.Logger,
		endpoint:     endpoint,
		timeout:      opts.FlushTimeout,
		temporality:  temporality(),
		startTime:    time.Now(),
		jobPointByID: make(map[string]int),
	}
	if r.timeout <= 0 {
		r.timeout = defaultFlushTimeout
	}
	if t, ok := r.envTimeout(); ok && t < r.timeout {
		r.timeout = t
	}
	r.headers = r.parsePairs(firstSet(envMetricsHeaders, envHeaders))
	r.resource = r.newResource()

	return r, nil
}

// RecordHook records the hook's duration and the duration of each leaf job
// in results. Jobs inside groups are named by their "/"-joined group path.
// Skipped hooks and jobs aren't recorded: they take no time, and in a large
// config they would outnumber the jobs that ran.
func (r *Recorder) RecordHook(hook string, d time.Duration, o Outcome, results []result.Result) {
	if !r.enabled {
		return
	}

	now := time.Now()
	if o != OutcomeSkip {
		r.hookPoints = append(r.hookPoints, newHistogramPoint(now, d, []keyValue{
			stringAttr(attrHookName, hook),
			stringAttr(attrOutcome, string(o)),
		}))
	}

	r.recordJobs(now, hook, "", o, results)
}

// Shutdown exports the recorded metrics. It waits at most the flush timeout
// so that an unreachable collector can't stall a commit.
func (r *Recorder) Shutdown(ctx context.Context) error {
	if !r.enabled || len(r.hookPoints)+len(r.jobPoints) == 0 {
		return nil
	}

	body, err := json.Marshal(r.payload())
	if err != nil {
		return fmt.Errorf("encode telemetry: %w", err)
	}

	// An interrupted run cancels ctx, but its metrics are still worth sending.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), r.timeout)
	defer cancel()

	if err := r.post(ctx, body); err != nil {
		return fmt.Errorf("export telemetry to %s: %w", r.endpoint, err)
	}

	return nil
}

func (r *Recorder) recordJobs(now time.Time, hook, prefix string, hookOutcome Outcome, results []result.Result) {
	for _, res := range results {
		name := res.Name
		if prefix != "" {
			name = prefix + "/" + name
		}

		if len(res.Sub) > 0 {
			r.recordJobs(now, hook, name, hookOutcome, res.Sub)
			continue
		}

		o := jobOutcome(res, hookOutcome)
		if o == OutcomeSkip {
			continue
		}

		// Jobs can share a name, and OTLP expects one point per attribute set.
		id := name + "\x00" + string(o)
		if i, ok := r.jobPointByID[id]; ok {
			r.jobPoints[i].add(res.Duration)
			continue
		}

		r.jobPointByID[id] = len(r.jobPoints)
		r.jobPoints = append(r.jobPoints, newHistogramPoint(now, res.Duration, []keyValue{
			stringAttr(attrHookName, hook),
			stringAttr(attrJobName, name),
			stringAttr(attrOutcome, string(o)),
		}))
	}
}

// jobOutcome reports a failed job of an interrupted hook as interrupted: the
// failure is almost always the signal killing the job, not a real failure.
func jobOutcome(res result.Result, hookOutcome Outcome) Outcome {
	switch {
	case res.Skipped():
		return OutcomeSkip
	case res.Successful():
		return OutcomeSuccess
	case hookOutcome == OutcomeInterrupted:
		return OutcomeInterrupted
	default:
		return OutcomeFailure
	}
}

func (r *Recorder) post(ctx context.Context, body []byte) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}

	for _, h := range r.headers {
		req.Header.Set(h[0], h[1])
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "lefthook/"+r.version)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}

	msg, readErr := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	closeErr := resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("%s: %s", resp.Status, bytes.TrimSpace(msg))
	}

	// The collector accepted the metrics, so a broken response body is the
	// only thing left to report.
	return errors.Join(readErr, closeErr)
}

// metricsEndpoint follows the OTLP exporter spec: the signal-specific variable
// is a full URL, while the generic one is a base URL that gets /v1/metrics.
func metricsEndpoint() (string, error) {
	raw := strings.TrimSpace(os.Getenv(envMetricsEndpoint))
	if raw == "" {
		base := strings.TrimSpace(os.Getenv(envEndpoint))
		if base == "" {
			base = defaultEndpoint
		}
		raw = strings.TrimSuffix(base, "/") + metricsPath
	}

	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse OTLP metrics endpoint: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("OTLP metrics endpoint %q: scheme must be http or https", raw)
	}

	return u.String(), nil
}

// temporality defaults to delta: every lefthook process is short-lived, so
// cumulative series from separate processes would collide in most backends.
func temporality() int {
	if strings.EqualFold(strings.TrimSpace(os.Getenv(envTemporalityPref)), "cumulative") {
		return temporalityCumulative
	}

	return temporalityDelta
}

func (r *Recorder) envTimeout() (time.Duration, bool) {
	raw := firstSet(envMetricsTimeout, envTimeout)
	if raw == "" {
		return 0, false
	}

	ms, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || ms <= 0 {
		r.debugf("ignoring invalid OTLP timeout %q", raw)
		return 0, false
	}

	return time.Duration(ms) * time.Millisecond, true
}

// newResource lists the defaults first so that OTEL_RESOURCE_ATTRIBUTES and
// then OTEL_SERVICE_NAME override them, as the SDK specification requires.
func (r *Recorder) newResource() []keyValue {
	attrs := []keyValue{stringAttr("service.name", serviceName)}
	if r.version != "" {
		attrs = append(attrs, stringAttr("service.version", r.version))
	}

	for _, p := range r.parsePairs(os.Getenv(envResourceAttrs)) {
		attrs = setAttr(attrs, p[0], p[1])
	}
	if name := strings.TrimSpace(os.Getenv(envServiceName)); name != "" {
		attrs = setAttr(attrs, "service.name", name)
	}

	return attrs
}

// parsePairs reads the comma-separated, percent-encoded key=value lists used
// by OTEL_EXPORTER_OTLP_HEADERS and OTEL_RESOURCE_ATTRIBUTES. A malformed pair
// is dropped on its own, so one typo doesn't disable telemetry.
func (r *Recorder) parsePairs(raw string) [][2]string {
	var pairs [][2]string
	for item := range strings.SplitSeq(raw, ",") {
		if strings.TrimSpace(item) == "" {
			continue
		}

		key, value, ok := strings.Cut(item, "=")
		key = strings.TrimSpace(key)
		if !ok || key == "" {
			r.debugf("ignoring malformed pair %q", item)
			continue
		}

		decoded, err := url.PathUnescape(strings.TrimSpace(value))
		if err != nil {
			r.debugf("ignoring pair %q: %v", key, err)
			continue
		}

		pairs = append(pairs, [2]string{key, decoded})
	}

	return pairs
}

func (r *Recorder) debugf(format string, args ...any) {
	if r.logger != nil {
		r.logger.Debugf("[lefthook] telemetry: "+format, args...)
	}
}

func firstSet(envs ...string) string {
	for _, env := range envs {
		if v := os.Getenv(env); strings.TrimSpace(v) != "" {
			return v
		}
	}

	return ""
}

func setAttr(attrs []keyValue, key, value string) []keyValue {
	for i := range attrs {
		if attrs[i].Key == key {
			attrs[i].Value.StringValue = value
			return attrs
		}
	}

	return append(attrs, stringAttr(key, value))
}
