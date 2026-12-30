package fsys

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/qlustra/conduit/policy"
)

// WriteOptions configures direct, atomic-replace, and create-only file writes.
type WriteOptions struct {
	DirMode       os.FileMode
	FileMode      os.FileMode
	Safety        policy.PathSafety
	Mode          policy.Write
	TempPlacement policy.TempPlacement
	TempDir       string
}

// ValidateWriteOptions rejects invalid safety, write mode, or temp placement.
func ValidateWriteOptions(opts WriteOptions) error {
	if err := opts.Safety.Validate(); err != nil {
		return err
	}
	if err := opts.Mode.Validate(); err != nil {
		return err
	}
	if opts.Mode == policy.WriteAtomicReplace {
		if err := opts.TempPlacement.Validate(); err != nil {
			return err
		}
		if opts.TempPlacement == policy.TempDir && opts.TempDir == "" {
			return fmt.Errorf("TempDir is required for TempDir placement")
		}
	}
	return nil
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
	if opts.Mode == policy.WriteDirect {
		return os.WriteFile(path, data, opts.FileMode)
	}

	staged, err := stageAtomicTemp(path, data, opts)
	if err != nil {
		return err
	}
	if renameErr := os.Rename(staged.path, path); renameErr != nil {
		err = atomicReplaceError(path, staged.path, renameErr)
		if cleanupErr := staged.cleanup(); cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
		}
		return err
	}
	return staged.cleanupDir()
}

// ReplaceSymlink creates or replaces a symlink at path pointing to target,
// honoring opts.Safety, opts.Mode (WriteDirect or WriteAtomicReplace), and
// opts.TempPlacement. Under WriteAtomicReplace, an existing symlink is replaced
// via a staged temp symlink + os.Rename without removing the prior link first.
func ReplaceSymlink(path, target string, opts WriteOptions) error {
	if err := ValidateWriteOptions(opts); err != nil {
		return err
	}
	if target == "" {
		return fmt.Errorf("invalid link target: target must not be empty")
	}
	if strings.ContainsRune(target, 0) {
		return fmt.Errorf("invalid link target %q: target must not contain NUL bytes", target)
	}
	if _, err := Inspect(path, KindLink, opts.Safety); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), opts.DirMode); err != nil {
		return err
	}
	if opts.Mode == policy.WriteDirect {
		info, err := os.Lstat(path)
		if err == nil {
			if !KindLink.Matches(info.Mode()) {
				return fmt.Errorf("path %s is not a symlink", path)
			}
			if err := os.Remove(path); err != nil {
				return err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return os.Symlink(target, path)
	}

	staged, err := stageAtomicSymlink(path, target, opts)
	if err != nil {
		return err
	}
	if renameErr := os.Rename(staged.path, path); renameErr != nil {
		err := atomicReplaceError(path, staged.path, renameErr)
		if cleanupErr := staged.cleanup(); cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
		}
		return err
	}
	return staged.cleanupDir()
}

func stageAtomicSymlink(destPath, target string, opts WriteOptions) (stagedTemp, error) {
	switch opts.TempPlacement {
	case policy.TempSystem:
		return createPrivateStageSymlink("", target)
	case policy.TempDir:
		if opts.TempDir == "" {
			return stagedTemp{}, fmt.Errorf("atomic write temp directory is required when TempFilePlacement is TempDir")
		}
		if _, err := Inspect(opts.TempDir, KindDir, opts.Safety); err != nil {
			return stagedTemp{}, err
		}
		if err := os.MkdirAll(opts.TempDir, opts.DirMode); err != nil {
			return stagedTemp{}, err
		}
		return createPrivateStageSymlink(opts.TempDir, target)
	case policy.TempAdjacent:
		dir := filepath.Dir(destPath)
		for range 16 {
			var rnd [8]byte
			if _, err := rand.Read(rnd[:]); err != nil {
				return stagedTemp{}, err
			}
			candidate := filepath.Join(dir, ".conduit-link-"+hex.EncodeToString(rnd[:]))
			err := os.Symlink(target, candidate)
			if err == nil {
				return stagedTemp{path: candidate}, nil
			}
			if !errors.Is(err, os.ErrExist) {
				return stagedTemp{}, err
			}
		}
		return stagedTemp{}, fmt.Errorf("create adjacent temporary symlink in %s: %w", dir, os.ErrExist)
	default:
		return stagedTemp{}, opts.TempPlacement.Validate()
	}
}

