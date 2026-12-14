package layout

import (
	"bytes"
	"fmt"
)

// Load observes and loads disk content according to ctx without accepting a baseline.
func (f *Format[T, C]) Load(ctx Context) (ResultCode, error) {
	if err := validateLocalLoad(ctx); err != nil {
		return EffectFailed, err
	}
	o, err := f.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	if o.disk == DiskMissing {
		return loadMissing(ctx, f.Path(), f.ClearContents)
	}
	data, err := readFileContent(f.Path())
	if err != nil {
		return EffectFailed, fmt.Errorf("load %s: %w", f.Path(), err)
	}
	if f.memory == MemoryDirty && f.content != nil {
		intended, err := f.codec().Marshal(*f.content)
		if err != nil {
			return EffectFailed, fmt.Errorf("encode intent %s: %w", f.Path(), err)
		}
		if !bytes.Equal(intended, data) {
			result, err := loadConflict(ctx, f.Path())
			if err != nil || result != EffectApplied {
				return result, err
			}
		}
	}
	value, err := f.codec().Unmarshal(data)
	if err != nil {
		return EffectFailed, fmt.Errorf("decode %s: %w", f.Path(), err)
	}
	f.content = &value
	f.memory = MemoryLoaded
	return EffectApplied, nil
}
