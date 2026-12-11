package controller

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/exec"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/utils"
	"github.com/evilmartians/lefthook/v2/internal/run/result"
	"github.com/evilmartians/lefthook/v2/internal/system"
	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/configtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/exectest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/gittest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

type (
	executor struct{}
)

func succeeded(name string) result.Result {
	return result.Success(name, time.Second)
}

func failed(name, failText string) result.Result {
	return result.Failure(name, failText, time.Second)
}

func (e executor) Execute(_ctx context.Context, opts exec.Options, _in io.Reader, _out io.Writer) (err error) {
	if strings.HasPrefix(opts.Commands[0], "success") {
		err = nil
	} else {
		err = errors.New(opts.Commands[0])
	}

	return err
}

func TestRunAll(t *testing.T) {
	root, err := filepath.Abs("src")
	assert.NoError(t, err)

	gitPath := gittest.GitPath(root)

	for name, tt := range map[string]struct {
		branch, hookName string
		args             []string
		sourceDirs       []string
		existingFiles    []string
		hook             *config.Hook
		success, fail    []result.Result
		gitCommands      []string
		force            bool
		skipLFS          bool
		runOnlyJobs      []string
		wantErr          bool
	}{
		"empty hook": {
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        piped: true
      `),
		},
		"with simple command": {
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        jobs:
          - name: test
            run: success
      `),
			success: []result.Result{succeeded("test")},
		},
		"with simple command in follow mode": {
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        follow: true
        jobs:
          - name: test
            run: "success"
      `),
			success: []result.Result{succeeded("test")},
		},
		"with multiple commands ran in parallel": {
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        jobs:
          - name: test
            run: success
          - name: lint
            run: success
          - name: type-check
            run: fail
      `),
			success: []result.Result{
				succeeded("test"),
				succeeded("lint"),
			},
			fail: []result.Result{failed("type-check", "")},
		},
		"with nested parallel groups": {
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        jobs:
          - name: outer
            group:
              parallel: true
              jobs:
                - name: middle
                  group:
                    parallel: true
                    jobs:
                      - name: inner
                        group:
                          parallel: true
                          jobs:
                            - name: alpha
                              run: success
                              exclude: [a.txt]
                            - name: beta
                              run: success
                              exclude: [b.txt]
                            - name: gamma
                              run: success
                              exclude: [c.txt]
                - name: sibling
                  run: success
      `),
			success: []result.Result{succeeded("outer")},
		},
		"with exclude tags": {
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        exclude_tags: [test, formatter]
        jobs:
          - name: test
            run: success
          - name: formatter
            run: success
          - name: lint
            run: success
      `),
			success: []result.Result{succeeded("lint")},
		},
		"with skip=true": {
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        jobs:
          - name: test
            run: success
            skip: true
          - name: lint
            run: success
      `),
			success: []result.Result{succeeded("lint")},
		},
		"with skip=merge": {
			hookName: "post-commit",
			existingFiles: []string{
				filepath.Join(gitPath, "MERGE_HEAD"),
			},
			hook: configtest.ParseHook(`
        jobs:
          - name: test
            run: success
            skip: merge
          - name: lint
            run: success
      `),
			success: []result.Result{succeeded("lint")},
		},
		"with only=merge match": {
			hookName: "post-commit",
			existingFiles: []string{
				filepath.Join(gitPath, "MERGE_HEAD"),
			},
			hook: configtest.ParseHook(`
        jobs:
          - name: test
            run: success
            only: merge
          - name: lint
            run: success
            skip: merge
      `),
			success: []result.Result{
				succeeded("test"),
			},
		},
		"with only=merge no match": {
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        jobs:
          - name: test
            run: success
            only: merge
          - name: lint
            run: success
      `),
			gitCommands: []string{`git show --no-patch --format="%P"`},
			success:     []result.Result{succeeded("lint")},
		},
		"with hook's skip=merge match": {
			hookName: "post-commit",
			existingFiles: []string{
				filepath.Join(gitPath, "MERGE_HEAD"),
			},
			hook: configtest.ParseHook(`
        skip: merge
        jobs:
          - name: test
            run: success
          - name: lint
            run: success
      `),
			success: []result.Result{},
		},
		"with hook's only=merge no match": {
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        only: merge
        jobs:
          - name: test
            run: success
          - name: lint
            run: success
      `),
			gitCommands: []string{`git show --no-patch --format="%P"`},
			success:     []result.Result{},
		},
		"with hook's only=merge match": {
			hookName: "post-commit",
			existingFiles: []string{
				filepath.Join(gitPath, "MERGE_HEAD"),
			},
			hook: configtest.ParseHook(`
        only: merge
        jobs:
          - name: test
            run: success
          - name: lint
            run: success
      `),
			success: []result.Result{
				succeeded("lint"),
				succeeded("test"),
			},
		},
		"with skip=[merge, rebase] match rebase": {
			hookName: "post-commit",
			existingFiles: []string{
				filepath.Join(gitPath, "rebase-merge"),
				filepath.Join(gitPath, "rebase-apply"),
			},
			hook: configtest.ParseHook(`
        jobs:
          - name: test
            run: success
            skip:
              - merge
              - rebase
          - name: lint
            run: success
      `),
			success: []result.Result{succeeded("lint")},
		},
		"with skip=ref match": {
			branch: "main",
			existingFiles: []string{
				filepath.Join(gitPath, "HEAD"),
			},
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        skip:
          - merge
          - ref: main
        jobs:
          - name: test
            run: success
          - name: lint
            run: success
      `),
			gitCommands: []string{`git show --no-patch --format="%P"`},
			success:     []result.Result{},
		},
		"with hook's only=ref match": {
			branch: "main",
			existingFiles: []string{
				filepath.Join(gitPath, "HEAD"),
			},
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        only:
          - merge
          - ref: main
        jobs:
          - name: test
            run: success
          - name: lint
            run: success
      `),
			gitCommands: []string{`git show --no-patch --format="%P"`},
			success: []result.Result{
				succeeded("lint"),
				succeeded("test"),
			},
		},
		"with hook's only=ref no match": {
			branch: "develop",
			existingFiles: []string{
				filepath.Join(gitPath, "HEAD"),
			},
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        only:
          - merge
          - ref: main
        jobs:
          - name: test
            run: success
          - name: lint
            run: success
      `),
			gitCommands: []string{`git show --no-patch --format="%P"`},
			success:     []result.Result{},
		},
		"with hook's skip=ref no match": {
			branch: "fix",
			existingFiles: []string{
				filepath.Join(gitPath, "HEAD"),
			},
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        skip:
          - merge
          - ref: main
        jobs:
          - name: test
            run: success
          - name: lint
            run: success
      `),
			gitCommands: []string{`git show --no-patch --format="%P"`},
			success: []result.Result{
				succeeded("test"),
				succeeded("lint"),
			},
		},
		"with fail": {
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        jobs:
          - name: test
            run: fail
            fail_text: try 'success'
      `),
			fail: []result.Result{failed("test", "try 'success'")},
		},
		"with simple scripts": {
			sourceDirs: []string{filepath.Join(root, config.DefaultSourceDir)},
			existingFiles: []string{
				filepath.Join(root, config.DefaultSourceDir, "post-commit", "script.sh"),
				filepath.Join(root, config.DefaultSourceDir, "post-commit", "failing.js"),
			},
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        jobs:
          - script: "script.sh"
            runner: success
          - script: "failing.js"
            runner: fail
            fail_text: install node
      `),
			success: []result.Result{succeeded("script.sh")},
			fail:    []result.Result{failed("failing.js", "install node")},
		},
		"with simple scripts and only=merge match": {
			sourceDirs: []string{filepath.Join(root, config.DefaultSourceDir)},
			existingFiles: []string{
				filepath.Join(root, config.DefaultSourceDir, "post-commit", "script.sh"),
				filepath.Join(root, config.DefaultSourceDir, "post-commit", "failing.js"),
				filepath.Join(gitPath, "MERGE_HEAD"),
			},
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        jobs:
          - script: "script.sh"
            runner: success
            only: merge
          - script: "failing.js"
            only: merge
            runner: fail
            fail_text: install node
      `),
			success: []result.Result{succeeded("script.sh")},
			fail:    []result.Result{failed("failing.js", "install node")},
		},
		"with simple scripts and only=merge no match": {
			sourceDirs: []string{filepath.Join(root, config.DefaultSourceDir)},
			existingFiles: []string{
				filepath.Join(root, config.DefaultSourceDir, "post-commit", "script.sh"),
				filepath.Join(root, config.DefaultSourceDir, "post-commit", "failing.js"),
			},
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        jobs:
          - script: "script.sh"
            runner: success
            only: merge
          - script: "failing.js"
            only: merge
            runner: fail
            fail_text: install node
      `),
			gitCommands: []string{`git show --no-patch --format="%P"`},
			success:     []result.Result{},
			fail:        []result.Result{},
		},
		"with interactive=true, parallel=true": {
			sourceDirs: []string{filepath.Join(root, config.DefaultSourceDir)},
			existingFiles: []string{
				filepath.Join(root, config.DefaultSourceDir, "post-commit", "script.sh"),
				filepath.Join(root, config.DefaultSourceDir, "post-commit", "failing.js"),
			},
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        parallel: true
        jobs:
          - name: ok
            run: success
            interactive: true
          - name: fail
            run: fail
          - script: "script.sh"
            runner: success
            interactive: true
          - script: "failing.js"
            runner: fail
      `),
			success: []result.Result{succeeded("ok"), succeeded("script.sh")},
			fail:    []result.Result{failed("failing.js", ""), failed("fail", "")},
		},
		"with stage_fixed=true": {
			sourceDirs: []string{filepath.Join(root, config.DefaultSourceDir)},
			existingFiles: []string{
				filepath.Join(root, config.DefaultSourceDir, "post-commit", "success.sh"),
				filepath.Join(root, config.DefaultSourceDir, "post-commit", "failing.js"),
			},
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        jobs:
          - name: ok
            run: success
            stage_fixed: true
          - name: fail
            run: fail
            stage_fixed: true
          - script: "success.sh"
            runner: success
            stage_fixed: true
          - script: "failing.js"
            runner: fail
            stage_fixed: true
      `),
			success: []result.Result{succeeded("ok"), succeeded("success.sh")},
			fail:    []result.Result{failed("fail", ""), failed("failing.js", "")},
		},
		"with simple pre-commit": {
			hookName:   "pre-commit",
			sourceDirs: []string{filepath.Join(root, config.DefaultSourceDir)},
			existingFiles: []string{
				filepath.Join(root, config.DefaultSourceDir, "pre-commit", "success.sh"),
				filepath.Join(root, config.DefaultSourceDir, "pre-commit", "failing.js"),
				filepath.Join(root, "scripts", "script.sh"),
				filepath.Join(root, "README.md"),
			},
			hook: configtest.ParseHook(`
        jobs:
          - name: ok
            run: success
            stage_fixed: true
          - name: fail
            run: fail
            stage_fixed: true
          - script: "success.sh"
            runner: success
            stage_fixed: true
          - script: "failing.js"
            runner: fail
            stage_fixed: true
      `),
			success: []result.Result{succeeded("ok"), succeeded("success.sh")},
			fail:    []result.Result{failed("fail", ""), failed("failing.js", "")},
			gitCommands: []string{
				"git --no-optional-locks status --short",
				"git diff -z --name-only --cached --diff-filter=ACMR",
				"git add --force -- (.*README.md.*script.sh|.*script.sh.*README.md)",
			},
		},
		"with pre-commit skip": {
			hookName: "pre-commit",
			existingFiles: []string{
				filepath.Join(root, "README.md"),
			},
			hook: configtest.ParseHook(`
        jobs:
          - name: ok
            run: success
            stage_fixed: true
            glob:
              - "*.md"
          - name: fail
            run: fail
            stage_fixed: true
            glob:
              - "*.txt"
      `),
			success: []result.Result{succeeded("ok")},
			gitCommands: []string{
				"git --no-optional-locks status --short",
				"git diff -z --name-only --cached --diff-filter=ACMR",
				"git diff -z --name-only --cached --diff-filter=ACMRD",
				"git add --force -- .*README.md",
			},
		},
		"with pre-commit skip but forced": {
			hookName: "pre-commit",
			existingFiles: []string{
				filepath.Join(root, "README.md"),
			},
			hook: configtest.ParseHook(`
        jobs:
          - name: ok
            run: success
            stage_fixed: true
            glob:
              - "*.md"
          - name: fail
            run: fail
            stage_fixed: true
            glob:
              - "*.sh"
      `),
			force:   true,
			success: []result.Result{succeeded("ok")},
			fail:    []result.Result{failed("fail", "")},
			gitCommands: []string{
				"git --no-optional-locks status --short",
				"git diff -z --name-only --cached --diff-filter=ACMR",
				"git add --force -- .*README.md",
			},
		},
		"with pre-commit and stage_fixed=true under root": {
			hookName: "pre-commit",
			existingFiles: []string{
				filepath.Join(root, "scripts", "script.sh"),
				filepath.Join(root, "README.md"),
			},
			hook: &config.Hook{
				Jobs: []*config.Job{{
					Name:       "ok",
					Run:        "success",
					Root:       filepath.Join(root, "scripts"),
					StageFixed: true,
				}},
			},
			success: []result.Result{succeeded("ok")},
			gitCommands: []string{
				"git --no-optional-locks status --short",
				"git diff -z --name-only --cached --diff-filter=ACMR",
				"git add --force -- .*scripts.*script.sh",
			},
		},
		"with pre-push skip": {
			hookName: "pre-push",
			existingFiles: []string{
				filepath.Join(root, "README.md"),
			},
			hook: configtest.ParseHook(`
        jobs:
          - name: ok
            run: success
            stage_fixed: true
            glob:
              - "*.md"
          - name: fail
            run: fail
            stage_fixed: true
            glob:
              - "*.sh"
      `),
			success: []result.Result{succeeded("ok")},
			gitCommands: []string{
				"git diff -z --name-only HEAD @{push}",
				"git diff -z --name-only HEAD @{push}",
			},
		},
		"with --job matching an existing job": {
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        jobs:
          - name: test
            run: success
          - name: lint
            run: fail
      `),
			runOnlyJobs: []string{"test"},
			success:     []result.Result{succeeded("test")},
		},
		"with --job matching nothing": {
			hookName: "post-commit",
			hook: configtest.ParseHook(`
        jobs:
          - name: test
            run: success
      `),
			runOnlyJobs: []string{"nonexistent"},
			wantErr:     true,
		},
		"with LFS disabled": {
			hookName: "post-checkout",
			skipLFS:  true,
			existingFiles: []string{
				filepath.Join(root, "README.md"),
			},
			hook: configtest.ParseHook(`
        jobs:
          - name: ok
            run: success
      `),
			success: []result.Result{succeeded("ok")},
		},
	} {
		fs := afero.NewMemMapFs()

		cmdExecutor := cmdtest.NewSpyCmd(func(command string, root string, out io.Writer) error {
			if command == "git diff -z --name-only --cached --diff-filter=ACMR" ||
				command == "git diff -z --name-only --cached --diff-filter=ACMRD" ||
				command == "git diff -z --name-only HEAD @{push}" {
				root, _ := filepath.Abs("src")
				_, err := out.Write([]byte(strings.Join([]string{
					filepath.Join(root, "scripts", "script.sh"),
					filepath.Join(root, "README.md"),
				}, "\x00")))
				if err != nil {
					return err
				}
			}

			return nil
		})

		repo := gittest.NewRepositoryBuilder().
			Root(root).
			Cmd(cmdExecutor).
			Fs(fs).
			Build()
		controller := &Controller{
			logger:       loggertest.NewExecution(),
			filesToStage: newStageFilesList(),
			git:          repo,
			executor:     executor{},
			cmd:          cmdtest.NewSpyCmd(nil), // lfs hooks ignored in this test
		}
		cmdExecutor.Reset()

		for _, file := range tt.existingFiles {
			assert.NoError(t, fs.MkdirAll(filepath.Dir(file), 0o755))
			assert.NoError(t, afero.WriteFile(fs, file, []byte{}, 0o755))
		}

		if len(tt.branch) > 0 {
			assert.NoError(t, afero.WriteFile(fs, filepath.Join(repo.Paths.Git, "HEAD"), []byte("ref: refs/heads/"+tt.branch), 0o644))
		}

		t.Run(name, func(t *testing.T) {
			assert := assert.New(t)
			repo.Cache.Reset()
			cmdExecutor.Reset()

			opts := Options{
				GitArgs:     tt.args,
				Force:       tt.force,
				SkipLFS:     tt.skipLFS,
				SourceDirs:  tt.sourceDirs,
				RunOnlyJobs: tt.runOnlyJobs,
			}
			tt.hook.Name = tt.hookName
			results, err := controller.RunHook(t.Context(), opts, tt.hook)
			if tt.wantErr {
				assert.Error(err)
				return
			}
			assert.NoError(err)

			var success, fail []result.Result
			for _, result := range results {
				if result.Successful() {
					success = append(success, succeeded(result.Name))
				} else if result.Failed() {
					fail = append(fail, failed(result.Name, result.Text()))
				}
			}

			assert.ElementsMatch(success, tt.success)
			assert.ElementsMatch(fail, tt.fail)

			if len(tt.gitCommands) > 0 {
				assert.Len(cmdExecutor.Commands, len(tt.gitCommands))
				for i, commandRe := range tt.gitCommands {
					re := regexp.MustCompile(commandRe)
					command := cmdExecutor.Commands[i]
					if !re.MatchString(command) {
						t.Errorf("wrong git command regexp #%d\nExpected: %s\nWas: %s", i, commandRe, command)
					}
				}
			}
		})
	}
}

