package filter

import (
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/afero"
	"github.com/stretchr/testify/assert"

	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	r := make(map[string]struct{})

	for _, item := range a {
		r[item] = struct{}{}
	}

	for _, item := range b {
		if _, ok := r[item]; !ok {
			return false
		}
	}

	return true
}

func TestByGlob(t *testing.T) {
	for i, tt := range [...]struct {
		source, result []string
		glob           []string
		globMatcher    string
	}{
		{
			source:      []string{"folder/subfolder/0.rb", "1.txt", "2.RB", "3.rbs"},
			glob:        []string{},
			globMatcher: "",
			result:      []string{"folder/subfolder/0.rb", "1.txt", "2.RB", "3.rbs"},
		},
		{
			source:      []string{"folder/subfolder/0.rb", "1.txt", "2.RB", "3.rbs"},
			glob:        []string{"*.rb"},
			globMatcher: "",
			result:      []string{"folder/subfolder/0.rb", "2.RB"},
		},
		{
			source:      []string{"folder/subfolder/0.rb", "1.rbs"},
			glob:        []string{"**/*.rb"},
			globMatcher: "",
			result:      []string{"folder/subfolder/0.rb"},
		},
		{
			source:      []string{"folder/0.rb", "1.rBs", "2.rbv"},
			glob:        []string{"*.rb?"},
			globMatcher: "",
			result:      []string{"1.rBs", "2.rbv"},
		},
		{
			source:      []string{"f.a", "f.b", "f.c", "f.cn"},
			glob:        []string{"*.{a,b,cn}"},
			globMatcher: "",
			result:      []string{"f.a", "f.b", "f.cn"},
		},
		{
			source:      []string{"a.rb", "b.rb", "c.txt"},
			glob:        []string{"*.rb", "a.*"},
			globMatcher: "",
			result:      []string{"a.rb", "b.rb"},
		},
	} {
		t.Run(fmt.Sprintf("%d:", i), func(t *testing.T) {
			res := byGlob(tt.source, tt.glob, tt.globMatcher)
			if !slicesEqual(res, tt.result) {
				t.Errorf("expected %v to be equal to %v", res, tt.result)
			}
		})
	}
}

func TestByGlobDoublestar(t *testing.T) {
	for i, tt := range [...]struct {
		source, result []string
		glob           []string
		globMatcher    string
	}{
		{
			source:      []string{"0.rb", "folder/1.rb", "folder/subfolder/2.rb"},
			glob:        []string{"**/*.rb"},
			globMatcher: "doublestar",
			result:      []string{"0.rb", "folder/1.rb", "folder/subfolder/2.rb"},
		},
		{
			source:      []string{"0.rb", "folder/1.rb", "folder/subfolder/2.rb"},
			glob:        []string{"**/*.rb"},
			globMatcher: "",
			result:      []string{"folder/1.rb", "folder/subfolder/2.rb"},
		},
		{
			source:      []string{"a/b.go", "a/c/d.go", "e.go"},
			glob:        []string{"**/*.go"},
			globMatcher: "doublestar",
			result:      []string{"a/b.go", "a/c/d.go", "e.go"},
		},
		{
			source:      []string{"a/b.go", "a/c/d.go", "e.go"},
			glob:        []string{"**/*.go"},
			globMatcher: "",
			result:      []string{"a/b.go", "a/c/d.go"},
		},
		{
			source:      []string{"test.js", "src/app.js", "src/lib/util.js"},
			glob:        []string{"**/*.js"},
			globMatcher: "doublestar",
			result:      []string{"test.js", "src/app.js", "src/lib/util.js"},
		},
		{
			source:      []string{"a.rb", "b.rb", "c.txt"},
			glob:        []string{"*.rb", "a.*"},
			globMatcher: "doublestar",
			result:      []string{"a.rb", "b.rb"},
		},
	} {
		t.Run(fmt.Sprintf("doublestar-%d:", i), func(t *testing.T) {
			res := byGlob(tt.source, tt.glob, tt.globMatcher)
			if !slicesEqual(res, tt.result) {
				t.Errorf("expected %v to be equal to %v", res, tt.result)
			}
		})
	}
}

func TestByExclude(t *testing.T) {
	for i, tt := range [...]struct {
		source, result []string
		exclude        []string
		globMatcher    string
	}{
		{
			source:      []string{"folder/subfolder/0.rb", "1.txt", "2.RB", "3.rb"},
			exclude:     []string{},
			globMatcher: "",
			result:      []string{"folder/subfolder/0.rb", "1.txt", "2.RB", "3.rb"},
		},
		{
			source:      []string{"f.a", "f.b", "f.c", "f.cn"},
			exclude:     []string{"*.a", "*.b", "*.cn"},
			globMatcher: "",
			result:      []string{"f.c"},
		},
	} {
		t.Run(fmt.Sprintf("%d:", i), func(t *testing.T) {
			res := byExclude(tt.source, tt.exclude, tt.globMatcher)
			if !slicesEqual(res, tt.result) {
				t.Errorf("expected %v to be equal to %v", res, tt.result)
			}
		})
	}
}

