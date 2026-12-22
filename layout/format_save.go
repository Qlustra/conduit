package layout

import (
	"bytes"
	"fmt"
)

// Save writes cached typed content, or an empty file when content is absent.
func (f *Format[T, C]) Save(ctx Context) (ResultCode, error) {
	if err := validateLocalSave(ctx); err != nil {
		return EffectFailed, err
	}
	o, err := f.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	var data []byte
	if f.content != nil {
		data, err = f.codec().Marshal(*f.content)
		if err != nil {
			return EffectFailed, fmt.Errorf("encode intent %s: %w", f.Path(), err)
		}
	}
	if o.disk == DiskPresent {
		disk, err := readFileContent(f.Path())
		if err != nil {
			return EffectFailed, err
		}
		if bytes.Equal(data, disk) {
			f.acceptBaseline(o)
			f.markSynced()
			return EffectAlreadySatisfied, nil
		}
	}
	result, err := saveMutationAllowed(ctx, f.Path(), f.Baseline(), o)
	if err != nil || result != EffectApplied {
		return result, err
	}
	if err := validateWritePolicies(ctx); err != nil {
		return EffectFailed, err
	}
	if err := f.File.WriteBytes(data, ctx); err != nil {
		return EffectFailed, err
	}
	post, err := f.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	if post.disk != DiskPresent {
		return EffectFailed, fmt.Errorf("saved file missing during observation: %s", f.Path())
	}
	f.acceptBaseline(post)
	f.markSynced()
	return EffectApplied, nil
}
