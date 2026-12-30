package layout

import (
	"encoding/hex"
	"errors"
	"hash"
	"os"
	"time"

	"github.com/qlustra/conduit/internal/composition/binding"
	icopy "github.com/qlustra/conduit/internal/copy"
	"github.com/qlustra/conduit/internal/fingerprint"
	"github.com/qlustra/conduit/internal/fsys"
	ihash "github.com/qlustra/conduit/internal/hash"
	"github.com/qlustra/conduit/policy"
)

// File is a regular file handle with optional last-observed evidence.
//
// A File may be created directly or attached to a composed layout. When it is
// attached through ComposeLayout, it can also report declared-path and
// compose-base-relative metadata in addition to its filesystem path.
type File struct {
	node
	fileRole
}

// NewFile returns a standalone file handle for path.
func NewFile(path string) File {
	return newFileWithCompose(path, "", false)
}

func newFileWithCompose(path string, composeBase string, composed bool) File {
	file := File{
		node: node{
			path: cleanBoundPath(path),
		},
	}
	if composed {
		file.compositionAnchor = binding.WithBase(composeBase)
	}
	return file
}

// Validate reports an error when Path exists but is not a regular file, or
// when validation policy rejects any symlink parent in the path.
func (f File) Validate(opts ValidateOptions) error {
	return f.node.validate(opts, expectFile)
}

// Observe acquires and publishes fresh file evidence.
func (f *File) Observe(ctx Context) (Observation, error) {
	return f.node.updateObservation(expectFile, ctx)
}

// Fingerprint returns a stateful fingerprint bound to the file.
func (f File) Fingerprint() FileFingerprint {
	return FileFingerprint{file: f}
}

