package layout

import (
	"fmt"

	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

func (Format[T, C]) ensureKind() policy.Ensure { return policy.EnsureStateful }

// Ensure materializes cached content without invoking Seed.
func (f *Format[T, C]) Ensure(ctx Context) error {
	_, err := f.EnsureWithResult(ctx)
	return err
}

// EnsureWithResult creates a missing backing file and accepts its observed baseline.
func (f *Format[T, C]) EnsureWithResult(ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.Validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.EnsurePolicy.Has(f.ensureKind()) {
		return EnsureSkippedPolicy, nil
	}
	o, err := f.Observe(ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if o.disk == DiskPresent {
		return EffectAlreadySatisfied, nil
	}
	if err := validateWritePolicies(ctx); err != nil {
		return EnsureFailed, err
	}
	var data []byte
	if f.content != nil {
		data, err = f.codec().Marshal(*f.content)
		if err != nil {
			return EnsureFailed, fmt.Errorf("encode intent %s: %w", f.Path(), err)
		}
	}
	created, err := fsys.CreateFileOnly(f.Path(), data, ctx.writeOptions())
	if err != nil {
		return EnsureFailed, err
	}
	if !created {
		return EffectAlreadySatisfied, nil
	}
	post, err := f.Observe(ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if post.disk != DiskPresent {
		return EnsureFailed, fmt.Errorf("created file missing during observation: %s", f.Path())
	}
	f.acceptBaseline(post)
	f.markSynced()
	return EnsureEnsured, nil
}
