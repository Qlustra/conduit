package layout

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/qlustra/conduit/internal/composition/binding"
	icopy "github.com/qlustra/conduit/internal/copy"
	"github.com/qlustra/conduit/internal/fsys"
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
			path: filepath.Clean(path),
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

// ChangeTo changes the process working directory to Path.
func (d Dir) ChangeTo() error {
	return os.Chdir(d.Path())
}

// Join returns a descendant path under the directory.
func (d Dir) Join(parts ...string) string {
	all := append([]string{d.path}, parts...)
	return filepath.Join(all...)
}

// List returns the direct children of the directory.
func (d Dir) List() ([]os.DirEntry, error) {
	return os.ReadDir(d.Path())
}

// FileList returns the direct files of the directory.
func (d Dir) FileList() ([]File, error) {
	files := []File{}

	nodes, err := d.List()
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

// DirList returns the direct dirs of the directory.
func (d Dir) DirList() ([]Dir, error) {
	dirs := []Dir{}

	nodes, err := d.List()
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
