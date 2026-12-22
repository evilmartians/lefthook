package filter

import (
	"errors"
	"fmt"
	"io"
	"os"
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

func (f *Filter) Apply(files []string) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}

	b := logger.NewBuilder(f.logger).
		WithPrefix("[lefthook] ").
		WithLevel(logger.LevelDebug).
		WriteLines("filtered [ ]: ", files)

	var err error
	files, err = byGlob(files, f.Glob, f.GlobMatcher)
	if err != nil {
		return nil, err
	}
	files, err = byExclude(files, f.ExcludeFiles, f.GlobMatcher)
	if err != nil {
		return nil, err
	}
	files = byRoot(files, f.Root)
	files = f.byType(f.fs, files, f.FileTypes)

	b.WriteLines("filtered [x]: ", files).
		Log()

	return files, nil
}

func byGlob(vs []string, matchers []string, globMatcher string) ([]string, error) {
	if len(matchers) == 0 {
		return vs, nil
	}

	var hasNonEmpty bool
	vsf := make([]string, 0)
	seen := make(map[string]struct{})
	for _, matcher := range matchers {
		if len(matcher) == 0 {
			continue
		}

		hasNonEmpty = true
		matched, err := matchFiles(vs, matcher, globMatcher)
		if err != nil {
			return nil, err
		}
		for _, file := range matched {
			if _, ok := seen[file]; ok {
				continue
			}
			seen[file] = struct{}{}
			vsf = append(vsf, file)
		}
	}

	if !hasNonEmpty {
		return vs, nil
	}

	return vsf, nil
}

func matchFiles(vs []string, matcher string, globMatcher string) ([]string, error) {
	if globMatcher == "doublestar" {
		return matchFilesDoublestar(vs, matcher)
	}

	return matchFilesGobwas(vs, matcher)
}

func matchFilesDoublestar(vs []string, matcher string) ([]string, error) {
	var matched []string
	lowerMatcher := strings.ToLower(matcher)
	for _, v := range vs {
		isMatched, err := doublestar.Match(lowerMatcher, strings.ToLower(v))
		if err != nil {
			return nil, fmt.Errorf("invalid glob pattern %q: %w", matcher, err)
		}
		if isMatched {
			matched = append(matched, v)
		}
	}
	return matched, nil
}

func matchFilesGobwas(vs []string, matcher string) ([]string, error) {
	var matched []string
	g, err := glob.Compile(strings.ToLower(matcher))
	if err != nil {
		return nil, fmt.Errorf("invalid glob pattern %q: %w", matcher, err)
	}
	for _, v := range vs {
		if g.Match(strings.ToLower(v)) {
			matched = append(matched, v)
		}
	}
	return matched, nil
}

func byExclude(vs []string, exclude []string, globMatcher string) ([]string, error) {
	if len(exclude) == 0 {
		return vs, nil
	}

	if globMatcher == "doublestar" {
		return byExcludeDoublestar(vs, exclude)
	}
	return byExcludeGobwas(vs, exclude)
}

func byExcludeDoublestar(vs []string, exclude []string) ([]string, error) {
	vsf := make([]string, 0)
	for _, v := range vs {
		matched, err := matchesAnyDoublestar(v, exclude)
		if err != nil {
			return nil, err
		}
		if !matched {
			vsf = append(vsf, v)
		}
	}
	return vsf, nil
}

func byExcludeGobwas(vs []string, exclude []string) ([]string, error) {
	globs := make([]glob.Glob, 0, len(exclude))
	for _, name := range exclude {
		g, err := glob.Compile(name)
		if err != nil {
			return nil, fmt.Errorf("invalid exclude glob pattern %q: %w", name, err)
		}
		globs = append(globs, g)
	}

	vsf := make([]string, 0)
	for _, v := range vs {
		if !matchesAnyGobwas(v, globs) {
			vsf = append(vsf, v)
		}
	}
	return vsf, nil
}

func matchesAnyDoublestar(path string, patterns []string) (bool, error) {
	for _, pattern := range patterns {
		matched, err := doublestar.Match(pattern, path)
		if err != nil {
			return false, fmt.Errorf("invalid exclude glob pattern %q: %w", pattern, err)
		}
		if matched {
			return true, nil
		}
	}
	return false, nil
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

	vsf := make([]string, 0)
	for _, v := range vs {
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
