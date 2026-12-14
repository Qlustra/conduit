package layout

import (
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"os"
	"path/filepath"

	"github.com/qlustra/conduit/internal/carrier"
)

// File is a regular file handle with optional last-observed evidence.
//
// A File may be created directly or attached to a composed layout. When it is
// attached through ComposeLayout, it can also report declared-path and
// compose-base-relative metadata in addition to its filesystem path.
type File struct {
	node
	carrier.FileRole
}

// NewFile returns a standalone file handle for path.
func NewFile(path string) File {
	return newFileWithCompose(path, "", false)
}

func newFileWithCompose(path string, composeBase string, composed bool) File {
	file := File{
		node: node{
			path: filepath.Clean(path),
		},
	}
	if composed {
		file.composeBase = filepath.Clean(composeBase)
		file.composedBase = true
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
	handle, err := f.OpenRead(ctx, OpenExisting)
	if err != nil {
		return nil, err
	}

	sum, hashErr := HashReader(handle, h)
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

// ReadBytes reads the file contents.
func (f File) ReadBytes() ([]byte, error) {
	return os.ReadFile(f.path)
}

// ReadBytesIfExists reads the file when present and returns ok == false when
// it is missing.
func (f File) ReadBytesIfExists() ([]byte, bool, error) {
	data, err := f.ReadBytes()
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
	if err := ctx.EnsurePolicy.validate(); err != nil {
		return err
	}
	if !ctx.ensurePolicy().allowsFile() {
		return nil
	}
	if err := guardPathMutation(f.Path(), ctx.pathSafetyPolicy(), expectFile); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), ctx.DirMode); err != nil {
		return err
	}

	handle, err := os.OpenFile(f.path, os.O_CREATE, ctx.FileMode)
	if err != nil {
		return err
	}

	return handle.Close()
}

// Copy

// CopyToPath copies the file payload onto the exact destination path.
func (f File) CopyToPath(path string, opts CopyOptions) error {
	if err := opts.validate(); err != nil {
		return err
	}
	dst := filepath.Clean(path)
	if samePath(f.Path(), dst) {
		return fmt.Errorf("source and destination must differ: %s", f.Path())
	}
	if err := guardNodeKind(f.Path(), expectFile); err != nil {
		return err
	}

	return newCopier(opts).copyFile(f.Path(), dst)
}

// CopyToFile copies the file payload onto dst.Path().
func (f File) CopyToFile(dst File, opts CopyOptions) error {
	return f.CopyToPath(dst.Path(), opts)
}

// CopyIntoDir copies the file under dir using the source basename.
func (f File) CopyIntoDir(dir Dir, opts CopyOptions) error {
	return f.CopyToPath(dir.File(f.Base()).Path(), opts)
}
