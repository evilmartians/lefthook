package wrapper

import (
	"strings"
)

var cmdStatusShort = []string{
	"git", "--no-optional-locks", "status", "--short", "--porcelain", "-z",
}

type FileStatus struct {
	Path     string
	Index    rune
	Worktree rune
}

// StatusShort returns the current Git status for project files.
// See https://git-scm.com/docs/git-status#_short_format.
func (w *Wrapper) StatusShort() ([]FileStatus, error) {
	output, err := w.cmd.WithoutTrim().cmd(cmdStatusShort) // there should be only one line with -z
	if err != nil {
		return nil, err
	}

	results := make([]FileStatus, 0)

	// parse short NUL separated porcelain v1 status output.
	skip := false
	for item := range strings.SplitSeq(output, "\x00") {
		if skip {
			skip = false
			continue
		}

		// Status characters are ASCII, but the name can be any bytes:
		// keep them as they are, not decoded as UTF-8.
		if len(item) < 4 || item[2] != ' ' { // two status characters, space, and a filename
			continue
		}

		if strings.ContainsAny(item[0:2], "CR") {
			// Next item after a Copy or Rename one is expected to be the old name, which we ignore
			skip = true
		}

		results = append(results, FileStatus{
			Path:     item[3:],
			Index:    rune(item[0]),
			Worktree: rune(item[1]),
		})
	}

	return results, nil
}
