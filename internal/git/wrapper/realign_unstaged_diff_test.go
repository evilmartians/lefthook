package wrapper_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/git/wrapper"
	"github.com/evilmartians/lefthook/v2/tests/helpers/cmdtest"
	"github.com/evilmartians/lefthook/v2/tests/helpers/loggertest"
)

func TestWrapper_RealignUnstagedDiff(t *testing.T) {
	errDiff := errors.New("diff failed")
	patchPath := filepath.Join("/repo/.git/info", "lefthook-unstaged.patch")
	diffHook := "git diff-index -U0 --no-ext-diff hash^2 -- a.txt b.txt"

	const (
		fileA = "diff --git a/a.txt b/a.txt\n"
		fileB = "diff --git a/b.txt b/b.txt\n"
	)

	for name, tt := range map[string]struct {
		patch    string
		hookDiff string
		diffErr  error
		want     string
		fails    bool
	}{
		"no-hook-changes": {
			patch: fileA + "@@ -5,0 +6 @@ func a() {\n+new\n",
			want:  fileA + "@@ -5,0 +6 @@ func a() {\n+new\n",
		},
		"lines-removed-above": {
			patch:    fileA + "@@ -5,0 +6 @@ func a() {\n+new\n",
			hookDiff: fileA + "@@ -2,2 +1,0 @@\n-\n-\n",
			want:     fileA + "@@ -5,0 +4 @@ func a() {\n+new\n",
		},
		"lines-added-above": {
			patch:    fileA + "@@ -5,2 +5 @@\n-old\n-old\n+new\n",
			hookDiff: fileA + "@@ -1 +1,3 @@\n-x\n+x\n+y\n+z\n",
			want:     fileA + "@@ -5,2 +7 @@\n-old\n-old\n+new\n",
		},
		"lines-added-below": {
			patch:    fileA + "@@ -5,0 +6 @@\n+new\n",
			hookDiff: fileA + "@@ -6 +6,2 @@\n-x\n+x\n+y\n",
			want:     fileA + "@@ -5,0 +6 @@\n+new\n",
		},
		"previous-line-rewritten": {
			patch:    fileA + "@@ -5,0 +6 @@\n+new\n",
			hookDiff: fileA + "@@ -5 +5,3 @@\n-x\n+x\n+y\n+z\n",
			want:     fileA + "@@ -5,0 +8 @@\n+new\n",
		},
		"added-same-place": {
			patch:    fileA + "@@ -5,0 +6 @@\n+new\n",
			hookDiff: fileA + "@@ -5,0 +6 @@\n+hook\n",
			want:     fileA + "@@ -5,0 +6 @@\n+new\n",
		},
		"added-before-changed": {
			patch:    fileA + "@@ -5 +5 @@\n-old\n+new\n",
			hookDiff: fileA + "@@ -4,0 +5 @@\n+hook\n",
			want:     fileA + "@@ -5 +6 @@\n-old\n+new\n",
		},
		"rewritten-around-same-count": {
			patch:    fileA + "@@ -5,0 +6 @@\n+new\n",
			hookDiff: fileA + "@@ -4,3 +4,3 @@\n-x\n-y\n-z\n+ x\n+ y\n+ z\n",
			want:     fileA + "@@ -5,0 +6 @@\n+new\n",
		},
		"rewritten-around-other-count": {
			patch:    fileA + "@@ -5,0 +6 @@\n+new\n",
			hookDiff: fileA + "@@ -4,3 +4 @@\n-x\n-y\n-z\n+xyz\n",
			want:     fileA + "@@ -5,0 +6 @@\n+new\n",
			fails:    true,
		},
		"several-files": {
			patch:    fileA + "@@ -5,0 +6 @@\n+new\n" + fileB + "@@ -5,0 +6 @@\n+new\n@@ -9,0 +11 @@\n+@@ -1 +1 @@\n",
			hookDiff: fileB + "@@ -1,0 +2,2 @@\n+x\n+y\n@@ -7 +8,0 @@\n-z",
			want:     fileA + "@@ -5,0 +6 @@\n+new\n" + fileB + "@@ -5,0 +8 @@\n+new\n@@ -9,0 +12 @@\n+@@ -1 +1 @@\n",
		},
		"diff-fails": {
			patch:   fileA + "@@ -5,0 +6 @@\n+new\n",
			diffErr: errDiff,
			want:    fileA + "@@ -5,0 +6 @@\n+new\n",
			fails:   true,
		},
	} {
		t.Run(name, func(t *testing.T) {
			fs := afero.NewMemMapFs()
			if err := afero.WriteFile(fs, patchPath, []byte(tt.patch), 0o644); err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			cmd := cmdtest.NewFakeCmd(t, []cmdtest.Out{
				pathsOut,
				{Command: "git stash create", Output: "hash"},
				{Command: "git stash store --quiet --message lefthook auto backup hash"},
				{Command: diffHook, Output: tt.hookDiff, Err: tt.diffErr},
			})
			w := wrapper.New(fs, cmd, loggertest.New())
			if _, err := w.Paths(); err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if err := w.StoreStash(); err != nil {
				t.Fatalf("unexpected error: %s", err)
			}

			err := w.RealignUnstagedDiff([]string{"a.txt", "b.txt"})

			if (err != nil) != tt.fails {
				t.Errorf("wrapper.RealignUnstagedDiff() error = %v, want an error: %v", err, tt.fails)
			}
			if tt.diffErr != nil && !errors.Is(err, tt.diffErr) {
				t.Errorf("wrapper.RealignUnstagedDiff() error = %v, want %v", err, tt.diffErr)
			}

			result, err := afero.ReadFile(fs, patchPath)
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if string(result) != tt.want {
				t.Errorf("patch = %q, want %q", result, tt.want)
			}
		})
	}
}
