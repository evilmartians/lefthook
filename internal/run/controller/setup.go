package controller

import (
	"context"
	"io"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/logger"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/command/replacer"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/exec"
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

	replacer := replacer.New(c.git, c.logger, "", "").
		AddTemplates(opts.Templates).
		AddGitArgs(opts.GitArgs)

	commands := make([]string, 0, len(setupInstructions))
	for _, instr := range setupInstructions {
		if err := replacer.Discover(instr.Run, nil); err != nil {
			return err
		}

		rawCommands, _ := replacer.ReplaceAndSplit(instr.Run, system.MaxCmdLen())
		commands = append(commands, rawCommands...)
	}

	r, w := io.Pipe()
	c.logger.LogSetup(r)

	err := c.executor.Execute(ctx, exec.Options{Commands: commands}, system.NullReader, logger.NewIndentWriter(w))
	_ = w.Close()

	return err
}
