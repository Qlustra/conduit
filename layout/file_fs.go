package layout

import (
	"os"
	"time"
)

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
// file.
func (f File) IsExecutable() bool {
	info, err := os.Stat(f.Path())
	if err != nil {
		return false
	}
	return info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

// Ext returns the final extension including the leading dot.
func (f File) Ext() string {
	_, ext := splitBaseExt(f.Base())
	return ext
}
