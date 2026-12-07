package wrapper

var cmdStagedFiles = []string{
	"git", "diff", "-z", "--name-only", "--cached", "--diff-filter=ACMR",
}

func (w *Wrapper) StagedFiles() ([]string, error) {
	return w.Files0(cmdStagedFiles)
}
