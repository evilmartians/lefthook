package filter

import (
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"github.com/gabriel-vasile/mimetype"
	"github.com/gobwas/glob"
	"github.com/spf13/afero"

	"github.com/evilmartians/lefthook/v2/internal/logger"
)

type fileTypeFilter struct {
	simpleTypes int
	mimeTypes   []string
}

const (
	typeExecutable int = 1 << iota
	typeNotExecutable
	typeSymlink
	typeNotSymlink
	typeText
	typeBinary

	detectTypes    = typeText | typeBinary
	detectBufSize  = 1024
	executableMask = 0o111
)

type Params struct {
	RepoRoot     string
	Root         string
	Glob         []string
	FileTypes    []string
	ExcludeFiles []string
	GlobMatcher  string
}

type Filter struct {
	Params

	logger *logger.ExecutionLogger
	fs     afero.Fs
}

func New(fs afero.Fs, logger *logger.ExecutionLogger, params Params) *Filter {
	return &Filter{fs: fs, Params: params, logger: logger}
}

func (f *Filter) Apply(files []string) []string {
	if len(files) == 0 {
		return nil
	}

	b := logger.NewBuilder(f.logger).
		WithPrefix("[lefthook] ").
		WithLevel(logger.LevelDebug).
		WriteLines("filtered [ ]: ", files)

	files = byGlob(files, f.Glob, f.GlobMatcher)
	files = byExclude(files, f.ExcludeFiles, f.GlobMatcher)
	files = byRoot(files, f.Root)
	files = f.byType(f.fs, files, f.FileTypes)

	b.WriteLines("filtered [x]: ", files).
		Log()

	return files
}

func byGlob(vs []string, matchers []string, globMatcher string) []string {
	if len(matchers) == 0 {
		return vs
	}

	var hasNonEmpty bool
	vsf := make([]string, 0)
	seen := make(map[string]struct{})
	for _, matcher := range matchers {
		if len(matcher) == 0 {
			continue
		}

		hasNonEmpty = true
		for _, file := range matchFiles(vs, matcher, globMatcher) {
			if _, ok := seen[file]; ok {
				continue
			}
			seen[file] = struct{}{}
			vsf = append(vsf, file)
		}
	}

	if !hasNonEmpty {
		return vs
	}

	return vsf
}

func matchFiles(vs []string, matcher string, globMatcher string) []string {
	var matched []string
	lowerMatcher := strings.ToLower(matcher)

	if globMatcher == "doublestar" {
		matched = matchFilesDoublestar(vs, lowerMatcher)
	} else {
		matched = matchFilesGobwas(vs, lowerMatcher)
	}

	return matched
}

func matchFilesDoublestar(vs []string, lowerMatcher string) []string {
	var matched []string
	for _, v := range vs {
		isMatched, err := doublestar.Match(lowerMatcher, strings.ToLower(v))
		if err == nil && isMatched {
			matched = append(matched, v)
		}
	}
	return matched
}

func matchFilesGobwas(vs []string, lowerMatcher string) []string {
	var matched []string
	g := glob.MustCompile(lowerMatcher)
	for _, v := range vs {
		if g.Match(strings.ToLower(v)) {
			matched = append(matched, v)
		}
	}
	return matched
}

func byExclude(vs []string, exclude []string, globMatcher string) []string {
	if len(exclude) == 0 {
		return vs
	}

	if globMatcher == "doublestar" {
		return byExcludeDoublestar(vs, exclude)
	}
	return byExcludeGobwas(vs, exclude)
}

func byExcludeDoublestar(vs []string, exclude []string) []string {
	vsf := make([]string, 0)
	for _, v := range vs {
		if !matchesAnyDoublestar(v, exclude) {
			vsf = append(vsf, v)
		}
	}
	return vsf
}

func byExcludeGobwas(vs []string, exclude []string) []string {
	globs := make([]glob.Glob, 0, len(exclude))
	for _, name := range exclude {
		globs = append(globs, glob.MustCompile(name))
	}

	vsf := make([]string, 0)
	for _, v := range vs {
		if !matchesAnyGobwas(v, globs) {
			vsf = append(vsf, v)
		}
	}
	return vsf
}

func matchesAnyDoublestar(path string, patterns []string) bool {
	for _, pattern := range patterns {
		matched, err := doublestar.Match(pattern, path)
		if err == nil && matched {
			return true
		}
	}
	return false
}

func matchesAnyGobwas(path string, globs []glob.Glob) bool {
	for _, g := range globs {
		if g.Match(path) {
			return true
		}
	}
	return false
}

