//go:build windows

package exec

import (
	"testing"

	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func TestNewCommand_CreationFlags(t *testing.T) {
	for name, tt := range map[string]struct {
		args       executeArgs
		console    bool
		wantNoWind bool
	}{
		"no console hides job window": {wantNoWind: true},
		"console is shared with job":  {console: true},
		"interactive keeps console":   {args: executeArgs{interactive: true}},
		"use_stdin keeps console":     {args: executeArgs{useStdin: true}},
	} {
		t.Run(name, func(t *testing.T) {
			orig := hasConsole
			hasConsole = func() bool { return tt.console }
			t.Cleanup(func() { hasConsole = orig })

			e := CommandExecutor{logger: loggertest.NewExecution()}
			cmd := e.newCommand(t.Context(), "sh.exe", "true", &tt.args)

			var flags uint32
			if cmd.SysProcAttr != nil {
				flags = cmd.SysProcAttr.CreationFlags
			}
			if got := flags&createNoWindow != 0; got != tt.wantNoWind {
				t.Errorf("CREATE_NO_WINDOW set = %v, want %v (flags %#x)", got, tt.wantNoWind, flags)
			}
		})
	}
}
