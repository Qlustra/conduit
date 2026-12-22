package layout

import (
	"os"

	icopy "github.com/qlustra/conduit/internal/copy"
)

// CopySymlinkPolicy controls how copy helpers handle symlinks encountered in
// the source tree.
type CopySymlinkPolicy uint8

const (
	// CopySymlinkPreserve recreates symlinks as symlinks using the raw source
	// target string.
	CopySymlinkPreserve CopySymlinkPolicy = iota

	// CopySymlinkFollow copies the payload reached through the symlink instead of
	// preserving the symlink entry.
	CopySymlinkFollow

	// CopySymlinkReject fails when a symlink is encountered.
	CopySymlinkReject
)

// CopyOverwritePolicy controls what copy helpers do when the destination
// already exists.
type CopyOverwritePolicy uint8

const (
	// CopyOverwriteFail returns an error when the destination already exists.
	CopyOverwriteFail CopyOverwritePolicy = iota

	// CopyOverwriteReplace removes the existing destination before copying.
	CopyOverwriteReplace
)

// CopyOptions configures File and Dir copy helpers.
//
// Select a path safety policy explicitly, or use DefaultCopyOptions.
type CopyOptions struct {
	Overwrite        CopyOverwritePolicy
	Symlinks         CopySymlinkPolicy
	PathSafetyPolicy PathSafetyPolicy
	PreserveMode     bool
	FileMode         os.FileMode
	DirMode          os.FileMode
}

// DefaultCopyOptions preserves source modes and symlinks and fails if the
// destination already exists.
var DefaultCopyOptions = CopyOptions{
	Overwrite:        CopyOverwriteFail,
	Symlinks:         CopySymlinkPreserve,
	PathSafetyPolicy: PathSafetyRejectSymlinkParents,
	PreserveMode:     true,
}

func (opts CopyOptions) toInternal() icopy.Options {
	return icopy.Options{
		Overwrite:       icopy.OverwritePolicy(opts.Overwrite),
		Symlinks:        icopy.SymlinkPolicy(opts.Symlinks),
		Safety:          opts.PathSafetyPolicy.toFSYS(),
		PreserveMode:    opts.PreserveMode,
		FileMode:        opts.FileMode,
		DirMode:         opts.DirMode,
		DefaultFileMode: DefaultContext.FileMode,
		DefaultDirMode:  DefaultContext.DirMode,
	}
}
