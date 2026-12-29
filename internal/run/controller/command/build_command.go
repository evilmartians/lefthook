package command

import (
	"strings"

	"al.essio.dev/pkg/shellescape"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/command/replacer"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/filter"
	"github.com/evilmartians/lefthook/v2/internal/system"
)

func (b *Builder) buildCommand(params *JobParams) ([]string, []string, error) {
	if err := params.validateCommand(); err != nil {
		return nil, nil, err
	}

	replacer := b.buildReplacer(params)
	filter := b.buildFilter(params)

	command := strings.Join([]string{params.Run, params.Args}, " ")
	err := replacer.Discover(command, filter)
	if err != nil {
		return nil, nil, err
	}

	// Checking substitutions and skipping execution if it is empty.
	if !b.opts.Force && replacer.HasEmpty() {
		return nil, nil, SkipError{NoFiles}
	}

	// Special case when `files` option specified but not referenced in `run`: return if the result is empty.
	if !b.opts.Force && len(params.FilesCmd) > 0 && replacer.Empty(config.SubFiles) {
		files, err := replacer.Files(config.SubFiles, filter)
		if err != nil {
			return nil, nil, err
		}

		if len(files) == 0 {
			return nil, nil, SkipError{NoFiles}
		}
	}

	commands, replacedFiles := replacer.ReplaceAndSplit(command, system.MaxCmdLen())

	if b.opts.Force || len(replacedFiles) != 0 {
		return commands, replacedFiles, nil
	}

	// Skip if no files were staged (including deleted)
	//nolint:nestif
	if config.HookUsesStagedFiles(b.opts.HookName) {
		files, err := replacer.Files(config.SubStagedFiles, filter)
		if err != nil {
			return nil, nil, err
		}

		if len(files) == 0 {
			files, err = b.git.StagedFilesWithDeleted()
			if err != nil {
				return nil, nil, err
			}

			if len(filter.Apply(files)) == 0 {
				return nil, nil, SkipError{NoStagedFiles}
			}
		}
	}

	// Stdin-only commands must receive ref updates even when no files are pushed.
	hasFileFilters := len(params.Glob) != 0 || len(params.ExcludeFiles) != 0 ||
		len(params.FileTypes) != 0 || len(params.Root) != 0
	if config.HookUsesPushFiles(b.opts.HookName) && (!params.UseStdin || hasFileFilters) {
		files, err := b.pushFilesForCheck(params)
		if err != nil {
			return nil, nil, err
		}

		if len(filter.Apply(files)) == 0 {
			return nil, nil, SkipError{NoPushFiles}
		}
	}

	return commands, replacedFiles, nil
}

func (b *Builder) pushFilesForCheck(params *JobParams) ([]string, error) {
	if len(b.opts.ForceFiles) != 0 {
		return b.opts.ForceFiles, nil
	}
	if len(params.FileTypes) != 0 {
		// A deleted path might still exist on the checked-out branch.
		return b.git.PushFiles()
	}
	return b.git.PushFilesWithDeleted()
}

// buildReplacer creates the replacer with all supported templates for files and arguments.
func (b *Builder) buildReplacer(params *JobParams) replacer.Replacer {
	var r replacer.Replacer
	if len(b.opts.ForceFiles) > 0 {
		r = replacer.NewMocked(b.logger, b.opts.ForceFiles)
	} else {
		r = replacer.New(b.git, b.logger, params.Root, params.FilesCmd)
	}

	return r.
		AddTemplates(b.opts.Templates).
		AddTemplates(map[string]string{
			"lefthook_job_name": shellescape.Quote(params.Name),
		}).
		AddGitArgs(b.opts.GitArgs)
}

func (b *Builder) buildFilter(params *JobParams) *filter.Filter {
	return filter.New(b.git.Fs, b.logger, filter.Params{
		RepoRoot:     b.git.Paths.Root,
		Glob:         params.Glob,
		ExcludeFiles: params.ExcludeFiles,
		Root:         params.Root,
		FileTypes:    params.FileTypes,
		GlobMatcher:  b.opts.GlobMatcher,
	})
}
