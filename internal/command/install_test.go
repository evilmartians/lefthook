package command

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/gittest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func TestLefthookInstall(t *testing.T) {
	t.Setenv("LEFTHOOK_CONFIG", "")

	const localConfig = "pre-commit:\n  jobs:\n    - run: go test ./...\n"

	root, err := filepath.Abs("src")
	assert.NoError(t, err)

	configPath := filepath.Join(root, "lefthook.yml")

	hookPath := func(hook string) string {
		return filepath.Join(gittest.GitPath(root), "hooks", hook)
	}

	infoPath := func(file string) string {
		return filepath.Join(gittest.GitPath(root), "info", file)
	}

	projectPath := func(file string) string {
		return filepath.Join(root, file)
	}

	for n, tt := range [...]struct {
		name, config, checksum  string
		force                   bool
		hooks                   []string
		git                     []cmdtest.Out
		existingFiles           map[string]string
		wantExist, wantNotExist []string
		wantError               bool
	}{
		{
			name:      "without a config file",
			wantExist: []string{configPath},
		},
		{
			name:          "local config",
			existingFiles: map[string]string{projectPath("lefthook-local.yml"): localConfig},
			wantExist:     []string{hookPath("pre-commit")},
			wantNotExist:  []string{configPath},
		},
		{
			name:          "hidden local config",
			existingFiles: map[string]string{projectPath(".lefthook-local.yml"): localConfig},
			wantExist:     []string{hookPath("pre-commit")},
			wantNotExist:  []string{configPath},
		},
		{
			name:          "local config directory",
			existingFiles: map[string]string{projectPath(".config/lefthook-local.yml"): localConfig},
			wantExist:     []string{hookPath("pre-commit")},
			wantNotExist:  []string{configPath},
		},
		{
			name: "simple default config",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test

post-commit:
  commands:
    notify:
      run: echo 'Done!'
`,
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				hookPath("post-commit"),
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				hookPath(config.GhostHookName),
			},
		},
		{
			name: "with given hook",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test

post-commit:
  commands:
    notify:
      run: echo 'Done!'
`,
			hooks: []string{"pre-commit"},
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				hookPath("post-commit"),
				hookPath(config.GhostHookName),
			},
		},
		{
			name: "with non-git hook",
			config: `
test:
  jobs:
    - run: echo test
`,
			wantNotExist: []string{
				hookPath("test"),
			},
		},
		{
			name: "with non-git hook",
			config: `
install_non_git_hooks: true

test:
  jobs:
    - run: echo test
`,
			wantExist: []string{
				hookPath("test"),
			},
		},
		{
			name: "with existing hooks",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test

post-commit:
  commands:
    notify:
      run: echo 'Done!'
`,
			existingFiles: map[string]string{
				hookPath("pre-commit"): "",
			},
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				hookPath("pre-commit.old"),
				hookPath("post-commit"),
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				hookPath(config.GhostHookName),
			},
		},
		{
			name: "with existing lefthook hooks",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test

post-commit:
  commands:
    notify:
      run: echo 'Done!'
`,
			existingFiles: map[string]string{
				hookPath("pre-commit"): "# LEFTHOOK file",
			},
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				hookPath("post-commit"),
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				hookPath("pre-commit.old"),
				hookPath(config.GhostHookName),
			},
		},
		{
			name: "with stale timestamp and checksum",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test

post-commit:
  commands:
    notify:
      run: echo 'Done!'
`,
			checksum: "8b2c9fc6b3391b3cf020b97ab7037c62 1555894310\n",
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				hookPath("post-commit"),
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				hookPath(config.GhostHookName),
			},
		},
		{
			name: "with existing hook and .old file",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test

post-commit:
  commands:
    notify:
      run: echo 'Done!'
`,
			existingFiles: map[string]string{
				hookPath("pre-commit"):     "",
				hookPath("pre-commit.old"): "",
			},
			wantError: true,
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				hookPath("pre-commit.old"),
			},
			wantNotExist: []string{
				infoPath(config.ChecksumFileName),
			},
		},
		{
			name:  "with existing hook and .old file, but forced",
			force: true,
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test

post-commit:
  commands:
    notify:
      run: echo 'Done!'
`,
			existingFiles: map[string]string{
				hookPath("pre-commit"):     "",
				hookPath("pre-commit.old"): "",
			},
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				hookPath("pre-commit.old"),
				hookPath("post-commit"),
				infoPath(config.ChecksumFileName),
			},
		},
		{
			name: "with custom hook",
			config: `
my-custom-hook:
  commands:
    custom:
      run: echo 'Hello from custom!'
`,
			wantNotExist: []string{
				hookPath("my-custom-hook"),
			},
		},
		{
			name: "with custom existing hook",
			config: `
my-custom-hook:
  commands:
    custom:
      run: echo 'Hello from custom!'
`,
			existingFiles: map[string]string{
				hookPath("my-custom-hook"): "",
			},
			wantExist: []string{
				hookPath("my-custom-hook.old"),
			},
			wantNotExist: []string{
				hookPath("my-custom-hook"),
			},
		},
		{
			name: "with unfetched remote",
			config: `
remotes:
  - git_url: https://github.com/evilmartians/lefthook
    configs:
      - lefthook.yml
`,
			git: []cmdtest.Out{
				{
					Command: "git -C " + filepath.Join(root, ".git", "info", "lefthook-remotes") + " clone --quiet --origin origin --depth 1 https://github.com/evilmartians/lefthook lefthook",
				},
			},
		},
		{
			name: "needs refetching",
			config: `
remotes:
  - git_url: https://github.com/evilmartians/lefthook
    ref: v2.0.0
    configs:
      - lefthook.yml
`,
			existingFiles: map[string]string{
				filepath.Join(root, ".git", "info", "lefthook-remotes", "lefthook-v2.0.1", ".git", "FETCH_HEAD"): "",
			},
			git: []cmdtest.Out{
				{
					Command: "git -C " + filepath.Join(root, ".git", "info", "lefthook-remotes") + " clone --quiet --origin origin --depth 1 --branch v2.0.0 https://github.com/evilmartians/lefthook lefthook-v2.0.0",
				},
				{
					Command: "git -C " + filepath.Join(root, ".git", "info", "lefthook-remotes", "lefthook-v2.0.0") + " fetch --quiet --depth 1 origin -- v2.0.0",
				},
				{
					Command: "git -C " + filepath.Join(root, ".git", "info", "lefthook-remotes", "lefthook-v2.0.0") + " checkout FETCH_HEAD",
				},
			},
		},
		{
			name: "simple config with ai",
			config: `
ai:
  claude:
    Stop: validate
  codex:
    Stop: validate

validate:
  jobs:
    - run: go test ./...
`,
			wantExist: []string{
				configPath,
				projectPath(".claude/settings.json"),
				projectPath(".codex/hooks.json"),
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				hookPath(config.GhostHookName),
			},
		},
		{
			name: "install removes stale ai files when provider list changes",
			config: `
ai:
  claude:
    Stop: validate

validate:
  jobs:
    - run: go test ./...
`,
			existingFiles: map[string]string{
				projectPath(".codex/hooks.json"):           `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"lefthook run old-hook"}]}]}}`,
				projectPath(".github/hooks/lefthook.json"): `{"version":1,"hooks":{"postToolUse":[{"command":"lefthook run old-hook"}]}}`,
			},
			wantExist: []string{
				configPath,
				projectPath(".claude/settings.json"),
				projectPath(".codex/hooks.json"),
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				projectPath(".github/hooks/lefthook.json"),
				hookPath(config.GhostHookName),
			},
		},
		{
			name: "install removes stale ai files when ai section is removed",
			config: `
