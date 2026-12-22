package config

import (
	"fmt"
	"image/color"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/knadh/koanf/maps"
	"github.com/knadh/koanf/parsers/json"
	"github.com/knadh/koanf/parsers/toml/v2"
	"github.com/knadh/koanf/parsers/yaml"
	kfs "github.com/knadh/koanf/providers/fs"
	"github.com/knadh/koanf/v2"
	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/git"
	"github.com/evilmartians/lefthook/v2/internal/logger"
)

const (
	DefaultConfigName     = "lefthook.yml"
	DefaultSourceDir      = ".lefthook"
	DefaultSourceDirLocal = ".lefthook-local"
)

var (
	hookKeyRegexp    = regexp.MustCompile(`^(?P<hookName>[^.]+)\.(?:scripts|commands|jobs)`)
	LocalConfigNames = []string{"lefthook-local", ".lefthook-local", filepath.Join(".config", "lefthook-local")}
	MainConfigNames  = []string{"lefthook", ".lefthook", filepath.Join(".config", "lefthook")}
	Extensions       = []string{
		".yml",
		".yaml",
		".json",
		".jsonc",
		".toml",
	}
	parsers = map[string]koanf.Parser{
		".yml":   yaml.Parser(),
		".yaml":  yaml.Parser(),
		".json":  json.Parser(),
		".jsonc": jsoncParser(),
		".toml":  toml.Parser(),
	}

	mergeJobsOption = koanf.WithMergeFunc(mergeHooks)
)

// ConfigNotFoundError.
type ConfigNotFoundError struct {
	message string
}

func (err ConfigNotFoundError) Error() string {
	return err.message
}

type Loader struct {
	repo   *git.Repo
	logger *logger.Logger
}

func NewLoader(repo *git.Repo, logger *logger.Logger) *Loader {
	return &Loader{
		repo:   repo,
		logger: logger,
	}
}

// loadConfig loads the config at the given path.
func (l *Loader) loadConfig(k *koanf.Koanf, path string) error {
	extension := filepath.Ext(path)
	l.logger.Debug("loading config: ", path)
	if err := k.Load(kfs.Provider(newIOFS(l.repo.Fs), path), parsers[extension], mergeJobsOption); err != nil {
		return err
	}

	return nil
}

// findFirst returns the first existing config from given names and supported extensions.
func findFirst(filesystem afero.Fs, root string, names []string) (string, bool) {
	for _, extension := range Extensions {
		for _, name := range names {
			configPath := filepath.Join(root, name+extension)
			if ok, _ := afero.Exists(filesystem, configPath); ok {
				return configPath, true
			}
		}
	}

	return "", false
}

// FindPrimary returns the primary config path:
// - LEFTHOOK_CONFIG env value if specified
// - main config (e.g. lefthook.yml)
// - local config (e.g. lefthook-local.yml) if main is missing.
func FindPrimary(filesystem afero.Fs, root string) (string, error) {
	if override := os.Getenv("LEFTHOOK_CONFIG"); len(override) != 0 {
		if !filepath.IsAbs(override) {
			override = filepath.Join(root, override)
		}
		if ok, _ := afero.Exists(filesystem, override); !ok {
			return "", ConfigNotFoundError{fmt.Sprintf("Config file \"%s\" not found!", override)}
		}

		return override, nil
	}

	for _, names := range [][]string{MainConfigNames, LocalConfigNames} {
		if path, ok := findFirst(filesystem, root, names); ok {
			return path, nil
		}
	}

	return "", ConfigNotFoundError{fmt.Sprintf("No config files with names %q have been found in \"%s\"", MainConfigNames, root)}
}

func (l *Loader) loadMain(root string) (*koanf.Koanf, error) {
	path, err := FindPrimary(l.repo.Fs, root)
	if err != nil {
		return nil, err
	}

	main := koanf.New(".")
	if err := l.loadConfig(main, path); err != nil {
		return nil, err
	}

	return main, nil
}

// findSecondaryLocal returns the path of the optional local config (e.g. lefthook-local.yml)
// to load over the main one. It is empty when there is no local config or when the local
// config is the primary one, which is already loaded as main.
func (l *Loader) findSecondaryLocal() (string, error) {
	localPath, ok := findFirst(l.repo.Fs, l.repo.Paths.Root, LocalConfigNames)
	if !ok {
		return "", nil
	}

	primaryPath, err := FindPrimary(l.repo.Fs, l.repo.Paths.Root)
	if err != nil {
		return "", err
	}
	if localPath == primaryPath {
		return "", nil
	}

	return localPath, nil
}

