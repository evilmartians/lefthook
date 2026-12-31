package wrapper

// LocalHooksPath returns core.hooksPath configured in the local scope,
// including values coming from files pulled in with [include] and [includeIf].
func (w *Wrapper) LocalHooksPath() string {
	res, _ := w.cmd.cmd([]string{"git", "config", "--local", "--includes", "core.hooksPath"})
	return res
}