validate:
  jobs:
    - run: go test ./...
`,
			existingFiles: map[string]string{
				projectPath(".claude/settings.json"):       `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"lefthook run validate"}]}]}}`,
				projectPath(".github/hooks/lefthook.json"): `{"version":1,"hooks":{"postToolUse":[{"command":"lefthook run validate"}]}}`,
			},
			wantExist: []string{
				configPath,
				projectPath(".claude/settings.json"),
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				projectPath(".github/hooks/lefthook.json"),
				hookPath(config.GhostHookName),
			},
		},
		{
			name: "simple invalid config with ai",
			config: `
ai:
  claude:
    Stop: validate1
  codex:
    Stop: validate

validate:
  jobs:
    - run: go test ./...
`,
			wantError: true,
			wantExist: []string{
				configPath,
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				projectPath(".claude/settings.json"),
				projectPath(".codex/hooks.json"),
				hookPath(config.GhostHookName),
			},
		},
	} {
		fs := afero.NewMemMapFs()

		t.Run(fmt.Sprintf("%d: %s", n, tt.name), func(t *testing.T) {
			assert := assert.New(t)

			// Append git config commands required by ensureHooksPathUnset() via installHooks().
			// These commands are called after remote syncing, when hooks are about to be created.
			gitCmds := tt.git
			if len(gitCmds) == 0 || gitCmds[0].Command != "git config --local core.hooksPath" {
				gitCmds = append(gitCmds,
					cmdtest.Out{Command: "git config --local core.hooksPath"},
					cmdtest.Out{Command: "git config --global core.hooksPath"},
				)
			}

			repo := gittest.NewRepositoryBuilder().
				Root(root).
				Fs(fs).
				Cmd(cmdtest.NewFakeCmd(t, gitCmds)).
				Build()
			lefthook := &Lefthook{
				logger: loggertest.New(),
				fs:     fs,
				repo:   repo,
			}

			// Create configuration file
			if len(tt.config) > 0 {
				assert.NoError(afero.WriteFile(fs, configPath, []byte(tt.config), 0o644))
				timestamp := time.Date(2022, time.June, 22, 10, 40, 10, 1, time.UTC)
				assert.NoError(fs.Chtimes(configPath, timestamp, timestamp))
			}

			if len(tt.checksum) > 0 {
				assert.NoError(afero.WriteFile(fs, lefthook.checksumFilePath(), []byte(tt.checksum), 0o644))
			}

			// Create files that should exist
			for path, content := range tt.existingFiles {
				assert.NoError(fs.MkdirAll(filepath.Dir(path), 0o755))
				assert.NoError(afero.WriteFile(fs, path, []byte(content), 0o755))
			}

			// Do install
			err := lefthook.Install(t.Context(), InstallArgs{Force: tt.force}, tt.hooks)
			if tt.wantError {
				assert.Error(err)
			} else {
				assert.NoError(err)
			}

			// Test files that should exist
			for _, file := range tt.wantExist {
				ok, err := afero.Exists(fs, file)
				assert.NoError(err)
				assert.Equal(true, ok)
			}

			// Test files that should not exist
			for _, file := range tt.wantNotExist {
				ok, err := afero.Exists(fs, file)
				assert.NoError(err)
				assert.Equal(false, ok)
			}
		})
	}
}

func TestLefthook_configLastUpdateTimestamp(t *testing.T) {
	root, err := filepath.Abs("src")
	if err != nil {
		t.Fatal(err)
	}

	fs := afero.NewMemMapFs()
	repo := gittest.NewRepositoryBuilder().Root(root).Fs(fs).Build()
	lefthook := &Lefthook{logger: loggertest.New(), fs: fs, repo: repo}
	selectedPath := filepath.Join(root, ".lefthook.yml")
	if err = afero.WriteFile(fs, selectedPath, []byte("source_dir: selected\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err = afero.WriteFile(fs, filepath.Join(root, "lefthook.toml"), []byte("source_dir = 'other'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	selectedTime := time.Unix(100, 0)
	if err = fs.Chtimes(selectedPath, selectedTime, selectedTime); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LEFTHOOK_CONFIG", "")

	cfg, err := lefthook.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SourceDir != "selected" {
		t.Errorf("SourceDir = %q, want %q", cfg.SourceDir, "selected")
	}

	timestamp, err := lefthook.configLastUpdateTimestamp()
	if err != nil {
		t.Fatal(err)
	}
	if timestamp != selectedTime.Unix() {
		t.Errorf("configLastUpdateTimestamp() = %d, want %d", timestamp, selectedTime.Unix())
	}
}

func TestLefthook_addChecksumFile(t *testing.T) {
	for name, tt := range map[string]struct {
		files    map[string]int64
		override string
		want     int64
	}{
		"main": {
			files: map[string]int64{"lefthook.yml": 100, "lefthook-local.yml": 200},
			want:  100,
		},
		"local-only": {
			files: map[string]int64{"lefthook-local.yml": 200},
			want:  200,
		},
		"override": {
			files:    map[string]int64{"lefthook.yml": 100, "custom.yml": 300},
			override: "custom.yml",
			want:     300,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("LEFTHOOK_CONFIG", tt.override)
			root := t.TempDir()
			fs := afero.NewMemMapFs()
			repo := gittest.NewRepositoryBuilder().Root(root).Fs(fs).Build()
			lefthook := &Lefthook{logger: loggertest.New(), fs: fs, repo: repo}

			for name, timestamp := range tt.files {
				path := filepath.Join(root, name)
				if err := afero.WriteFile(fs, path, nil, 0o644); err != nil {
					t.Fatal(err)
				}

				stamp := time.Unix(timestamp, 0)
				if err := fs.Chtimes(path, stamp, stamp); err != nil {
					t.Fatal(err)
				}
			}

			if err := fs.MkdirAll(repo.Paths.Info, 0o755); err != nil {
				t.Fatal(err)
			}

			if err := lefthook.addChecksumFile("abc", []string{"pre-commit"}); err != nil {
				t.Fatal(err)
			}

			got, err := afero.ReadFile(fs, lefthook.checksumFilePath())
			if err != nil {
				t.Fatal(err)
			}

			want := fmt.Sprintf("abc %d pre-commit\n", tt.want)
			if string(got) != want {
				t.Errorf("checksum file = %q, want %q", got, want)
			}
		})
	}
}

func TestLefthook_createConfigExisting(t *testing.T) {
	root := t.TempDir()
	fs := afero.NewMemMapFs()
	path := filepath.Join(root, "lefthook.yml")
	if err := afero.WriteFile(fs, path, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	lefthook := &Lefthook{logger: loggertest.New(), fs: fs}
	if err := lefthook.createConfig(root); !errors.Is(err, os.ErrExist) {
		t.Errorf("createConfig() error = %v, want %v", err, os.ErrExist)
	}
	content, err := afero.ReadFile(fs, path)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "original" {
		t.Errorf("config = %q, want original", content)
	}
}

func Test_syncHooks(t *testing.T) {
	root, err := filepath.Abs("src")
	assert.NoError(t, err)

	configPath := filepath.Join(root, "lefthook.yml")

	hookPath := func(hook string) string {
		return filepath.Join(root, ".git", "hooks", hook)
	}

	infoPath := func(file string) string {
		return filepath.Join(root, ".git", "info", file)
	}

	for n, tt := range [...]struct {
		name, config, checksum string
		existingFiles          map[string]string
		git                    []cmdtest.Out
		// hooksPath overrides Paths.Hooks in the repo builder, simulating an
		// effective hooks path different from the default <root>/.git/hooks.
		hooksPath string
		// commandHooksPathOut is the output of `git config --show-scope --get
		// core.hooksPath` when hooksPath is non-empty. If empty and hooksPath
		// is set, it defaults to "command\t<hooksPath>" (command-scoped).
		commandHooksPathOut     string
		wantExist, wantNotExist []string
		wantError               bool
	}{
		{
			name: "with synchronized hooks",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test

post-commit:
  commands:
    notify:
      run: echo 'Done!'
`,
			checksum: "8b2c9fc6b3391b3cf020b97ab7037c61 1655894410\n",
			wantExist: []string{
				configPath,
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				hookPath("pre-commit"),
				hookPath("post-commit"),
				hookPath(config.GhostHookName),
			},
		},
		{
			name: "with stale timestamp but synchronized",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test

post-commit:
  commands:
    notify:
      run: echo 'Done!'
`,
			checksum: "939f59e3f706df65f379a9ff5ce0119b 1555894310\n",
			wantExist: []string{
				configPath,
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				hookPath("pre-commit"),
				hookPath("post-commit"),
				hookPath(config.GhostHookName),
			},
		},
		{
			name: "unsynchronized",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test

post-commit:
  commands:
    notify:
      run: echo 'Done!'

commit-msg:
  jobs:
    - run: echo 'commit-msg'
`,
			checksum: "00000000f706df65f379a9ff5ce0119b 1555894311\n",
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				hookPath("post-commit"),
				hookPath("commit-msg"),
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				hookPath(config.GhostHookName),
			},
		},
		{
			name: "unsynchronized with selected hooks",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test

post-commit:
  commands:
    notify:
      run: echo 'Done!'

commit-msg:
  jobs:
    - run: echo 'commit-msg'
`,
			checksum: "00000000f706df65f379a9ff5ce0119b 1555894310 pre-commit,post-commit\n",
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				hookPath("post-commit"),
				infoPath(config.ChecksumFileName),
			},
			wantNotExist: []string{
				hookPath("commit-msg"),
				hookPath(config.GhostHookName),
			},
		},
		{
			// Reproduces the bug: when core.hooksPath is set globally (e.g. for
			// credential leak detection), syncHooks should skip hook creation
			// rather than overwriting the user's global hooks directory.
			// See: reproduce-bug.sh
			name: "unsynchronized with global core.hooksPath set",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test
`,
			checksum: "00000000f706df65f379a9ff5ce0119b 1555894311\n",
			git: []cmdtest.Out{
				{Command: "git config --local core.hooksPath"},
				{Command: "git config --global core.hooksPath", Output: "/home/user/.config/git/hooks"},
			},
			wantExist: []string{
				configPath,
			},
			wantNotExist: []string{
				hookPath("pre-commit"),
				hookPath(config.GhostHookName),
			},
		},
		{
			name: "unsynchronized with local core.hooksPath set",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test
`,
			checksum: "00000000f706df65f379a9ff5ce0119b 1555894311\n",
			git: []cmdtest.Out{
				{Command: "git config --local core.hooksPath", Output: ".custom-hooks"},
				{Command: "git config --global core.hooksPath"},
			},
			wantExist: []string{
				configPath,
			},
			wantNotExist: []string{
				hookPath("pre-commit"),
				hookPath(config.GhostHookName),
			},
		},
		{
			// Reproduces #1584: when git is invoked as
			// `git -c core.hooksPath=<dir> commit`, git resolves --git-path hooks
			// to <dir>. The effective hooks path seen by Paths.Hooks then differs
			// from the canonical <git-common-dir>/hooks, and --show-scope confirms
			// the scope is "command". syncHooks must skip so hooks and the synced
			// marker are not written into the transient path.
			name: "unsynchronized with command-scoped core.hooksPath",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test
`,
			// No pre-existing checksum → checkHooksSynchronized returns false →
			// syncHooks attempts to install → blocked by hasCommand → nothing written.
			hooksPath: "/tmp/command-scoped-hooks",
			// commandHooksPathOut left empty → defaults to "command\t<hooksPath>".
			wantExist: []string{
				configPath,
			},
			wantNotExist: []string{
				hookPath("pre-commit"),
				hookPath(config.GhostHookName),
				infoPath(config.ChecksumFileName), // synced marker must NOT be written
			},
		},
		{
			// If the command-scoped core.hooksPath happens to equal the repo's
			// default hooks directory, the effective path is unchanged and
			// auto-sync must proceed normally (no false positive).
			name: "unsynchronized with command-scoped core.hooksPath equal to default",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test
`,
			// hooksPath left empty → RepositoryBuilder defaults to <root>/.git/hooks
			// which equals CommonGit/hooks → hasCommand = false → sync proceeds
			// without any --show-scope git call.
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				infoPath(config.ChecksumFileName),
			},
		},
		{
			// System-scope regression check: when core.hooksPath is set at system
			// scope (e.g. company-wide hooks), the effective path differs from the
			// default but --show-scope returns "system", not "command". hasCommand
			// must be false and sync must proceed normally (base behavior).
			name: "unsynchronized with system-scoped core.hooksPath",
			config: `
pre-commit:
  commands:
    tests:
      run: yarn test
`,
			hooksPath:           "/etc/git/hooks",
			commandHooksPathOut: "system\t/etc/git/hooks", // not command scope
			wantExist: []string{
				configPath,
				"/etc/git/hooks/pre-commit", // installed into system hooks dir
				infoPath(config.ChecksumFileName),
			},
		},
		{
			name: "with unfetched remote",
			config: `
remotes:
  - git_url: https://github.com/evilmartians/lefthook
    configs:
      - lefthook.yml
`,
			git: []cmdtest.Out{
				{
					Command: "git -C " + filepath.Join(root, ".git", "info", "lefthook-remotes") + " clone --quiet --origin origin --depth 1 https://github.com/evilmartians/lefthook lefthook",
				},
			},
		},
		{
			name: "no need to refetch",
			config: `
remotes:
  - git_url: https://github.com/evilmartians/lefthook
    ref: v2.0.1
    configs:
      - lefthook.yml
`,
			existingFiles: map[string]string{
				filepath.Join(root, ".git", "info", "lefthook-remotes", "lefthook-v2.0.1", ".git", "FETCH_HEAD"): "",
			},
		},
		{
			name: "needs refetching",
			config: `
remotes:
  - git_url: https://github.com/evilmartians/lefthook
    ref: v2.0.0
    configs:
      - lefthook.yml
`,
			existingFiles: map[string]string{
				filepath.Join(root, ".git", "info", "lefthook-remotes", "lefthook-v2.0.1", ".git", "FETCH_HEAD"): "",
			},
			git: []cmdtest.Out{
				{
					Command: "git -C " + filepath.Join(root, ".git", "info", "lefthook-remotes") + " clone --quiet --origin origin --depth 1 --branch v2.0.0 https://github.com/evilmartians/lefthook lefthook-v2.0.0",
				},
				{
					Command: "git -C " + filepath.Join(root, ".git", "info", "lefthook-remotes", "lefthook-v2.0.0") + " fetch --quiet --depth 1 origin -- v2.0.0",
				},
				{
					Command: "git -C " + filepath.Join(root, ".git", "info", "lefthook-remotes", "lefthook-v2.0.0") + " checkout FETCH_HEAD",
				},
			},
			wantNotExist: []string{
				filepath.Join(root, ".git", "info", "lefthook-remotes", "lefthook-v2.0.1"),
			},
		},
	} {
		fs := afero.NewMemMapFs()

		t.Run(fmt.Sprintf("%d: %s", n, tt.name), func(t *testing.T) {
			assert := assert.New(t)

			// Append git config commands required by ensureHooksPathUnset() via installHooks().
			// These commands are called when syncHooks needs to create/update hooks,
			// which happens after any remote fetching.
			gitCmds := tt.git
			if len(gitCmds) == 0 || gitCmds[0].Command != "git config --local core.hooksPath" {
				gitCmds = append(gitCmds,
					cmdtest.Out{Command: "git config --local core.hooksPath"},
					cmdtest.Out{Command: "git config --global core.hooksPath"},
				)
			}
			// When Paths.Hooks differs from the default, ensureHooksPathUnset calls
			// CommandHooksPath() = `git config --show-scope --get core.hooksPath`.
			// commandHooksPathOut defaults to "command\t<hooksPath>" when not set.
			if tt.hooksPath != "" {
				out := tt.commandHooksPathOut
				if out == "" {
					out = "command\t" + tt.hooksPath
				}
				gitCmds = append(gitCmds, cmdtest.Out{
					Command: "git config --show-scope --get core.hooksPath",
					Output:  out + "\n",
				})
			}

			builder := gittest.NewRepositoryBuilder().Root(root).Fs(fs).Cmd(cmdtest.NewFakeCmd(t, gitCmds))
			if tt.hooksPath != "" {
				builder = builder.HooksPath(tt.hooksPath)
			}
			repo := builder.Build()
			lefthook := &Lefthook{
				logger: loggertest.New(),
				fs:     fs,
				repo:   repo,
			}

			// Create configuration file
			if len(tt.config) > 0 {
				assert.NoError(afero.WriteFile(fs, configPath, []byte(tt.config), 0o644))
				timestamp := time.Date(2022, time.June, 22, 10, 40, 10, 1, time.UTC)
				assert.NoError(fs.Chtimes(configPath, timestamp, timestamp))
			}

			if len(tt.checksum) > 0 {
				assert.NoError(afero.WriteFile(fs, lefthook.checksumFilePath(), []byte(tt.checksum), 0o644))
			}

			// Create files that should exist
			for path, content := range tt.existingFiles {
				assert.NoError(fs.MkdirAll(filepath.Dir(path), 0o755))
				assert.NoError(afero.WriteFile(fs, path, []byte(content), 0o755))
			}

			cfg, err := config.NewLoader(repo, loggertest.New()).Load()
			assert.NoError(err)

			// Create hooks
			_, err = lefthook.syncHooks(cfg, true)
			if tt.wantError {
				assert.Error(err)
			} else {
				assert.NoError(err)
			}

			// Test files that should exist
			for _, file := range tt.wantExist {
				ok, err := afero.Exists(fs, file)
				assert.NoError(err)
				assert.Equal(true, ok, file)
			}

			// Test files that should not exist
			for _, file := range tt.wantNotExist {
				ok, err := afero.Exists(fs, file)
				assert.NoError(err)
				assert.Equal(false, ok, file)
			}
		})
	}
}