// Hash reads the file into h and returns the digest bytes.
func (f File) Hash(ctx Context, h hash.Hash) ([]byte, error) {
	handle, err := f.OpenRead(ctx, policy.OpenExisting)
	if err != nil {
		return nil, err
	}

	sum, hashErr := ihash.Reader(handle, h)
	closeErr := handle.Close()
	if hashErr != nil {
		return nil, hashErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return sum, nil
}

// HashHex reads the file into h and returns the digest as lowercase hex.
func (f File) HashHex(ctx Context, h hash.Hash) (string, error) {
	sum, err := f.Hash(ctx, h)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(sum), nil
}

// Stat inspects the file path under ctx.PathSafetyPolicy and returns its
// os.FileInfo. It rejects symlink leaves, non-regular entries, and missing paths.
func (f File) Stat(ctx Context) (os.FileInfo, error) {
	return f.node.stat(ctx, expectFile)
}

// ReadBytes reads the file contents under ctx.PathSafetyPolicy, rejecting
// symlink leaves, non-regular files, and disallowed symlink parents.
func (f File) ReadBytes(ctx Context) ([]byte, error) {
	if err := ctx.PathSafetyPolicy.Validate(); err != nil {
		return nil, err
	}
	return fsys.ReadFile(f.path, ctx.PathSafetyPolicy)
}

// ReadBytesIfExists reads the file when present under ctx.PathSafetyPolicy and
// returns ok == false when it is missing.
func (f File) ReadBytesIfExists(ctx Context) ([]byte, bool, error) {
	data, err := f.ReadBytes(ctx)
	if err == nil {
		return data, true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	return nil, false, err
}

// Ensure

// Ensure creates parent directories and creates the file when it is missing.
//
// Existing contents are preserved.
func (f File) Ensure(ctx Context) error {
	_, err := f.EnsureWithResult(ctx)
	return err
}

// Copy

// CopyToPath copies the file payload onto the exact destination path.
func (f File) CopyToPath(path string, opts CopyOptions) error {
	return icopy.File(f.Path(), path, opts.toCopyOptions())
}

// CopyToFile copies the file payload onto dst.Path().
func (f File) CopyToFile(dst File, opts CopyOptions) error {
	return f.CopyToPath(dst.Path(), opts)
}

// CopyIntoDir copies the file under dir using the source basename.
func (f File) CopyIntoDir(dir Dir, opts CopyOptions) error {
	return f.CopyToPath(dir.File(f.Base()).Path(), opts)
}

// Chown applies os.Chown to the file path after checking path safety and kind.
func (f File) Chown(uid int, gid int, ctx Context) error {
	return f.node.chown(uid, gid, ctx, expectFile)
}

// Chmod changes the file mode using os.Chmod.
func (f File) Chmod(mode os.FileMode, ctx Context) error {
	return f.node.chmod(mode, ctx, expectFile)
}

// Chtimes changes the file access and modification times using os.Chtimes.
func (f File) Chtimes(atime time.Time, mtime time.Time, ctx Context) error {
	if err := guardPathMutation(f.Path(), ctx.pathSafetyPolicy(), expectFile); err != nil {
		return err
	}
	return os.Chtimes(f.Path(), atime, mtime)
}

// IsExecutable reports whether Path currently points to an executable regular
// file under ctx.PathSafetyPolicy. Missing and non-regular entries return
// false, nil; policy, empty-path, symlink-parent, and stat errors are returned.
func (f File) IsExecutable(ctx Context) (bool, error) {
	if err := guardPathParents(f.Path(), ctx.pathSafetyPolicy()); err != nil {
		return false, err
	}
	info, err := os.Lstat(f.Path())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0, nil
}

// Ext returns the final extension including the leading dot.
func (f File) Ext() string {
	_, ext := splitBaseExt(f.Base())
	return ext
}

func (File) ensureKind() policy.Ensure { return policy.EnsureFiles }

// EnsureWithResult ensures a raw file without replacing an existing entry.
func (f File) EnsureWithResult(ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.Validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.EnsurePolicy.Has(f.ensureKind()) {
		return EnsureSkippedPolicy, nil
	}
	return ensureFile(f.Path(), ctx)
}

// FileFingerprint is a stateful file observer for change detection bound to a File.
//
// It keeps the current and previous successful observations of a File's disk
// presence, size, modification time, and content checksum so callers can ask
// whether the file changed since the last scan.
type FileFingerprint struct {
	file    File
	tracker fingerprint.Tracker
}

func diskStateFromFingerprint(s fingerprint.State) DiskState {
	switch s {
	case fingerprint.Missing:
		return DiskMissing
	case fingerprint.Present:
		return DiskPresent
	default:
		return DiskUnknown
	}
}

func (fp FileFingerprint) File() File { return fp.file }
func (fp FileFingerprint) DiskState() DiskState {
	return diskStateFromFingerprint(fp.tracker.DiskState())
}
func (fp FileFingerprint) PreviousDiskState() DiskState {
	return diskStateFromFingerprint(fp.tracker.PreviousDiskState())
}
func (fp FileFingerprint) HasKnownDiskState() bool { return fp.tracker.HasKnownDiskState() }
func (fp FileFingerprint) HasPreviousKnownDiskState() bool {
	return fp.tracker.HasPreviousKnownDiskState()
}
func (fp FileFingerprint) WasObservedOnDisk() bool { return fp.tracker.WasObservedOnDisk() }
func (fp FileFingerprint) WasPreviouslyObservedOnDisk() bool {
	return fp.tracker.WasPreviouslyObservedOnDisk()
}
func (fp FileFingerprint) Size() int64                { return fp.tracker.Size() }
func (fp FileFingerprint) PreviousSize() int64        { return fp.tracker.PreviousSize() }
func (fp FileFingerprint) ModTime() time.Time         { return fp.tracker.ModTime() }
func (fp FileFingerprint) PreviousModTime() time.Time { return fp.tracker.PreviousModTime() }
func (fp FileFingerprint) Checksum() string           { return fp.tracker.Checksum() }
func (fp FileFingerprint) PreviousChecksum() string   { return fp.tracker.PreviousChecksum() }
func (fp FileFingerprint) Changed() bool              { return fp.tracker.Changed() }
func (fp FileFingerprint) PresenceChanged() bool      { return fp.tracker.PresenceChanged() }
func (fp FileFingerprint) ChangedMetadata() bool      { return fp.tracker.ChangedMetadata() }
func (fp FileFingerprint) ChangedContent() bool       { return fp.tracker.ChangedContent() }

// Scan refreshes both metadata and content observations under ctx.PathSafetyPolicy.
func (fp *FileFingerprint) Scan(ctx Context) (DiskState, error) {
	return fp.ScanContent(ctx)
}

// ScanMetadata refreshes size and modification-time observation state under
// ctx.PathSafetyPolicy.
func (fp *FileFingerprint) ScanMetadata(ctx Context) (DiskState, error) {
	state, err := fp.tracker.ScanMetadata(fp.file.Path(), ctx.PathSafetyPolicy)
	return diskStateFromFingerprint(state), err
}

// ScanContent refreshes metadata and SHA-256 content checksum state under
// ctx.PathSafetyPolicy.
func (fp *FileFingerprint) ScanContent(ctx Context) (DiskState, error) {
	state, err := fp.tracker.ScanContent(fp.file.Path(), ctx.PathSafetyPolicy)
	return diskStateFromFingerprint(state), err
}
