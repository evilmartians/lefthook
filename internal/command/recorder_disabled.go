//go:build no_telemetry

package command

import (
	"context"
	"time"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/run/result"
)

type noopHookRecorder struct{}

func (*Lefthook) newRecorder(context.Context, *config.Config) hookRecorder {
	return noopHookRecorder{}
}

func (noopHookRecorder) shutdown(context.Context, *Lefthook) {}

func (noopHookRecorder) record(context.Context, *config.Hook, time.Duration, error, []result.Result) {
}
