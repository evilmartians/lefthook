package exec

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/mattn/go-isatty"
	"github.com/mattn/go-tty"

	"github.com/evilmartians/lefthook/v2/internal/logger"
	"github.com/evilmartians/lefthook/v2/internal/system"
)

// createNoWindow is the CREATE_NO_WINDOW process creation flag. When lefthook
// runs without a console (git GUI clients, IDE commit dialogs), it keeps Windows
// from opening a visible console window for every job. stdio pipes work as usual.
const createNoWindow = 0x08000000

var procGetConsoleWindow = syscall.NewLazyDLL("kernel32.dll").NewProc("GetConsoleWindow")

// hasConsole reports whether lefthook is attached to a console. Jobs share that
// console as before, so terminal behavior such as Ctrl+C is unchanged.
var hasConsole = func() bool {
	if procGetConsoleWindow.Find() != nil {
		return true
	}
	hwnd, _, _ := procGetConsoleWindow.Call()
	return hwnd != 0
}

type CommandExecutor struct {
	logger *logger.ExecutionLogger
}

type executeArgs struct {
	in                    io.Reader
	out                   io.Writer
	envs                  []string
	root                  string
	interactive, useStdin bool
}

func (e CommandExecutor) Execute(ctx context.Context, opts Options, in io.Reader, out io.Writer) error {
	if opts.Interactive && !isatty.IsTerminal(os.Stdin.Fd()) {
		tty, err := tty.Open()
		if err == nil {
			defer func() {
				if cErr := tty.Close(); cErr != nil {
					e.logger.Warnf("Could not close TTY input: %s\n", cErr)
				}
			}()
			in = tty.Input()
		} else {
			e.logger.Errorf("Couldn't enable TTY input: %s\n", err)
		}
	}

	root, _ := filepath.Abs(opts.Root)
	envs := make([]string, 0, len(opts.Env))
	for name, value := range opts.Env {
		envs = append(
			envs,
			fmt.Sprintf("%s=%s", name, os.ExpandEnv(value)),
		)
	}
	if env, ok := colorEnv(e.logger, opts); ok {
		envs = append(envs, env)
	}

	args := &executeArgs{
		in:          in,
		out:         out,
		envs:        envs,
		root:        root,
		interactive: opts.Interactive,
		useStdin:    opts.UseStdin,
	}

	for _, command := range opts.Commands {
		if err := e.execute(ctx, command, args); err != nil {
			return err
		}
	}

	return nil
}

func (e CommandExecutor) newCommand(ctx context.Context, sh, cmdstr string, args *executeArgs) *exec.Cmd {
	command := exec.CommandContext(ctx, sh, "-c", cmdstr)
	command.Dir = args.root
	command.Env = commandEnv(args.envs, e.logger)
	if !args.interactive && !args.useStdin && !hasConsole() {
		// Without a console of our own, sh.exe would get a new visible one.
		command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	}

	return command
}

func (e CommandExecutor) execute(ctx context.Context, cmdstr string, args *executeArgs) error {
	sh, err := system.Sh()
	if err != nil {
		e.logger.Errorf("Couldn't find sh.exe: %s\n", err)
		return err
	}

	e.logger.Debug("[lefthook] run: ", cmdstr)

	// Passing the command string as a regular argument lets os/exec quote it
	// so that sh receives it verbatim, the same way it does on other platforms.
	command := e.newCommand(ctx, sh, cmdstr, args)

	command.Stdout = args.out
	command.Stdin = args.in
	if args.interactive || args.useStdin {
		command.Stderr = os.Stderr
	} else {
		// As on Unix, keep stderr in the job output. A job given the console can garble or hang lefthook (#1256).
		command.Stderr = args.out
	}
	err = command.Start()
	if err != nil {
		return err
	}

	defer func() { _ = command.Process.Kill() }()

	return command.Wait()
}
