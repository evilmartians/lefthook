package wrapper_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/git/wrapper"
	"github.com/evilmartians/lefthook/v2/internal/system"
	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func TestWrapper_PushFiles(t *testing.T) {
	fs := afero.NewMemMapFs()
	logger := loggertest.New()

	for _, file := range []string{"a", "b", "c"} {
		if err := afero.WriteFile(fs, file, []byte("content"), 0o644); err != nil {
			t.Fatalf("unexpected error: %s", err)
		}
	}

	for name, tt := range map[string]struct {
		baseBranch string
		cmd        system.Command
		want       []string
		err        error
	}{
		"@{push}": {
			cmd: cmdtest.NewFakeCmd(
				t,
				[]cmdtest.Out{
					{
						Command: "git diff -z --name-only HEAD @{push}",
						Output:  "a\x00b\x00c\x00",
					},
				},
			),
			want: []string{"a", "b", "c"},
		},
		"head-branch": {
			cmd: cmdtest.NewFakeCmd(
				t,
				[]cmdtest.Out{
					{
						Command: "git diff -z --name-only HEAD @{push}",
						Err:     errors.New("oops"),
					},
					{
						Command: "git branch --remotes",
						Output:  "  origin/fix\n  origin/feat\n  origin/HEAD -> origin/main\n  origin/bug\n",
					},
					{
						Command: "git diff -z --name-only origin/main...HEAD --",
						Output:  "a\x00b\x00",
					},
				},
			),
			want: []string{"a", "b"},
		},
		"failed-head-branch": {
			cmd: cmdtest.NewFakeCmd(
				t,
				[]cmdtest.Out{
					{
						Command: "git diff -z --name-only HEAD @{push}",
						Err:     errors.New("oops"),
					},
					{
						Command: "git branch --remotes",
						Output:  "  origin/fix\n  origin/feat\n  origin/HEAD -> origin/main\n  origin/bug\n",
					},
					{
						Command: "git diff -z --name-only origin/main...HEAD --",
						Err:     errors.New("oops"),
					},
					{
						Command: "git ls-tree -z -r --name-only HEAD",
						Output:  "a\x00",
					},
				},
			),
			want: []string{"a"},
		},
		"no-head-branch": {
			cmd: cmdtest.NewFakeCmd(
				t,
				[]cmdtest.Out{
					{
						Command: "git diff -z --name-only HEAD @{push}",
						Err:     errors.New("oops"),
					},
					{
						Command: "git branch --remotes",
						Output:  "  origin/fix\n  origin/feat\n  origin/bug\n",
					},
					{
						Command: "git ls-tree -z -r --name-only HEAD",
						Output:  "a\x00",
					},
				},
			),
			want: []string{"a"},
		},
		"base-branch": {
			baseBranch: "develop",
			cmd: cmdtest.NewFakeCmd(
				t,
				[]cmdtest.Out{
					{
						Command: "git diff -z --name-only HEAD @{push}",
						Err:     errors.New("oops"),
					},
					{
						Command: "git branch --remotes",
						Output:  "  origin/HEAD -> origin/main\n",
					},
					{
						Command: "git diff -z --name-only refs/remotes/origin/develop...HEAD --",
						Output:  "a\x00",
					},
				},
			),
			want: []string{"a"},
		},
		"base-branch-pushed-before": {
			baseBranch: "develop",
			cmd: cmdtest.NewFakeCmd(
				t,
				[]cmdtest.Out{
					{
						Command: "git diff -z --name-only HEAD @{push}",
						Output:  "a\x00",
					},
				},
			),
			want: []string{"a"},
		},
		"base-branch-other-remote": {
			baseBranch: "develop",
			cmd: cmdtest.NewFakeCmd(
				t,
				[]cmdtest.Out{
					{
						Command: "git diff -z --name-only HEAD @{push}",
						Err:     errors.New("oops"),
					},
					{
						Command: "git branch --remotes",
						Output:  "  upstream/HEAD -> upstream/main\n",
					},
					{
						Command: "git diff -z --name-only refs/remotes/upstream/develop...HEAD --",
						Output:  "a\x00",
					},
				},
			),
			want: []string{"a"},
		},
		"base-branch-no-head": {
			baseBranch: "develop",
			cmd: cmdtest.NewFakeCmd(
				t,
				[]cmdtest.Out{
					{
						Command: "git diff -z --name-only HEAD @{push}",
						Err:     errors.New("oops"),
					},
					{
						Command: "git branch --remotes",
						Output:  "  origin/develop\n",
					},
					{
						Command: "git diff -z --name-only refs/remotes/origin/develop...HEAD --",
						Output:  "a\x00",
					},
				},
			),
			want: []string{"a"},
		},
		"failed-base-branch": {
			baseBranch: "develop",
			cmd: cmdtest.NewFakeCmd(
				t,
				[]cmdtest.Out{
					{
						Command: "git diff -z --name-only HEAD @{push}",
						Err:     errors.New("oops"),
					},
					{
						Command: "git branch --remotes",
						Output:  "  origin/HEAD -> origin/main\n",
					},
					{
						Command: "git diff -z --name-only refs/remotes/origin/develop...HEAD --",
						Err:     errors.New("oops"),
					},
					{
						Command: "git diff -z --name-only origin/main...HEAD --",
						Output:  "a\x00b\x00",
					},
				},
			),
			want: []string{"a", "b"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := wrapper.New(fs, tt.cmd, logger)

			result, err := w.PushFiles(tt.baseBranch)

			if !cmp.Equal(err, tt.err) {
				t.Errorf("err = %v, want %v", err, tt.err)
			}

			if !cmp.Equal(result, tt.want) {
				t.Errorf("wrapper.PushFiles() = %v, want %v", result, tt.want)
			}
		})
	}
}