func TestController_RunHookPushStdin(t *testing.T) {
	repo := gittest.NewRepositoryBuilder().
		Root(t.TempDir()).
		Fs(afero.NewMemMapFs()).
		Cmd(cmdtest.NewSpyCmd(nil)).
		Build()
	controller := NewController(repo, loggertest.NewExecution())
	payload := "refs/heads/main " + strings.Repeat("a", 40) + " refs/heads/main " + strings.Repeat("b", 40) + "\n"
	controller.cachedStdin = utils.NewCachedReader(strings.NewReader(payload))

	var got []string
	var calls, commands int
	controller.executor = exectest.ExecutorFunc(func(_ context.Context, opts exec.Options, in io.Reader, _ io.Writer) error {
		calls++
		commands += len(opts.Commands)
		data, err := io.ReadAll(in)
		if err != nil {
			return fmt.Errorf("read job stdin: %w", err)
		}
		got = append(got, string(data))
		return nil
	})

	files := make([]string, 0, system.MaxCmdLen()/100+2)
	for i := range system.MaxCmdLen()/100 + 2 {
		files = append(files, fmt.Sprintf("%05d-%s.txt", i, strings.Repeat("f", 100)))
	}
	hook := configtest.ParseHook("jobs:\n  - run: inspect {push_files}\n    use_stdin: true\n")
	hook.Name = "pre-push"
	results, err := controller.RunHook(t.Context(), Options{
		GitArgs:    []string{"origin", "remote"},
		Files:      files,
		SkipLFS:    true,
		DisableTTY: true,
	}, hook)
	if err != nil {
		t.Fatal(err)
	}
	if calls < 2 || commands != calls || len(got) != calls {
		t.Fatalf("execution = %d calls, %d commands, %d reads; want a fresh input for each split command", calls, commands, len(got))
	}
	for i, input := range got {
		if input != payload {
			t.Errorf("command %d stdin = %q, want %q", i, input, payload)
		}
	}
	if len(results) != 1 || !results[0].Successful() {
		t.Errorf("RunHook() results = %v, want one successful job", results)
	}
}
