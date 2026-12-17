package exec

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/evilmartians/lefthook/v2/internal/logger"
)

const (
	lefthookBinEnv = "LEFTHOOK_BIN"
	pathEnv        = "PATH"
	lefthookName   = "lefthook"
	// Capacity for optional LEFTHOOK_BIN + PATH entries when enriching env.
	lefthookEnvExtraSlots = 2
)

var errEmptyExecutable = errors.New("empty executable path")

var (
	// lefthookBinary resolves the running binary only once per process.
	lefthookBinary = sync.OnceValues(func() (string, error) {
		return resolveBinary(os.Executable, filepath.EvalSymlinks)
	})
	warnOnce sync.Once
)

// commandEnv returns the environment for a job command: the process environment
// extended with extra entries, and enriched with the lefthook binary location.
func commandEnv(extra []string, log *logger.ExecutionLogger) []string {
	return withLefthookEnv(append(os.Environ(), extra...), log)
}

// withLefthookEnv appends the running lefthook binary's directory to PATH and
// sets LEFTHOOK_BIN so nested hook commands like `run: lefthook validate` work
// when git invokes hooks with a stripped PATH (see issue #1518).
func withLefthookEnv(env []string, log *logger.ExecutionLogger) []string {
	exe, err := lefthookBinary()
	if err != nil {
		if log != nil {
			warnOnce.Do(func() {
				log.Warnf("Could not enrich hook environment with lefthook binary: %v\n", err)
			})
		}
		return env
	}

	return enrichEnvWithLefthookBinary(env, exe, runtime.GOOS == "windows")
}

// resolveBinary returns the path to the running binary with symlinks resolved.
// If symlinks cannot be resolved, the unresolved path is returned.
func resolveBinary(
	executable func() (string, error),
	evalSymlinks func(string) (string, error),
) (string, error) {
	exe, err := executable()
	if err != nil {
		return "", fmt.Errorf("find executable: %w", err)
	}
	if exe == "" {
		return "", errEmptyExecutable
	}

	if resolved, err := evalSymlinks(exe); err == nil {
		return resolved, nil
	}

	return exe, nil
}

// enrichEnvWithLefthookBinary sets LEFTHOOK_BIN (unless already set) and appends
// the binary directory to every PATH entry. When foldCase is true, variable names
// and paths are compared case-insensitively (Windows).
//
// PATH is changed only when the binary is named `lefthook`. Otherwise, the
// directory on PATH would not make the `lefthook` command resolvable.
func enrichEnvWithLefthookBinary(env []string, exe string, foldCase bool) []string {
	binDir := filepath.Dir(exe)
	addPath := sameName(strings.TrimSuffix(filepath.Base(exe), ".exe"), lefthookName, foldCase)

	hasBin := false
	hasPath := false
	out := make([]string, 0, len(env)+lefthookEnvExtraSlots)

	for _, entry := range env {
		name, value, _ := strings.Cut(entry, "=")

		switch {
		case sameName(name, lefthookBinEnv, foldCase):
			hasBin = true
			out = append(out, entry)
		case sameName(name, pathEnv, foldCase):
			hasPath = true
			if addPath {
				entry = name + "=" + appendPathDir(value, binDir, foldCase)
			}
			out = append(out, entry)
		default:
			out = append(out, entry)
		}
	}

	if !hasBin {
		out = append(out, lefthookBinEnv+"="+exe)
	}
	if !hasPath && addPath {
		out = append(out, pathEnv+"="+binDir)
	}

	return out
}

// appendPathDir adds dir to the end of a PATH value unless it is already there.
// An empty value stays free of empty entries, because those mean the current directory.
func appendPathDir(pathValue, dir string, foldCase bool) string {
	if pathValue == "" {
		return dir
	}

	entries := strings.Split(pathValue, string(os.PathListSeparator))
	if slices.ContainsFunc(entries, func(e string) bool { return sameName(e, dir, foldCase) }) {
		return pathValue
	}

	return pathValue + string(os.PathListSeparator) + dir
}

func sameName(a, b string, foldCase bool) bool {
	if foldCase {
		return strings.EqualFold(a, b)
	}

	return a == b
}
