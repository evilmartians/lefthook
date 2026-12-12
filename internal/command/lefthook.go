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

// lstat checks whether path exists without following a trailing symlink.
func (l *Lefthook) lstat(path string) (os.FileInfo, bool, error) {
	var (
		info os.FileInfo
		err  error
	)
	if lfs, ok := l.fs.(afero.Lstater); ok {
		info, _, err = lfs.LstatIfPossible(path)
	} else {
		info, err = l.fs.Stat(path)
	}
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return info, true, nil
}

// Removes the hook from hooks path, saving non-lefthook hooks with .old suffix.
func (l *Lefthook) cleanHook(hook string, force bool) error {
	hookPath := filepath.Join(l.repo.Paths.Hooks, hook)
	info, exists, err := l.lstat(hookPath)
	if err != nil {
		return err
	}
	if !exists {
		return nil
	}

	isSymlink := info.Mode()&os.ModeSymlink != 0

	// Just remove lefthook hook
	if !isSymlink && l.isLefthookFile(hookPath) {
		return l.fs.Remove(hookPath)
	}

	// Check if .old file already exists before renaming.
	_, exists, err = l.lstat(hookPath + oldHookPostfix)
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

	err = l.fs.Rename(hookPath, hookPath+oldHookPostfix)
	if err != nil {
		return err
	}

	l.logger.Info("renamed: ", hookPath, " → ", hookPath+".old")
	return nil
}

// Creates a hook file using hook template without following symlinks at the target path.
func (l *Lefthook) addHook(hook string, args templates.Args) error {
	hookPath := filepath.Join(l.repo.Paths.Hooks, hook)
	content := templates.Hook(hook, args)

	tmpFile, err := afero.TempFile(l.fs, l.repo.Paths.Hooks, "."+hook+".*")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()

	renamed := false
	defer func() {
		if !renamed {
			if rmErr := l.fs.Remove(tmpPath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
				l.logger.Warnf("Could not remove temporary hook file %s: %s", tmpPath, rmErr)
			}
		}
	}()

	_, writeErr := tmpFile.Write(content)
	if err = errors.Join(writeErr, tmpFile.Close()); err != nil {
		return err
	}
	if err = l.fs.Chmod(tmpPath, hookFileMode); err != nil {
		return err
	}
	if err = l.fs.Rename(tmpPath, hookPath); err != nil {
		return err
	}

	renamed = true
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
