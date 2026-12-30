package wrapper

// GlobalHooksPath returns core.hooksPath configured in the global scope,
// including values coming from files pulled in with [include] and [includeIf].
func (w *Wrapper) GlobalHooksPath() string {
	res, _ := w.cmd.cmd([]string{"git", "config", "--global", "--includes", "core.hooksPath"})
	return res
}
