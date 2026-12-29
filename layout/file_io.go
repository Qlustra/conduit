package layout

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

// OpenRead opens the file read-only.
func (f File) OpenRead(ctx Context, op policy.Open) (*os.File, error) {
	flags, err := op.Flags()
	if err != nil {
		return nil, err
	}
	return f.OpenFile(ctx, os.O_RDONLY|flags, ctx.FileMode)
}

// OpenWrite opens the file write-only without truncating or appending.
func (f File) OpenWrite(ctx Context, op policy.Open) (*os.File, error) {
	flags, err := op.Flags()
	if err != nil {
		return nil, err
	}
	return f.OpenFile(ctx, os.O_WRONLY|flags, ctx.FileMode)
}

// OpenRewrite opens the file write-only and truncates it.
func (f File) OpenRewrite(ctx Context, op policy.Open) (*os.File, error) {
	flags, err := op.Flags()
	if err != nil {
		return nil, err
	}
	return f.OpenFile(ctx, os.O_WRONLY|os.O_TRUNC|flags, ctx.FileMode)
}

// OpenReadWrite opens the file for reading and writing without truncating or appending.
func (f File) OpenReadWrite(ctx Context, op policy.Open) (*os.File, error) {
	flags, err := op.Flags()
	if err != nil {
		return nil, err
	}
	return f.OpenFile(ctx, os.O_RDWR|flags, ctx.FileMode)
}

// OpenReadRewrite opens the file for reading and writing and truncates it.
func (f File) OpenReadRewrite(ctx Context, op policy.Open) (*os.File, error) {
	flags, err := op.Flags()
	if err != nil {
		return nil, err
	}
	return f.OpenFile(ctx, os.O_RDWR|os.O_TRUNC|flags, ctx.FileMode)
}

// OpenAppend opens the file write-only and appends all writes to the end.
func (f File) OpenAppend(ctx Context, op policy.Open) (*os.File, error) {
	flags, err := op.Flags()
	if err != nil {
		return nil, err
	}
	return f.OpenFile(ctx, os.O_WRONLY|os.O_APPEND|flags, ctx.FileMode)
}

// OpenReadAppend opens the file for reading and writing and appends all writes to the end.
func (f File) OpenReadAppend(ctx Context, op policy.Open) (*os.File, error) {
	flags, err := op.Flags()
	if err != nil {
		return nil, err
	}
	return f.OpenFile(ctx, os.O_RDWR|os.O_APPEND|flags, ctx.FileMode)
}

// OpenRewriteAppend opens the file write-only, truncates it, and appends all writes.
func (f File) OpenRewriteAppend(ctx Context, op policy.Open) (*os.File, error) {
	flags, err := op.Flags()
	if err != nil {
		return nil, err
	}
	return f.OpenFile(ctx, os.O_WRONLY|os.O_APPEND|os.O_TRUNC|flags, ctx.FileMode)
}

// OpenReadRewriteAppend opens the file for reading and writing, truncates it, and appends all writes.
func (f File) OpenReadRewriteAppend(ctx Context, op policy.Open) (*os.File, error) {
	flags, err := op.Flags()
	if err != nil {
		return nil, err
	}
	return f.OpenFile(ctx, os.O_RDWR|os.O_APPEND|os.O_TRUNC|flags, ctx.FileMode)
}

// OpenFile opens the file with explicit os.OpenFile flags and mode.
func (f File) OpenFile(ctx Context, flag int, perm os.FileMode) (*os.File, error) {
	if err := guardPathMutation(f.Path(), ctx.PathSafetyPolicy, expectFile); err != nil {
		return nil, err
	}
	if flag&os.O_CREATE != 0 {
		if err := os.MkdirAll(filepath.Dir(f.Path()), ctx.DirMode); err != nil {
			return nil, err
		}
	}
	return os.OpenFile(f.Path(), flag, perm)
}

func (ctx Context) writeOptions() fsys.WriteOptions {
	return fsys.WriteOptions{
		DirMode:       ctx.DirMode,
		FileMode:      ctx.FileMode,
		Safety:        ctx.PathSafetyPolicy,
		Mode:          ctx.WritePolicy,
		TempPlacement: ctx.TempFilePlacement,
		TempDir:       ctx.TempDir.Path(),
	}
}

func validateWritePolicies(ctx Context) error {
	return fsys.ValidateWriteOptions(ctx.writeOptions())
}

