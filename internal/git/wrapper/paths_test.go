package wrapper_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/git/wrapper"
	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

// pathsOut answers wrapper.Paths() call with paths of a repository in /repo.
var pathsOut = cmdtest.Out{
	Command: "git rev-parse --path-format=absolute --show-toplevel --git-path hooks --git-path info --git-dir --git-common-dir",
	Output:  "/repo\n/repo/.git/hooks\n/repo/.git/info/\n/repo/.git\n/repo/.git\n",
}

// worktreePathsOut answers wrapper.Paths() call with paths of a git worktree "feature" of a repository in /repo.
var worktreePathsOut = cmdtest.Out{
	Command: pathsOut.Command,
	Output:  "/repo-feature\n/repo/.git/hooks\n/repo/.git/info/\n/repo/.git/worktrees/feature\n/repo/.git\n",
}

func TestWrapper_Paths(t *testing.T) {
	fs := afero.NewMemMapFs()
	errPaths := errors.New("rev-parse failed")

	for name, tt := range map[string]struct {
		out  cmdtest.Out
		want *wrapper.Paths
		err  error
	}{
		"returns-paths": {
			out: pathsOut,
			want: &wrapper.Paths{
				Root:  "/repo",
				Hooks: "/repo/.git/hooks",
				Info:  filepath.Clean("/repo/.git/info/"),
				Git:   "/repo/.git",
			},
		},
		"rev-parse-fails": {
			out: cmdtest.Out{Command: pathsOut.Command, Err: errPaths},
			err: errPaths,
		},
	} {
		t.Run(name, func(t *testing.T) {
			cmd := cmdtest.NewFakeCmd(t, []cmdtest.Out{tt.out})
			w := wrapper.New(fs, cmd, loggertest.New())

			result, err := w.Paths()

			if !errors.Is(err, tt.err) {
				t.Errorf("wrapper.Paths() error = %v, want %v", err, tt.err)
			}

			if !cmp.Equal(result, tt.want) {
				t.Errorf("wrapper.Paths() = %v, want %v", result, tt.want)
			}
		})
	}
}

// Git older than 2.31.0 prints the unknown --path-format option back and then relative paths.
func TestWrapper_Paths_oldGit(t *testing.T) {
	repo, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	for _, dir := range []string{".git/hooks", ".git/info", "sub"} {
		if err := os.MkdirAll(filepath.Join(repo, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	link := filepath.Join(t.TempDir(), "link")
	linkErr := os.Symlink(filepath.Join(repo, "sub"), link)

	slashed := filepath.ToSlash(repo)
	fromRoot := "--path-format=absolute\n" + slashed + "\n.git/hooks\n.git/info\n.git\n.git\n"
	// In a subdirectory --git-dir is absolute, the rest is relative.
	fromSubdir := "--path-format=absolute\n" + slashed + "\n../.git/hooks\n../.git/info\n" + slashed + "/.git\n../.git\n"
	version := cmdtest.Out{Command: "git version", Output: "git version 2.25.0\n"}

	for name, tt := range map[string]struct {
		dir    string
		output string
	}{
		"from-root":       {dir: repo, output: fromRoot},
		"from-subdir":     {dir: filepath.Join(repo, "sub"), output: fromSubdir},
		"through-symlink": {dir: link, output: fromSubdir},
	} {
		t.Run(name, func(t *testing.T) {
			if tt.dir == link && linkErr != nil {
				t.Skipf("cannot create a symlink: %s", linkErr)
			}
			t.Chdir(tt.dir)

			cmd := cmdtest.NewFakeCmd(t, []cmdtest.Out{
				{Command: pathsOut.Command, Output: tt.output},
				version,
				// The second call runs in the project root, not in the current directory.
				{Command: pathsOut.Command, Output: fromRoot},
				version,
				{Command: "git stash create", Output: "abc123\n"},
				// A linked worktree would add its name to the message.
				{Command: "git stash store --quiet --message lefthook auto backup abc123"},
			})
			w := wrapper.New(afero.NewOsFs(), cmd, loggertest.New())
			want := &wrapper.Paths{
				Root:  slashed,
				Hooks: slashed + "/.git/hooks",
				Info:  filepath.Join(repo, ".git", "info"),
				Git:   slashed + "/.git",
			}

			for _, call := range []string{"first", "second"} {
				result, err := w.Paths()
				if err != nil {
					t.Fatalf("%s wrapper.Paths() error = %v", call, err)
				}
				if !cmp.Equal(result, want) {
					t.Errorf("%s wrapper.Paths() = %v, want %v", call, result, want)
				}
			}

			if err := w.StoreStash(); err != nil {
				t.Errorf("wrapper.StoreStash() error = %v", err)
			}
		})
	}
}

// Below Git 2.25.0 lefthook cannot run all hooks, so the paths stay as Git printed them.
func TestWrapper_Paths_gitBelow225(t *testing.T) {
	for name, tt := range map[string]struct {
		version string
		output  string
		want    *wrapper.Paths
	}{
		"work-tree": {
			version: "git version 2.13.7\n",
			output:  "--path-format=absolute\n/repo\n.git/hooks\n.git/info\n.git\n.git\n",
			want: &wrapper.Paths{
				Root:  "--path-format=absolute",
				Hooks: "/repo",
				Info:  filepath.Clean(".git/hooks"),
				Git:   ".git/info",
			},
		},
		// There is no root line outside of a work tree, and no error.
		"bare-repository": {
			version: "git version 2.24.4\n",
			output:  "--path-format=absolute\nhooks\ninfo\n.\n.\n",
			want: &wrapper.Paths{
				Root:  "--path-format=absolute",
				Hooks: "hooks",
				Info:  "info",
				Git:   ".",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			cmd := cmdtest.NewFakeCmd(t, []cmdtest.Out{
				{Command: pathsOut.Command, Output: tt.output},
				{Command: "git version", Output: tt.version},
			})
			w := wrapper.New(afero.NewMemMapFs(), cmd, loggertest.New())

			result, err := w.Paths()
			if err != nil {
				t.Fatalf("wrapper.Paths() error = %v", err)
			}
			if !cmp.Equal(result, tt.want) {
				t.Errorf("wrapper.Paths() = %v, want %v", result, tt.want)
			}
		})
	}
}
