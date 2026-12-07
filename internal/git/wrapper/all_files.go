package wrapper

var cmdAllFiles = []string{"git", "ls-files", "-z", "--cached"}

func (w *Wrapper) AllFiles() ([]string, error) {
	return w.Files0(cmdAllFiles)
}
