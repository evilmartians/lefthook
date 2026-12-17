package command

import (
	"path/filepath"
	"testing"

	"al.essio.dev/pkg/shellescape"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"

	"github.com/evilmartians/lefthook/v2/tests/helpers/gittest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func TestBuildScript(t *testing.T) {
	root, err := filepath.Abs("src")
	assert.NoError(t, err)

	hookName := "echo-args"
	sourceDir := filepath.Join(root, ".lefthook")
	scriptPath := filepath.Join(sourceDir, hookName, "echo.sh")
	quotedScript := shellescape.Quote(scriptPath)
	quoted := func(script string) string {
		return shellescape.Quote(filepath.Join(sourceDir, hookName, script))
	}

	for name, tt := range map[string]struct {
		script  string
		runner  string
		gitArgs []string
		exec    string
	}{
		"no args": {
			runner: "sh",
			exec:   "sh " + quotedScript,
		},
		"simple args are passed as-is": {
			runner:  "sh",
			gitArgs: []string{"-Apply", "file.txt"},
			exec:    "sh " + quotedScript + " -Apply file.txt",
		},
		"args with spaces are kept intact": {
			runner:  "powershell",
			gitArgs: []string{"path with spaces.yml", "file (1).txt"},
			exec:    "powershell " + quotedScript + " 'path with spaces.yml' 'file (1).txt'",
		},
		"args with shell special characters are escaped": {
			runner:  "sh",
			gitArgs: []string{"a$b", "c`d", "e&f;g", "h\"i"},
			exec:    "sh " + quotedScript + " 'a$b' 'c`d' 'e&f;g' 'h\"i'",
		},
		"args with single quotes are escaped": {
			runner:  "sh",
			gitArgs: []string{"it's"},
			exec:    "sh " + quotedScript + ` 'it'"'"'s'`,
		},
		"powershell runs ps1 scripts as files": {
			script:  "echo.ps1",
			runner:  "powershell",
			gitArgs: []string{".git/COMMIT_EDITMSG"},
			exec:    "powershell -File " + quoted("echo.ps1") + " .git/COMMIT_EDITMSG",
		},
		"powershell.exe runs ps1 scripts as files": {
			script: "echo.ps1",
			runner: `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`,
			exec:   `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe -File ` + quoted("echo.ps1"),
		},
		"powershell with its own args is kept as is": {
			script: "echo.ps1",
			runner: "powershell -NoProfile -Command",
			exec:   "powershell -NoProfile -Command " + quoted("echo.ps1"),
		},
		"powershell runs other scripts as before": {
			script: "echo.bat",
			runner: "powershell",
			exec:   "powershell " + quoted("echo.bat"),
		},
		"pwsh is kept as is": {
			script: "echo.ps1",
			runner: "pwsh",
			exec:   "pwsh " + quoted("echo.ps1"),
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert := assert.New(t)

			script := tt.script
			if script == "" {
				script = "echo.sh"
			}

			fs := afero.NewMemMapFs()
			assert.NoError(fs.MkdirAll(filepath.Dir(scriptPath), 0o755))
			assert.NoError(afero.WriteFile(fs, filepath.Join(sourceDir, hookName, script), []byte("#!/bin/sh\n"), 0o755))

			repo := gittest.NewRepositoryBuilder().Root(root).Fs(fs).Build()
			builder := NewBuilder(repo, loggertest.NewExecution(), BuilderOptions{
				HookName:   hookName,
				SourceDirs: []string{sourceDir},
				GitArgs:    tt.gitArgs,
			})

			execs, files, err := builder.BuildCommands(&JobParams{
				Name:   script,
				Script: script,
				Runner: tt.runner,
			})

			assert.NoError(err)
			assert.Empty(files)
			assert.Equal([]string{tt.exec}, execs)
		})
	}
}
