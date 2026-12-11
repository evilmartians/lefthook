package controller

import (
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/command"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/exec"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/filter"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/utils"
	"github.com/evilmartians/lefthook/v2/internal/run/result"
)

const (
	invalidJobError = "either `run`,`script`, or `group` must be provided for a job"
	emptyGroupError = "group must have `jobs`"
)

func (c *Controller) runJob(ctx context.Context, scope *scope, id string, job *config.Job) result.Result {
	// Check if do job is properly configured
	if len(job.Run) > 0 && len(job.Script) > 0 {
		return result.Failure(job.PrintableName(id), invalidJobError, 0)
	}
	if len(job.Run) == 0 && len(job.Script) == 0 && job.Group == nil {
		return result.Failure(job.PrintableName(id), invalidJobError, 0)
	}

	startTime := time.Now()
	if job.Interactive && !scope.opts.DisableTTY && !scope.follow {
		c.logger.Spinner.Stop()
		defer c.logger.Spinner.Start()
	}

	if len(job.Run) != 0 || len(job.Script) != 0 {
		if len(scope.opts.RunOnlyJobs) != 0 && !slices.Contains(scope.opts.RunOnlyJobs, job.Name) {
			return result.Skip(job.PrintableName(id), "by passed job")
		}

		if len(scope.opts.RunOnlyTags) != 0 && (!utils.Intersect(scope.opts.RunOnlyTags, job.Tags) && !utils.Intersect(scope.opts.RunOnlyTags, scope.tags)) {
			return result.Skip(job.PrintableName(id), "by passed tag")
		}

		return c.runSingleJob(ctx, scope, id, job)
	}

	if job.Group != nil {
		extendedScope := scope.extend(job)
		groupName := utils.FirstNonBlank(job.Name, "group #"+id)

		if reason := c.skipReason(extendedScope, job, groupName); len(reason) > 0 {
			return result.Skip(groupName, reason).WithJobs(nil)
		}

		extendedScope.names = slices.Concat(extendedScope.names, []string{groupName})

		if len(job.Group.Jobs) == 0 {
			return result.Failure(groupName, emptyGroupError, 0).WithJobs(nil)
		}

		var results []result.Result
		if job.Group.Parallel {
			results = c.concurrently(ctx, extendedScope, job.Group.Jobs)
		} else {
			results = c.sequentially(ctx, extendedScope, job.Group.Jobs, job.Group.Piped)
		}

		return result.Group(groupName, results, time.Since(startTime))
	}

	return result.Failure(job.PrintableName(id), invalidJobError, time.Since(startTime))
}

func (c *Controller) runSingleJob(ctx context.Context, scope *scope, id string, job *config.Job) result.Result {
	startTime := time.Now()

	name := job.PrintableName(id)
	scope = scope.extend(job)
	logName := strings.Join(slices.Concat(scope.names, []string{name}), " › ")

	if reason := c.skipReason(scope, job, name); len(reason) > 0 {
		return result.Skip(name, reason)
	}

	builder := command.NewBuilder(c.git, c.logger, command.BuilderOptions{
		HookName:    scope.hookName,
		ForceFiles:  scope.opts.Files,
		Force:       scope.opts.Force,
		SourceDirs:  scope.opts.SourceDirs,
		GitArgs:     scope.opts.GitArgs,
		Templates:   scope.opts.Templates,
		GlobMatcher: scope.opts.GlobMatcher,
	})
	commands, files, err := builder.BuildCommands(&command.JobParams{
		Name:         name,
		Run:          job.Run,
		Runner:       job.Runner,
		Args:         job.Args,
		Script:       job.Script,
		Only:         job.Only,
		Skip:         job.Skip,
		Root:         scope.root,
		FileTypes:    scope.fileTypes,
		Glob:         scope.glob,
		FilesCmd:     scope.filesCmd,
		Tags:         scope.tags,
		ExcludeFiles: scope.excludeFiles,
	})
	if err != nil {
		if _, ok := errors.AsType[command.SkipError](err); ok {
			return result.Skip(name, err.Error())
		}

		return result.Failure(name, err.Error(), time.Since(startTime))
	}

	env := maps.Clone(scope.env)
	maps.Copy(env, job.Env)
	env = withGitWorkTree(env, c.git.Paths.Root)

	if job.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, job.Timeout)
		defer cancel()
	}
	err = c.run(ctx, logName, scope.follow, exec.Options{
		Root:        filepath.Join(c.git.Paths.Root, scope.root),
		Commands:    commands,
		Interactive: job.Interactive && !scope.opts.DisableTTY,
		UseStdin:    job.UseStdin,
		Env:         env,
	})

	executionTime := time.Since(startTime)

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return result.Failure(name, "timeout ("+job.Timeout.String()+")", executionTime)
		}

		return result.Failure(name, job.FailText, executionTime)
	}

	if config.HookUsesStagedFiles(scope.hookName) && job.StageFixed && !scope.opts.NoStageFixed {
		if len(files) == 0 {
			var err error
			files, err = c.git.StagedFiles()
			if err != nil {
				c.logger.Warn("Couldn't stage fixed files:", err)
				return result.Success(name, executionTime)
			}

			files = filter.New(c.git.Fs, c.logger, filter.Params{
				RepoRoot:     c.git.Paths.Root,
				Glob:         scope.glob,
				Root:         scope.root,
				ExcludeFiles: scope.excludeFiles,
				FileTypes:    scope.fileTypes,
				GlobMatcher:  scope.opts.GlobMatcher,
			}).Apply(files)
		}

		if len(scope.root) > 0 {
			for i, file := range files {
				files[i] = filepath.Join(scope.root, file)
			}
		}

		c.addStagedFiles(files)
	}

	return result.Success(name, executionTime)
}

// withGitWorkTree pins GIT_WORK_TREE to the repository root when GIT_DIR is set.
//
// Git exports GIT_DIR (but not GIT_WORK_TREE) to hooks running in a linked
// worktree. Without GIT_WORK_TREE git treats the current directory as the top
// of the work tree, so `git add` in a job with `root` stages files at the wrong path.
func withGitWorkTree(env map[string]string, repoRoot string) map[string]string {
	if len(env["GIT_WORK_TREE"]) > 0 || len(os.Getenv("GIT_WORK_TREE")) > 0 {
		return env
	}
	if len(env["GIT_DIR"]) == 0 && len(os.Getenv("GIT_DIR")) == 0 {
		return env
	}

	if env == nil {
		env = make(map[string]string, 1)
	}
	env["GIT_WORK_TREE"] = repoRoot

	return env
}

func (c *Controller) addStagedFiles(files []string) {
	c.filesToStage.Add(files)
}

func (c *Controller) skipReason(scope *scope, job *config.Job, name string) string {
	if c.skipChecker.Check(c.git.State, job.Skip, job.Only) {
		return "by condition"
	}

	if utils.Intersect(scope.excludeTags, scope.tags) {
		return "tags"
	}

	if utils.Intersect(scope.excludeTags, []string{name}) {
		return "name"
	}

	return ""
}
