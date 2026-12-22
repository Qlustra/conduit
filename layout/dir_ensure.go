package layout

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/qlustra/conduit/policy"
)

func (Dir) ensureKind() policy.Ensure { return policy.EnsureDirs }

// EnsureWithResult ensures the directory without reporting it.
func (d Dir) EnsureWithResult(ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.Validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.EnsurePolicy.Has(d.ensureKind()) {
		return EnsureSkippedPolicy, nil
	}
	present, err := ensurePresence(d.Path(), expectDir, ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if present {
		return EffectAlreadySatisfied, nil
	}
	if err := os.MkdirAll(filepath.Dir(d.Path()), ctx.DirMode); err != nil {
		return EnsureFailed, err
	}
	if err := os.Mkdir(d.Path(), ctx.DirMode); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return EnsureFailed, err
		}
		present, checkErr := ensurePresence(d.Path(), expectDir, ctx)
		if checkErr != nil {
			return EnsureFailed, checkErr
		}
		if !present {
			return EnsureFailed, err
		}
		return EffectAlreadySatisfied, nil
	}
	return EnsureEnsured, nil
}