func TestByExcludeDoublestar(t *testing.T) {
	for i, tt := range [...]struct {
		source, result []string
		exclude        []string
		globMatcher    string
	}{
		{
			source:      []string{"0.rb", "folder/1.rb", "folder/subfolder/2.rb", "test.js"},
			exclude:     []string{"**/*.rb"},
			globMatcher: "doublestar",
			result:      []string{"test.js"},
		},
		{
			source:      []string{"0.rb", "folder/1.rb", "folder/subfolder/2.rb", "test.js"},
			exclude:     []string{"**/*.rb"},
			globMatcher: "",
			result:      []string{"0.rb", "test.js"},
		},
		{
			source:      []string{"src/app.js", "src/lib/util.js", "test.py", "src/test.py"},
			exclude:     []string{"**/*.py"},
			globMatcher: "doublestar",
			result:      []string{"src/app.js", "src/lib/util.js"},
		},
		{
			source:      []string{"a.go", "src/b.go", "src/lib/c.go"},
			exclude:     []string{"**/*.go"},
			globMatcher: "doublestar",
			result:      []string{},
		},
	} {
		t.Run(fmt.Sprintf("doublestar-%d:", i), func(t *testing.T) {
			res := byExclude(tt.source, tt.exclude, tt.globMatcher)
			if !slicesEqual(res, tt.result) {
				t.Errorf("expected %v to be equal to %v", res, tt.result)
			}
		})
	}
}

func TestByRoot(t *testing.T) {
	for i, tt := range [...]struct {
		source, result []string
		path           string
	}{
		{
			source: []string{"folder/subfolder/0.rb", "1.txt", "2.RB", "3.rb"},
			path:   "",
			result: []string{"folder/subfolder/0.rb", "1.txt", "2.RB", "3.rb"},
		},
		{
			source: []string{"folder/subfolder/0.rb", "subfolder/1.txt", "folder/2.RB", "3.rbs"},
			path:   "folder",
			result: []string{"./subfolder/0.rb", "./2.RB"},
		},
		{
			source: []string{"folder/subfolder/0.rb", "folder/1.rbs"},
			path:   "folder/subfolder",
			result: []string{"./0.rb"},
		},
		{
			source: []string{"folder/subfolder/0.rb", "folder/1.rbs"},
			path:   "folder/subfolder/",
			result: []string{"./0.rb"},
		},
		{
			source: []string{"folder/subfolder/0.rb", "folder/1.rbs"},
			path:   "folder/subfolder//",
			result: []string{"./0.rb"},
		},
		{
			source: []string{"app/a.rb", "application/b.rb", "app-old/c.rb", "app2/d.rb"},
			path:   "app",
			result: []string{"./a.rb"},
		},
		{
			source: []string{"app\\a.rb", "application\\b.rb", "app-old\\c.rb", "app2\\d.rb"},
			path:   "app/",
			result: []string{".\\a.rb"},
		},
	} {
		t.Run(fmt.Sprintf("%d:", i), func(t *testing.T) {
			result := byRoot(tt.source, tt.path)
			if !slicesEqual(result, tt.result) {
				t.Errorf("expected %v to be equal to %v", result, tt.result)
			}
		})
	}
}

func Test_byRoot(t *testing.T) {
	for name, tt := range map[string]struct {
		source []string
		root   string
		want   []string
	}{
		"skips sibling prefix": {
			source: []string{"api/user.go", "apiv2/user.go", "api2/user.go", "other/api/user.go"},
			root:   "api/",
			want:   []string{"./user.go"},
		},
		"keeps nested root": {
			source: []string{"api/v2/user.go", "api/v2extra/user.go", "api/v2"},
			root:   "api/v2",
			want:   []string{"./user.go", "."},
		},
		"strips trailing slash": {
			source: []string{"folder/subfolder/0.rb", "folder/1.rbs"},
			root:   "folder/subfolder//",
			want:   []string{"./0.rb"},
		},
		"ignores slash-only root": {
			source: []string{"api/user.go", "readme.md"},
			root:   "/",
			want:   []string{"api/user.go", "readme.md"},
		},
		"windows directory boundary": {
			source: []string{`C:\src\scripts\script.sh`, `C:\src\scripts2\other.sh`, `C:\src\README.md`},
			root:   `C:\src\scripts`,
			want:   []string{`.\script.sh`},
		},
		"backslash sibling boundary": {
			source: []string{`api\user.go`, `apiv2\user.go`, `api2\user.go`},
			root:   `api\`,
			want:   []string{`.\user.go`},
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := byRoot(tt.source, tt.root)
			if !cmp.Equal(got, tt.want) {
				t.Errorf("byRoot() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestByTypeResolvesPathsFromRepoRoot(t *testing.T) {
	for name, tt := range map[string]struct {
		repoRoot, root string
		source, result []string
	}{
		"resolves paths relative to repo root": {
			repoRoot: "/repo",
			source:   []string{"subdir/file.txt", "subdir/missing.txt"},
			result:   []string{"subdir/file.txt"},
		},
		"resolves paths relative to configured root": {
			repoRoot: "/repo",
			root:     "subdir",
			source:   []string{"./file.txt"},
			result:   []string{"./file.txt"},
		},
		"returns empty result without a repo root": {
			source: []string{"subdir/file.txt"},
			result: []string{},
		},
	} {
		t.Run(name, func(t *testing.T) {
			fs := afero.NewMemMapFs()
			assert.NoError(t, afero.WriteFile(fs, "/repo/subdir/file.txt", []byte("some text"), 0o644))

			f := New(fs, loggertest.NewExecution(), Params{RepoRoot: tt.repoRoot, Root: tt.root})
			res := f.byType(fs, tt.source, []string{"text"})
			assert.True(t, slicesEqual(res, tt.result), "expected %v to be equal to %v", res, tt.result)
		})
	}
}
