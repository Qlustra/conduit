package layout

// EnsureWithResult ensures a raw file without replacing an existing entry.
func (f File) EnsureWithResult(ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.EnsurePolicy.allowsFile() {
		return EnsureSkippedPolicy, nil
	}
	return ensureFile(f.Path(), ctx)
}
