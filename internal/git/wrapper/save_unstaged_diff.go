package wrapper

import (
	"fmt"

	"github.com/spf13/afero"
)

const patchMode = 0o644

func (w *Wrapper) SaveUnstagedDiff(files []string) error {
	if len(files) == 0 {
		// Git is not called without files, and a patch left by a killed hook must not be applied
		if err := afero.WriteFile(w.fs, w.unstagedPatchPath(), nil, patchMode); err != nil {
			return fmt.Errorf("failed to clean up the patch: %w", err)
		}
	}

	_, err := w.cmd.batchedCmd(
		[]string{
			"git",
			"diff",
			"--binary",          // support binary files
			"--unified=0",       // do not add lines around diff for consistent behavior
			"--no-color",        // disable colors for consistent behavior
			"--no-ext-diff",     // disable external diff tools for consistent behavior
			"--src-prefix=a/",   // force prefix for consistent behavior
			"--dst-prefix=b/",   // force prefix for consistent behavior
			"--patch",           // output a patch that can be applied
			"--submodule=short", // always use the default short format for submodules
			"--output=" + w.unstagedPatchPath(),
			"--",
		}, files)
	if err != nil {
		return fmt.Errorf("failed to create a diff for files: %w", err)
	}

	_, err = w.cmd.cmd([]string{
		"git",
		"diff",
		"--binary",
		"--unified=0",
		"--no-color",
		"--no-ext-diff",
		"--src-prefix=a/",
		"--dst-prefix=b/",
		"--patch",
		"--submodule=short",
		"--output=" + w.unstagedAllPatchPath(),
		"--",
	})
	if err != nil {
		return fmt.Errorf("failed to create a diff for all files: %w", err)
	}

	return nil
}