func (l *Loader) LoadSecondary(main *koanf.Koanf) (*koanf.Koanf, error) {
	var remotes []*Remote
	if err := main.Unmarshal("remotes", &remotes); err != nil {
		return nil, err
	}
	return l.loadSecondary(main, remotes)
}

func (l *Loader) loadSecondary(main *koanf.Koanf, remotes []*Remote) (*koanf.Koanf, error) {
	extends := main.Strings("extends")
	secondary := koanf.New(".")

	// Load main `extends`
	if err := extend(secondary, l.repo.Fs, l.repo.Paths.Root, extends); err != nil {
		return nil, err
	}

	// Some extends required the other extends and changed the list
	// We don't want to load those extends again, so unsetting them.
	if !slices.Equal(secondary.Strings("extends"), extends) {
		secondary.Delete("extends")
	}

	// Load main `remotes`
	if err := l.loadRemotes(secondary, remotes); err != nil {
		return nil, err
	}

	// Don't allow to set `lefthook` field from a remote config
	secondary.Delete("lefthook")

	// Load optional local config (e.g. lefthook-local.yml)
	localPath, err := l.findSecondaryLocal()
	if err != nil {
		return nil, err
	}
	if localPath == "" {
		return secondary, nil
	}

	if err = l.loadConfig(secondary, localPath); err != nil {
		return nil, err
	}

	// Load local `extends`
	localExtends := secondary.Strings("extends")
	if !slices.Equal(extends, localExtends) {
		if err = extend(secondary, l.repo.Fs, l.repo.Paths.Root, localExtends); err != nil {
			return nil, err
		}
	}

	return secondary, nil
}

func (l *Loader) LoadKoanf() (*koanf.Koanf, *koanf.Koanf, error) {
	// Load the primary config
	main, err := l.loadMain(l.repo.Paths.Root)
	if err != nil {
		return nil, nil, err
	}

	// Load secondary extends, remotes and lefthook-local.yml
	secondary, err := l.LoadSecondary(main)
	if err != nil {
		return nil, nil, err
	}

	return main, secondary, nil
}

// Reload loads configs again using the resolved remote refs.
func (l *Loader) Reload(remotes []*Remote) (*Config, error) {
	main, err := l.loadMain(l.repo.Paths.Root)
	if err != nil {
		return nil, err
	}
	secondary, err := l.loadSecondary(main, remotes)
	if err != nil {
		return nil, err
	}
	cfg, err := l.Unmarshal(main, secondary)
	if err != nil {
		return nil, err
	}
	cfg.Remotes = remotes
	return cfg, nil
}

// Load loads configs from the given directory with extensions.
func (l *Loader) Load() (*Config, error) {
	main, secondary, err := l.LoadKoanf()
	if err != nil {
		return nil, err
	}

	return l.Unmarshal(main, secondary)
}

func (l *Loader) Unmarshal(main *koanf.Koanf, secondary *koanf.Koanf) (*Config, error) {
	var config Config

	config.SourceDir = DefaultSourceDir
	config.SourceDirLocal = DefaultSourceDirLocal

	if err := unmarshalConfigs(main, secondary, &config); err != nil {
		return nil, err
	}

	switch colors := config.Colors.(type) {
	case string:
		switch colors {
		case "on":
			l.logger.EnableColors()
		case "off":
			l.logger.DisableColors()
		}
	case bool:
		if colors {
			l.logger.EnableColors()
		} else {
			l.logger.DisableColors()
		}
	case map[string]any:
		newColors := make(map[logger.Color]color.Color)

		for name, code := range colors {
			var colorCode string
			switch cCode := code.(type) {
			case int:
				colorCode = strconv.Itoa(cCode)
			case string:
				colorCode = cCode
			default:
				continue
			}

			switch name {
			case "cyan":
				newColors[logger.ColorCyan] = lipgloss.Color(colorCode)
			case "gray":
				newColors[logger.ColorGray] = lipgloss.Color(colorCode)
			case "green":
				newColors[logger.ColorGreen] = lipgloss.Color(colorCode)
			case "red":
				newColors[logger.ColorRed] = lipgloss.Color(colorCode)
			case "yellow":
				newColors[logger.ColorYellow] = lipgloss.Color(colorCode)
			}
		}
		l.logger.SetColors(newColors)
	}

	return &config, nil
}