func TestShouldRefetch(t *testing.T) {
	root, err := filepath.Abs("src")
	assert.NoError(t, err)

	configPath := filepath.Join(root, "lefthook.yml")
	fetchHeadPath := func(lefthook *Lefthook, remote *config.Remote) string {
		remotePath := lefthook.repo.RemoteFolder(remote.GitURL, remote.Ref)
		return filepath.Join(remotePath, ".git", "FETCH_HEAD")
	}

	for n, tt := range [...]struct {
		name, config                                                    string
		shouldRefetchInitially, shouldRefetchAfter, shouldRefetchBefore bool
	}{
		{
			name: "with refetch frequency configured to always",
			config: `
remotes:
  - git_url: https://github.com/evilmartians/lefthook
    refetch_frequency: always
    configs:
      - examples/remote/ping.yml
`,
			shouldRefetchInitially: true,
			shouldRefetchAfter:     true,
			shouldRefetchBefore:    true,
		},
		{
			name: "with refetch frequency configured to 1 minute",
			config: `
remotes:
  - git_url: https://github.com/evilmartians/lefthook
    refetch_frequency: 1m
    configs:
      - examples/remote/ping.yml
`,
			shouldRefetchInitially: true,
			shouldRefetchAfter:     true,
			shouldRefetchBefore:    false,
		},
		{
			name: "with refetch frequency configured to never",
			config: `
remotes:
  - git_url: https://github.com/evilmartians/lefthook
    refetch_frequency: never
    configs:
      - examples/remote/ping.yml
`,
			shouldRefetchInitially: false,
			shouldRefetchAfter:     false,
			shouldRefetchBefore:    false,
		},
		{
			name: "with refetch frequency not configured",
			config: `
remotes:
  - git_url: https://github.com/evilmartians/lefthook
    configs:
      - examples/remote/ping.yml
`,
			shouldRefetchInitially: true,
			shouldRefetchAfter:     false,
			shouldRefetchBefore:    false,
		},
	} {
		fs := afero.NewMemMapFs()
		repo := gittest.NewRepositoryBuilder().Root(root).Fs(fs).Build()
		lefthook := &Lefthook{
			logger: loggertest.New(),
			fs:     fs,
			repo:   repo,
		}

		t.Run(fmt.Sprintf("%d: %s", n, tt.name), func(t *testing.T) {
			assert := assert.New(t)

			// Create configuration file
			if len(tt.config) > 0 {
				assert.NoError(afero.WriteFile(fs, configPath, []byte(tt.config), 0o644))
				timestamp := time.Date(2022, time.June, 22, 10, 40, 10, 1, time.UTC)
				assert.NoError(fs.Chtimes(configPath, timestamp, timestamp))
			}

			cfg, err := config.NewLoader(repo, loggertest.New()).Load()
			assert.NoError(err)

			remote := cfg.Remotes[0]

			assert.Equal(lefthook.shouldRefetch(remote), tt.shouldRefetchInitially)

			assert.NoError(afero.WriteFile(fs, fetchHeadPath(lefthook, remote), []byte(""), 0o644))
			firstFetchTime := time.Now().Add(-2 * time.Minute)

			assert.NoError(fs.Chtimes(fetchHeadPath(lefthook, remote), firstFetchTime, firstFetchTime))
			assert.Equal(lefthook.shouldRefetch(remote), tt.shouldRefetchAfter)

			assert.NoError(fs.Chtimes(fetchHeadPath(lefthook, remote), firstFetchTime, time.Now()))
			assert.Equal(lefthook.shouldRefetch(remote), tt.shouldRefetchBefore)
		})
	}
}

