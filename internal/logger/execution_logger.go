package logger

import (
	"fmt"
	"image/color"
	"io"
	"os"
	"strings"
	"time"

	"charm.land/lipgloss/v2"

	"github.com/evilmartians/lefthook/v2/internal/version"
)

const (
	separatorWidth  = 36
	separatorMargin = 2
	padding         = 2
)

var colorBorder color.Color = lipgloss.Color("#383838")

// ExecutionLogger wraps the Logger but also provides additional methods for logging execution
// with predefined style to simplify the caller side.
type ExecutionLogger struct {
	// Inherit all Logger methods
	*Logger

	// Control printing of execution sections
	settings *ExecutionSettings

	// Custom summary marks, the defaults are used when empty
	successSymbol string
	failureSymbol string
}

func (l *Logger) NewExecutionLogger(configs ...any) *ExecutionLogger {
	settings := NewExecutionSettings()

	for _, config := range configs {
		switch c := config.(type) {
		case bool:
			if c {
				settings.enable(executionFull)
			}
		case []any:
			for _, option := range c {
				name, ok := option.(string)
				if !ok {
					l.Warnf("Unknown output setting: %#v", option)
					continue
				}
				if len(name) == 0 {
					continue
				}

				setting, err := nameToSetting(name)
				if err != nil {
					l.Warn(err)
					continue
				}
				settings.enable(setting)
			}
		case string:
			names := strings.Split(c, ",")
			for _, name := range names {
				if len(name) == 0 {
					continue
				}

				setting, err := nameToSetting(name)
				if err != nil {
					l.Warn(err)
					break // fallthrough to default
				}
				settings.enable(setting)
			}
		default:
			settings.enable(executionFull)
		}
	}

	return &ExecutionLogger{
		Logger:   l,
		settings: settings,
	}
}

// SetSymbols replaces the marks printed in the summary. An empty value keeps the default mark.
func (el *ExecutionLogger) SetSymbols(success, failure string) {
	el.successSymbol = success
	el.failureSymbol = failure
}

func (el *ExecutionLogger) symbol(custom, colorful, plain string) string {
	switch {
	case custom != "":
		return custom
	case el.NoColors():
		return plain
	default:
		return colorful
	}
}

func (el *ExecutionLogger) Enabled(setting ExecutionSetting) bool {
	return el.settings.enabled(setting)
}

func (el *ExecutionLogger) LogSkipped(name, reason string) {
	if !el.Enabled(LogSkips) {
		return
	}

	el.Info(
		lipgloss.NewStyle().
			BorderLeft(true).
			BorderStyle(lipgloss.NormalBorder()).
			BorderForeground(el.Logger.colors.get(ColorCyan)).
			PaddingLeft(padding).
			Render(
				el.Paint(ColorCyan, name) + " " +
					el.Paint(ColorGray, "(skip)") + " " +
					el.Paint(ColorYellow, reason),
			),
	)
}

func (el *ExecutionLogger) LogSeparator() {
	el.log(LevelInfo,
		lipgloss.NewStyle().
			Foreground(colorBorder).
			Render("  "+strings.Repeat("─", separatorWidth)),
	)
}

func (el *ExecutionLogger) LogExecution(name string, err error, out io.Reader) {
	if err == nil && !el.Enabled(LogExecution) {
		return
	}

	var execLog string
	var color Color
	switch {
	case !el.Enabled(LogExecutionInfo):
		execLog = ""
	case err != nil:
		execLog = el.Paint(ColorRed, fmt.Sprintf("%s ❯ ", name))
		color = ColorRed
	default:
		execLog = el.Paint(ColorCyan, fmt.Sprintf("%s ❯ ", name))
		color = ColorCyan
	}

	if execLog != "" {
		el.Info(
			lipgloss.NewStyle().
				BorderStyle(lipgloss.ThickBorder()).
				BorderLeft(true).
				BorderForeground(el.Logger.colors.get(color)).
				PaddingLeft(padding).
				Render(execLog),
		)
	}

	if err == nil && !el.Enabled(LogExecutionOutput) {
		return
	}

	if out != nil {
		el.Info(out)
	}

	if err != nil {
		el.Info(el.Paint(ColorRed, err.Error()))
	}
}

func (el *ExecutionLogger) LogSetup(r io.Reader) {
	go func() {
		if !el.Enabled(LogSetup) {
			_, _ = io.Copy(io.Discard, r)
			return
		}

		el.Info(
			lipgloss.NewStyle().
				BorderStyle(lipgloss.ThickBorder()).
				BorderLeft(true).
				BorderForeground(el.Logger.colors.get(ColorYellow)).
				PaddingLeft(padding).
				Render(el.Paint(ColorYellow, "setup ❯ ")),
		)

		_, _ = io.Copy(os.Stdout, r)
	}()
}

func (el *ExecutionLogger) LogMeta(hookName string) {
	var (
		name  = "🥊 lefthook "
		style = lipgloss.NewStyle().BorderForeground(colorBorder)
	)

	if el.NoColors() {
		name = "lefthook "
	}

	el.Info(
		lipgloss.JoinHorizontal(
			lipgloss.Top,
			style.
				Border(lipgloss.RoundedBorder(), true, true, true, true).
				Padding(0, 1).
				Render(
					el.Paint(ColorCyan, name),
					el.Paint(ColorGray, fmt.Sprintf("v%s", version.Version(false))),
					el.Paint(ColorGray, "  hook: "),
					lipgloss.NewStyle().Bold(true).Render(hookName),
				),
		),
	)
}

func (el *ExecutionLogger) LogSuccess(indent int, name string, duration time.Duration) {
	el.Infof(
		"%s%s %s %s",
		strings.Repeat("  ", indent),
		el.symbol(el.successSymbol, "✔️", "✓"),
		el.Paint(ColorGreen, name),
		el.Paint(ColorGray, fmt.Sprintf("(%.2f seconds)", duration.Seconds())),
	)
}

func (el *ExecutionLogger) LogFailure(indent int, name, failText string, duration time.Duration) {
	if len(failText) != 0 {
		failText = fmt.Sprintf(": %s", failText)
	}

	el.Infof(
		"%s%s %s%s %s",
		strings.Repeat("  ", indent),
		el.symbol(el.failureSymbol, "🥊", "✗"),
		el.Paint(ColorRed, name),
		el.Paint(ColorRed, failText),
		el.Paint(ColorGray, fmt.Sprintf("(%.2f seconds)", duration.Seconds())),
	)
}
