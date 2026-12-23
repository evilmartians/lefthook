package command

import (
	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/git"
	"github.com/evilmartians/lefthook/v2/internal/logger"
)

type JobParams struct {
	Name         string
	Run          string
	Root         string
	Runner       string
	Args         string
	Script       string
	FilesCmd     string
	FileTypes    []string
	Tags         []string
	Glob         []string
	ExcludeFiles []string
	Only         any
	Skip         any
}

type BuilderOptions struct {
	HookName    string
	GitArgs     []string
	ForceFiles  []string
	SourceDirs  []string
	Templates   map[string]string
	GlobMatcher string
	Force       bool

	// FilesFromStdin makes ForceFiles apply even when the list is empty.
	FilesFromStdin bool
}

type Builder struct {
	git    *git.Repo
	logger *logger.ExecutionLogger
	opts   BuilderOptions
}

func NewBuilder(repo *git.Repo, logger *logger.ExecutionLogger, opts BuilderOptions) *Builder {
	return &Builder{
		git:    repo,
		logger: logger,
		opts:   opts,
	}
}

// BuildCommands returns the list of commands and the list of files touched by the command.
func (b *Builder) BuildCommands(params *JobParams) ([]string, []string, error) {
	if len(params.Run) != 0 {
		return b.buildCommand(params)
	} else {
		return b.buildScript(params)
	}
}

func (p *JobParams) validateCommand() error {
	if !config.IsRunFilesCompatible(p.Run) {
		return config.ErrFilesIncompatible
	}

	return nil
}

func (p *JobParams) validateScript() error {
	return nil
}