// loadRemotes merges remote configs to the current one.
func (l *Loader) loadRemotes(k *koanf.Koanf, remotes []*Remote) error {
	for _, remote := range remotes {
		if !remote.Configured() {
			continue
		}

		if len(remote.Configs) == 0 {
			remote.Configs = append(remote.Configs, DefaultConfigName)
		}

		for _, config := range remote.Configs {
			remotePath := l.repo.RemoteFolder(remote.GitURL, remote.Ref)
			configFile := config
			configPath := filepath.Join(remotePath, configFile)

			l.logger.Debugf("Merging remote config: %s: %s", remote.GitURL, configPath)

			if ok, err := afero.Exists(l.repo.Fs, configPath); !ok || err != nil {
				continue
			}

			parser, ok := parsers[filepath.Ext(configPath)]
			if !ok {
				return fmt.Errorf("can't parse config '%[1]s', file has unsupported or no extension\nhint: rename %[1]s to %[1]s.yml", configPath)
			}

			if err := k.Load(kfs.Provider(newIOFS(l.repo.Fs), configPath), parser, mergeJobsOption); err != nil {
				return err
			}

			extends := k.Strings("extends")
			if err := extend(k, l.repo.Fs, filepath.Dir(configPath), extends); err != nil {
				return err
			}
		}

		// Reset extends to omit issues when extending with remote extends.
		if err := k.Set("extends", []string(nil)); err != nil {
			return err
		}
	}

	return nil
}

// extend merges all files listed in 'extends' option into the config.
func extend(k *koanf.Koanf, filesystem afero.Fs, root string, extends []string) error {
	return extendRecursive(k, filesystem, root, extends, make(map[string]struct{}))
}

// extendRecursive merges extends.
// If extends contain other extends they get merged too.
func extendRecursive(k *koanf.Koanf, filesystem afero.Fs, root string, extends []string, visited map[string]struct{}) error {
	for _, pathOrGlob := range extends {
		if !filepath.IsAbs(pathOrGlob) {
			pathOrGlob = filepath.Join(root, pathOrGlob)
		}

		paths, err := afero.Glob(filesystem, pathOrGlob)
		if err != nil {
			return fmt.Errorf("bad glob syntax for '%s': %w", pathOrGlob, err)
		}

		for _, path := range paths {
			if _, contains := visited[path]; contains {
				return fmt.Errorf("possible recursion in extends: path %s is specified multiple times", path)
			}
			visited[path] = struct{}{}

			extent := koanf.New(".")
			parser, ok := parsers[filepath.Ext(path)]
			if !ok {
				return fmt.Errorf("can't parse config '%[1]s', file has unsupported or no extension\nhint: rename %[1]s to %[1]s.yml", path)
			}
			if err := extent.Load(kfs.Provider(newIOFS(filesystem), path), parser, mergeJobsOption); err != nil {
				return err
			}

			if err := extendRecursive(extent, filesystem, root, extent.Strings("extends"), visited); err != nil {
				return err
			}

			if err := k.Load(koanfProvider{extent}, nil, mergeJobsOption); err != nil {
				return err
			}
		}
	}

	return nil
}

func unmarshalConfigs(main, secondary *koanf.Koanf, c *Config) error {
	c.Hooks = make(map[string]*Hook)

	for hookName := range AvailableHooks {
		if !main.Exists(hookName) && !secondary.Exists(hookName) {
			continue
		}

		if err := addHook(hookName, main, secondary, c); err != nil {
			return err
		}
	}

	// For extra non-git hooks.
	// Notice that with append we're allowing extra hooks to be added in local config
	for _, maybeHook := range append(main.Keys(), secondary.Keys()...) {
		matches := hookKeyRegexp.FindStringSubmatch(maybeHook)
		if matches == nil {
			continue
		}
		hookName := matches[hookKeyRegexp.SubexpIndex("hookName")]
		if _, ok := c.Hooks[hookName]; ok {
			continue
		}

		if err := addHook(hookName, main, secondary, c); err != nil {
			return err
		}
	}

	// Merge config and unmarshal it
	if err := main.Merge(secondary); err != nil {
		return err
	}

	if err := main.Unmarshal("", c); err != nil {
		return err
	}

	return nil
}

