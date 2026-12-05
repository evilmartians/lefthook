package command

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"charm.land/lipgloss/v2"
	"charm.land/lipgloss/v2/table"

	"github.com/evilmartians/lefthook/v2/internal/config"
	"github.com/evilmartians/lefthook/v2/internal/git"
	"github.com/evilmartians/lefthook/v2/internal/logger"
	"github.com/evilmartians/lefthook/v2/internal/run"
	"github.com/evilmartians/lefthook/v2/internal/run/controller/utils"
	"github.com/evilmartians/lefthook/v2/internal/run/result"
	"github.com/evilmartians/lefthook/v2/internal/telemetry"
	"github.com/evilmartians/lefthook/v2/internal/version"
)

const (
	envEnabled       = "LEFTHOOK"                 // "0", "false"
	envOutput        = "LEFTHOOK_OUTPUT"          // "meta,success,failure,summary,skips,execution,execution_out,execution_info"
	envNoAutoInstall = "LEFTHOOK_NO_AUTO_INSTALL" // "1", "true"; "0", "false" keep auto-install
)

var errPipedAndParallelSet = errors.New("conflicting options 'piped' and 'parallel' are set to 'true', remove one of this option from hook group")

type RunArgs struct {
	NoTTY             bool
	AllFiles          bool
	FilesFromStdin    bool
	Force             bool
	NoAutoInstall     bool
	NoStageFixed      bool
	SkipLFS           bool
	Verbose           bool
	FailOnChanges     *bool
	FailOnChangesDiff *bool
	Hook              string
	Exclude           []string
	Files             []string
	RunOnlyCommands   []string
	RunOnlyJobs       []string
	RunOnlyTags       []string
	GitArgs           []string
}

func (l *Lefthook) Run(ctx context.Context, args RunArgs) error {
	if os.Getenv(envEnabled) == "0" || os.Getenv(envEnabled) == "false" {
		return nil
	}

	waitCacheWarmUp := l.repo.Cache.WarmUp()
	defer waitCacheWarmUp()

	if args.Verbose {
		l.logger.SetLevel(logger.LevelDebug)
	}

	// Load config
	cfg, err := l.LoadConfig()
	if err != nil {
		var errNotFound config.ConfigNotFoundError
		if ok := errors.As(err, &errNotFound); ok {
			l.logger.Warn(err.Error())
			return nil
		}
		return err
	}

	if err = checkVersion(cfg.MinVersion); err != nil {
		return err
	}

	// Suppress prepare-commit-msg output if the hook doesn't exist in config.
	// prepare-commit-msg hook is used for seamless synchronization of hooks with config.
	// See: internal/lefthook/install.go
	_, ok := cfg.Hooks[args.Hook]
	isGhostHook := args.Hook == config.GhostHookName && !ok && !args.Verbose
	if isGhostHook {
		l.logger.SetLevel(logger.LevelWarn)
	}

	enableLogTags := os.Getenv(envOutput)
	output := cfg.Output
	if enableLogTags != "" {
		output = enableLogTags
		if enableLogTags == "false" {
			output = false
		}
	}

	exLogger := l.logger.NewExecutionLogger(output)

	if exLogger.Enabled(logger.LogMeta) {
		exLogger.LogMeta(args.Hook)
	}

	if !args.NoAutoInstall && !cfg.NoAutoInstall && !isEnvEnabled(envNoAutoInstall) {
		// This line controls updating the git hook if config has changed
		var newCfg *config.Config
		newCfg, err = l.syncHooks(cfg, !isGhostHook)
		if err != nil {
			l.logger.Warnf(
				"⚠️  There was a problem with synchronizing git hooks. Run 'lefthook install' manually.\n   Error: %s", err,
			)
		} else {
			cfg = newCfg
		}
	}

	hook, err := l.resolveHook(cfg, args.Hook)
	if err != nil {
		return err
	}
	if hook == nil {
		return nil
	}

	files, err := getFiles(l.repo, args)
	if err != nil {
		return err
	}
	args.Files = files

	sourceDirs := getSourceDirs(l.repo, cfg)

	failOnChanges, err := shouldFailOnChanges(args.FailOnChanges, hook.FailOnChanges)
	if err != nil {
		return err
	}
	failOnChangesDiff := shouldFailOnChangesDiff(args.FailOnChangesDiff, hook.FailOnChangesDiff)

	// Convert Commands and Scripts into Jobs
	hook.Jobs = append(hook.Jobs, config.CommandsToJobs(hook.Commands)...)
	hook.Commands = nil
	hook.Jobs = append(hook.Jobs, config.ScriptsToJobs(hook.Scripts)...)
	hook.Scripts = nil
	args.RunOnlyJobs = append(args.RunOnlyJobs, args.RunOnlyCommands...)

	waitCacheWarmUp()

	recorder := l.newRecorder(ctx, cfg)
	defer l.shutdownRecorder(ctx, recorder)

	return l.runHook(ctx, hook, l.repo, exLogger, recorder, run.Options{
		DisableTTY:        cfg.NoTTY || args.NoTTY,
		SkipLFS:           cfg.SkipLFS || args.SkipLFS,
		Templates:         cfg.Templates,
		GlobMatcher:       cfg.GlobMatcher,
		GitArgs:           args.GitArgs,
		ExcludeFiles:      args.Exclude,
		Files:             args.Files,
		Force:             args.Force,
		NoStageFixed:      args.NoStageFixed,
		RunOnlyJobs:       args.RunOnlyJobs,
		RunOnlyTags:       args.RunOnlyTags,
		SourceDirs:        sourceDirs,
		FailOnChanges:     failOnChanges,
		FailOnChangesDiff: failOnChangesDiff,
	})
}

