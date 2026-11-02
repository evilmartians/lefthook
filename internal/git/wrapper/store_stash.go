package wrapper

import (
	"os"
	"strconv"
)

// backupRefPrefix keeps backups out of the stash list, which all worktrees
// share, so a cleanup can only ever delete its own backup.
const backupRefPrefix = "refs/lefthook/backup/"

var cmdCreateStash = []string{"git", "stash", "create"}

func (w *Wrapper) StoreStash() error {
	stashHash, err := w.cmd.cmd(cmdCreateStash)
	if err != nil {
		return err
	}

	// Two runs can create the same stash hash (same commit, same changes, same
	// second), so the process id keeps their refs apart.
	ref := backupRefPrefix + stashHash + "-" + strconv.Itoa(os.Getpid())
	_, err = w.cmd.cmd([]string{
		"git",
		"update-ref",
		ref,
		stashHash,
		"",
	})
	if err != nil {
		return err
	}

	w.cache.backupStashHash = stashHash
	w.cache.backupRef = ref

	return nil
}
