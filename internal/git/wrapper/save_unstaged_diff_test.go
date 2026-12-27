package wrapper_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/git/wrapper"
	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func TestWrapper_SaveUnstagedDiff(t *testing.T) {
	fs := afero.NewMemMapFs()
	errDiff := errors.New("diff failed")
	diffArgs := " diff --binary --unified=0 --no-color --no-ext-diff --src-prefix=a/ --dst-prefix=b/ --patch --submodule=short --output="
	diffFiles := "git --literal-pathspecs" + diffArgs + filepath.Join("/repo/.git/info", "lefthook-unstaged.patch") + " -- a b"
	diffAll := "git" + diffArgs + filepath.Join("/repo/.git/info", "lefthook-unstaged-all.patch") + " --"

	worktreeDiffFiles := "git --literal-pathspecs" + diffArgs + filepath.Join("/repo/.git/info", "lefthook-unstaged.feature.patch") + " -- a b"
	worktreeDiffAll := "git" + diffArgs + filepath.Join("/repo/.git/info", "lefthook-unstaged-all.feature.patch") + " --"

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
