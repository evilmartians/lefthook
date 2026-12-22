package wrapper

import (
	"fmt"
	"io"
	"os"
)

var unstagedDiffCmd = []string{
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
}

func (w *Wrapper) SaveUnstagedDiff(files []string) error {
	if err := w.saveUnstagedDiffBatched(files); err != nil {
		return fmt.Errorf("failed to create a diff for files: %w", err)
	}

	cmd := append(append([]string{}, unstagedDiffCmd...), "--output="+w.unstagedAllPatchPath(), "--")
	if _, err := w.cmd.cmd(cmd); err != nil {
		return fmt.Errorf("failed to create a diff for all files: %w", err)
	}

	return nil
}

// saveUnstagedDiffBatched writes the diff of the files to the patch. The files are split
// into batches to fit the command length limit: each batch is written to a separate
// file, and appended to the patch.
func (w *Wrapper) saveUnstagedDiffBatched(files []string) error {
	patchPath := w.unstagedPatchPath()
	partPath := patchPath + ".part"
	defer func() { _ = w.fs.Remove(partPath) }()

	for i, batch := range w.cmd.batches(len(unstagedDiffCmd), files) {
		output := patchPath
		if i > 0 {
			output = partPath
		}

		cmd := append(append([]string{}, unstagedDiffCmd...), "--output="+output, "--")
		if _, err := w.cmd.cmd(append(cmd, batch...)); err != nil {
			return fmt.Errorf("error in batch %d: %w", i, err)
		}

		if i > 0 {
			if err := w.appendFile(patchPath, partPath); err != nil {
				return err
			}
		}
	}

	return nil
}

func (w *Wrapper) appendFile(dst, src string) error {
	in, err := w.fs.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := w.fs.OpenFile(dst, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}

	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}

	return out.Close()
}