func addHook(name string, main, secondary *koanf.Koanf, c *Config) error {
	mainHook := main.Cut(name)
	overrideHook := secondary.Cut(name)

	// Special merge func to support merging {cmd} templates
	options := koanf.WithMergeFunc(func(src, dest map[string]any) error {
		var destCommands map[string]string

		switch commands := dest["commands"].(type) {
		case map[string]any:
			destCommands = make(map[string]string, len(commands))
			for cmdName, command := range commands {
				switch cmd := command.(type) {
				case map[string]any:
					switch run := cmd["run"].(type) {
					case string:
						destCommands[cmdName] = run
					default:
					}
				default:
				}
			}
		default:
		}

		destJobs := anySlice(dest, "jobs")
		srcJobs := anySlice(src, "jobs")
		destSetup := anySlice(dest, "setup")
		srcSetup := anySlice(src, "setup")

		destJobs = mergeJobsSlice(srcJobs, destJobs)
		destSetup = slices.Concat(srcSetup, destSetup)

		maps.Merge(src, dest)

		if len(destCommands) > 0 {
			switch commands := dest["commands"].(type) {
			case map[string]any:
				for cmdName, command := range commands {
					switch cmd := command.(type) {
					case map[string]any:
						switch run := cmd["run"].(type) {
						case string:
							newRun := strings.ReplaceAll(run, CMD, destCommands[cmdName])
							command.(map[string]any)["run"] = newRun
						default:
						}
					default:
					}
				}
			default:
			}
		}

		if len(destJobs) > 0 {
			dest["jobs"] = destJobs
		}
		if len(destSetup) > 0 {
			dest["setup"] = destSetup
		}

		return nil
	})

	if err := mainHook.Load(koanfProvider{overrideHook}, nil, options); err != nil {
		return err
	}
	var hook Hook
	if err := mainHook.Unmarshal("", &hook); err != nil {
		return err
	}
	// Assign custom hook name
	hook.Name = name

	if tags := os.Getenv("LEFTHOOK_EXCLUDE"); tags != "" {
		hook.ExcludeTags = append(hook.ExcludeTags, strings.Split(tags, ",")...)
	}

	c.Hooks[name] = &hook
	return nil
}

// Rewritten from afero.NewIOFS to support opening paths starting with '/'.

type iofs struct {
	fs afero.Fs
}

func newIOFS(filesystem afero.Fs) iofs {
	return iofs{filesystem}
}

func (iofs iofs) Open(name string) (fs.File, error) {
	file, err := iofs.fs.Open(name)
	if err != nil {
		return nil, fmt.Errorf("open failed: %s: %w", name, err)
	}

	return file, nil
}

type koanfProvider struct {
	k *koanf.Koanf
}

func (k koanfProvider) Read() (map[string]any, error) {
	return k.k.Raw(), nil
}

func (k koanfProvider) ReadBytes() ([]byte, error) {
	panic("not implemented")
}

// mergeHooks merges `jobs` and `setup` settings.
//
// `jobs` settings get overwritten by name or get appended to the end.
// `setup` always get prepended.
// `{cmd}` in `commands` is replaced with the command being overwritten.
func mergeHooks(src, dest map[string]any) error {
	replaceCommandsCMD(src, dest)

	srcJobs := extractHookSlices(src, "jobs")
	destJobs := extractHookSlices(dest, "jobs")
	srcSetup := extractHookSlices(src, "setup")
	destSetup := extractHookSlices(dest, "setup")

	if (len(srcJobs) == 0 || len(destJobs) == 0) && (len(srcSetup) == 0 || len(destSetup) == 0) {
		maps.Merge(src, dest)
		return nil
	}

	for hook, newJobs := range srcJobs {
		oldJobs, ok := destJobs[hook]
		if !ok {
			destJobs[hook] = newJobs
			continue
		}

		destJobs[hook] = mergeJobsSlice(newJobs, oldJobs)
	}

	for hook, newSetup := range srcSetup {
		oldSetup, ok := destSetup[hook]
		if !ok {
			destSetup[hook] = newSetup
			continue
		}

		destSetup[hook] = slices.Concat(oldSetup, newSetup)
	}

	maps.Merge(src, dest)

	for name, maybeHook := range dest {
		if jobs, ok := destJobs[name]; ok {
			switch hook := maybeHook.(type) {
			case map[string]any:
				hook["jobs"] = jobs
			default:
			}
		}
	}

	for name, maybeHook := range dest {
		if setup, ok := destSetup[name]; ok {
			switch hook := maybeHook.(type) {
			case map[string]any:
				hook["setup"] = setup
			default:
			}
		}
	}

	return nil
}

