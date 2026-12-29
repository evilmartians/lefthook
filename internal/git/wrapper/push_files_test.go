package wrapper_test

import (
	"errors"
	"strings"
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
		cmd  system.Command
		want []string
		err  error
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
	} {
		t.Run(name, func(t *testing.T) {
			w := wrapper.New(fs, tt.cmd, logger)

			result, err := w.PushFiles()

			if !cmp.Equal(err, tt.err) {
				t.Errorf("err = %v, want %v", err, tt.err)
			}

			if !cmp.Equal(result, tt.want) {
				t.Errorf("wrapper.PushFiles() = %v, want %v", result, tt.want)
			}
		})
	}
}

func TestWrapper_PushFilesFromRefs(t *testing.T) {
	oid := strings.Repeat("a", 40)
	for name, tt := range map[string]struct {
		input   string
		wantErr bool
	}{
		"empty":          {},
		"whitespace":     {input: " \n\t\n"},
		"deleted-sha1":   {input: "(delete) " + strings.Repeat("0", 40) + " refs/heads/main " + oid},
		"deleted-sha256": {input: "(delete) " + strings.Repeat("0", 64) + " refs/heads/main " + strings.Repeat("b", 64)},
		"missing-field":  {input: "refs/heads/main " + oid + " refs/heads/main", wantErr: true},
		"extra-field":    {input: "refs/heads/main " + oid + " refs/heads/main " + oid + " extra", wantErr: true},
		"invalid-local":  {input: "refs/heads/main --output=bad refs/heads/main " + oid, wantErr: true},
		"invalid-remote": {input: "refs/heads/main " + oid + " refs/heads/main " + strings.Repeat("z", 40), wantErr: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := wrapper.New(afero.NewMemMapFs(), cmdtest.NewFakeCmd(t, nil), loggertest.New())
			files, err := w.PushFilesFromRefs("origin", tt.input, false)
			if (err != nil) != tt.wantErr {
				t.Errorf("PushFilesFromRefs() error = %v, want error %v", err, tt.wantErr)
			}
			if len(files) != 0 {
				t.Errorf("PushFilesFromRefs() = %v, want no files", files)
			}
		})
	}
}
