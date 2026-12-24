package wrapper

import (
	"slices"

	"github.com/spf13/afero"
)

func (w *Wrapper) UnstagedDiffApplicable() bool {
	return w.diffApplicable(w.unstagedPatchPath())
}

// AllUnstagedDiffApplicableToIndex checks if the diff of all unstaged changes applies to the index.
func (w *Wrapper) AllUnstagedDiffApplicableToIndex() bool {
	return w.diffApplicable(w.unstagedAllPatchPath(), "--cached")
}

func (w *Wrapper) diffApplicable(diffPath string, args ...string) bool {
	if ok, _ := afero.Exists(w.fs, diffPath); !ok {
		return true
	}

	stat, err := w.fs.Stat(diffPath)
	if err != nil {
		return true
	}

	if stat.Size() == 0 {
		return true
	}

	_, err = w.cmd.cmd(slices.Concat([]string{
		"git",
		"apply",
		"-v",
		"--whitespace=nowarn",
		"--recount",
		"--unidiff-zero",
		"--check",
	}, args, []string{"--", diffPath}))

	return err == nil
}
