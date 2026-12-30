package wrapper

func (w *Wrapper) UnsetLocalHooksPath() error {
	return w.unsetHooksPath("--local")
}