func (l *Lefthook) resolveHook(cfg *config.Config, hookName string) (*config.Hook, error) {
	hook, ok := cfg.Hooks[hookName]
	if !ok {
		if config.KnownHook(hookName) {
			l.logger.Debugf("[lefthook] skip: Hook %s doesn't exist in the config", hookName)
			return nil, nil
		}
		return nil, fmt.Errorf("hook %s doesn't exist in the config", hookName)
	}

	if hook.Parallel && hook.Piped {
		return nil, errPipedAndParallelSet
	}

	return hook, nil
}

func getFiles(repo *git.Repo, args RunArgs) ([]string, error) {
	if args.FilesFromStdin {
		paths, err := io.ReadAll(os.Stdin)
		if err != nil {
			return nil, fmt.Errorf("failed to read the files from standard input: %w", err)
		}
		return append(args.Files, parseFilesFromString(string(paths))...), nil
	} else if args.AllFiles {
		files, err := repo.AllFiles()
		if err != nil {
			return nil, fmt.Errorf("failed to get all files: %w", err)
		}
		return append(args.Files, files...), nil
	}

	return args.Files, nil
}

func getSourceDirs(repo *git.Repo, cfg *config.Config) []string {
	sourceDirs := []string{
		filepath.Join(repo.Paths.Root, cfg.SourceDir),
		filepath.Join(repo.Paths.Root, cfg.SourceDirLocal),

		// Additional source dirs to support .config/
		filepath.Join(repo.Paths.Root, ".config", "lefthook"),
		filepath.Join(repo.Paths.Root, ".config", "lefthook-local"),
	}

	for _, remote := range cfg.Remotes {
		if remote.Configured() {
			// Append only source_dir, because source_dir_local doesn't make sense
			sourceDirs = append(
				sourceDirs,
				filepath.Join(
					repo.RemoteFolder(remote.GitURL, remote.Ref),
					cfg.SourceDir,
				),
			)
		}
	}

	return sourceDirs
}

func shouldFailOnChanges(fromArg *bool, fromHook string) (bool, error) {
	if fromArg != nil {
		return *fromArg, nil
	}

	switch fromHook {
	case "never", "false", "0", "":
		return false, nil
	case "always", "true", "1":
		return true, nil
	case "ci":
		_, ok := os.LookupEnv("CI")
		return ok, nil
	case "non-ci":
		_, ok := os.LookupEnv("CI")
		return !ok, nil
	default:
		return false, fmt.Errorf("invalid value for fail_on_changes: %s", fromHook)
	}
}

func shouldFailOnChangesDiff(fromArg *bool, fromHook *bool) bool {
	if fromArg != nil {
		return *fromArg
	}
	if fromHook != nil {
		return *fromHook
	}

	_, ok := os.LookupEnv("CI")
	return ok
}

