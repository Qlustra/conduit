package layout

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/qlustra/conduit/internal/fsys"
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

func (ctx Context) writeOptions() fsys.WriteOptions {
	return fsys.WriteOptions{
		DirMode:       ctx.DirMode,
		FileMode:      ctx.FileMode,
		Safety:        ctx.PathSafetyPolicy.toFSYS(),
		Mode:          fsys.WriteMode(ctx.WritePolicy),
		TempPlacement: fsys.TempPlacement(ctx.TempFilePlacement),
		TempDir:       ctx.TempDir.Path(),
	}
}

func validateWritePolicies(ctx Context) error {
	return fsys.ValidateWriteOptions(ctx.writeOptions())
}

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

// AppendString creates parent directories if needed and appends string content.
func (f File) AppendString(content string, ctx Context) error {
	return f.AppendReader(strings.NewReader(content), ctx)
}

// AppendFile creates parent directories if needed and appends the source file
// payload.
func (f File) AppendFile(src File, ctx Context) (err error) {
	if err := validatePathSafetyPolicy(ctx.PathSafetyPolicy); err != nil {
		return err
	}
	if fsys.SamePath(f.Path(), src.Path()) {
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
	return f.AppendReader(in, ctx)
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

// WriteBytes creates parent directories if needed and rewrites the file contents.
//
// With WriteDirect it rewrites the destination path directly. With
// WriteAtomicReplace it writes data to a temporary file in the configured
// TempFilePlacement and renames that file over the destination only when the
// filesystem can guarantee atomic replacement.
func (f File) WriteBytes(data []byte, ctx Context) error {
	return fsys.WriteFile(f.Path(), data, ctx.writeOptions())
}

// DeleteIfExists removes the file when it exists.
func (f File) DeleteIfExists(ctx Context) error {
	entry, err := fsys.Inspect(f.Path(), expectFile, ctx.pathSafetyPolicy().toFSYS())
	if err != nil || !entry.Present {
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
