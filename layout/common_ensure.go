package layout

import (
	"errors"
	"fmt"
	"os"
)

// ensurePresence checks path safety and kind without publishing an observation.
func ensurePresence(path string, kind expectedNodeKind, ctx Context) (bool, error) {
	if err := guardPathMutation(path, ctx.PathSafetyPolicy, kind); err != nil {
		return false, err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	valid := kind == expectFile && info.Mode().IsRegular() || kind == expectDir && info.IsDir() ||
		kind == expectLink && info.Mode()&os.ModeSymlink != 0
	if !valid {
		return false, fmt.Errorf("unexpected entry kind at %s", path)
	}
	return true, nil
}

func ensureFile(path string, ctx Context) (ResultCode, error) {
	present, err := ensurePresence(path, expectFile, ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if present {
		return EffectAlreadySatisfied, nil
	}
	created, err := createFileOnly(path, nil, ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if !created {
		return EffectAlreadySatisfied, nil
	}
	return EnsureEnsured, nil
}
