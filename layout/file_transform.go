package layout

import (
	"bytes"
	"fmt"
	"io"
	"strings"

	"github.com/qlustra/conduit/policy"
)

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
