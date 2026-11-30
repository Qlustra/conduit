package layout

import (
	"os"
	"time"
)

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
