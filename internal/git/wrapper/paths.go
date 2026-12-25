package wrapper

import (
	"fmt"
	"path/filepath"
	"regexp"

	"github.com/evilmartians/lefthook/v2/internal/version"
)

const (
	pathFormatAbsolute = "--path-format=absolute"
	// Below this version an old Git gets no fallback: lefthook could install
	// hooks there but not run all of them.
	minFallbackVersion = "2.25.0"
)

var reGitVersion = regexp.MustCompile(`\d+\.\d+\.\d+`)

var cmdPaths = []string{
	"git", "rev-parse", pathFormatAbsolute,
	"--show-toplevel",
	"--git-path", "hooks",
	"--git-path", "info",
	"--git-dir",
	"--git-common-dir",
}

type Paths struct {
	// Project root path
	Root string

	// .git/hooks/ dir path
	Hooks string

	// .git/ dir path
	Git string

	// .git/info/ dir path
	Info string
}

func (w *Wrapper) Paths() (*Paths, error) {
	paths, err := w.cmd.cmdLines(cmdPaths)
	if err != nil {
		return nil, err
	}

	// Git older than 2.31.0 does not know --path-format: it prints the option
	// back as the first line and then paths relative to the working directory.
	if paths[0] == pathFormatAbsolute {
		gitVersion, err := w.Version()
		if err != nil {
			return nil, fmt.Errorf("failed to get Git version: %w", err)
		}

		if version.Check(minFallbackVersion, reGitVersion.FindString(gitVersion)) == nil {
			paths, err = absolutePaths(w.cmd.root, paths[1:])
			if err != nil {
				return nil, fmt.Errorf("failed to make Git paths absolute: %w", err)
			}
		}
	}

	// Refresh the current paths
	w.cmd.root = paths[0]
	w.cache.infoPath = filepath.Clean(paths[2])
	w.cache.gitPath = paths[3]
	w.cache.worktree = paths[3] != paths[4]

	return &Paths{
		Root:  paths[0],
		Hooks: paths[1],
		Info:  w.cache.infoPath,
		Git:   w.cache.gitPath,
	}, nil
}

// absolutePaths resolves the relative paths Git printed, dir being the directory it ran in.
func absolutePaths(dir string, paths []string) ([]string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}

	// Git counts from the real directory, not from a symlink leading to it.
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}

	result := make([]string, len(paths))
	for i, path := range paths {
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		// Git prints forward slashes on Windows too.
		result[i] = filepath.ToSlash(path)
	}

	return result, nil
}
