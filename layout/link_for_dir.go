package layout

import (
	"fmt"

	"github.com/qlustra/conduit/internal/carrier"
)

// DirLink is a Link that exposes the resolved target as a Dir handle.
type DirLink struct {
	Link
	carrier.DirLinkRole
}

// TargetDir returns a checked handle for the cached target, even if it is missing.
func (l DirLink) TargetDir(policy PathSafetyPolicy) (Dir, error) {
	path, ok := l.ResolvedTargetPath()
	if !ok {
		return Dir{}, fmt.Errorf("link target is not loaded")
	}
	if err := l.validateTarget(policy, expectDir); err != nil {
		return Dir{}, err
	}
	return NewDir(path), nil
}

// MustTargetDir returns the checked target or panics on error.
func (l DirLink) MustTargetDir(policy PathSafetyPolicy) Dir {
	target, err := l.TargetDir(policy)
	if err != nil {
		panic(err)
	}
	return target
}

// Validate checks the link and any cached target without loading either.
func (l DirLink) Validate(opts ValidateOptions) error {
	if err := l.Link.Validate(opts); err != nil {
		return err
	}
	return l.validateTarget(opts.PathSafetyPolicy, expectDir)
}
