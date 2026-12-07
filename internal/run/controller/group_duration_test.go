package controller

import (
	"context"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"

	"github.com/evilmartians/lefthook/v2/internal/run/controller/exec"
	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/configtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/gittest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

const jobTime = 200 * time.Millisecond

// sleepExecutor runs every command by waiting jobTime.
type sleepExecutor struct{}

func (sleepExecutor) Execute(_ context.Context, _ exec.Options, _ io.Reader, _ io.Writer) error {
	time.Sleep(jobTime)
	return nil
}

func TestGroupDurationIsTheTimeTheGroupRan(t *testing.T) {
	root, err := filepath.Abs("src")
	assert.NoError(t, err)

	controller := &Controller{
		logger:       loggertest.NewExecution(),
		filesToStage: newStageFilesList(),
		git: gittest.NewRepositoryBuilder().
			Root(root).
			Cmd(cmdtest.NewSpyCmd(nil)).
			Fs(afero.NewMemMapFs()).
			Build(),
		executor: sleepExecutor{},
		cmd:      cmdtest.NewSpyCmd(nil),
	}

	hook := configtest.ParseHook(`
    jobs:
      - name: sequential
        group:
          jobs:
            - run: one
            - run: two
      - name: parallel
        group:
          parallel: true
          jobs:
            - run: one
            - run: two
            - run: three
  `)
	hook.Name = "post-commit"

	results, err := controller.RunHook(t.Context(), Options{}, hook)
	assert.NoError(t, err)
	assert.Len(t, results, 2)

	sequential, parallel := results[0], results[1]
	assert.Equal(t, "sequential", sequential.Name)
	assert.GreaterOrEqual(t, sequential.Duration, 2*jobTime)
	assert.Equal(t, "parallel", parallel.Name)
	assert.GreaterOrEqual(t, parallel.Duration, jobTime)
	assert.Less(t, parallel.Duration, 2*jobTime, "three jobs ran at once, not one after another")
}
