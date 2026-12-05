package command

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"

	"github.com/evilmartians/lefthook/v2/internal/logger"
	"github.com/evilmartians/lefthook/v2/internal/run/result"
	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/gittest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func TestRun(t *testing.T) {
	root, err := filepath.Abs("src")
	if err != nil {
		t.Errorf("unexpected error: %s", err)
	}

	gitPath := gittest.GitPath(root)
	configPath := filepath.Join(root, "lefthook.yml")

	for i, tt := range [...]struct {
		name, hook, config string
		gitArgs            []string
		envs               map[string]string
		existingDirs       []string
		error              bool
	}{
		{
			name: "Skip case",
			hook: "pre-commit",
			envs: map[string]string{
				"LEFTHOOK": "0",
			},
			error: false,
		},
		{
			name: "Skip case",
			hook: "pre-commit",
			envs: map[string]string{
				"LEFTHOOK": "false",
			},
			error: false,
		},
		{
			name: "Invalid version",
			hook: "pre-commit",
			config: `
min_version: 23.0.1
`,
			error: true,
		},
		{
			name: "Valid version, no hook",
			hook: "pre-commit",
			config: `
min_version: 0.7.9
`,
			error: false,
		},
		{
			name: "Invalid hook",
			hook: "pre-commit",
			config: `
pre-commit:
  parallel: true
  piped: true
`,
			error: true,
		},
		{
			name: "Valid hook",
			hook: "pre-commit",
			config: `
pre-commit:
  parallel: false
  piped: true
`,
			error: false,
		},
		{
			name: "When in git rebase-merge flow",
			hook: "pre-commit",
			config: `
pre-commit:
  parallel: false
  piped: true
  commands:
    echo:
      skip:
        - rebase
        - merge
      run: echo 'SHOULD NEVER RUN'
`,
			existingDirs: []string{
				filepath.Join(gitPath, "rebase-merge"),
			},
			error: false,
		},
		{
			name: "When in git rebase-apply flow",
			hook: "pre-commit",
			config: `
pre-commit:
  parallel: false
  piped: true
  commands:
    echo:
      skip:
        - rebase
        - merge
      run: echo 'SHOULD NEVER RUN'
`,
			existingDirs: []string{
				filepath.Join(gitPath, "rebase-apply"),
			},
			error: false,
		},
		{
			name: "When not in rebase flow",
			hook: "post-commit",
			config: `
post-commit:
  parallel: false
  piped: true
  commands:
    echo:
      skip:
        - rebase
        - merge
      run: echo 'SHOULD RUN'
`,
			error: true,
		},
	} {
		t.Run(fmt.Sprintf("%d: %s", i, tt.name), func(t *testing.T) {
			assert := assert.New(t)
			fs := afero.NewMemMapFs()
			lefthook := &Lefthook{
				logger: loggertest.New(),
				fs:     fs,
				repo:   gittest.NewRepositoryBuilder().Cmd(cmdtest.NewStubCmd()).Fs(fs).Root(root).Build(),
			}
			lefthook.repo.Cache.Reset()

			// Create files that should exist
			for _, path := range tt.existingDirs {
				assert.NoError(fs.MkdirAll(path, 0o755))
			}

			assert.NoError(afero.WriteFile(fs, configPath, []byte(tt.config), 0o644))
			for env, value := range tt.envs {
				t.Setenv(env, value)
			}

			err = lefthook.Run(t.Context(), RunArgs{Hook: tt.hook, GitArgs: tt.gitArgs})
			if tt.error {
				assert.Error(err)
			} else {
				assert.NoError(err)
			}
		})
	}
}

func Test_hasFailedResults(t *testing.T) {
	for name, tt := range map[string]struct {
		results []result.Result
		want    bool
	}{
		"failure": {
			results: []result.Result{result.Failure("failing", "failed", time.Second)},
			want:    true,
		},
		"success": {
			results: []result.Result{result.Success("passing", time.Second)},
		},
		"skipped": {
			results: []result.Result{result.Skip("skipped", "no files")},
		},
		"empty": {},
	} {
		t.Run(name, func(t *testing.T) {
			got := hasFailedResults(tt.results)
			if got != tt.want {
				t.Errorf("hasFailedResults() = %t, want %t", got, tt.want)
			}
		})
	}
}

func Test_logResults(t *testing.T) {
	for name, tt := range map[string]struct {
		level      logger.Level
		output     any
		wantOutput bool
	}{
		"empty": {
			level:  logger.LevelInfo,
			output: false,
		},
		"configured-writer": {
			level:      logger.LevelInfo,
			output:     "success",
			wantOutput: true,
		},
		"suppressed-level": {
			level:  logger.LevelWarn,
			output: "success",
		},
	} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			log := logger.New(&buf)
			log.DisableColors()
			log.SetLevel(tt.level)
			exLogger := log.NewExecutionLogger(tt.output)

			logResults(exLogger, []result.Result{
				result.Success("lint", time.Second),
			})

			output := buf.String()
			if (len(output) > 0) != tt.wantOutput {
				t.Errorf("logResults() output = %q, wantOutput %t", output, tt.wantOutput)
			}
			if tt.wantOutput && !strings.Contains(output, "lint") {
				t.Errorf("logResults() output = %q, want result name", output)
			}
		})
	}
}

func Test_parseFilesFromString(t *testing.T) {
	for name, tt := range map[string]struct {
		paths string
		want  []string
	}{
		"single-path": {
			paths: "a",
			want:  []string{"a"},
		},
		"nul-terminated": {
			paths: "a\x00b\x00",
			want:  []string{"a", "b"},
		},
		"nul-separated": {
			paths: "a\x00b",
			want:  []string{"a", "b"},
		},
		"single-nul-terminated": {
			paths: "a\x00",
			want:  []string{"a"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			result := parseFilesFromString(tt.paths)

			if !cmp.Equal(result, tt.want) {
				t.Errorf("parseFilesFromString() = %q, want %q", result, tt.want)
			}
		})
	}
}

func Test_interruptSignals(t *testing.T) {
	for name, tt := range map[string]struct {
		hupIgnored bool
		want       []os.Signal
	}{
		"hup-handled": {
			want: []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP},
		},
		"hup-ignored": {
			hupIgnored: true,
			want:       []os.Signal{os.Interrupt, syscall.SIGTERM},
		},
	} {
		t.Run(name, func(t *testing.T) {
			result := interruptSignals(tt.hupIgnored)

			if !cmp.Equal(result, tt.want) {
				t.Errorf("interruptSignals() = %v, want %v", result, tt.want)
			}
		})
	}
}
