package layout

import "os"

func ensureExecutable(e Exec, ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.EnsurePolicy.allowsExec() {
		return EnsureSkippedPolicy, nil
	}
	ctx.FileMode = e.executableMode(ctx)
	result, err := ensureFile(e.Path(), ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if err := os.Chmod(e.Path(), ctx.FileMode); err != nil {
		return EnsureFailed, err
	}
	return result, nil
}
