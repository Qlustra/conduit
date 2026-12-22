package layout

import (
	"fmt"

	"github.com/qlustra/conduit/internal/fsys"
)

// Load reads a link's raw target, including dangling links, under ctx.
func (l *Link) Load(ctx Context) (ResultCode, error) {
	if err := validateLocalLoad(ctx); err != nil {
		return EffectFailed, err
	}
	o, err := l.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	if o.disk == DiskMissing {
		return loadMissing(ctx, l.Path(), l.ClearContents)
	}
	target, err := fsys.ReadLink(l.Path(), ctx.PathSafetyPolicy)
	if err != nil {
		return EffectFailed, fmt.Errorf("read link %s: %w", l.Path(), err)
	}
	if l.memory == MemoryDirty && l.target != nil && *l.target != target {
		result, err := loadConflict(ctx, l.Path())
		if err != nil || result != EffectApplied {
			return result, err
		}
	}
	l.target = &target
	l.memory = MemoryLoaded
	return EffectApplied, nil
}
