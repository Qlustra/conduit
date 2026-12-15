package layout

import (
	"os"
	"path/filepath"
)

// Save writes the cached raw link target.
func (l *Link) Save(ctx Context) (ResultCode, error) {
	if err := validateLocalSave(ctx); err != nil {
		return EffectFailed, err
	}
	o, err := l.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	if l.target == nil {
		return EffectFailed, ErrSaveNoTarget
	}
	if o.disk == DiskPresent {
		target, err := os.Readlink(l.Path())
		if err != nil {
			return EffectFailed, err
		}
		if target == *l.target {
			l.acceptBaseline(o)
			l.markSynced()
			return EffectAlreadySatisfied, nil
		}
	}
	result, err := saveMutationAllowed(ctx, l.Path(), l.Baseline(), o)
	if err != nil || result != EffectApplied {
		return result, err
	}
	if err := guardPathMutation(l.Path(), ctx.pathSafetyPolicy(), expectLink); err != nil {
		return EffectFailed, err
	}
	if err := os.MkdirAll(filepath.Dir(l.path), ctx.DirMode); err != nil {
		return EffectFailed, err
	}
	l.applyObservation(Observation{})
	if err := l.replace(*l.target); err != nil {
		return EffectFailed, err
	}
	post, err := l.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	l.acceptBaseline(post)
	l.markSynced()
	return EffectApplied, nil
}
