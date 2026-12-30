package layout

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/qlustra/conduit/internal/composition/binding"
	icopy "github.com/qlustra/conduit/internal/copy"
	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

// Dir is a directory handle with optional last-observed evidence.
//
// A Dir may be created directly or attached to a composed layout. When it is
// attached through ComposeLayout, it can also report declared-path and
// compose-base-relative metadata in addition to its filesystem path.
type Dir struct {
	node
	directoryRole
}

// NewDir returns a standalone directory handle for path.
func NewDir(path string) Dir {
	return newDirWithCompose(path, "", false)
}

func newDirWithCompose(path string, composeBase string, composed bool) Dir {
	dir := Dir{
		node: node{
			path: cleanBoundPath(path),
		},
	}
	if composed {
		dir.compositionAnchor = binding.WithBase(composeBase)
	}
	return dir
}

// Validate reports an error when Path exists but is not a directory, or
// when validation policy rejects any symlink parent in the path.
func (d Dir) Validate(opts ValidateOptions) error {
	return d.node.validate(opts, expectDir)
}

// Observe acquires and publishes fresh directory evidence.
func (d *Dir) Observe(ctx Context) (Observation, error) {
	return d.node.updateObservation(expectDir, ctx)
}

// Stat inspects the directory path under ctx.PathSafetyPolicy and returns its
// os.FileInfo. It rejects symlink leaves, non-directory entries, and missing paths.
func (d Dir) Stat(ctx Context) (os.FileInfo, error) {
	return d.node.stat(ctx, expectDir)
}

// ChangeTo changes the process working directory to Path after validating
// directory kind and ctx.PathSafetyPolicy.
func (d Dir) ChangeTo(ctx Context) error {
	entry, err := fsys.Inspect(d.Path(), expectDir, ctx.pathSafetyPolicy())
	if err != nil {
		return err
	}
	if !entry.Present {
		return &os.PathError{Op: "chdir", Path: d.Path(), Err: os.ErrNotExist}
	}
	return os.Chdir(d.Path())
}

// Join returns a descendant path under the directory.
func (d Dir) Join(parts ...string) string {
	all := append([]string{d.path}, parts...)
	return filepath.Join(all...)
}

// List returns the direct children of the directory after validating directory
// kind and ctx.PathSafetyPolicy.
func (d Dir) List(ctx Context) ([]os.DirEntry, error) {
	entry, err := fsys.Inspect(d.Path(), expectDir, ctx.pathSafetyPolicy())
	if err != nil {
		return nil, err
	}
	if !entry.Present {
		return nil, &os.PathError{Op: "readdir", Path: d.Path(), Err: os.ErrNotExist}
	}
	return os.ReadDir(d.Path())
}

// FileList returns the direct regular files of the directory under ctx.PathSafetyPolicy.
func (d Dir) FileList(ctx Context) ([]File, error) {
	files := []File{}

	nodes, err := d.List(ctx)
	if err != nil {
		return files, err
	}

	for _, node := range nodes {
		info, err := node.Info()
		if err != nil {
			return files, err
		}
		if info.Mode().IsRegular() {
			files = append(files, d.File(node.Name()))
		}
	}

	return files, nil
}

// DirList returns the direct subdirectories of the directory under ctx.PathSafetyPolicy.
func (d Dir) DirList(ctx Context) ([]Dir, error) {
	dirs := []Dir{}

	nodes, err := d.List(ctx)
	if err != nil {
		return dirs, err
	}

	for _, node := range nodes {
		info, err := node.Info()
		if err != nil {
			return dirs, err
		}
		if info.Mode().IsDir() {
			dirs = append(dirs, d.Dir(node.Name()))
		}
	}

	return dirs, nil
}

// Dir returns a child directory handle under the receiver.
func (d Dir) Dir(name string) Dir {
	base, ok := binding.Base(d.compositionAnchor)
	return newDirWithCompose(filepath.Join(d.path, name), base, ok)
}

// File returns a child file handle under the receiver.
func (d Dir) File(name string) File {
	base, ok := binding.Base(d.compositionAnchor)
	return newFileWithCompose(filepath.Join(d.path, name), base, ok)
}

// DeleteIfExists removes the directory tree when it exists.
func (d Dir) DeleteIfExists(ctx Context) error {
	entry, err := fsys.Inspect(d.Path(), expectDir, ctx.pathSafetyPolicy())
	if err != nil || !entry.Present {
		return err
	}
	return os.RemoveAll(d.Path())
}

// Empty removes all children under the directory while preserving the
// directory itself.
//
// Empty returns nil when the directory is missing. If Path exists but is not a
// directory, Empty returns an error. Symlink roots are rejected. Symlink
// children are removed as entries and are never followed.
func (d Dir) Empty(ctx Context) error {
	if err := guardPathMutation(d.Path(), ctx.pathSafetyPolicy(), expectDir); err != nil {
		return err
	}

	entries, err := os.ReadDir(d.Path())
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}

	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(d.Path(), entry.Name())); err != nil {
			return err
		}
	}

	return nil
}

// Ensure

// Ensure creates the directory tree using ctx.DirMode.
func (d Dir) Ensure(ctx Context) error {
	_, err := d.EnsureWithResult(ctx)
	return err
}

// Copy

// CopyToPath copies the directory tree onto the exact destination path.
//
// The destination must differ from the source and must not be inside the
// source tree.
func (d Dir) CopyToPath(path string, opts CopyOptions) error {
	return icopy.Dir(d.Path(), path, opts.toCopyOptions())
}

// CopyToDir copies the directory tree onto dst.Path().
func (d Dir) CopyToDir(dst Dir, opts CopyOptions) error {
	return d.CopyToPath(dst.Path(), opts)
}

// CopyIntoDir copies the directory tree under parent using the source
// basename.
func (d Dir) CopyIntoDir(parent Dir, opts CopyOptions) error {
	return d.CopyToPath(parent.Dir(d.Base()).Path(), opts)
}

// Chown applies os.Chown to the directory path after checking path safety and kind.
func (d Dir) Chown(uid int, gid int, ctx Context) error {
	return d.node.chown(uid, gid, ctx, expectDir)
}

// Chmod changes the directory mode using os.Chmod.
func (d Dir) Chmod(mode os.FileMode, ctx Context) error {
	return d.node.chmod(mode, ctx, expectDir)
}

// Open opens the directory path and returns its file descriptor.
func (d Dir) Open(ctx Context) (*os.File, error) {
	if err := guardPathMutation(d.Path(), ctx.pathSafetyPolicy(), expectDir); err != nil {
		return nil, err
	}
	return os.Open(d.Path())
}

// OpenRoot opens the directory as an os.Root.
func (d Dir) OpenRoot(ctx Context) (*os.Root, error) {
	if err := guardPathMutation(d.Path(), ctx.pathSafetyPolicy(), expectDir); err != nil {
		return nil, err
	}
	return os.OpenRoot(d.Path())
}

// Chtimes changes the directory access and modification times using os.Chtimes.
func (d Dir) Chtimes(atime time.Time, mtime time.Time, ctx Context) error {
	if err := guardPathMutation(d.Path(), ctx.pathSafetyPolicy(), expectDir); err != nil {
		return err
	}
	return os.Chtimes(d.Path(), atime, mtime)
}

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