func (l *Lefthook) runHook(
	ctx context.Context,
	hook *config.Hook,
	repo *git.Repo,
	exLogger *logger.ExecutionLogger,
	recorder *telemetry.Recorder,
	opts run.Options,
) error {
	ctx, stop := signal.NotifyContext(ctx, interruptSignals(signal.Ignored(syscall.SIGHUP))...)
	defer stop()

	startTime := time.Now()
	results, err := run.Run(ctx, hook, repo, exLogger, opts)
	duration := time.Since(startTime)
	recorder.RecordHook(hook.Name, duration, hookOutcome(ctx.Err() != nil, err, results), metricResults(hook.Jobs, results))

	if err != nil {
		if _, ok := errors.AsType[*run.FailOnChangesError](err); ok {
			return err
		}
		return fmt.Errorf("failed to run the hook: %w", err)
	}

	if ctx.Err() != nil {
		return errors.New("Interrupted")
	}

	l.logSummary(exLogger, duration, results)
	logResults(exLogger, results)

	if hasFailedResults(results) {
		return errors.New("") // No error should be printed
	}

	return nil
}

// newRecorder never fails the run: telemetry problems only reach the debug log.
func (l *Lefthook) newRecorder(ctx context.Context, cfg *config.Config) *telemetry.Recorder {
	recorder, err := telemetry.NewRecorder(ctx, telemetry.Options{
		Enabled:        telemetry.MetricsEnabled(cfg.Telemetry != nil && cfg.Telemetry.Metrics),
		ServiceVersion: version.Version(false),
		Logger:         l.logger,
	})
	if err != nil {
		l.logger.Debugf("[lefthook] telemetry: %s", err)
	}

	return recorder
}

func (l *Lefthook) shutdownRecorder(ctx context.Context, recorder *telemetry.Recorder) {
	if err := recorder.Shutdown(ctx); err != nil {
		l.logger.Debugf("[lefthook] telemetry: %s", err)
	}
}

// metricResults renames the results of unnamed jobs, which lefthook names
// after their run command, to "[<index>]": commands can hold secrets and
// change often, so they must not become metric attributes.
func metricResults(jobs []*config.Job, results []result.Result) []result.Result {
	commandIDs := make(map[string]string)
	groupJobs := make(map[string][]*config.Job)
	for i, job := range jobs {
		id := strconv.Itoa(i)
		switch {
		case job.Group != nil:
			groupJobs[utils.FirstNonBlank(job.Name, "group ("+id+")")] = job.Group.Jobs
		case job.Name == "" && job.Run != "":
			commandIDs[job.Run] = "[" + id + "]"
		}
	}

	renamed := make([]result.Result, len(results))
	for i, res := range results {
		if sub, ok := groupJobs[res.Name]; ok && len(res.Sub) > 0 {
			res.Sub = metricResults(sub, res.Sub)
		} else if id, ok := commandIDs[res.Name]; ok {
			res.Name = id
		}
		renamed[i] = res
	}

	return renamed
}

// hookOutcome treats a hook in which no job ran as skipped, so hooks that
// skip themselves (e.g. during a rebase) don't skew the duration histogram.
func hookOutcome(interrupted bool, runErr error, results []result.Result) telemetry.Outcome {
	if interrupted {
		return telemetry.OutcomeInterrupted
	}
	if runErr != nil {
		return telemetry.OutcomeFailure
	}

	outcome := telemetry.OutcomeSkip
	for _, res := range results {
		if res.Failed() {
			return telemetry.OutcomeFailure
		}
		if res.Successful() {
			outcome = telemetry.OutcomeSuccess
		}
	}

	return outcome
}

// interruptSignals returns the signals that cancel a running hook, so jobs get
// stopped and hidden unstaged changes get restored. SIGHUP is skipped when it
// is ignored (e.g. under nohup) because subscribing to it would unignore it.
func interruptSignals(hupIgnored bool) []os.Signal {
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !hupIgnored {
		signals = append(signals, syscall.SIGHUP)
	}

	return signals
}

