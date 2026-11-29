package logger_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/evilmartians/lefthook/v2/internal/logger"
)

func TestExecutionLogger_SetSymbols(t *testing.T) {
	for name, tt := range map[string]struct {
		colors      bool
		success     string
		failure     string
		wantSuccess string
		wantFailure string
	}{
		"default-with-colors": {
			colors:      true,
			wantSuccess: "✔️ ",
			wantFailure: "🥊 ",
		},
		"default-without-colors": {
			wantSuccess: "✓ ",
			wantFailure: "✗ ",
		},
		"custom-with-colors": {
			colors:      true,
			success:     "OK",
			failure:     "KO",
			wantSuccess: "OK ",
			wantFailure: "KO ",
		},
		"custom-without-colors": {
			success:     "OK",
			failure:     "KO",
			wantSuccess: "OK ",
			wantFailure: "KO ",
		},
		"custom-success-only": {
			success:     "OK",
			wantSuccess: "OK ",
			wantFailure: "✗ ",
		},
	} {
		t.Run(name, func(t *testing.T) {
			var out bytes.Buffer
			l := logger.New(&out)
			if tt.colors {
				l.EnableColors()
			} else {
				l.DisableColors()
			}
			el := l.NewExecutionLogger()
			el.SetSymbols(tt.success, tt.failure)

			el.LogSuccess(0, "lint", time.Second)
			el.LogFailure(0, "test", "", time.Second)

			lines := strings.Split(strings.TrimSpace(out.String()), "\n")
			if len(lines) != 2 {
				t.Fatalf("output = %q, want 2 lines", out.String())
			}
			if !strings.HasPrefix(lines[0], tt.wantSuccess) {
				t.Errorf("LogSuccess() = %q, want prefix %q", lines[0], tt.wantSuccess)
			}
			if !strings.HasPrefix(lines[1], tt.wantFailure) {
				t.Errorf("LogFailure() = %q, want prefix %q", lines[1], tt.wantFailure)
			}
		})
	}
}