// replaceCommandsCMD replaces {cmd} in the `run` of src commands with the `run` of
// the dest command of the same name, so the original command is not lost when src overwrites dest.
func replaceCommandsCMD(src, dest map[string]any) {
	for hookName, maybeSrcHook := range src {
		srcHook, ok := maybeSrcHook.(map[string]any)
		if !ok {
			continue
		}
		destHook, ok := dest[hookName].(map[string]any)
		if !ok {
			continue
		}
		srcCommands, ok := srcHook["commands"].(map[string]any)
		if !ok {
			continue
		}
		destCommands, ok := destHook["commands"].(map[string]any)
		if !ok {
			continue
		}

		for cmdName, maybeSrcCommand := range srcCommands {
			srcCommand, ok := maybeSrcCommand.(map[string]any)
			if !ok {
				continue
			}
			destCommand, ok := destCommands[cmdName].(map[string]any)
			if !ok {
				continue
			}
			srcRun, ok := srcCommand["run"].(string)
			if !ok {
				continue
			}
			destRun, ok := destCommand["run"].(string)
			if !ok {
				continue
			}

			srcCommand["run"] = strings.ReplaceAll(srcRun, CMD, destRun)
		}
	}
}

// anySlice extracts a []any value from a string-keyed map, returning nil if absent or wrong type.
func anySlice(m map[string]any, key string) []any {
	v, _ := m[key].([]any)
	return v
}

// extractHookSlices builds a name→[]any map from a hooks map for the given field key.
func extractHookSlices(hooks map[string]any, key string) map[string][]any {
	result := make(map[string][]any)
	for name, maybeHook := range hooks {
		if hook, ok := maybeHook.(map[string]any); ok {
			if v, ok := hook[key].([]any); ok {
				result[name] = v
			}
		}
	}
	return result
}

func mergeJobsSlice(src, dest []any) []any {
	mergeable := make(map[string]map[string]any)
	result := make([]any, 0, len(dest))

	// Pass 1: index dest jobs by name and preserve order.
	for _, maybeJob := range dest {
		switch destJob := maybeJob.(type) {
		case map[string]any:
			switch name := destJob["name"].(type) {
			case string:
				mergeable[name] = destJob
			default:
			}

			result = append(result, maybeJob)
		default:
		}
	}

	// Pass 2: merge src jobs into dest by name, or append unnamed ones.
	for _, maybeJob := range src {
		switch srcJob := maybeJob.(type) {
		case map[string]any:
			switch name := srcJob["name"].(type) {
			case string:
				destJob, ok := mergeable[name]
				if ok {
					var srcSubJobs []any
					var destSubJobs []any

					switch srcGroup := srcJob["group"].(type) {
					case map[string]any:
						switch subJobs := srcGroup["jobs"].(type) {
						case []any:
							srcSubJobs = subJobs
						default:
						}
					default:
					}
					switch destGroup := destJob["group"].(type) {
					case map[string]any:
						switch subJobs := destGroup["jobs"].(type) {
						case []any:
							destSubJobs = subJobs
						default:
						}
					default:
					}

					if len(destSubJobs) != 0 && len(srcSubJobs) != 0 {
						destSubJobs = mergeJobsSlice(srcSubJobs, destSubJobs)
					}

					// Replace possible {cmd} before merging the jobs
					switch srcRun := srcJob["run"].(type) {
					case string:
						switch destRun := destJob["run"].(type) {
						case string:
							newRun := strings.ReplaceAll(srcRun, CMD, destRun)
							srcJob["run"] = newRun
						default:
						}
					default:
					}

					maps.Merge(srcJob, destJob)

					if len(destSubJobs) != 0 {
						switch destGroup := destJob["group"].(type) {
						case map[string]any:
							switch destGroup["jobs"].(type) {
							case []any:
								destGroup["jobs"] = destSubJobs
							default:
							}
						default:
						}
					}
					continue
				}
			default:
			}

			result = append(result, maybeJob)
		default:
		}
	}

	return result
}
