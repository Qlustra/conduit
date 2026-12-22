package layout

import (
	"fmt"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/policy"
)

// FileLink is a Link that exposes the resolved target as a File handle.
type FileLink struct {
	Link
	carrier.FileLinkRole
}

// TargetFile returns a checked handle for the cached target, even if it is missing.
func (l FileLink) TargetFile(safety policy.PathSafety) (File, error) {
	path, ok := l.ResolvedTargetPath()
	if !ok {
		return File{}, fmt.Errorf("link target is not loaded")
	}
	if err := l.validateTarget(safety, expectFile); err != nil {
		return File{}, err
	}
	return NewFile(path), nil
}

// MustTargetFile returns the checked target or panics on error.
func (l FileLink) MustTargetFile(safety policy.PathSafety) File {
	target, err := l.TargetFile(safety)
	if err != nil {
		panic(err)
	}
	return target
}

// Validate checks the link and any cached target without loading either.
func (l FileLink) Validate(opts ValidateOptions) error {
	if err := l.Link.Validate(opts); err != nil {
		return err
	}
	return l.validateTarget(opts.PathSafetyPolicy, expectFile)
}