func byRoot(vs []string, matcher string) []string {
	if matcher == "" {
		return vs
	}

	matcher = strings.TrimRight(matcher, "/")
	if matcher == "" {
		return vs
	}

	matcher = path.Clean(matcher)
	if matcher == "." {
		return slices.DeleteFunc(slices.Clone(vs), func(v string) bool { return v == "" })
	}

	vsf := make([]string, 0)
	for _, v := range vs {
		v = strings.TrimPrefix(v, "./") // --file can have it too
		if v == matcher || hasDirPrefix(v, matcher) {
			vsf = append(vsf, strings.Replace(v, matcher, ".", 1))
		}
	}
	return vsf
}

func hasDirPrefix(path, dir string) bool {
	if !strings.HasPrefix(path, dir) || len(path) <= len(dir) {
		return false
	}

	switch path[len(dir)] {
	case '/', '\\':
		return true
	default:
		return false
	}
}

// byType filters files by one or more file type predicates.
// To add a new type: add a typeX constant, handle it in parseFileTypeFilter,
// and add the corresponding guard below.
func (f *Filter) byType(fs afero.Fs, vs []string, types []string) []string {
	if len(types) == 0 {
		return vs
	}

	filter := f.parseFileTypeFilter(types)

	vsf := make([]string, 0)
	for _, v := range vs {
		path := f.resolve(v)

		var err error
		var fileInfo os.FileInfo
		lfs, ok := fs.(afero.Lstater)
		if ok {
			fileInfo, _, err = lfs.LstatIfPossible(path)
		} else {
			fileInfo, err = fs.Stat(path)
		}
		if err != nil {
			f.logger.Errorf("Couldn't check file type of %s: %s", v, err)
			continue
		}

		isSymlink := fileInfo.Mode()&os.ModeSymlink != 0
		isExecutable := fileInfo.Mode().Perm()&executableMask != 0
		if filter.simpleTypes&typeSymlink != 0 && !isSymlink {
			continue
		}
		if filter.simpleTypes&typeNotSymlink != 0 && isSymlink {
			continue
		}
		if filter.simpleTypes&typeExecutable != 0 && (!isExecutable || isSymlink) {
			continue
		}
		if filter.simpleTypes&typeNotExecutable != 0 && (isExecutable && !isSymlink) {
			continue
		}

		if filter.simpleTypes&detectTypes != 0 {
			if !fileInfo.Mode().IsRegular() {
				continue
			}

			text := f.checkIsText(path)
			binary := !text

			if filter.simpleTypes&typeText != 0 && binary {
				continue
			}
			if filter.simpleTypes&typeBinary != 0 && text {
				continue
			}
		}

		if len(filter.mimeTypes) != 0 {
			if !fileInfo.Mode().IsRegular() {
				continue
			}

			fileMimeType, err := mimetype.DetectFile(path)
			if err != nil {
				f.logger.Errorf("Couldn't check mime type of file %s: %s", v, err)
				continue
			}
			if !slices.ContainsFunc(filter.mimeTypes, fileMimeType.Is) {
				continue
			}
		}

		vsf = append(vsf, v)
	}

	return vsf
}

// resolve returns the absolute path of a file reported by git, which is always
// relative to the repository root and not to the current working directory.
func (f *Filter) resolve(path string) string {
	if f.RepoRoot == "" || filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(f.RepoRoot, f.Root, path)
}

func (f *Filter) parseFileTypeFilter(types []string) fileTypeFilter {
	var filter fileTypeFilter

	for _, t := range types {
		switch {
		case t == "executable":
			filter.simpleTypes |= typeExecutable
		case t == "symlink":
			filter.simpleTypes |= typeSymlink
		case t == "not executable":
			filter.simpleTypes |= typeNotExecutable
		case t == "not symlink":
			filter.simpleTypes |= typeNotSymlink
		case t == "binary":
			filter.simpleTypes |= typeBinary
		case t == "text":
			filter.simpleTypes |= typeText
		case strings.Contains(t, "/") && mimetype.Lookup(t) != nil:
			filter.mimeTypes = append(filter.mimeTypes, t)
		default:
			f.logger.Warn("Unknown filter type: ", t)
		}
	}

	return filter
}

func (f *Filter) checkIsText(filepath string) bool {
	file, err := f.fs.Open(filepath)
	if err != nil {
		f.logger.Error("Couldn't open file for content detecting: ", err)
		return false
	}
	defer func() {
		if cErr := file.Close(); cErr != nil {
			f.logger.Errorf("Couldn't close file %s after checking its type: %s", filepath, cErr)
		}
	}()

	buf := make([]byte, detectBufSize)
	n, err := io.ReadFull(file, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		f.logger.Error("Couldn't read file for content detecting: ", err)
		return false
	}

	return detectText(buf[:n])
}
