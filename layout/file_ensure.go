package layout

import "github.com/qlustra/conduit/policy"

// EnsureWithResult ensures a raw file without replacing an existing entry.
func (f File) EnsureWithResult(ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.Validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.EnsurePolicy.Has(policy.EnsureFiles) {
		return EnsureSkippedPolicy, nil
	}
	return ensureFile(f.Path(), ctx)
}
