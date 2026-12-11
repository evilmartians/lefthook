package filter_test

import (
	"testing"

	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/run/controller/filter"
	"github.com/evilmartians/lefthook/v2/tests/helpers/fstest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func TestFilter_Apply(t *testing.T) {
	fs := &fstest.OpenTracker{Fs: afero.NewMemMapFs()}
	const name = "file.txt"
	if err := afero.WriteFile(fs, name, []byte("some text"), 0o644); err != nil {
		t.Fatalf("write test file: %v", err)
	}

	f := filter.New(fs, loggertest.NewExecution(), filter.Params{FileTypes: []string{"text"}})
	files := f.Apply([]string{name})
	if len(files) != 1 || files[0] != name {
		t.Errorf("Filter.Apply() = %v, want [%s]", files, name)
	}
	if fs.OpenFiles != 0 {
		t.Errorf("Filter.Apply() left %d file(s) open, want 0", fs.OpenFiles)
	}
}
