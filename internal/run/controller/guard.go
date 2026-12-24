package controller

import (
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/evilmartians/lefthook/v2/internal/git"
	"github.com/evilmartians/lefthook/v2/internal/logger"
)

var errRestorationConflict = errors.New("conflict while merging unstaged changes")

type FailOnChangesError struct {
	changedFiles []string
}

func (e *FailOnChangesError) Error() string {
	return "files were modified by a hook, and fail_on_changes is enabled"
}

type guard struct {
	git          *git.Repo
	logger       *logger.ExecutionLogger
	filesToStage *stageFilesList

	stashUnstagedChanges bool
	failOnChanges        bool
	failOnChangesDiff    bool
}

func newGuard(
	repo *git.Repo,
	logger *logger.ExecutionLogger,
	filesToStage *stageFilesList,
	stashUnstagedChanges bool,
	failOnChanges bool,
	failOnChangesDiff bool,
) *guard {
	return &guard{
		git:                  repo,
		logger:               logger,
		stashUnstagedChanges: stashUnstagedChanges,
		filesToStage:         filesToStage,
		failOnChanges:        failOnChanges,
		failOnChangesDiff:    failOnChangesDiff,
	}
}

func (g *guard) wrap(fn func()) error {
	if !g.failOnChanges && !g.stashUnstagedChanges {
		fn()

		return nil
	}

	return g.withHiddenUnstagedChanges(
		func() error {
			return g.withFailOnChanges(fn)
		},
	)
}

// withHiddenUnstagedChanges hides unstaged changes, runs `fn()`, then restores them.
//
// If the changes can't be restored, the hook changes are reverted and you'll be
// prompted to stage your changes first — to avoid any risk of losing them.
func (g *guard) withHiddenUnstagedChanges(fn func() error) error {
	if !g.stashUnstagedChanges {
		return fn()
	}

	partiallyStagedFiles, err := g.git.PartiallyStagedFiles()
	if err != nil {
		g.logger.Warnf("Failed to find partially staged files: %s\n", err)
		return err
	}

	if len(partiallyStagedFiles) == 0 {
		resErr := fn()

		if err := g.git.AddFiles(g.filesToStage.Files()); err != nil {
			g.logger.Warn("Couldn't stage fixed files:", err)
			resErr = errors.Join(resErr, fmt.Errorf("couldn't stage fixed files: %w", err))
		}

		return resErr
	}

	g.logger.Debug("[lefthook] saving partially staged files")

	if err := g.git.SaveUnstagedChanges(partiallyStagedFiles); err != nil {
		g.logger.Warnf("Failed to save unstaged changes: %s\n", err)
		return err
	}

	logger.NewBuilder(g.logger).
		WithPrefix("[lefthook] ").
		WithLevel(logger.LevelDebug).
		WriteLines("hide partially staged files: ", partiallyStagedFiles).
		Log()

	if err := g.git.DiscardUnstagedChanges(partiallyStagedFiles); err != nil {
		g.logger.Warnf("Failed to hide unstaged files: %s", err)
		return err
	}

	wrappedErr := fn()

	failOnChangesErr, failedOnChanges := errors.AsType[*FailOnChangesError](wrappedErr)
	if failedOnChanges {
		// Revert only the partially staged files, so that the saved patch applies.
		// Other files may have unstaged changes of their own or be untracked.
		files := slices.DeleteFunc(failOnChangesErr.changedFiles, func(file string) bool {
			return !slices.Contains(partiallyStagedFiles, file)
		})
		if err := g.git.DiscardUnstagedChanges(files); err != nil {
			g.logger.Warnf("Failed to revert file changes: %s", err)
			return wrappedErr
		}
	}

	canRestore := g.git.CanRestoreUnstagedChanges()
	if !canRestore && failedOnChanges && !g.git.CanRestoreAllUnstagedChanges() {
		// The fallback below would discard the changes of other files and fail to restore them.
		g.logger.Warn(
			"Unable to restore previously hidden unstaged changes. " +
				"Restore them manually from the 'lefthook auto backup' stash: git stash list",
		)
		return wrappedErr
	}

	// Don't stage the hook changes when the hook fails because of them.
	var filesToStage []string
	if !failedOnChanges {
		filesToStage = g.filesToStage.Files()
	}

	restoreAllUnstagedChanges := false
	if canRestore {
		if err := g.git.AddFiles(filesToStage); err != nil {
			g.logger.Warn("Couldn't stage fixed files:", err)
			wrappedErr = errors.Join(wrappedErr, fmt.Errorf("couldn't stage fixed files: %w", err))
		}
	} else {
		if wrappedErr != nil {
			g.logger.Error("Error: ", wrappedErr)
		}
		wrappedErr = errRestorationConflict

		if err := g.git.DiscardAllUnstagedChanges(); err != nil {
			g.logger.Warnf("Failed to restore initial worktree state: %s", err)
			return err
		}
		restoreAllUnstagedChanges = true

		logger.NewBuilder(g.logger).
			WithLevel(logger.LevelWarn).
			WriteLines("", "Unable to restore previously hidden unstaged changes.").
			WriteLines("", "This may happen when changes introduced by the hook conflict with your unstaged changes.").
			WriteLines("", "Stage all changes with `git add -A` and try again.").
			Log()
	}

	var restoreErr error
	if restoreAllUnstagedChanges {
		restoreErr = g.git.RestoreAllUnstagedChanges()
	} else {
		restoreErr = g.git.RestoreUnstagedChanges()
	}
	if restoreErr != nil {
		g.logger.Warnf("Failed to restore unstaged files: %s", restoreErr)
		return restoreErr
	}

	return wrappedErr
}

func (g *guard) withFailOnChanges(fn func()) error {
	if !g.failOnChanges {
		fn()
		return nil
	}

	changesetBefore, err := g.git.Changeset()
	if err != nil {
		return fmt.Errorf("changeset calculation failed: %w", err)
	}

	fn()

	changesetAfter, err := g.git.Changeset()
	if err != nil {
		return fmt.Errorf("changeset calculation failed: %w", err)
	}
	if !maps.Equal(changesetBefore, changesetAfter) {
		changedFiles := g.printDiff(changesetBefore, changesetAfter)
		return &FailOnChangesError{changedFiles: changedFiles}
	}

	return nil
}

func (g *guard) printDiff(changesetBefore, changesetAfter map[string]string) []string {
	changedFiles := g.getChangedFiles(changesetBefore, changesetAfter)

	if g.failOnChangesDiff && len(changedFiles) > 0 {
		g.git.PrintDiff(changedFiles)
	}

	return changedFiles
}

func (g *guard) getChangedFiles(changesetBefore, changesetAfter map[string]string) []string {
	changed := make([]string, 0, len(changesetBefore))
	for f, hashBefore := range changesetBefore {
		if hashAfter, ok := changesetAfter[f]; !ok || hashBefore != hashAfter {
			changed = append(changed, f)
		}
	}

	for f := range changesetAfter {
		if _, ok := changesetBefore[f]; !ok {
			changed = append(changed, f)
		}
	}

	return changed
}
