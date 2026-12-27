package controller

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"

	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/gittest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func Test_guard_wrap(t *testing.T) {
	for name, tt := range map[string]struct {
		stashUnstagedChanges bool
		failOnChanges        bool
		failOnChangesDiff    bool
		commands             []cmdtest.Out
		err                  error
	}{
		"just call": {
			stashUnstagedChanges: false,
			failOnChanges:        false,
			commands:             []cmdtest.Out{},
		},
		"failOnChanges=true no files": {
			stashUnstagedChanges: false,
			failOnChanges:        true,
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: ""},
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: ""},
			},
		},
		"failOnChanges=true no fail": {
			stashUnstagedChanges: false,
			failOnChanges:        true,
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: " M file1\x00 M file2\x00"},
				{Command: "git hash-object -- file1 file2", Output: "0\n1\n"},
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: " M file1\x00 M file2\x00"},
				{Command: "git hash-object -- file1 file2", Output: "0\n1\n"},
			},
		},
		"failOnChanges=true fail with changeset different with diff": {
			stashUnstagedChanges: false,
			failOnChanges:        true,
			failOnChangesDiff:    true,
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: " M file1\x00 M file2\x00"},
				{Command: "git hash-object -- file1 file2", Output: "0\n1\n"},
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: " M file1\x00 M file2\x00"},
				{Command: "git hash-object -- file1 file2", Output: "2\n3\n"},
				{Command: "git --literal-pathspecs diff -- file1 file2", Output: "diff --git a/file1 b/file1\n..."},
			},
			err: &FailOnChangesError{[]string{"file1", "file2"}},
		},
		"failOnChanges=true fail with extra files without diff": {
			stashUnstagedChanges: false,
			failOnChanges:        true,
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: ""},
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: " M file1\x00 M file2\x00"},
				{Command: "git hash-object -- file1 file2", Output: "0\n1\n"},
			},
			err: &FailOnChangesError{[]string{"file1", "file2"}},
		},
		"stashUnstagedChanges=true no files": {
			stashUnstagedChanges: true,
			failOnChanges:        false,
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: ""},
			},
		},
		"stashUnstagedChanges=true no unstaged": {
			stashUnstagedChanges: true,
			failOnChanges:        false,
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "M  file1\x00M  file2\x00M  file3\x00"},
			},
		},
		"stashUnstagedChanges=true with partially staged": {
			stashUnstagedChanges: true,
			failOnChanges:        false,
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "AM file1\x00 M file2\x00 A file3\x00"},
				{Command: "git --literal-pathspecs diff --binary --unified=0 --no-color --no-ext-diff --src-prefix=a/ --dst-prefix=b/ --patch --submodule=short --output=" +
					filepath.Join("root", ".git", "info", "lefthook-unstaged.patch") +
					" -- file1", Output: ""},
				{Command: "git diff --binary --unified=0 --no-color --no-ext-diff --src-prefix=a/ --dst-prefix=b/ --patch --submodule=short --output=" +
					filepath.Join("root", ".git", "info", "lefthook-unstaged-all.patch") +
					" --", Output: ""},
				{Command: "git stash create", Output: "<stash-hash>"},
				{Command: "git stash store --quiet --message lefthook auto backup <stash-hash>", Output: ""},
				{Command: "git --literal-pathspecs checkout --force -- file1", Output: ""},
				{Command: "git stash list", Output: "0: my stash\n1: lefthook auto backup\n2: my second stash\n"},
				{Command: "git stash drop --quiet -- 1", Output: ""},
			},
		},
		"stashUnstagedChanges=true failOnChanges=true with partially staged no hook changes": {
			stashUnstagedChanges: true,
			failOnChanges:        true,
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "AM file1\x00 M file2\x00"},
				{Command: "git --literal-pathspecs diff --binary --unified=0 --no-color --no-ext-diff --src-prefix=a/ --dst-prefix=b/ --patch --submodule=short --output=" +
					filepath.Join("root", ".git", "info", "lefthook-unstaged.patch") +
					" -- file1", Output: ""},
				{Command: "git diff --binary --unified=0 --no-color --no-ext-diff --src-prefix=a/ --dst-prefix=b/ --patch --submodule=short --output=" +
					filepath.Join("root", ".git", "info", "lefthook-unstaged-all.patch") +
					" --", Output: ""},
				{Command: "git stash create", Output: "<stash-hash>"},
				{Command: "git stash store --quiet --message lefthook auto backup <stash-hash>", Output: ""},
				{Command: "git --literal-pathspecs checkout --force -- file1", Output: ""},
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "A file1\x00"},
				// job run
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "A file1\x00"},
				{Command: "git stash list", Output: "0: my stash\n1: lefthook auto backup\n2: my second stash\n"},
				{Command: "git stash drop --quiet -- 1", Output: ""},
			},
		},
		"stashUnstagedChanges=true failOnChanges=true with partially staged and hook changes with diff": {
			stashUnstagedChanges: true,
			failOnChanges:        true,
			failOnChangesDiff:    true,
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "AM file1\x00"},
				{Command: "git --literal-pathspecs diff --binary --unified=0 --no-color --no-ext-diff --src-prefix=a/ --dst-prefix=b/ --patch --submodule=short --output=" +
					filepath.Join("root", ".git", "info", "lefthook-unstaged.patch") +
					" -- file1", Output: ""},
				{Command: "git diff --binary --unified=0 --no-color --no-ext-diff --src-prefix=a/ --dst-prefix=b/ --patch --submodule=short --output=" +
					filepath.Join("root", ".git", "info", "lefthook-unstaged-all.patch") +
					" --", Output: ""},
				{Command: "git stash create", Output: "<stash-hash>"},
				{Command: "git stash store --quiet --message lefthook auto backup <stash-hash>", Output: ""},
				{Command: "git --literal-pathspecs checkout --force -- file1", Output: ""},
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "A  file1\x00"},
				{Command: "git hash-object -- file1", Output: "hash1\n"},
				// job run
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "AM file1\x00"},
				{Command: "git hash-object -- file1", Output: "hash2\n"},
				{Command: "git --literal-pathspecs diff -- file1", Output: "diff --git a/file1 b/file1\n..."},
				{Command: "git --literal-pathspecs checkout --force -- file1", Output: ""},
				{Command: "git stash list", Output: "0: my stash\n1: lefthook auto backup\n2: my second stash\n"},
				{Command: "git stash drop --quiet -- 1", Output: ""},
			},
			err: &FailOnChangesError{[]string{"file2"}},
		},
		"failOnChanges=true with deleted file no change": {
			stashUnstagedChanges: false,
			failOnChanges:        true,
			commands: []cmdtest.Out{
				// Deleted file in before and after - same state, no change
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "D  file1\x00"},
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "D  file1\x00"},
			},
		},
		"failOnChanges=true with directory": {
			stashUnstagedChanges: false,
			failOnChanges:        true,
			commands: []cmdtest.Out{
				// Directory in before() - marked as "directory"
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "?? dir/\x00"},
				// Directory still there in after() - same state, no change
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "?? dir/\x00"},
			},
		},
		"failOnChanges=true with changeset error in before": {
			stashUnstagedChanges: false,
			failOnChanges:        true,
			commands: []cmdtest.Out{
				// Changeset() error in before() - empty output simulates error
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: ""},
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: ""},
			},
		},
		"failOnChanges=true failOnChangesDiff=true with no changed files": {
			stashUnstagedChanges: false,
			failOnChanges:        true,
			failOnChangesDiff:    true,
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: ""},
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: ""},
			},
		},
		"failOnChanges=true with deleted file in changeset": {
			stashUnstagedChanges: false,
			failOnChanges:        true,
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: " M file1\x00"},
				{Command: "git hash-object -- file1", Output: "hash1\n"},
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "D  file1\x00"},
				// file1 was deleted, so it's in changesetAfter but marked as "deleted"
			},
			err: &FailOnChangesError{[]string{"file1"}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert := assert.New(t)

			repo := gittest.NewRepositoryBuilder().
				Cmd(cmdtest.NewFakeCmd(t, tt.commands)).
				Fs(afero.NewMemMapFs()).
				Root("root").
				Build()
			repo.Cache.Reset()
			g := newGuard(
				repo,
				loggertest.NewExecution(),
				newStageFilesList(),
				tt.stashUnstagedChanges,
				tt.failOnChanges,
				tt.failOnChangesDiff,
			)

			var beenCalled bool
			err := g.wrap(func() { beenCalled = true })
			if tt.err != nil {
				assert.ErrorAs(tt.err, &err)
			} else {
				assert.NoError(err)
			}

			assert.Equal(true, beenCalled)
		})
	}
}

