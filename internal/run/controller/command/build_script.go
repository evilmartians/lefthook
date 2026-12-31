package command

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"al.essio.dev/pkg/shellescape"

	"github.com/evilmartians/lefthook/v2/internal/run/controller/command/replacer"
	"github.com/evilmartians/lefthook/v2/internal/system"
)

const (
	executableFileMode os.FileMode = 0o751
	executableMask     os.FileMode = 0o111
)

type scriptNotExistsError struct {
	scriptPath string
}

func (s scriptNotExistsError) Error() string {
	return fmt.Sprintf("script does not exist: %s", s.scriptPath)
}

func (b *Builder) buildScript(params *JobParams) ([]string, []string, error) {
	if err := params.validateScript(); err != nil {
		return nil, nil, err
	}

	var replacer replacer.Replacer
	if len(params.Args) > 0 {
		replacer = b.buildReplacer(params)
		filter := b.buildFilter(params)
		err := replacer.Discover(params.Args, filter)
		if err != nil {
			return nil, nil, err
		}

		if !b.opts.Force && replacer.HasEmpty() {
			return nil, nil, SkipError{NoFiles}
		}
	}

	var scriptExists bool
	execs := make([]string, 0)
	for _, sourceDir := range b.opts.SourceDirs {
		scriptPath := filepath.Join(sourceDir, b.opts.HookName, params.Script)
		fileInfo, err := b.git.Fs.Stat(scriptPath)
		if os.IsNotExist(err) {
			b.logger.Debugf("[lefthook] script doesn't exist: %s", scriptPath)
			continue
		}
		if err != nil {
			b.logger.Errorf("Failed to get info about a script: %s", params.Script)
			return nil, nil, err
		}

		scriptExists = true

		if !fileInfo.Mode().IsRegular() {
			b.logger.Debugf("[lefthook] script '%s' is not a regular file, skipping", scriptPath)
			return nil, nil, SkipError{InvalidScript}
		}

		// Make sure file is executable
		if (fileInfo.Mode() & executableMask) == 0 {
			if err := b.git.Fs.Chmod(scriptPath, executableFileMode); err != nil {
				b.logger.Errorf("Couldn't change file mode to make file executable: %s", err)
				return nil, nil, err
			}
		}

		var args []string
		if len(params.Runner) > 0 {
			args = append(args, params.Runner)
			if isBarePowerShell(params.Runner) && strings.EqualFold(filepath.Ext(scriptPath), ".ps1") {
				// powershell.exe runs a bare argument as a command, which splits a
				// script path with spaces into words. -File runs it as a script.
				// pwsh already treats a bare argument as -File.
				args = append(args, "-File")
			}
		}

		args = append(args, shellescape.Quote(scriptPath))
		if len(params.Args) > 0 {
			args = append(args, params.Args)
			command := strings.Join(args, " ")
			commands, _ := replacer.ReplaceAndSplit(command, system.MaxCmdLen())
			execs = append(execs, commands...)
		} else {
			// Quote the args to pass them to the script as-is, even if they contain
			// spaces or shell special characters.
			for _, gitArg := range b.opts.GitArgs {
				args = append(args, shellescape.Quote(gitArg))
			}
			execs = append(execs, strings.Join(args, " "))
		}
	}

	if !scriptExists {
		return nil, nil, scriptNotExistsError{params.Script}
	}

	return execs, nil, nil
}

// isBarePowerShell reports whether runner is Windows PowerShell given without
// any arguments of its own.
func isBarePowerShell(runner string) bool {
	name := strings.TrimSpace(runner)
	name = name[strings.LastIndexAny(name, `/\`)+1:]

	return strings.EqualFold(name, "powershell") || strings.EqualFold(name, "powershell.exe")
}
