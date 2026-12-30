package wrapper

import (
	"errors"
	"strings"
)

const (
	originFilePrefix = "file:"
	includesFlag     = "--includes"
)

// unsetHooksPath removes core.hooksPath from the config scope (`--global` or `--local`).
//
// `git config --unset-all` only touches the file of the scope itself, so a value
// that comes from an included file (see [include] and [includeIf]) survives it.
// Such a value is removed from the file it is defined in.
func (w *Wrapper) unsetHooksPath(scope string) error {
	_, unsetErr := w.cmd.cmd([]string{"git", "config", scope, "--unset-all", "core.hooksPath"})

	out, err := w.cmd.cmd([]string{"git", "config", scope, includesFlag, "--show-origin", "--get-all", "core.hooksPath"})
	if err != nil || out == "" {
		// Nothing is left or it can't be told where it is: report the first error, if any.
		return unsetErr
	}

	var errs []error
	for _, file := range originFiles(out) {
		_, err := w.cmd.cmd([]string{"git", "config", "--file", file, "--unset-all", "core.hooksPath"})
		if err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// originFiles extracts config file paths from the `--show-origin` output.
// Lines look like `file:<path><TAB><value>`; other origins (like `command line:`) are skipped.
func originFiles(out string) []string {
	var files []string
	seen := make(map[string]struct{})

	for line := range strings.SplitSeq(out, "\n") {
		origin, _, found := strings.Cut(line, "\t")
		if !found {
			continue
		}
		file, ok := strings.CutPrefix(origin, originFilePrefix)
		if !ok || file == "" {
			continue
		}
		if _, ok := seen[file]; ok {
			continue
		}
		seen[file] = struct{}{}
		files = append(files, file)
	}

	return files
}