func createPrivateStageSymlink(parent, target string) (stagedTemp, error) {
	stageDir, err := os.MkdirTemp(parent, "conduit-stage-")
	if err != nil {
		return stagedTemp{}, err
	}
	linkPath := filepath.Join(stageDir, "link")
	if err := os.Symlink(target, linkPath); err != nil {
		if rmErr := os.Remove(stageDir); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("remove temporary staging dir %s: %w", stageDir, rmErr))
		}
		return stagedTemp{}, err
	}
	return stagedTemp{path: linkPath, stageDir: stageDir}, nil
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
	if opts.Mode == policy.WriteDirect {
		file, openErr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, opts.FileMode)
		if openErr != nil {
			return checkCreateCollision(path, openErr)
		}
		return true, writeAndClose(file, data)
	}

	staged, err := stageAtomicTemp(path, data, opts)
	if err != nil {
		return false, err
	}
	defer func() {
		if cleanupErr := staged.cleanupStrict(); cleanupErr != nil {
			err = errors.Join(err, cleanupErr)
		}
	}()
	if linkErr := os.Link(staged.path, path); linkErr != nil {
		return checkCreateCollision(path, linkErr)
	}
	return true, nil
}

type stagedTemp struct {
	path     string
	stageDir string // non-empty when staged inside a private 0700 directory
}

func (s stagedTemp) cleanup() error {
	var err error
	if s.path != "" {
		if rmErr := os.Remove(s.path); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("remove temporary file %s: %w", s.path, rmErr))
		}
	}
	if dirErr := s.cleanupDir(); dirErr != nil {
		err = errors.Join(err, dirErr)
	}
	return err
}

func (s stagedTemp) cleanupStrict() error {
	var err error
	if s.path != "" {
		if rmErr := os.Remove(s.path); rmErr != nil {
			err = errors.Join(err, fmt.Errorf("remove temporary file %s: %w", s.path, rmErr))
		}
	}
	if s.stageDir != "" {
		if rmErr := os.Remove(s.stageDir); rmErr != nil {
			err = errors.Join(err, fmt.Errorf("remove temporary staging dir %s: %w", s.stageDir, rmErr))
		}
	}
	return err
}

func (s stagedTemp) cleanupDir() error {
	if s.stageDir == "" {
		return nil
	}
	if rmErr := os.Remove(s.stageDir); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
		return fmt.Errorf("remove temporary staging dir %s: %w", s.stageDir, rmErr)
	}
	return nil
}

// stageAtomicTemp creates, writes, chmods, syncs, and closes a complete temp
// file. On failure it removes the temp file and any private staging directory
// before returning.
func stageAtomicTemp(destPath string, data []byte, opts WriteOptions) (stagedTemp, error) {
	temp, stageDir, err := createAtomicTemp(destPath, opts)
	if err != nil {
		return stagedTemp{}, err
	}
	staged := stagedTemp{path: temp.Name(), stageDir: stageDir}
	cleanupOnErr := func(cause error) (stagedTemp, error) {
		if rmErr := staged.cleanup(); rmErr != nil {
			cause = errors.Join(cause, rmErr)
		}
		return stagedTemp{}, cause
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
	return staged, nil
}

func createAtomicTemp(destPath string, opts WriteOptions) (*os.File, string, error) {
	switch opts.TempPlacement {
	case policy.TempSystem:
		return createPrivateStageTemp("")
	case policy.TempDir:
		if opts.TempDir == "" {
			return nil, "", fmt.Errorf("atomic write temp directory is required when TempFilePlacement is TempDir")
		}
		if _, err := Inspect(opts.TempDir, KindDir, opts.Safety); err != nil {
			return nil, "", err
		}
		if err := os.MkdirAll(opts.TempDir, opts.DirMode); err != nil {
			return nil, "", err
		}
		return createPrivateStageTemp(opts.TempDir)
	case policy.TempAdjacent:
		prefix := ".conduit-" + filepath.Base(destPath) + "-"
		temp, err := os.CreateTemp(filepath.Dir(destPath), prefix)
		return temp, "", err
	default:
		return nil, "", opts.TempPlacement.Validate()
	}
}

func createPrivateStageTemp(parent string) (*os.File, string, error) {
	stageDir, err := os.MkdirTemp(parent, "conduit-stage-")
	if err != nil {
		return nil, "", err
	}
	temp, err := os.CreateTemp(stageDir, "payload-")
	if err != nil {
		if rmErr := os.Remove(stageDir); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("remove temporary staging dir %s: %w", stageDir, rmErr))
		}
		return nil, "", err
	}
	return temp, stageDir, nil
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
	return fmt.Errorf("atomic replace failed for %s: %s: %w\ncorrective actions:\n- set Context.TempFilePlacement = policy.TempAdjacent if watcher noise is acceptable\n- set Context.TempFilePlacement = policy.TempDir and Context.TempDir to a directory on the same filesystem\n- set Context.WritePolicy = policy.WriteDirect if atomic replacement is not required\ntemp file: %s", dest, reason, err, temp)
}
