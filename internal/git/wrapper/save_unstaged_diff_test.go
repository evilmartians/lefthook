package wrapper_test

import (
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/git/wrapper"
	"github.com/evilmartians/lefthook/v2/internal/system"
	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func TestWrapper_SaveUnstagedDiff(t *testing.T) {
	fs := afero.NewMemMapFs()
	errDiff := errors.New("diff failed")
	diffArgs := "git diff --binary --unified=0 --no-color --no-ext-diff --src-prefix=a/ --dst-prefix=b/ --patch --submodule=short --output="
	diffFiles := diffArgs + filepath.Join("/repo/.git/info", "lefthook-unstaged.patch") + " -- a b"
	diffAll := diffArgs + filepath.Join("/repo/.git/info", "lefthook-unstaged-all.patch") + " --"

	worktreeDiffFiles := diffArgs + filepath.Join("/repo/.git/info", "lefthook-unstaged.feature.patch") + " -- a b"
	worktreeDiffAll := diffArgs + filepath.Join("/repo/.git/info", "lefthook-unstaged-all.feature.patch") + " --"

	for name, tt := range map[string]struct {
		outs []cmdtest.Out
		err  error
	}{
		"saves-both-diffs": {
			outs: []cmdtest.Out{
				pathsOut,
				{Command: diffFiles},
				{Command: diffAll},
			},
		},
		"files-diff-fails": {
			outs: []cmdtest.Out{
				pathsOut,
				{Command: diffFiles, Err: errDiff},
			},
			err: errDiff,
		},
		"all-diff-fails": {
			outs: []cmdtest.Out{
				pathsOut,
				{Command: diffFiles},
				{Command: diffAll, Err: errDiff},
			},
			err: errDiff,
		},
		"worktree-saves-both-diffs": {
			outs: []cmdtest.Out{
				worktreePathsOut,
				{Command: worktreeDiffFiles},
				{Command: worktreeDiffAll},
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			cmd := cmdtest.NewFakeCmd(t, tt.outs)
			w := wrapper.New(fs, cmd, loggertest.New())
			if _, err := w.Paths(); err != nil {
				t.Fatalf("unexpected error: %s", err)
			}

			err := w.SaveUnstagedDiff([]string{"a", "b"})

			if !errors.Is(err, tt.err) {
				t.Errorf("wrapper.SaveUnstagedDiff() error = %v, want %v", err, tt.err)
			}
		})
	}
}

// diffWriterCmd emulates `git diff --output=<path> -- <files>` by writing the file names into <path>.
type diffWriterCmd struct {
	fs afero.Fs
}

func (c diffWriterCmd) WithoutEnvs(...string) system.Command { return c }

func (c diffWriterCmd) Run(command []string, _ string, _ io.Reader, out io.Writer, _ io.Writer) error {
	if command[1] == "rev-parse" {
		_, err := out.Write([]byte(pathsOut.Output))
		return err
	}

	var output string
	var files []string
	for i, arg := range command {
		if path, ok := strings.CutPrefix(arg, "--output="); ok {
			output = path
		}
		if arg == "--" {
			files = command[i+1:]
		}
	}

	var content strings.Builder
	for _, file := range files {
		content.WriteString("diff " + file[:1] + "\n")
	}

	return afero.WriteFile(c.fs, output, []byte(content.String()), 0o644)
}

func TestWrapper_SaveUnstagedDiff_batches(t *testing.T) {
	fs := afero.NewMemMapFs()
	w := wrapper.New(fs, diffWriterCmd{fs: fs}, loggertest.New())
	if _, err := w.Paths(); err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	// Files do not fit into one command: the diff is saved in several batches.
	files := []string{
		"a" + strings.Repeat("-", 70000),
		"b" + strings.Repeat("-", 70000),
		"c" + strings.Repeat("-", 70000),
	}

	if err := w.SaveUnstagedDiff(files); err != nil {
		t.Fatalf("wrapper.SaveUnstagedDiff() error = %v", err)
	}

	patch, err := afero.ReadFile(fs, filepath.Join("/repo/.git/info", "lefthook-unstaged.patch"))
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	want := "diff a\ndiff b\ndiff c\n"
	if string(patch) != want {
		t.Errorf("wrapper.SaveUnstagedDiff() patch = %q, want %q", patch, want)
	}

	if exists, _ := afero.Exists(fs, filepath.Join("/repo/.git/info", "lefthook-unstaged.patch.part")); exists {
		t.Errorf("wrapper.SaveUnstagedDiff() left a temporary file behind")
	}
}
