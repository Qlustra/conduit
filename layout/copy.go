package layout

import (
	"os"

	icopy "github.com/qlustra/conduit/internal/copy"
	"github.com/qlustra/conduit/policy"
)

// CopyOptions configures File and Dir copy operations.
type CopyOptions struct {
	Overwrite        policy.CopyOverwrite
	Symlinks         policy.CopySymlink
	PathSafetyPolicy policy.PathSafety
	PreserveMode     bool
	FileMode         os.FileMode
	DirMode          os.FileMode
}

// DefaultCopyOptions preserves source modes and symlinks and fails if the
// destination already exists.
var DefaultCopyOptions = CopyOptions{
	Overwrite:        policy.CopyOverwriteFail,
	Symlinks:         policy.CopySymlinkPreserve,
	PathSafetyPolicy: policy.RejectSymlinkParents,
	PreserveMode:     true,
}

func (opts CopyOptions) toCopyOptions() icopy.Options {
	return icopy.Options{
		Overwrite:       opts.Overwrite,
		Symlinks:        opts.Symlinks,
		Safety:          opts.PathSafetyPolicy,
		PreserveMode:    opts.PreserveMode,
		FileMode:        opts.FileMode,
		DirMode:         opts.DirMode,
		DefaultFileMode: DefaultContext.FileMode,
		DefaultDirMode:  DefaultContext.DirMode,
	}
}