// Truncate resizes the file in place using os.Truncate.
func (f File) Truncate(size int64, ctx Context) error {
	if err := guardPathMutation(f.Path(), ctx.PathSafetyPolicy, expectFile); err != nil {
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
	if err := ctx.PathSafetyPolicy.Validate(); err != nil {
		return err
	}
	if fsys.SamePath(f.Path(), src.Path()) {
		return fmt.Errorf("source and destination must differ: %s", f.Path())
	}
	if err := guardPathMutation(src.Path(), ctx.PathSafetyPolicy, expectFile); err != nil {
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
func (f File) WriteBytes(data []byte, ctx Context) error {
	return fsys.WriteFile(f.Path(), data, ctx.writeOptions())
}

// DeleteIfExists removes the file when it exists.
func (f File) DeleteIfExists(ctx Context) error {
	entry, err := fsys.Inspect(f.Path(), expectFile, ctx.PathSafetyPolicy)
	if err != nil || !entry.Present {
		return err
	}
	return os.Remove(f.Path())
}

func (f File) openAppendDestination(ctx Context) (*os.File, error) {
	if err := guardPathMutation(f.Path(), ctx.PathSafetyPolicy, expectFile); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(f.path), ctx.DirMode); err != nil {
		return nil, err
	}
	return os.OpenFile(f.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, ctx.FileMode)
}

// ConcatOptions configures buffered concat helpers.
type ConcatOptions struct {
	// Header is written once before any entries.
	Header []byte

	// Footer is written once after all entries and any final separator.
	Footer []byte

	// Separator is written between entries. When FinalSeparator is true, it is
	// also written after the final entry when at least one entry exists.
	Separator []byte

	// FinalSeparator controls whether Separator is written after the final entry.
	FinalSeparator bool

	// EntryPrefix is written before each entry payload.
	EntryPrefix []byte

	// EntrySuffix is written after each entry payload.
	EntrySuffix []byte
}

// ConcatReaders reads srcs in order and rewrites the file only after all input
// has been concatenated successfully.
func (f File) ConcatReaders(ctx Context, opts ConcatOptions, srcs ...io.Reader) error {
	out, err := concatReaders(opts, srcs...)
	if err != nil {
		return err
	}
	return f.WriteBytes(out, ctx)
}

// ConcatBytes rewrites the file with the complete concatenated output.
func (f File) ConcatBytes(ctx Context, opts ConcatOptions, srcs ...[]byte) error {
	readers := make([]io.Reader, 0, len(srcs))
	for _, src := range srcs {
		readers = append(readers, bytes.NewReader(src))
	}
	return f.ConcatReaders(ctx, opts, readers...)
}

// ConcatStrings rewrites the file with the complete concatenated output.
func (f File) ConcatStrings(ctx Context, opts ConcatOptions, srcs ...string) error {
	readers := make([]io.Reader, 0, len(srcs))
	for _, src := range srcs {
		readers = append(readers, strings.NewReader(src))
	}
	return f.ConcatReaders(ctx, opts, readers...)
}

// ConcatFiles reads srcs in order and rewrites the file only after all input
// files have been read and concatenated successfully.
func (f File) ConcatFiles(ctx Context, opts ConcatOptions, srcs ...File) error {
	chunks := make([][]byte, 0, len(srcs))
	for _, src := range srcs {
		data, err := readFileForProcessing(ctx, src)
		if err != nil {
			return err
		}
		chunks = append(chunks, data)
	}
	return f.ConcatBytes(ctx, opts, chunks...)
}

func concatReaders(opts ConcatOptions, srcs ...io.Reader) ([]byte, error) {
	var out bytes.Buffer
	if _, err := out.Write(opts.Header); err != nil {
		return nil, err
	}
	for i, src := range srcs {
		if src == nil {
			return nil, fmt.Errorf("concat source %d must not be nil", i)
		}
		if i > 0 {
			if _, err := out.Write(opts.Separator); err != nil {
				return nil, err
			}
		}
		if _, err := out.Write(opts.EntryPrefix); err != nil {
			return nil, err
		}
		if _, err := io.Copy(&out, src); err != nil {
			return nil, err
		}
		if _, err := out.Write(opts.EntrySuffix); err != nil {
			return nil, err
		}
	}
	if opts.FinalSeparator && len(srcs) > 0 {
		if _, err := out.Write(opts.Separator); err != nil {
			return nil, err
		}
	}
	if _, err := out.Write(opts.Footer); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// TransformFunc transforms data from src into dst.
type TransformFunc func(dst io.Writer, src io.Reader) error

// TransformReader applies transform to src and rewrites the file only after the
// transform succeeds.
func (f File) TransformReader(ctx Context, src io.Reader, transform TransformFunc) error {
	out, err := transformReader(src, transform)
	if err != nil {
		return err
	}
	return f.WriteBytes(out, ctx)
}

// TransformBytes applies transform to data and rewrites the file only after the
// transform succeeds.
func (f File) TransformBytes(ctx Context, data []byte, transform TransformFunc) error {
	return f.TransformReader(ctx, bytes.NewReader(data), transform)
}

// TransformString applies transform to data and rewrites the file only after
// the transform succeeds.
func (f File) TransformString(ctx Context, data string, transform TransformFunc) error {
	return f.TransformReader(ctx, strings.NewReader(data), transform)
}

// TransformFile reads src, applies transform, and rewrites the file only after
// the transform succeeds.
func (f File) TransformFile(ctx Context, src File, transform TransformFunc) error {
	data, err := readFileForProcessing(ctx, src)
	if err != nil {
		return err
	}
	return f.TransformBytes(ctx, data, transform)
}

// Transform reads the file, applies transform, and rewrites the same file only
// after the transform succeeds.
func (f File) Transform(ctx Context, transform TransformFunc) error {
	return f.TransformFile(ctx, f, transform)
}

func transformReader(src io.Reader, transform TransformFunc) ([]byte, error) {
	if src == nil {
		return nil, fmt.Errorf("transform source must not be nil")
	}
	if transform == nil {
		return nil, fmt.Errorf("transform must not be nil")
	}
	var out bytes.Buffer
	if err := transform(&out, src); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func readFileForProcessing(ctx Context, src File) ([]byte, error) {
	handle, err := src.OpenRead(ctx, policy.OpenExisting)
	if err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(handle)
	closeErr := handle.Close()
	if readErr != nil {
		return nil, readErr
	}
	if closeErr != nil {
		return nil, closeErr
	}
	return data, nil
}
