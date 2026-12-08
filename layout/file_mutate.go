package layout

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// WritePolicy controls how File.WriteBytes replaces destination content.
type WritePolicy uint8

const (
	// WriteDirect rewrites the destination path directly.
	WriteDirect WritePolicy = iota + 1

	// WriteAtomicReplace writes to a temporary file, then atomically replaces the
	// destination when the filesystem can guarantee an atomic rename.
	WriteAtomicReplace
)

// TempFilePlacement controls where atomic writes create their temporary file.
type TempFilePlacement uint8

const (
	// TempFileSystem creates temporary files in the system temp directory.
	TempFileSystem TempFilePlacement = iota + 1

	// TempFileDir creates temporary files in Context.TempDir.
	TempFileDir

	// TempFileAdjacent creates temporary files next to the destination file.
	TempFileAdjacent
)

// Truncate resizes the file in place using os.Truncate.
func (f File) Truncate(size int64, ctx Context) error {
	if err := guardPathMutation(f.Path(), ctx.pathSafetyPolicy(), expectFile); err != nil {
		return err
	}
	return os.Truncate(f.Path(), size)
}

// AppendReader creates parent directories if needed and appends bytes read
// from src.
func (f File) AppendReader(src io.Reader, ctx Context) error {
	if src == nil {
		return fmt.Errorf("append source must not be nil")
	}

	out, err := f.openAppendDestination(ctx)
	if err != nil {
		return err
	}

	_, copyErr := io.Copy(out, src)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

// AppendBytes creates parent directories if needed and appends raw bytes.
func (f File) AppendBytes(data []byte, ctx Context) error {
	return f.AppendReader(bytes.NewReader(data), ctx)
}

// AppendString creates parent directories if needed and appends string
// content.
func (f File) AppendString(content string, ctx Context) error {
	return f.AppendReader(strings.NewReader(content), ctx)
}

// AppendFile creates parent directories if needed and appends the source file
// payload.
func (f File) AppendFile(src File, ctx Context) (err error) {
	if err := validatePathSafetyPolicy(ctx.PathSafetyPolicy); err != nil {
		return err
	}
	if samePath(f.Path(), src.Path()) {
		return fmt.Errorf("source and destination must differ: %s", f.Path())
	}
	if err := guardNodeKind(src.Path(), expectFile); err != nil {
		return err
	}

	in, err := os.Open(src.Path())
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := in.Close(); err == nil {
			err = closeErr
		}
	}()

	err = f.AppendReader(in, ctx)
	return err
}

// AppendFiles creates parent directories if needed and appends each source
// file payload in order.
func (f File) AppendFiles(ctx Context, srcs ...File) error {
	for _, src := range srcs {
		if err := f.AppendFile(src, ctx); err != nil {
			return err
		}
	}
	return nil
}

func validateWritePolicies(ctx Context) error {
	if err := validatePathSafetyPolicy(ctx.PathSafetyPolicy); err != nil {
		return err
	}
	switch ctx.writePolicy() {
	case WriteDirect:
		return nil
	case WriteAtomicReplace:
		if ctx.TempFilePlacement != TempFileSystem && ctx.TempFilePlacement != TempFileDir && ctx.TempFilePlacement != TempFileAdjacent {
			return fmt.Errorf("unsupported temp file placement %d", ctx.TempFilePlacement)
		}
		if ctx.TempFilePlacement == TempFileDir && ctx.TempDir.Path() == "" {
			return fmt.Errorf("TempDir is required for TempFileDir")
		}
		return nil
	default:
		return fmt.Errorf("unsupported write policy %d", ctx.writePolicy())
	}
}

// WriteBytes creates parent directories if needed and rewrites the file contents.
//
// With WriteDirect it rewrites the destination path directly. With
// WriteAtomicReplace it writes data to a temporary file in the configured
// TempFilePlacement and renames that file over the destination only when the
// filesystem can guarantee atomic replacement.
func (f File) WriteBytes(data []byte, ctx Context) error {
	if err := validateWritePolicies(ctx); err != nil {
		return err
	}
	if ctx.WritePolicy == WriteDirect {
		return f.writeBytesDirect(data, ctx)
	}
	return f.writeBytesAtomic(data, ctx)
}

func (f File) writeBytesDirect(data []byte, ctx Context) error {
	if err := guardPathMutation(f.Path(), ctx.pathSafetyPolicy(), expectFile); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), ctx.DirMode); err != nil {
		return err
	}
	return os.WriteFile(f.path, data, ctx.FileMode)
}

func (f File) writeBytesAtomic(data []byte, ctx Context) error {
	if err := guardPathMutation(f.Path(), ctx.pathSafetyPolicy(), expectFile); err != nil {
		return err
	}
	parent := filepath.Dir(f.Path())
	if err := os.MkdirAll(parent, ctx.DirMode); err != nil {
		return err
	}

	temp, err := f.createAtomicTemp(ctx)
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()

	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Chmod(ctx.FileMode); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}

	if err := os.Rename(tempPath, f.Path()); err != nil {
		return atomicReplaceError(f.Path(), tempPath, err)
	}
	cleanup = false
	return nil
}

// DeleteIfExists removes the file when it exists.
func (f File) DeleteIfExists(ctx Context) error {
	if err := guardPathMutation(f.Path(), ctx.pathSafetyPolicy(), expectFile); err != nil {
		return err
	}
	_, err := os.Lstat(f.Path())
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	return os.Remove(f.Path())
}

func (f File) openAppendDestination(ctx Context) (*os.File, error) {
	if err := guardPathMutation(f.Path(), ctx.pathSafetyPolicy(), expectFile); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), ctx.DirMode); err != nil {
		return nil, err
	}
	return os.OpenFile(f.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, ctx.FileMode)
}

func (f File) createAtomicTemp(ctx Context) (*os.File, error) {
	prefix := "conduit-" + filepath.Base(f.Path()) + "-"
	switch ctx.tempFilePlacement() {
	case TempFileSystem:
		return os.CreateTemp("", prefix)
	case TempFileDir:
		if ctx.TempDir.Path() == "" {
			return nil, fmt.Errorf("atomic write temp directory is required when TempFilePlacement is TempFileDir")
		}
		if err := guardPathMutation(ctx.TempDir.Path(), ctx.pathSafetyPolicy(), expectDir); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(ctx.TempDir.Path(), ctx.DirMode); err != nil {
			return nil, err
		}
		return os.CreateTemp(ctx.TempDir.Path(), prefix)
	case TempFileAdjacent:
		return os.CreateTemp(filepath.Dir(f.Path()), "."+prefix)
	default:
		return nil, fmt.Errorf("unsupported temp file placement %d", ctx.tempFilePlacement())
	}
}

func atomicReplaceError(dest string, temp string, err error) error {
	reason := "rename could not atomically replace the destination"
	if isCrossDeviceRenameError(err) {
		reason = "temp file is not on the same filesystem as destination"
	}
	return fmt.Errorf("atomic replace failed for %s: %s: %w\ncorrective actions:\n- set Context.TempFilePlacement = TempFileAdjacent if watcher noise is acceptable\n- set Context.TempFilePlacement = TempFileDir and Context.TempDir to a directory on the same filesystem\n- set Context.WritePolicy = WriteDirect if atomic replacement is not required\ntemp file: %s", dest, reason, err, temp)
}
