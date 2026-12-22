package controller

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/exec"
	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/gittest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

type spyExecutor struct {
	commands []string
}

func (e *spyExecutor) Execute(_ context.Context, opts exec.Options, _ io.Reader, _ io.Writer) error {
	e.commands = append(e.commands, opts.Commands...)
	return nil
}

func TestController_setup(t *testing.T) {
	root, err := filepath.Abs("src")
	if err != nil {
		t.Fatalf("unexpected error: %s", err)
	}

	for name, tt := range map[string]struct {
		instructions []*config.SetupInstruction
		stagedFiles  []string
		force        bool
		want         []string
	}{
		"staged-files-template": {
			instructions: []*config.SetupInstruction{
				{Run: "echo {staged_files}"},
			},
			stagedFiles: []string{"a.txt", "b.txt"},
			want:        []string{"echo a.txt b.txt"},
		},
		"empty-staged-files-skipped": {
			instructions: []*config.SetupInstruction{
				{Run: "echo {staged_files}"},
			},
			stagedFiles: nil,
			want:        nil,
		},
		"empty-staged-files-forced": {
			instructions: []*config.SetupInstruction{
				{Run: "echo {staged_files}"},
			},
			stagedFiles: nil,
			force:       true,
			want:        []string{"echo "},
		},
		"empty-staged-files-do-not-skip-the-next-instruction": {
			instructions: []*config.SetupInstruction{
				{Run: "echo {staged_files}"},
				{Run: "echo second"},
			},
			stagedFiles: nil,
			want:        []string{"echo second"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			fs := afero.NewMemMapFs()
			for _, file := range tt.stagedFiles {
				if err := afero.WriteFile(fs, filepath.Join(root, file), []byte("x"), 0o644); err != nil {
					t.Fatalf("unexpected error: %s", err)
				}
			}

			cmdExec := cmdtest.NewSpyCmd(func(command string, _ string, out io.Writer) error {
				if command == "git diff -z --name-only --cached --diff-filter=ACMR" && len(tt.stagedFiles) > 0 {
					_, wErr := out.Write([]byte(strings.Join(tt.stagedFiles, "\x00") + "\x00"))
					return wErr
				}
				return nil
			})

			repo := gittest.NewRepositoryBuilder().
				Root(root).
				Cmd(cmdExec).
				Fs(fs).
				Build()
			repo.Cache.Reset()

			execSpy := &spyExecutor{}
			ctrl := &Controller{
				git:      repo,
				logger:   loggertest.NewExecution(),
				executor: execSpy,
			}

			if err := ctrl.setup(t.Context(), Options{Force: tt.force}, tt.instructions); err != nil {
				t.Fatalf("Controller.setup() error = %v", err)
			}

			if !cmp.Equal(execSpy.commands, tt.want) {
				t.Errorf("Controller.setup() commands = %q, want %q", execSpy.commands, tt.want)
			}
		})
	}
}
