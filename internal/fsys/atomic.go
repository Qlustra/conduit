package fsys

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// WriteMode selects direct or temp-staged atomic file writing.
type WriteMode uint8

const (
	WriteDirect WriteMode = iota + 1
	WriteAtomicReplace
)

// TempPlacement selects where atomic writes stage temporary files.
type TempPlacement uint8

const (
	TempSystem TempPlacement = iota + 1
	TempDir
	TempAdjacent
)

// WriteOptions configures direct, atomic-replace, and create-only file writes.
type WriteOptions struct {
	DirMode       os.FileMode
	FileMode      os.FileMode
	Safety        Safety
	Mode          WriteMode
	TempPlacement TempPlacement
	TempDir       string
}

// ValidateWriteOptions rejects invalid safety, write mode, or temp placement.
func ValidateWriteOptions(opts WriteOptions) error {
	if err := opts.Safety.Validate(); err != nil {
		return err
	}
	switch opts.Mode {
	case WriteDirect:
		return nil
	case WriteAtomicReplace:
		if opts.TempPlacement != TempSystem && opts.TempPlacement != TempDir && opts.TempPlacement != TempAdjacent {
			return fmt.Errorf("unsupported temp file placement %d", opts.TempPlacement)
		}
		if opts.TempPlacement == TempDir && opts.TempDir == "" {
			return fmt.Errorf("TempDir is required for TempFileDir")
		}
		return nil
	default:
		return fmt.Errorf("unsupported write policy %d", opts.Mode)
	}
}

// WriteFile creates parent directories and writes data to path either directly
// or via staged atomic replacement.
func WriteFile(path string, data []byte, opts WriteOptions) (err error) {
	if err := ValidateWriteOptions(opts); err != nil {
		return err
	}
	if _, err := Inspect(path, KindFile, opts.Safety); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), opts.DirMode); err != nil {
		return err
	}
	if opts.Mode == WriteDirect {
		return os.WriteFile(path, data, opts.FileMode)
	}

	tempPath, err := stageAtomicTemp(path, data, opts)
	if err != nil {
		return err
	}
	if renameErr := os.Rename(tempPath, path); renameErr != nil {
		err = atomicReplaceError(path, tempPath, renameErr)
		if cleanupErr := os.Remove(tempPath); cleanupErr != nil {
			err = errors.Join(err, fmt.Errorf("remove temporary file %s: %w", tempPath, cleanupErr))
		}
		return err
	}
	return nil
}

// CreateFileOnly writes data to path only when no entry exists there.
// Direct mode uses O_CREAT|O_EXCL; atomic mode stages a completed temp file and
// links it with os.Link (no-replace), removing the temp path afterward.
// created remains true if the link/create succeeded and a subsequent close or
// temp cleanup failed.
func CreateFileOnly(path string, data []byte, opts WriteOptions) (created bool, err error) {
	if err := ValidateWriteOptions(opts); err != nil {
		return false, err
	}
	if _, err := Inspect(path, KindFile, opts.Safety); err != nil {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), opts.DirMode); err != nil {
		return false, err
	}
	if opts.Mode == WriteDirect {
		file, openErr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, opts.FileMode)
		if openErr != nil {
			return checkCreateCollision(path, openErr)
		}
		return true, writeAndClose(file, data)
	}

	tempPath, err := stageAtomicTemp(path, data, opts)
	if err != nil {
		return false, err
	}
	defer func() {
		if cleanupErr := os.Remove(tempPath); cleanupErr != nil {
			err = errors.Join(err, fmt.Errorf("remove temporary file %s: %w", tempPath, cleanupErr))
		}
	}()
	if linkErr := os.Link(tempPath, path); linkErr != nil {
		return checkCreateCollision(path, linkErr)
	}
	return true, nil
}

// stageAtomicTemp creates, writes, chmods, syncs, and closes a complete temp
// file. On failure it removes the temp file before returning.
func stageAtomicTemp(destPath string, data []byte, opts WriteOptions) (string, error) {
	temp, err := createAtomicTemp(destPath, opts)
	if err != nil {
		return "", err
	}
	tempPath := temp.Name()
	cleanupOnErr := func(cause error) (string, error) {
		if rmErr := os.Remove(tempPath); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			cause = errors.Join(cause, fmt.Errorf("remove temporary file %s: %w", tempPath, rmErr))
		}
		return "", cause
	}

	n, writeErr := temp.Write(data)
	if writeErr == nil && n != len(data) {
		writeErr = io.ErrShortWrite
	}
	if writeErr != nil {
		return cleanupOnErr(errors.Join(writeErr, temp.Close()))
	}
	if err := temp.Chmod(opts.FileMode); err != nil {
		return cleanupOnErr(errors.Join(err, temp.Close()))
	}
	if err := temp.Sync(); err != nil {
		return cleanupOnErr(errors.Join(err, temp.Close()))
	}
	if err := temp.Close(); err != nil {
		return cleanupOnErr(err)
	}
	return tempPath, nil
}

func createAtomicTemp(destPath string, opts WriteOptions) (*os.File, error) {
	prefix := "conduit-" + filepath.Base(destPath) + "-"
	switch opts.TempPlacement {
	case TempSystem:
		return os.CreateTemp("", prefix)
	case TempDir:
		if opts.TempDir == "" {
			return nil, fmt.Errorf("atomic write temp directory is required when TempFilePlacement is TempFileDir")
		}
		if _, err := Inspect(opts.TempDir, KindDir, opts.Safety); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(opts.TempDir, opts.DirMode); err != nil {
			return nil, err
		}
		return os.CreateTemp(opts.TempDir, prefix)
	case TempAdjacent:
		return os.CreateTemp(filepath.Dir(destPath), "."+prefix)
	default:
		return nil, fmt.Errorf("unsupported temp file placement %d", opts.TempPlacement)
	}
}

func writeAndClose(w io.WriteCloser, data []byte) error {
	n, writeErr := w.Write(data)
	if writeErr == nil && n != len(data) {
		writeErr = io.ErrShortWrite
	}
	return errors.Join(writeErr, w.Close())
}

// checkCreateCollision treats os.ErrExist as a preserved existing file only
// when Lstat confirms a regular file currently occupies path.
func checkCreateCollision(path string, err error) (bool, error) {
	if !errors.Is(err, os.ErrExist) {
		return false, err
	}
	info, statErr := os.Lstat(path)
	if statErr != nil {
		return false, errors.Join(err, statErr)
	}
	if !KindFile.Matches(info.Mode()) {
		return false, fmt.Errorf("path %s is not a regular file: %w", path, err)
	}
	return false, nil
}

func atomicReplaceError(dest, temp string, err error) error {
	reason := "rename could not atomically replace the destination"
	if isCrossDeviceError(err) {
		reason = "temp file is not on the same filesystem as destination"
	}
	return fmt.Errorf("atomic replace failed for %s: %s: %w\ncorrective actions:\n- set Context.TempFilePlacement = TempFileAdjacent if watcher noise is acceptable\n- set Context.TempFilePlacement = TempFileDir and Context.TempDir to a directory on the same filesystem\n- set Context.WritePolicy = WriteDirect if atomic replacement is not required\ntemp file: %s", dest, reason, err, temp)
}
