package exec

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func Test_enrichEnvWithLefthookBinary(t *testing.T) {
	sep := string(os.PathListSeparator)
	binDir := filepath.Join(string(filepath.Separator), "opt", "lefthook-bin")
	exe := filepath.Join(binDir, "lefthook")
	otherDir := filepath.Join(string(filepath.Separator), "usr", "bin")

	for name, tt := range map[string]struct {
		env      []string
		exe      string
		foldCase bool
		want     []string
	}{
		"append-path": {
			env: []string{"FOO=bar", "PATH=" + otherDir},
			exe: exe,
			want: []string{
				"FOO=bar",
				"PATH=" + otherDir + sep + binDir,
				"LEFTHOOK_BIN=" + exe,
			},
		},
		"keep-lefthook-bin": {
			env: []string{"LEFTHOOK_BIN=/custom/lefthook", "PATH=" + otherDir},
			exe: exe,
			want: []string{
				"LEFTHOOK_BIN=/custom/lefthook",
				"PATH=" + otherDir + sep + binDir,
			},
		},
		"no-duplicate-dir": {
			env: []string{"PATH=" + binDir + sep + otherDir},
			exe: exe,
			want: []string{
				"PATH=" + binDir + sep + otherDir,
				"LEFTHOOK_BIN=" + exe,
			},
		},
		"no-path": {
			env: []string{"FOO=bar"},
			exe: exe,
			want: []string{
				"FOO=bar",
				"LEFTHOOK_BIN=" + exe,
				"PATH=" + binDir,
			},
		},
		"empty-path": {
			env: []string{"PATH="},
			exe: exe,
			want: []string{
				"PATH=" + binDir,
				"LEFTHOOK_BIN=" + exe,
			},
		},
		"multiple-paths": {
			env: []string{"PATH=" + otherDir, "PATH=/custom"},
			exe: exe,
			want: []string{
				"PATH=" + otherDir + sep + binDir,
				"PATH=/custom" + sep + binDir,
				"LEFTHOOK_BIN=" + exe,
			},
		},
		"other-binary-name": {
			env: []string{"PATH=" + otherDir},
			exe: filepath.Join(binDir, "lefthook_2.0_Linux_x86_64"),
			want: []string{
				"PATH=" + otherDir,
				"LEFTHOOK_BIN=" + filepath.Join(binDir, "lefthook_2.0_Linux_x86_64"),
			},
		},
		"fold-case": {
			env:      []string{"Path=" + otherDir + sep + strings.ToUpper(binDir), "lefthook_bin=/custom"},
			exe:      filepath.Join(binDir, "LEFTHOOK.exe"),
			foldCase: true,
			want: []string{
				"Path=" + otherDir + sep + strings.ToUpper(binDir),
				"lefthook_bin=/custom",
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			result := enrichEnvWithLefthookBinary(tt.env, tt.exe, tt.foldCase)

			if !cmp.Equal(result, tt.want) {
				t.Errorf("enrichEnvWithLefthookBinary() = %v, want %v", result, tt.want)
			}
		})
	}
}

func Test_resolveBinary(t *testing.T) {
	for name, tt := range map[string]struct {
		executable func() (string, error)
		eval       func(string) (string, error)
		want       string
		wantErr    error
	}{
		"executable-error": {
			executable: func() (string, error) { return "", errTest },
			eval:       func(s string) (string, error) { return s, nil },
			wantErr:    errTest,
		},
		"empty-executable": {
			executable: func() (string, error) { return "", nil },
			eval:       func(s string) (string, error) { return s, nil },
			wantErr:    errEmptyExecutable,
		},
		"resolved-symlink": {
			executable: func() (string, error) { return "/tmp/link", nil },
			eval:       func(string) (string, error) { return "/tmp/lefthook", nil },
			want:       "/tmp/lefthook",
		},
		"symlink-error": {
			executable: func() (string, error) { return "/tmp/lefthook", nil },
			eval:       func(string) (string, error) { return "", errTest },
			want:       "/tmp/lefthook",
		},
	} {
		t.Run(name, func(t *testing.T) {
			result, err := resolveBinary(tt.executable, tt.eval)

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("resolveBinary() error = %v, want %v", err, tt.wantErr)
			}
			if result != tt.want {
				t.Errorf("resolveBinary() = %q, want %q", result, tt.want)
			}
		})
	}
}

func Test_withLefthookEnv(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatal(err)
	}

	in := []string{"FOO=bar"}
	result := withLefthookEnv(in, loggertest.NewExecution())

	want := "LEFTHOOK_BIN=" + exe
	found := false
	for _, entry := range result {
		if entry == want {
			found = true
		}
	}
	if !found {
		t.Errorf("withLefthookEnv() = %v, want it to contain %q", result, want)
	}
}

var errTest = errors.New("test error")