func TestLefthookInstallWithCoreHooksPath(t *testing.T) {
	root, err := filepath.Abs("src")
	assert.NoError(t, err)

	configPath := filepath.Join(root, "lefthook.yml")

	hookPath := func(hook string) string {
		return filepath.Join(gittest.GitPath(root), "hooks", hook)
	}

	infoPath := func(file string) string {
		return filepath.Join(gittest.GitPath(root), "info", file)
	}

	configContent := `
pre-commit:
  commands:
    tests:
      run: yarn test
`

	for n, tt := range [...]struct {
		name           string
		force          bool
		resetHooksPath bool
		git            []cmdtest.Out
		// hooksPath overrides Paths.Hooks; simulates a non-default effective path.
		hooksPath    string
		wantError    bool
		wantErrorMsg string
		wantExist    []string
	}{
		{
			name:           "with local and global core.hooksPath without flags",
			force:          false,
			resetHooksPath: false,
			git: []cmdtest.Out{
				{
					Command: "git config --local core.hooksPath",
					Output:  ".custom-hooks",
				},
				{
					Command: "git config --global core.hooksPath",
					Output:  "/usr/local/hooks",
				},
			},
			wantError:    true,
			wantErrorMsg: "", // empty
		},
		{
			name:           "with local and global core.hooksPath with --force",
			force:          true,
			resetHooksPath: false,
			git: []cmdtest.Out{
				{
					Command: "git config --local core.hooksPath",
					Output:  ".custom-hooks",
				},
				{
					Command: "git config --global core.hooksPath",
					Output:  "/usr/local/hooks",
				},
			},
			wantError: false,
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				infoPath(config.ChecksumFileName),
			},
		},
		{
			name:           "with local and global core.hooksPath with --reset-hooks-path",
			force:          false,
			resetHooksPath: true,
			git: []cmdtest.Out{
				{
					Command: "git config --local core.hooksPath",
					Output:  ".custom-hooks",
				},
				{
					Command: "git config --global core.hooksPath",
					Output:  "/usr/local/hooks",
				},
				{
					Command: "git config --local --unset-all core.hooksPath",
				},
				{
					Command: "git config --global --unset-all core.hooksPath",
				},
				{
					Command: "git rev-parse --path-format=absolute --show-toplevel --git-path hooks --git-path info --git-dir --git-common-dir",
					Output: root + "\n" +
						filepath.Join(gittest.GitPath(root), "hooks") + "\n" +
						filepath.Join(gittest.GitPath(root), "info") + "\n" +
						gittest.GitPath(root) + "\n" +
						gittest.GitPath(root),
				},
			},
			wantError: false,
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				infoPath(config.ChecksumFileName),
			},
		},
		{
			name:           "with only global core.hooksPath with --force",
			force:          true,
			resetHooksPath: false,
			git: []cmdtest.Out{
				{
					Command: "git config --local core.hooksPath",
					Output:  "",
				},
				{
					Command: "git config --global core.hooksPath",
					Output:  "/usr/local/hooks",
				},
			},
			wantError: false,
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				infoPath(config.ChecksumFileName),
			},
		},
		{
			name:           "with only local core.hooksPath with --reset-hooks-path",
			force:          false,
			resetHooksPath: true,
			git: []cmdtest.Out{
				{
					Command: "git config --local core.hooksPath",
					Output:  ".custom-hooks",
				},
				{
					Command: "git config --global core.hooksPath",
					Output:  "",
				},
				{
					Command: "git config --local --unset-all core.hooksPath",
				},
				{
					Command: "git rev-parse --path-format=absolute --show-toplevel --git-path hooks --git-path info --git-dir --git-common-dir",
					Output: root + "\n" +
						filepath.Join(gittest.GitPath(root), "hooks") + "\n" +
						filepath.Join(gittest.GitPath(root), "info") + "\n" +
						gittest.GitPath(root) + "\n" +
						gittest.GitPath(root),
				},
			},
			wantError: false,
			wantExist: []string{
				configPath,
				hookPath("pre-commit"),
				infoPath(config.ChecksumFileName),
			},
		},
		{
			// System-scope regression: Install must succeed when core.hooksPath is
			// set at system scope (e.g. a company-wide hooks directory). Only
			// command scope (`git -c`) should cause a skip or error.
			name:  "with system-scoped core.hooksPath",
			force: false,
			git: []cmdtest.Out{
				{Command: "git config --local core.hooksPath"},
				{Command: "git config --global core.hooksPath"},
				{
					Command: "git config --show-scope --get core.hooksPath",
					Output:  "system\t/etc/git/hooks\n",
				},
			},
			hooksPath: "/etc/git/hooks",
			wantError: false,
			wantExist: []string{
				configPath,
				"/etc/git/hooks/pre-commit",
				infoPath(config.ChecksumFileName),
			},
		},
	} {
		fs := afero.NewMemMapFs()

		t.Run(fmt.Sprintf("%d: %s", n, tt.name), func(t *testing.T) {
			assert := assert.New(t)

			builder := gittest.NewRepositoryBuilder().
				Root(root).
				Fs(fs).
				Cmd(cmdtest.NewFakeCmd(t, tt.git))
			if tt.hooksPath != "" {
				builder = builder.HooksPath(tt.hooksPath)
			}
			repo := builder.Build()
			lefthook := &Lefthook{
				logger: loggertest.New(),
				fs:     fs,
				repo:   repo,
			}

			// Create configuration file
			assert.NoError(afero.WriteFile(fs, configPath, []byte(configContent), 0o644))
			timestamp := time.Date(2022, time.June, 22, 10, 40, 10, 1, time.UTC)
			assert.NoError(fs.Chtimes(configPath, timestamp, timestamp))

			// Do install
			err := lefthook.Install(t.Context(), InstallArgs{Force: tt.force, ResetHooksPath: tt.resetHooksPath}, nil)
			if tt.wantError {
				if assert.Error(err) {
					assert.Equal(err.Error(), tt.wantErrorMsg)
				}
			} else {
				assert.NoError(err)
				// Test files that should exist
				for _, file := range tt.wantExist {
					ok, err := afero.Exists(fs, file)
					assert.NoError(err)
					assert.True(ok)
				}
			}
		})
	}
}
