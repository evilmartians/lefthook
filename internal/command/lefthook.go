package command

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/knadh/koanf/parsers/json"
	"github.com/knadh/koanf/providers/rawbytes"
	"github.com/knadh/koanf/v2"
	"github.com/spf13/afero"
	"github.com/urfave/cli/v3"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/git"
	"github.com/evilmartians/lefthook/v2/internal/logger"
	"github.com/evilmartians/lefthook/v2/internal/templates"
)

const (
	EnvVerbose             = "LEFTHOOK_VERBOSE" // keep all output
	envNoColor             = "NO_COLOR"
	envClicolorForce       = "CLICOLOR_FORCE"
	envClicolor            = "CLICOLOR"
	hookFileMode           = 0o755
	oldHookPostfix         = ".old"
	hookContentFingerprint = "LEFTHOOK"
)

type Lefthook struct {
	logger *logger.Logger
	fs     afero.Fs
	repo   *git.Repo
}

// NewLefthook returns an instance of Lefthook.
func NewLefthook(verbose bool, colors string) (*Lefthook, error) {
	l := logger.New(os.Stdout)
	switch colors {
	case "on", "yes", "true", "1":
		l.EnableColors()
	case "off", "no", "false", "0":
		l.DisableColors()
	}

	if verbose || isEnvEnabled(EnvVerbose) {
		l.SetLevel(logger.LevelDebug)
	}

	fs := afero.NewOsFs()
	repo, err := git.BuildRepo(fs, l)
	if err != nil {
		return nil, err
	}

	return &Lefthook{
		logger: l,
		fs:     fs,
		repo:   repo,
	}, nil
}

func (l *Lefthook) LoadConfig() (*config.Config, error) {
	loader := config.NewLoader(l.repo, l.logger)
	return loader.Load()
}

func (l *Lefthook) reloadConfig(cfg *config.Config) (*config.Config, error) {
	l.logger.Debug("Reloading config...")

	loader := config.NewLoader(l.repo, l.logger)

	buffer := new(bytes.Buffer)
	if err := cfg.Dump(config.JSONCompactFormat, buffer); err != nil {
		return nil, err
	}

	main := koanf.New(".")
	if err := main.Load(rawbytes.Provider(buffer.Bytes()), json.Parser()); err != nil {
		return nil, err
	}

	secondary, err := loader.LoadSecondary(main)
	if err != nil {
		return nil, err
	}

	return loader.Unmarshal(main, secondary)
}

// Tests a file whether it is a lefthook-created file.
func (l *Lefthook) isLefthookFile(path string) bool {
	file, err := l.fs.Open(path)
	if err != nil {
		return false
	}
	defer func() {
		if cErr := file.Close(); cErr != nil {
			l.logger.Warnf("Could not close %s: %s", file.Name(), cErr)
		}
	}()

	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		if strings.Contains(scanner.Text(), hookContentFingerprint) {
			return true
		}
	}
	if err = scanner.Err(); err != nil {
		l.logger.Warnf("Could not read %s: %s", file.Name(), err)
	}

	return false
}

// Prepares the hook path for a lefthook hook, saving non-lefthook hooks with .old suffix.
// The hook itself is left in place: addHook replaces it in one step, so git
// always finds either the previous hook or the new one.
func (l *Lefthook) cleanHook(hook string, force bool) error {
	hookPath := filepath.Join(l.repo.Paths.Hooks, hook)
	exists, err := afero.Exists(l.fs, hookPath)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}

	// Lefthook hook is replaced by addHook
	if l.isLefthookFile(hookPath) {
		return nil
	}

	// Check if .old file already exists before saving.
	exists, err = afero.Exists(l.fs, hookPath+oldHookPostfix)
	if err != nil {
		return err
	}
	if exists {
		if force {
			l.logger.Info("owerwriting: ", "file ", hook, ".old already exists")
		} else {
			return fmt.Errorf("can't rename %s to %s.old - file already exists", hook, hook)
		}
	}

	// Copy instead of renaming, so the hook stays in place until it is replaced.
	content, err := afero.ReadFile(l.fs, hookPath)
	if err != nil {
		return err
	}
	info, err := l.fs.Stat(hookPath)
	if err != nil {
		return err
	}
	err = l.writeFileAtomic(hookPath+oldHookPostfix, content, info.Mode().Perm())
	if err != nil {
		return err
	}

	l.logger.Info("renamed: ", hookPath, " → ", hookPath+".old")
	return nil
}

// Removes the hook from hooks path if it exists.
func (l *Lefthook) removeHook(hook string) error {
	hookPath := filepath.Join(l.repo.Paths.Hooks, hook)
	err := l.fs.Remove(hookPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	return nil
}

// Creates a hook file using hook template.
func (l *Lefthook) addHook(hook string, args templates.Args) error {
	hookPath := filepath.Join(l.repo.Paths.Hooks, hook)
	return l.writeFileAtomic(hookPath, templates.Hook(hook, args), hookFileMode)
}

// Writes the content to a temporary file in the same directory and renames it to the path.
// A reader sees either the previous file or the new one, never a missing or
// partially written file.
func (l *Lefthook) writeFileAtomic(path string, content []byte, mode os.FileMode) error {
	tmp, err := afero.TempFile(l.fs, filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()

	_, err = tmp.Write(content)
	if cErr := tmp.Close(); err == nil {
		err = cErr
	}
	if err == nil {
		err = l.fs.Chmod(tmpPath, mode)
	}
	if err == nil {
		err = l.fs.Rename(tmpPath, path)
	}
	if err != nil {
		if rErr := l.fs.Remove(tmpPath); rErr != nil && !errors.Is(rErr, os.ErrNotExist) {
			l.logger.Warnf("Could not remove %s: %s", tmpPath, rErr)
		}
		return err
	}

	return nil
}

func isEnvEnabled(name string) bool {
	value := os.Getenv(name)
	if len(value) > 0 && value != "0" && value != "false" {
		return true
	}

	return false
}

func ShellCompleteHookNames() {
	l, err := NewLefthook(false, "off")
	if err != nil {
		return
	}

	cfg, err := l.LoadConfig()
	if err != nil {
		return
	}

	for hook := range cfg.Hooks {
		fmt.Println(hook) //nolint:forbidigo // undecorated stdout is a must
	}
}

func ShellCompleteFlags(cmd *cli.Command) {
	given := cmd.FlagNames()
flags:
	for _, f := range cmd.VisibleFlags() {
		toAdd := make([]string, 0, len(f.Names()))
		for _, fn := range f.Names() {
			// Exclude all aliases of a flag if any of them is already given
			if slices.Contains(given, fn) {
				continue flags
			}
			// Do not bother with single letter flags.
			// If the user knows what they're for, they can just write them (hit the letter instead of tab),
			// no need to clutter the output with them.
			if len(fn) != 1 {
				toAdd = append(toAdd, fn)
			}
		}
		for _, fn := range toAdd {
			fmt.Println("--" + fn) //nolint:forbidigo // undecorated stdout is a must
		}
	}
}
