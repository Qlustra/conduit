package layout

import "github.com/qlustra/conduit/internal/fsys"

// ensurePresence checks path safety and kind in a single Lstat pass without
// publishing an observation.
func ensurePresence(path string, kind expectedNodeKind, ctx Context) (bool, error) {
	entry, err := fsys.Inspect(path, kind, ctx.PathSafetyPolicy.toFSYS())
	if err != nil {
		return false, err
	}
	return entry.Present, nil
}

func ensureFile(path string, ctx Context) (ResultCode, error) {
	present, err := ensurePresence(path, expectFile, ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if present {
		return EffectAlreadySatisfied, nil
	}
	created, err := fsys.CreateFileOnly(path, nil, ctx.writeOptions())
	if err != nil {
		return EnsureFailed, err
	}
	if !created {
		return EffectAlreadySatisfied, nil
	}
	return EnsureEnsured, nil
}
