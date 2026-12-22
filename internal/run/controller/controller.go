// Package controller handles ordering, filtering, substitutions while running
// jobs for a given hook.
package controller

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/git"
	"github.com/evilmartians/lefthook/v2/internal/logger"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/exec"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/utils"
	"github.com/evilmartians/lefthook/v2/internal/run/result"
	"github.com/evilmartians/lefthook/v2/internal/system"
)

const prePushHook = "pre-push"

type Controller struct {
	git          *git.Repo
	logger       *logger.ExecutionLogger
	cachedStdin  *utils.CachedReader
	executor     exec.Executor
	cmd          system.CommandWithContext
	skipChecker  *config.SkipChecker
	filesToStage *stageFilesList
}

type Options struct {
	GitArgs           []string
	ExcludeFiles      []string
	Files             []string
	RunOnlyJobs       []string
	RunOnlyTags       []string
	SourceDirs        []string
	Templates         map[string]string
	GlobMatcher       string
	DisableTTY        bool
	FailOnChanges     bool
	FailOnChangesDiff bool
	Force             bool
	SkipLFS           bool
	NoStageFixed      bool
}

func NewController(repo *git.Repo, logger *logger.ExecutionLogger) *Controller {
	return &Controller{
		git:    repo,
		logger: logger,

		// Some hooks use STDIN for parsing data from Git. To allow multiple commands
		// and scripts access the same Git data STDIN is cached via CachedReader.
		cachedStdin: utils.NewCachedReader(os.Stdin),

		// Executor interface for jobs
		executor: exec.New(logger),

		// Command interface (for LFS hooks)
		cmd: system.Cmd,

		skipChecker:  config.NewSkipChecker(logger, system.Cmd),
		filesToStage: newStageFilesList(),
	}
}

func (c *Controller) RunHook(ctx context.Context, opts Options, hook *config.Hook) ([]result.Result, error) {
	results := make([]result.Result, 0, len(hook.Jobs))

	if c.skipChecker.Check(c.git.State, hook.Skip, hook.Only) {
		// Not a good UI here, need to reconsider logging the skipping of the whole hook
		results = append(results, result.Skip(hook.Name, "hook setting").WithJobs(nil))
		return results, nil
	}

	if hook.Name == prePushHook && len(opts.GitArgs) > 0 {
		input, err := io.ReadAll(c.cachedStdin.Reader())
		if err != nil {
			return results, fmt.Errorf("read pre-push ref updates: %w", err)
		}
		repo := c.git
		defer func() { c.git = repo }()
		c.git = c.git.WithPushRefs(opts.GitArgs[0], string(input))
	}

	if !opts.SkipLFS {
		if err := c.runLFSHook(ctx, hook.Name, opts.GitArgs); err != nil {
			return results, err
		}
	}

	if err := c.setup(ctx, opts, hook.Setup); err != nil {
		c.logger.Warnf("Failed to run setup: %s\n", err)
	}

	if !opts.DisableTTY && !hook.Follow {
		c.logger.Spinner.Start()
		defer c.logger.Spinner.Stop()
	}

	guard := newGuard(
		c.git,
		c.logger,
		c.filesToStage,
		!opts.NoStageFixed && config.HookUsesStagedFiles(hook.Name),
		opts.FailOnChanges,
		opts.FailOnChangesDiff,
	)
	scope := newScope(hook, opts)
	err := guard.wrap(func() {
		if hook.Parallel {
			results = c.concurrently(ctx, scope, hook.Jobs)
		} else {
			results = c.sequentially(ctx, scope, hook.Jobs, hook.Piped)
		}
	})
	if err != nil {
		return results, err
	}

	// If --job/--command was given but nothing in the hook matched it, every job
	// (and therefore every top-level result, since a Group's status is `skip` only
	// when all of its own sub-results are) was skipped rather than actually run.
	// Without this check, a typo'd job/command name silently "succeeds" having done
	// nothing at all.
	if len(opts.RunOnlyJobs) > 0 && len(results) > 0 {
		matched := false
		for _, res := range results {
			if !res.Skipped() {
				matched = true
				break
			}
		}
		if !matched {
			return results, fmt.Errorf("no job matching %s found in hook %q", strings.Join(opts.RunOnlyJobs, ", "), hook.Name)
		}
	}

	return results, nil
}

func (c *Controller) concurrently(ctx context.Context, scope *scope, jobs []*config.Job) []result.Result {
	var wg sync.WaitGroup

	results := make([]result.Result, 0, len(jobs))
	resultsChan := make(chan result.Result, len(jobs))

	for i, job := range jobs {
		id := strconv.Itoa(i)

		wg.Add(1)
		go func(job *config.Job) {
			defer wg.Done()
			resultsChan <- c.runJob(ctx, scope, id, job)
		}(job)
	}

	wg.Wait()
	close(resultsChan)
	for result := range resultsChan {
		results = append(results, result)
	}

	return results
}

func (c *Controller) sequentially(ctx context.Context, scope *scope, jobs []*config.Job, piped bool) []result.Result {
	results := make([]result.Result, 0, len(jobs))
	var failPipe bool

	for i, job := range jobs {
		id := strconv.Itoa(i)

		if piped && failPipe {
			skipped := result.Skip(job.PrintableName(id), "broken pipe")
			if job.Group != nil && job.Run == "" && job.Script == "" {
				skipped = skipped.WithJobs(nil)
			}
			results = append(results, skipped)
			continue
		}

		result := c.runJob(ctx, scope, id, job)
		if piped && result.Failed() {
			failPipe = true
		}

		results = append(results, result)
	}

	return results
}