func (l *Lefthook) logSummary(
	exLogger *logger.ExecutionLogger,
	duration time.Duration,
	results []result.Result,
) {
	if !exLogger.Enabled(logger.LogSummary) {
		return
	}

	var (
		skipped int
		failed  int
		passed  int
	)

	for _, result := range results {
		switch {
		case result.Successful():
			passed += 1
		case result.Failed():
			failed += 1
		case result.Skipped():
			skipped += 1
		}
	}

	var summary strings.Builder

	if failed > 0 {
		summary.WriteString(
			l.logger.Paint(logger.ColorRed, fmt.Sprintf("%s %d failed", logger.FailureSign, failed)),
		)
	}

	if passed > 0 {
		if summary.Len() > 0 {
			summary.WriteString(" · ")
		} else {
			summary.WriteString(l.logger.Paint(logger.ColorGreen, logger.SuccessSign+" "))
		}
		summary.WriteString(
			l.logger.Paint(logger.ColorGreen, fmt.Sprintf("%d passed", passed)),
		)
	}

	if skipped > 0 {
		if summary.Len() > 0 {
			summary.WriteString(" · ")
		} else {
			summary.WriteString(l.logger.Paint(logger.ColorGray, logger.SkipSign+" "))
		}
		summary.WriteString(
			l.logger.Paint(logger.ColorGray, fmt.Sprintf("%d skipped", skipped)),
		)
	}

	if duration > 0 {
		if summary.Len() > 0 {
			summary.WriteString(" · ")
			summary.WriteString(l.logger.Paint(logger.ColorGray, logger.PrintableDuration(duration)))
		} else {
			summary.WriteString(l.logger.Paint(logger.ColorGray, "no hooks"))
		}
	}

	if summary.Len() > 0 {
		if len(results) > 0 && exLogger.Enabled(logger.LogExecution) {
			exLogger.LogSeparator()
		}

		exLogger.Print(summary.String())
	}
}

func hasFailedResults(results []result.Result) bool {
	for _, result := range results {
		if result.Failed() {
			return true
		}
	}

	return false
}

func logResults(exLogger *logger.ExecutionLogger, results []result.Result) {
	t := table.New().
		Border(lipgloss.HiddenBorder()).
		BorderTop(false).
		BorderBottom(false).
		BorderLeft(false).
		BorderRight(false)

	appendResults(0, t, exLogger, results)
	if t.GetData().Rows() > 0 {
		exLogger.Print(t)
	}
}

func appendResults(indent int, t *table.Table, exLogger *logger.ExecutionLogger, results []result.Result) {
	if exLogger.Enabled(logger.LogSkips) {
		for _, result := range results {
			if !result.Skipped() {
				continue
			}

			exLogger.AddResult(
				t,
				indent,
				exLogger.Paint(logger.ColorGray, logger.SkipSign),
				exLogger.Paint(logger.ColorGray, result.Name),
				result.Duration,
				exLogger.Paint(logger.ColorYellow, result.Text()),
			)

			if len(result.Sub) > 0 {
				appendResults(indent+1, t, exLogger, result.Sub)
			}
		}
	}
	if exLogger.Enabled(logger.LogSuccess) {
		for _, result := range results {
			if !result.Successful() {
				continue
			}

			exLogger.AddResult(
				t,
				indent,
				exLogger.Paint(logger.ColorGreen, logger.SuccessSign),
				exLogger.Paint(logger.ColorGreen, result.Name),
				result.Duration,
				"",
			)

			if len(result.Sub) > 0 {
				appendResults(indent+1, t, exLogger, result.Sub)
			}
		}
	}

	if exLogger.Enabled(logger.LogFailure) {
		for _, result := range results {
			if !result.Failed() {
				continue
			}

			exLogger.AddResult(
				t,
				indent,
				exLogger.Paint(logger.ColorRed, logger.FailureSign),
				exLogger.Paint(logger.ColorRed, result.Name),
				result.Duration,
				exLogger.Paint(logger.ColorRed, result.Text()),
			)

			if len(result.Sub) > 0 {
				appendResults(indent+1, t, exLogger, result.Sub)
			}
		}
	}
}

// parseFilesFromString splits NUL-separated paths. A trailing NUL, as written by git -z, is ignored.
func parseFilesFromString(paths string) []string {
	return strings.Split(strings.TrimSuffix(paths, "\x00"), "\x00")
}

func checkVersion(minVersion string) error {
	if len(minVersion) == 0 {
		return nil
	}

	if err := version.Check(minVersion, version.Version(false)); err != nil {
		if errors.Is(err, version.ErrInvalidVersion) {
			return errors.New("format of 'min_version' setting is incorrect")
		}

		execPath, oserr := os.Executable()
		if oserr != nil {
			execPath = "<unknown>"
		}

		return fmt.Errorf("required lefthook version (%s) is higher than current (%s) at %s", minVersion, version.Version(false), execPath)
	}

	return nil
}
