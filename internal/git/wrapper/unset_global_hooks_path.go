package wrapper

func (w *Wrapper) UnsetGlobalHooksPath() error {
	return w.unsetHooksPath("--global")
}
