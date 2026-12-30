package wrapper_test //nolint:dupl

import (
	"errors"
	"testing"

	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/git/wrapper"
	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func TestWrapper_UnsetGlobalHooksPath(t *testing.T) {
	fs := afero.NewMemMapFs()
	errCommand := errors.New("config failed")

	const (
		unset  = "git config --global --unset-all core.hooksPath"
		origin = "git config --global --includes --show-origin --get-all core.hooksPath"
	)

	for name, tt := range map[string]struct {
		outs []cmdtest.Out
		err  error
	}{
		"succeeds": {
			outs: []cmdtest.Out{{Command: unset}, {Command: origin}},
		},
		"unset-fails": {
			outs: []cmdtest.Out{{Command: unset, Err: errCommand}, {Command: origin}},
			err:  errCommand,
		},
		"included-file": {
			outs: []cmdtest.Out{
				{Command: unset, Err: errCommand},
				{Command: origin, Output: "file:/home/user/.gitconfig-code\t.githooks\n"},
				{Command: "git config --file /home/user/.gitconfig-code --unset-all core.hooksPath"},
			},
		},
		"included-files-deduplicated": {
			outs: []cmdtest.Out{
				{Command: unset},
				{Command: origin, Output: "file:/a.cfg\t.one\nfile:/a.cfg\t.two\nfile:/b.cfg\t.three\ncommand line:\t.four\n"},
				{Command: "git config --file /a.cfg --unset-all core.hooksPath"},
				{Command: "git config --file /b.cfg --unset-all core.hooksPath"},
			},
		},
		"included-file-unset-fails": {
			outs: []cmdtest.Out{
				{Command: unset, Err: errCommand},
				{Command: origin, Output: "file:/a.cfg\t.hooks\n"},
				{Command: "git config --file /a.cfg --unset-all core.hooksPath", Err: errCommand},
			},
			err: errCommand,
		},
	} {
		t.Run(name, func(t *testing.T) {
			cmd := cmdtest.NewFakeCmd(t, tt.outs)
			w := wrapper.New(fs, cmd, loggertest.New())

			err := w.UnsetGlobalHooksPath()

			if !errors.Is(err, tt.err) {
				t.Errorf("wrapper.UnsetGlobalHooksPath() error = %v, want %v", err, tt.err)
			}
		})
	}
}
