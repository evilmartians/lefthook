package wrapper

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/logger"
	"github.com/evilmartians/lefthook/v2/internal/system"
)

const (
	unstagedPatchName    = "lefthook-unstaged"     // -> .git/info/lefthook-unstaged.patch
	unstagedAllPatchName = "lefthook-unstaged-all" // -> .git/info/lefthook-unstaged-all.patch

	// By default git reads file names as glob patterns: [id].js also matches i.js and d.js.
	literalPathspecs = "--literal-pathspecs"
)

var (
	cmdRemotes         = []string{"git", "branch", "--remotes"}
	reHeadBranch       = regexp.MustCompile(`HEAD -> (?P<name>.*)$`)
	reOriginHeadBranch = regexp.MustCompile(`ref: refs/remotes/origin/(?P<name>.*)$`)
)

// Wrapper wraps the calls to Git.
type Wrapper struct {
	// File system layer
	fs afero.Fs

	// Logger
	logger *logger.Logger

	// Command executor with system-dependent adjustments
	cmd *Cmd

	// Cached values
	cache *cache
}

func New(fs afero.Fs, command system.Command, logger *logger.Logger) *Wrapper {
	cmd := NewCmd(command, logger)

	return &Wrapper{
		fs:     fs,
		logger: logger,
		cmd:    cmd,
		cache:  &cache{},
	}
}

// Files0 returns NULL-separated file names by command.
func (w *Wrapper) Files0(cmd []string) ([]string, error) {
	lines, err := w.cmd.cmdList0Relative(cmd, "")
	if err != nil {
		return nil, err
	}

	return w.existingFilepaths(lines), nil
}

// FilesRelative returns \n-separated file names by command.
func (w *Wrapper) FilesRelative(cmd []string, dir string) ([]string, error) {
	lines, err := w.cmd.cmdListRelative(cmd, dir)
	if err != nil {
		return nil, err
	}

	// Without -z git quotes names with special characters.
	return slices.Collect(w.selectFiles(unquoted(trimmed(slices.Values(lines))))), nil
}

// existingFilepaths keeps the files among NULL-separated names. Git prints
// such names as they are, so quotes in them are part of the name.
func (w *Wrapper) existingFilepaths(lines []string) []string {
	return slices.Collect(w.selectFiles(trimmed(slices.Values(lines))))
}

// resolveHeadBranch determines the upstream head branch.
func (w *Wrapper) resolveHeadBranch() string {
	if branch := w.readOriginHead(); len(branch) > 0 {
		return branch
	}

	branches, err := w.cmd.cmdLines(cmdRemotes)
	if err == nil {
		for _, branch := range branches {
			matches := reHeadBranch.FindStringSubmatch(branch)
			if matches == nil {
				continue
			}
			return matches[reHeadBranch.SubexpIndex("name")]
		}
	}

	return ""
}

func (w *Wrapper) readOriginHead() string {
	originHead := filepath.Join(w.cache.gitPath, "refs", "remotes", "origin", "HEAD")
	if _, err := w.fs.Stat(originHead); os.IsNotExist(err) {
		return ""
	}

	file, err := w.fs.Open(originHead)
	if err != nil {
		return ""
	}
	defer func() {
		if err := file.Close(); err != nil {
			w.logger.Warnf("Could not close %s: %s", originHead, err)
		}
	}()

	scanner := bufio.NewScanner(file)
	_ = scanner.Scan()
	match := reOriginHeadBranch.FindStringSubmatch(scanner.Text())
	if match == nil {
		return ""
	}

	// Return the remote-tracking ref (e.g. "origin/main"), not the bare
	// branch name: the bare name may not exist as a local branch (a clone
	// that never checked out the default branch has no local "main").
	return "origin/" + match[reOriginHeadBranch.SubexpIndex("name")]
}

func (w *Wrapper) unstagedPatchPath() string {
	if len(w.cache.unstagedPatchPath) > 0 {
		return w.cache.unstagedPatchPath
	}

	w.cache.unstagedPatchPath = w.buildPatchPath(unstagedPatchName)

	return w.cache.unstagedPatchPath
}

func (w *Wrapper) unstagedAllPatchPath() string {
	if len(w.cache.unstagedAllPatchPath) > 0 {
		return w.cache.unstagedAllPatchPath
	}

	w.cache.unstagedAllPatchPath = w.buildPatchPath(unstagedAllPatchName)

	return w.cache.unstagedAllPatchPath
}

func (w *Wrapper) buildPatchPath(name string) string {
	pathBuilder := strings.Builder{}
	pathBuilder.WriteString(filepath.Join(w.cache.infoPath, name))

	if w.cache.worktree {
		pathBuilder.WriteString(".")
		pathBuilder.WriteString(w.cache.projectDirname())
	}

	pathBuilder.WriteString(".patch")

	return pathBuilder.String()
}
