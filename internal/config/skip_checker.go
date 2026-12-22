package config

import (
	"fmt"

	"github.com/gobwas/glob"

	"github.com/evilmartians/lefthook/v2/internal/git/wrapper"
	"github.com/evilmartians/lefthook/v2/internal/logger"
	"github.com/evilmartians/lefthook/v2/internal/system"
)

type SkipChecker struct {
	exec   *commandExecutor
	logger *logger.ExecutionLogger
}

func NewSkipChecker(logger *logger.ExecutionLogger, cmd system.Command) *SkipChecker {
	return &SkipChecker{
		exec: &commandExecutor{
			cmd:    cmd,
			logger: logger,
		},
		logger: logger,
	}
}

// Check returns the result of applying a skip/only setting which can be a branch, git state, shell command, etc.
func (sc *SkipChecker) Check(state func() wrapper.State, skip any, only any) (bool, error) {
	if skip == nil && only == nil {
		return false, nil
	}

	if skip != nil {
		matched, err := sc.matches(state, skip)
		if err != nil {
			return false, err
		}
		if matched {
			return true, nil
		}
	}

	if only != nil {
		matched, err := sc.matches(state, only)
		if err != nil {
			return false, err
		}
		return !matched, nil
	}

	return false, nil
}

func (sc *SkipChecker) matches(state func() wrapper.State, value any) (bool, error) {
	switch typedValue := value.(type) {
	case bool:
		return typedValue, nil
	case string:
		return typedValue == state().State, nil
	case []any:
		return sc.matchesSlices(state, typedValue)
	}
	return false, nil
}

func (sc *SkipChecker) matchesSlices(gitState func() wrapper.State, slice []any) (bool, error) {
	for _, state := range slice {
		switch typedState := state.(type) {
		case string:
			if typedState == gitState().State {
				return true, nil
			}
		case map[string]any:
			matched, err := sc.matchesRef(gitState, typedState)
			if err != nil {
				return false, err
			}
			if matched {
				return true, nil
			}

			if sc.matchesCommands(typedState) {
				return true, nil
			}
		}
	}

	return false, nil
}

func (sc *SkipChecker) matchesRef(state func() wrapper.State, typedState map[string]any) (bool, error) {
	ref, ok := typedState["ref"].(string)
	if !ok {
		return false, nil
	}

	branch := state().Branch
	if ref == branch {
		return true, nil
	}

	g, err := glob.Compile(ref)
	if err != nil {
		return false, fmt.Errorf("invalid ref glob pattern %q: %w", ref, err)
	}

	return g.Match(branch), nil
}

func (sc *SkipChecker) matchesCommands(typedState map[string]any) bool {
	commandLine, ok := typedState["run"].(string)
	if !ok {
		return false
	}

	result := sc.exec.execute(commandLine)

	logger.NewBuilder(sc.logger).
		WithLevel(logger.LevelDebug).
		WithPrefix("[lefthook] ").
		WriteLines("skip/only: ", commandLine).
		WriteLines("result:    ", result).
		Log()

	return result
}
