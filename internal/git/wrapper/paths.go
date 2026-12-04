package wrapper

import (
	"path/filepath"
)

var cmdPaths = []string{
	"git", "rev-parse", "--path-format=absolute",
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

	// Worktree is true when Git dir belongs to a linked worktree.
	Worktree bool
}

func (w *Wrapper) Paths() (*Paths, error) {
	paths, err := w.cmd.cmdLines(cmdPaths)
	if err != nil {
		return nil, err
	}

	// Refresh the current paths
	w.cmd.root = paths[0]
	w.cache.infoPath = filepath.Clean(paths[2])
	w.cache.gitPath = paths[3]
	w.cache.worktree = paths[3] != paths[4]

	return &Paths{
		Root:     paths[0],
		Hooks:    paths[1],
		Info:     w.cache.infoPath,
		Git:      w.cache.gitPath,
		Worktree: w.cache.worktree,
	}, nil
}
