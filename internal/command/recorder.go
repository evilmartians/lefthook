//go:build !no_telemetry

package command

import (
	"context"
	"strconv"
	"time"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/utils"
	"github.com/evilmartians/lefthook/v2/internal/run/result"
	"github.com/evilmartians/lefthook/v2/internal/telemetry"
	"github.com/evilmartians/lefthook/v2/internal/version"
)

// newRecorder never fails the run: telemetry problems only reach the debug log.
func (l *Lefthook) newRecorder(ctx context.Context, cfg *config.Config) hookRecorder {
	recorder, err := telemetry.NewRecorder(ctx, telemetry.Options{
		Enabled:        telemetry.MetricsEnabled(cfg.Telemetry != nil && cfg.Telemetry.Metrics),
		ServiceVersion: version.Version(false),
		Logger:         l.logger,
	})
	if err != nil {
		l.logger.Debugf("[lefthook] telemetry: %s", err)
	}

	return otelHookRecorder{recorder: recorder}
}

type otelHookRecorder struct {
	recorder *telemetry.Recorder
}

func (r otelHookRecorder) shutdown(ctx context.Context, l *Lefthook) {
	if err := r.recorder.Shutdown(ctx); err != nil {
		l.logger.Debugf("[lefthook] telemetry: %s", err)
	}
}

func (r otelHookRecorder) record(ctx context.Context, hook *config.Hook, duration time.Duration, err error, results []result.Result) {
	r.recorder.RecordHook(hook.Name, duration, hookOutcome(ctx.Err() != nil, err, results), metricResults(hook.Jobs, results))
}

// metricResults renames the results of unnamed jobs, which lefthook names
// after their run command, to "[<index>]": commands can hold secrets and
// change often, so they must not become metric attributes.
func metricResults(jobs []*config.Job, results []result.Result) []result.Result {
	commandIDs := make(map[string]string)
	groupJobs := make(map[string][]*config.Job)
	for i, job := range jobs {
		id := strconv.Itoa(i)
		switch {
		case job.Group != nil:
			groupJobs[utils.FirstNonBlank(job.Name, "group ("+id+")")] = job.Group.Jobs
		case job.Name == "" && job.Run != "":
			commandIDs[job.Run] = "[" + id + "]"
		}
	}

	renamed := make([]result.Result, len(results))
	for i, res := range results {
		if sub, ok := groupJobs[res.Name]; ok && len(res.Sub) > 0 {
			res.Sub = metricResults(sub, res.Sub)
		} else if id, ok := commandIDs[res.Name]; ok {
			res.Name = id
		}
		renamed[i] = res
	}

	return renamed
}

// hookOutcome treats a hook in which no job ran as skipped, so hooks that
// skip themselves (e.g. during a rebase) don't skew the duration histogram.
func hookOutcome(interrupted bool, runErr error, results []result.Result) telemetry.Outcome {
	if interrupted {
		return telemetry.OutcomeInterrupted
	}
	if runErr != nil {
		return telemetry.OutcomeFailure
	}

	outcome := telemetry.OutcomeSkip
	for _, res := range results {
		if res.Failed() {
			return telemetry.OutcomeFailure
		}
		if res.Successful() {
			outcome = telemetry.OutcomeSuccess
		}
	}

	return outcome
}
