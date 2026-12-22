package layout

import "github.com/qlustra/conduit/policy"

func (File) ensureKind() policy.Ensure { return policy.EnsureFiles }

// EnsureWithResult ensures a raw file without replacing an existing entry.
func (f File) EnsureWithResult(ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.Validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.EnsurePolicy.Has(f.ensureKind()) {
		return EnsureSkippedPolicy, nil
	}
	return ensureFile(f.Path(), ctx)
}
