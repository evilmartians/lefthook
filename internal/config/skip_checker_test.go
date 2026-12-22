package config

import (
	"errors"
	"io"
	"testing"

	"github.com/evilmartians/lefthook/v2/internal/git/wrapper"
	"github.com/evilmartians/lefthook/v2/internal/system"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

type mockCmd struct{}

func (mc mockCmd) WithoutEnvs(...string) system.Command {
	return mc
}

func (mc mockCmd) Run(cmd []string, _root string, _in io.Reader, _out io.Writer, _errOut io.Writer) error {
	if len(cmd) == 3 && cmd[2] == "success" {
		return nil
	} else {
		return errors.New("failure")
	}
}

func TestSkipChecker_Check(t *testing.T) {
	skipChecker := NewSkipChecker(loggertest.NewExecution(), mockCmd{})

	for _, tt := range [...]struct {
		name       string
		state      func() wrapper.State
		skip, only any
		skipped    bool
		wantErr    bool
	}{
		{
			name:    "when true",
			state:   func() wrapper.State { return wrapper.State{} },
			skip:    true,
			skipped: true,
		},
		{
			name:    "when false",
			state:   func() wrapper.State { return wrapper.State{} },
			skip:    false,
			skipped: false,
		},
		{
			name:    "when merge",
			state:   func() wrapper.State { return wrapper.State{State: "merge"} },
			skip:    "merge",
			skipped: true,
		},
		{
			name:    "when merge-commit",
			state:   func() wrapper.State { return wrapper.State{State: "merge-commit"} },
			skip:    "merge-commit",
			skipped: true,
		},
		{
			name:    "when rebase (but want merge)",
			state:   func() wrapper.State { return wrapper.State{State: "rebase"} },
			skip:    "merge",
			skipped: false,
		},
		{
			name:    "when rebase",
			state:   func() wrapper.State { return wrapper.State{State: "rebase"} },
			skip:    []any{"rebase"},
			skipped: true,
		},
		{
			name:    "when rebase (but want merge)",
			state:   func() wrapper.State { return wrapper.State{State: "rebase"} },
			skip:    []any{"merge"},
			skipped: false,
		},
		{
			name:    "when branch",
			state:   func() wrapper.State { return wrapper.State{Branch: "feat/skipme"} },
			skip:    []any{map[string]any{"ref": "feat/skipme"}},
			skipped: true,
		},
		{
			name:    "when branch doesn't match",
			state:   func() wrapper.State { return wrapper.State{Branch: "feat/important"} },
			skip:    []any{map[string]any{"ref": "feat/skipme"}},
			skipped: false,
		},
		{
			name:    "when branch glob",
			state:   func() wrapper.State { return wrapper.State{Branch: "feat/important"} },
			skip:    []any{map[string]any{"ref": "feat/*"}},
			skipped: true,
		},
		{
			name:    "when branch glob doesn't match",
			state:   func() wrapper.State { return wrapper.State{Branch: "feat"} },
			skip:    []any{map[string]any{"ref": "feat/*"}},
			skipped: false,
		},
		{
			name:    "when only specified",
			state:   func() wrapper.State { return wrapper.State{Branch: "feat"} },
			only:    []any{map[string]any{"ref": "feat"}},
			skipped: false,
		},
		{
			name:    "when only branch doesn't match",
			state:   func() wrapper.State { return wrapper.State{Branch: "dev"} },
			only:    []any{map[string]any{"ref": "feat"}},
			skipped: true,
		},
		{
			name:    "when only branch with glob",
			state:   func() wrapper.State { return wrapper.State{Branch: "feat/important"} },
			only:    []any{map[string]any{"ref": "feat/*"}},
			skipped: false,
		},
		{
			name:    "when only merge",
			state:   func() wrapper.State { return wrapper.State{State: "merge"} },
			only:    []any{"merge"},
			skipped: false,
		},
		{
			name:    "when only and skip",
			state:   func() wrapper.State { return wrapper.State{State: "rebase"} },
			skip:    []any{map[string]any{"ref": "feat/*"}},
			only:    "rebase",
			skipped: false,
		},
		{
			name:    "when only and skip applies skip",
			state:   func() wrapper.State { return wrapper.State{State: "rebase"} },
			skip:    []any{"rebase"},
			only:    "rebase",
			skipped: true,
		},
		{
			name:    "when skip with run command",
			state:   func() wrapper.State { return wrapper.State{} },
			skip:    []any{map[string]any{"run": "success"}},
			skipped: true,
		},
		{
			name:    "when skip with multi-run command",
			state:   func() wrapper.State { return wrapper.State{Branch: "feat"} },
			skip:    []any{map[string]any{"run": "success", "ref": "feat"}},
			skipped: true,
		},
		{
			name:    "when only with run command",
			state:   func() wrapper.State { return wrapper.State{} },
			only:    []any{map[string]any{"run": "fail"}},
			skipped: true,
		},
		{
			name:    "when skip with invalid ref glob",
			state:   func() wrapper.State { return wrapper.State{Branch: "feat/test"} },
			skip:    []any{map[string]any{"ref": "[invalid"}},
			wantErr: true,
		},
		{
			name:    "when only with invalid ref glob",
			state:   func() wrapper.State { return wrapper.State{Branch: "feat/test"} },
			only:    []any{map[string]any{"ref": "[invalid"}},
			wantErr: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			skipped, err := skipChecker.Check(tt.state, tt.skip, tt.only)
			if tt.wantErr {
				if err == nil {
					t.Errorf("Expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
			if skipped != tt.skipped {
				t.Errorf("Expected: %v, Was %v", tt.skipped, skipped)
			}
		})
	}
}
