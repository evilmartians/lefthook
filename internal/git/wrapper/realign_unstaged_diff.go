package wrapper

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/afero"
)

const patchFileMode os.FileMode = 0o644

var (
	errAmbiguousInsertion = errors.New("a hook rewrote the lines around an unstaged insertion")

	reHunkHeader = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)
)

// hunk replaces `oldCount` lines starting from the line `old` with `newCount` lines.
// If `oldCount` is 0 the new lines are inserted after the line `old`.
type hunk struct {
	old, oldCount int
	new, newCount int
}

// RealignUnstagedDiff updates line numbers in the saved diff of the given files after
// a hook changed them.
//
// The saved diff has no context lines, so `git apply` puts added lines by their number.
// If the hook added or removed lines above, that number points to a wrong place.
func (w *Wrapper) RealignUnstagedDiff(files []string) error {
	patchPath := w.unstagedPatchPath()
	if ok, _ := afero.Exists(w.fs, patchPath); !ok {
		return nil
	}

	patch, err := afero.ReadFile(w.fs, patchPath)
	if err != nil {
		return fmt.Errorf("failed to read the patch %s: %w", patchPath, err)
	}
	if len(patch) == 0 || len(w.cache.backupStashHash) == 0 {
		return nil
	}

	// The second parent of a stash is the index before the hook. The current index
	// can't be used, because the hook might have already staged its changes.
	// Unlike `git diff`, `git diff-index` ignores the user's diff settings.
	hookDiff, err := w.cmd.batchedCmd([]string{
		"git",
		"diff-index",
		"-U0", // print a patch without context lines, like the saved one
		"--no-ext-diff",
		w.cache.backupStashHash + "^2",
		"--",
	}, files)
	if err != nil {
		return fmt.Errorf("failed to get the changes made by the hook: %w", err)
	}

	realigned, err := realignHunks(string(patch), hunksByFile(hookDiff))
	if err != nil {
		return err
	}
	if realigned == string(patch) {
		return nil
	}

	if err = afero.WriteFile(w.fs, patchPath, []byte(realigned), patchFileMode); err != nil {
		return fmt.Errorf("failed to update the patch %s: %w", patchPath, err)
	}

	return nil
}

// realignHunks updates the new line number of every hunk in the patch, the one
// `git apply` starts from.
func realignHunks(patch string, hookHunks map[string][]hunk) (string, error) {
	var (
		result strings.Builder
		file   string
	)

	for line := range strings.Lines(patch) {
		if isFileHeader(line) {
			file = strings.TrimSpace(line)
		}

		h, ok := parseHunk(line)
		if !ok {
			result.WriteString(line)
			continue
		}

		shift, err := h.shift(hookHunks[file])
		if err != nil {
			return "", err
		}

		pos := reHunkHeader.FindStringSubmatchIndex(line)[6:8] // the new line number
		result.WriteString(line[:pos[0]])
		result.WriteString(strconv.Itoa(h.new + shift))
		result.WriteString(line[pos[1]:])
	}

	return result.String(), nil
}

// shift returns the number of lines the hook added (or removed, if negative) above the hunk.
func (h hunk) shift(hookHunks []hunk) (int, error) {
	inserts := h.oldCount == 0

	// The last line above the hunk.
	above := h.old
	if !inserts {
		above--
	}

	var shift int
	for _, hook := range hookHunks {
		last := hook.old
		if hook.oldCount > 0 {
			last += hook.oldCount - 1
		}

		switch {
		case inserts && hook.oldCount == 0 && last == above:
			// Both add lines at the same place: keep the unstaged ones first.
		case last <= above:
			shift += hook.newCount - hook.oldCount
		case inserts && hook.old <= above && hook.newCount != hook.oldCount:
			return 0, errAmbiguousInsertion
		}
	}

	return shift, nil
}

func hunksByFile(diff string) map[string][]hunk {
	var file string
	hunks := make(map[string][]hunk)

	for line := range strings.Lines(diff) {
		if isFileHeader(line) {
			file = strings.TrimSpace(line)
		}
		if h, ok := parseHunk(line); ok {
			hunks[file] = append(hunks[file], h)
		}
	}

	return hunks
}

func isFileHeader(line string) bool {
	return strings.HasPrefix(line, "diff --git ")
}

func parseHunk(line string) (hunk, bool) {
	matches := reHunkHeader.FindStringSubmatch(line)
	if matches == nil {
		return hunk{}, false
	}

	numbers := make([]int, 0, len(matches)-1)
	for _, match := range matches[1:] {
		number := 1 // an omitted number of lines means 1
		if len(match) > 0 {
			var err error
			if number, err = strconv.Atoi(match); err != nil {
				return hunk{}, false
			}
		}
		numbers = append(numbers, number)
	}

	return hunk{old: numbers[0], oldCount: numbers[1], new: numbers[2], newCount: numbers[3]}, true
}
