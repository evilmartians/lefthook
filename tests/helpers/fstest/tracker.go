package fstest

import "github.com/spf13/afero"

type OpenTracker struct {
	afero.Fs
	OpenFiles int
}

func (fs *OpenTracker) Open(name string) (afero.File, error) {
	file, err := fs.Fs.Open(name)
	if err != nil {
		return nil, err
	}
	fs.OpenFiles++
	return &trackedFile{File: file, fs: fs}, nil
}

type trackedFile struct {
	afero.File
	fs *OpenTracker
}

func (f *trackedFile) Close() error {
	f.fs.OpenFiles--
	return f.File.Close()
}
