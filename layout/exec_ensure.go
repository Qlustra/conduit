package layout

import (
	"os"

	"github.com/qlustra/conduit/policy"
)

func (Exec) ensureKind() policy.Ensure { return policy.EnsureExecs }

func ensureExecutable(e Exec, ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.Validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.EnsurePolicy.Has(e.ensureKind()) {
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
