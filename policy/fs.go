package policy

import (
	"fmt"
	"os"
)

// PathSafety controls how filesystem operations treat symlinks encountered
// while resolving parent path segments.
type PathSafety uint8

const (
	// RejectSymlinkParents rejects existing symlink parents during path resolution.
	RejectSymlinkParents PathSafety = iota + 1

	// FollowSymlinks preserves path-following behavior through symlink parents.
	FollowSymlinks
)

// Validate rejects unspecified and unknown path-safety selections.
func (p PathSafety) Validate() error {
	if p != RejectSymlinkParents && p != FollowSymlinks {
		return fmt.Errorf("invalid PathSafetyPolicy %d", p)
	}
	return nil
}

// Write controls how file writes replace destination content.
type Write uint8

const (
	// WriteDirect writes the destination path directly.
	WriteDirect Write = iota + 1

	// WriteAtomicReplace stages data in a temporary file, then atomically
	// replaces the destination when the filesystem supports it.
	WriteAtomicReplace
)

// Validate rejects unspecified and unknown write modes.
func (p Write) Validate() error {
	if p != WriteDirect && p != WriteAtomicReplace {
		return fmt.Errorf("unsupported write policy %d", p)
	}
	return nil
}

// TempPlacement controls where atomic writes create their temporary file.
type TempPlacement uint8

const (
	// TempSystem creates temporary files in the system temp directory.
	TempSystem TempPlacement = iota + 1

	// TempDir creates temporary files in Context.TempDir.
	TempDir

	// TempAdjacent creates temporary files next to the destination file.
	TempAdjacent
)

// Validate rejects unspecified and unknown temp-file placements.
func (p TempPlacement) Validate() error {
	if p != TempSystem && p != TempDir && p != TempAdjacent {
		return fmt.Errorf("unsupported temp file placement %d", p)
	}
	return nil
}

// Open controls creation flags added by file open helpers.
type Open uint8

const (
	// OpenExisting adds no creation flags.
	OpenExisting Open = iota + 1

	// OpenOrCreate adds os.O_CREATE.
	OpenOrCreate

	// OpenOrCreateExclusive adds os.O_CREATE and os.O_EXCL.
	OpenOrCreateExclusive
)

// Validate rejects unspecified and unknown open policies.
func (p Open) Validate() error {
	_, err := p.Flags()
	return err
}

// Flags converts p into its os.OpenFile creation flags.
func (p Open) Flags() (int, error) {
	switch p {
	case OpenExisting:
		return 0, nil
	case OpenOrCreate:
		return os.O_CREATE, nil
	case OpenOrCreateExclusive:
		return os.O_CREATE | os.O_EXCL, nil
	default:
		return 0, fmt.Errorf("unsupported open policy %d", p)
	}
}

// CopySymlink controls how copy operations handle symlinks encountered in the
// source tree.
type CopySymlink uint8

const (
	// CopySymlinkPreserve recreates symlinks using the raw source target string.
	CopySymlinkPreserve CopySymlink = iota + 1

	// CopySymlinkFollow copies the payload reached through the symlink.
	CopySymlinkFollow

	// CopySymlinkReject fails when a symlink is encountered.
	CopySymlinkReject
)

// Validate rejects unspecified and unknown copy symlink policies.
func (p CopySymlink) Validate() error {
	switch p {
	case CopySymlinkPreserve, CopySymlinkFollow, CopySymlinkReject:
		return nil
	default:
		return fmt.Errorf("unsupported symlink policy %d", p)
	}
}

// CopyOverwrite controls what copy operations do when the destination exists.
type CopyOverwrite uint8

const (
	// CopyOverwriteFail returns an error when the destination already exists.
	CopyOverwriteFail CopyOverwrite = iota + 1

	// CopyOverwriteReplace removes the existing destination before copying.
	CopyOverwriteReplace
)

// Validate rejects unspecified and unknown copy overwrite policies.
func (p CopyOverwrite) Validate() error {
	switch p {
	case CopyOverwriteFail, CopyOverwriteReplace:
		return nil
	default:
		return fmt.Errorf("unsupported overwrite policy %d", p)
	}
}