// Staging the files fixed by a hook must not fail silently: if `git add` fails, the
// commit would proceed with the unfixed content while the summary stays green.
func Test_guard_wrap_stageFixed(t *testing.T) {
	errStaging := errors.New("exit status 128")

	for name, tt := range map[string]struct {
		filesToStage []string
		commands     []cmdtest.Out
		err          error
	}{
		"no files to stage": {
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "M  file1\x00"},
			},
		},
		"fixed files staged": {
			filesToStage: []string{"file1"},
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "M  file1\x00"},
				{Command: "git --literal-pathspecs add --force -- file1", Output: ""},
			},
		},
		"staging fixed files fails": {
			filesToStage: []string{"file1"},
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "M  file1\x00"},
				{Command: "git --literal-pathspecs add --force -- file1", Err: errStaging},
			},
			err: errStaging,
		},
		"staging fixed files fails with partially staged": {
			filesToStage: []string{"file2"},
			commands: []cmdtest.Out{
				{Command: "git --no-optional-locks status --short --porcelain -z", Output: "AM file1\x00"},
				{Command: "git --literal-pathspecs diff --binary --unified=0 --no-color --no-ext-diff --src-prefix=a/ --dst-prefix=b/ --patch --submodule=short --output=" +
					filepath.Join("root", ".git", "info", "lefthook-unstaged.patch") +
					" -- file1", Output: ""},
				{Command: "git diff --binary --unified=0 --no-color --no-ext-diff --src-prefix=a/ --dst-prefix=b/ --patch --submodule=short --output=" +
					filepath.Join("root", ".git", "info", "lefthook-unstaged-all.patch") +
					" --", Output: ""},
				{Command: "git stash create", Output: "<stash-hash>"},
				{Command: "git stash store --quiet --message lefthook auto backup <stash-hash>", Output: ""},
				{Command: "git --literal-pathspecs checkout --force -- file1", Output: ""},
				{Command: "git --literal-pathspecs add --force -- file2", Err: errStaging},
				{Command: "git stash list"},
			},
			err: errStaging,
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert := assert.New(t)

			repo := gittest.NewRepositoryBuilder().
				Cmd(cmdtest.NewFakeCmd(t, tt.commands)).
				Fs(afero.NewMemMapFs()).
				Root("root").
				Build()
			repo.Cache.Reset()

			filesToStage := newStageFilesList()
			filesToStage.Add(tt.filesToStage)

			g := newGuard(
				repo,
				loggertest.NewExecution(),
				filesToStage,
				true,
				false,
				false,
			)

			var beenCalled bool
			err := g.wrap(func() { beenCalled = true })
			if tt.err != nil {
				assert.ErrorIs(err, tt.err)
				assert.ErrorContains(err, "couldn't stage fixed files")
			} else {
				assert.NoError(err)
			}

			assert.Equal(true, beenCalled)
		})
	}
}
