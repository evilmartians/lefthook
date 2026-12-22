package controller

import (
	"context"
	"io"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/logger"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/command/replacer"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/exec"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/filter"
	"github.com/evilmartians/lefthook/v2/internal/system"
)

func (c *Controller) setup(
	ctx context.Context,
	opts Options,
	setupInstructions []*config.SetupInstruction,
) error {
	if len(setupInstructions) == 0 {
		return nil
	}

	c.logger.Spinner.Stop()
	defer c.logger.Spinner.Start()

	emptyFilter := filter.New(c.git.Fs, c.logger, filter.Params{})
	commands := make([]string, 0, len(setupInstructions))
	for _, instr := range setupInstructions {
		r := replacer.New(c.git, c.logger, "", "").
			AddTemplates(opts.Templates).
			AddGitArgs(opts.GitArgs)

		if err := r.Discover(instr.Run, emptyFilter); err != nil {
			return err
		}

		if !opts.Force && r.HasEmpty() {
			continue
		}

		rawCommands, _ := r.ReplaceAndSplit(instr.Run, system.MaxCmdLen())
		commands = append(commands, rawCommands...)
	}

	if len(commands) == 0 {
		return nil
	}

	r, w := io.Pipe()
	c.logger.LogSetup(r)

	err := c.executor.Execute(ctx, exec.Options{Commands: commands}, system.NullReader, logger.NewIndentWriter(w))
	_ = w.Close()

	return err
}
