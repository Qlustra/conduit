package layout

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/qlustra/conduit/policy"
)

func (Link) ensureKind() policy.Ensure { return policy.EnsureStateful }

// Ensure creates a missing link from its cached target without invoking Seed.
func (l *Link) Ensure(ctx Context) error {
	_, err := l.EnsureWithResult(ctx)
	return err
}

// EnsureWithResult preserves an existing link and never creates its referent.
func (l *Link) EnsureWithResult(ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.Validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.EnsurePolicy.Has(l.ensureKind()) {
		return EnsureSkippedPolicy, nil
	}
	o, err := l.Observe(ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if o.disk == DiskPresent {
		return EffectAlreadySatisfied, nil
	}
	if l.target == nil {
		return EnsureFailed, ErrEnsureNoTarget
	}
	if err := guardPathMutation(l.Path(), ctx.PathSafetyPolicy, expectLink); err != nil {
		return EnsureFailed, err
	}
	if err := os.MkdirAll(filepath.Dir(l.Path()), ctx.DirMode); err != nil {
		return EnsureFailed, err
	}
	if err := os.Symlink(*l.target, l.Path()); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return EnsureFailed, err
		}
		present, checkErr := ensurePresence(l.Path(), expectLink, ctx)
		if checkErr != nil {
			return EnsureFailed, checkErr
		}
		if !present {
			return EnsureFailed, err
		}
		return EffectAlreadySatisfied, nil
	}
	post, err := l.Observe(ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if post.disk != DiskPresent {
		return EnsureFailed, fmt.Errorf("created link missing during observation: %s", l.Path())
	}
	l.acceptBaseline(post)
	l.markSynced()
	return EnsureEnsured, nil
}
