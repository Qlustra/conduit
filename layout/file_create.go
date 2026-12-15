package layout

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// createFileOnly publishes data without replacing an existing entry. created
// remains true if publication succeeded but a subsequent close or cleanup fails.
// It does not update observations or cached state.
func createFileOnly(path string, data []byte, ctx Context) (created bool, err error) {
	if err := validateWritePolicies(ctx); err != nil {
		return false, err
	}
	if err := guardPathMutation(path, ctx.pathSafetyPolicy(), expectFile); err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), ctx.DirMode); err != nil {
		return false, err
	}
	if ctx.WritePolicy == WriteDirect {
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, ctx.FileMode)
		if err != nil {
			return createFileCollision(path, err)
		}
		return true, writeAndClose(file, data)
	}

	file := NewFile(path)
	temp, err := file.createAtomicTemp(ctx)
	if err != nil {
		return false, err
	}
	tempPath := temp.Name()
	defer func() {
		if cleanupErr := os.Remove(tempPath); cleanupErr != nil {
			err = errors.Join(err, fmt.Errorf("remove temporary file %s: %w", tempPath, cleanupErr))
		}
	}()
	n, writeErr := temp.Write(data)
	if writeErr == nil && n != len(data) {
		writeErr = io.ErrShortWrite
	}
	if writeErr != nil {
		return false, errors.Join(writeErr, temp.Close())
	}
	if err := temp.Chmod(ctx.FileMode); err != nil {
		return false, errors.Join(err, temp.Close())
	}
	if err := temp.Sync(); err != nil {
		return false, errors.Join(err, temp.Close())
	}
	if err := temp.Close(); err != nil {
		return false, err
	}
	if err := os.Link(tempPath, path); err != nil {
		return createFileCollision(path, err)
	}
	return true, nil
}

// writeAndClose reports short writes and close errors without repairing the destination.
func writeAndClose(w io.WriteCloser, data []byte) error {
	n, writeErr := w.Write(data)
	if writeErr == nil && n != len(data) {
		writeErr = io.ErrShortWrite
	}
	return errors.Join(writeErr, w.Close())
}

// Only an actual, still-present regular file is an existing-file collision.
func createFileCollision(path string, err error) (bool, error) {
	if !errors.Is(err, os.ErrExist) {
		return false, err
	}
	info, statErr := os.Lstat(path)
	if statErr != nil {
		return false, errors.Join(err, statErr)
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("path %s is not a regular file: %w", path, err)
	}
	return false, nil
}
