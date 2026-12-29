package wrapper

import (
	"cmp"
	"strings"
)

var cmdPushFilesBase = []string{
	"git", "diff", "-z", "--name-only", "HEAD", "@{push}",
}

var cmdPushFilesHead = []string{
	"git", "diff", "-z", "--name-only", // origin/main...HEAD
}

var cmdLsTreeFilesHead = []string{
	"git", "ls-tree", "-z", "-r", "--name-only", "HEAD",
}

// PushFiles returns the list of files changed between the local branch
// and the remote branch.
//
// The list of files will be the best effort of:
// 1. Trying to compare current HEAD with @{push} ref
// 2. Trying to compare current HEAD with <remote>/<baseBranch>, if baseBranch is not empty
// 3. Trying to compare current HEAD with the default branch of the remote
// 4. Returning all files known to Git.
func (w *Wrapper) PushFiles(baseBranch string) ([]string, error) {
	// Upstream can be unset, do not log the failure as an error
	lines, err := w.cmd.OnlyDebugLogs().cmdList0(cmdPushFilesBase)
	if err == nil { // ignoring error for best effort
		return w.existingFilepaths(lines), nil
	}

	if len(w.cache.headBranch) == 0 {
		w.cache.headBranch = w.resolveHeadBranch()
	}

	if len(baseBranch) != 0 {
		// Look for the base branch in the same remote as the default branch
		remote, _, _ := strings.Cut(w.cache.headBranch, "/")
		ref := "refs/remotes/" + cmp.Or(remote, "origin") + "/" + baseBranch
		lines, err = w.cmd.OnlyDebugLogs().cmdList0(append(cmdPushFilesHead, ref+"...HEAD", "--"))
		if err == nil { // ignoring error for best effort
			return w.existingFilepaths(lines), nil
		}
	}

	if len(w.cache.headBranch) != 0 {
		lines, err = w.cmd.OnlyDebugLogs().cmdList0(append(cmdPushFilesHead, w.cache.headBranch+"...HEAD", "--"))
		if err == nil { // ignoring error for best effort
			return w.existingFilepaths(lines), nil
		}
	}

	// Nothing has been pushed yet or upstream is not set
	return w.Files0(cmdLsTreeFilesHead)
}
