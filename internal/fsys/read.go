package fsys

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/qlustra/conduit/policy"
)

// FileMeasurement captures a single raw file acquisition independent of any
// history or cache state.
type FileMeasurement struct {
	Present         bool
	Size            int64
	ModTime         time.Time
	Permissions     os.FileMode
	Checksum        string
	ContentMeasured bool
}

// ReadFile verifies that path is a regular file, opens it, confirms via fstat
// that the opened descriptor matches the inspected entry, and reads its bytes.
// When safety is non-zero, parent-symlink safety is checked first.
func ReadFile(path string, safety policy.PathSafety) ([]byte, error) {
	if safety != 0 {
		if err := GuardParents(path, safety); err != nil {
			return nil, err
		}
	} else if path == "" {
		return nil, fmt.Errorf("path must not be empty")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !KindFile.Matches(info.Mode()) {
		return nil, fmt.Errorf("unexpected entry kind at %s", path)
	}
	handle, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	opened, err := handle.Stat()
	if err != nil {
		_ = handle.Close()
		return nil, err
	}
	if !KindFile.Matches(opened.Mode()) || !os.SameFile(info, opened) {
		_ = handle.Close()
		return nil, fmt.Errorf("file changed during load: %s", path)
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

// ReadLink verifies parent safety (when non-zero) and symlink kind before
// reading the raw symlink target without following referents.
func ReadLink(path string, safety policy.PathSafety) (string, error) {
	if safety != 0 {
		if err := GuardParents(path, safety); err != nil {
			return "", err
		}
	} else if path == "" {
		return "", fmt.Errorf("path must not be empty")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !KindLink.Matches(info.Mode()) {
		return "", fmt.Errorf("unexpected entry kind at %s", path)
	}
	return os.Readlink(path)
}

// MeasureFile acquires metadata and, when withChecksum is true, SHA-256 content
// evidence for path. It verifies via Lstat that existing entries are regular
// files (rejecting symlinks, directories, FIFOs, and special files) and checks
// via os.SameFile that the opened file matches the inspected entry.
func MeasureFile(path string, withChecksum bool, expected os.FileInfo) (FileMeasurement, error) {
	if path == "" {
		return FileMeasurement{}, fmt.Errorf("path must not be empty")
	}
	if expected == nil {
		info, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			return FileMeasurement{ContentMeasured: withChecksum}, nil
		}
		if err != nil {
			return FileMeasurement{}, err
		}
		if err := verifyKind(path, info.Mode(), KindFile); err != nil {
			return FileMeasurement{}, err
		}
		expected = info
	}
	if !withChecksum {
		return FileMeasurement{
			Present:     true,
			Size:        expected.Size(),
			ModTime:     expected.ModTime(),
			Permissions: expected.Mode().Perm(),
		}, nil
	}

	handle, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return FileMeasurement{ContentMeasured: true}, nil
	}
	if err != nil {
		return FileMeasurement{}, err
	}
	info, statErr := handle.Stat()
	if statErr != nil {
		_ = handle.Close()
		return FileMeasurement{}, statErr
	}
	if !KindFile.Matches(info.Mode()) || !os.SameFile(expected, info) {
		_ = handle.Close()
		return FileMeasurement{}, fmt.Errorf("file changed during observation: %s", path)
	}
	sum := sha256.New()
	_, hashErr := io.Copy(sum, handle)
	closeErr := handle.Close()
	if hashErr != nil {
		return FileMeasurement{}, hashErr
	}
	if closeErr != nil {
		return FileMeasurement{}, closeErr
	}
	return FileMeasurement{
		Present:         true,
		Size:            info.Size(),
		ModTime:         info.ModTime(),
		Permissions:     info.Mode().Perm(),
		Checksum:        hex.EncodeToString(sum.Sum(nil)),
		ContentMeasured: true,
	}, nil
}

// EnumerateDir checks parent safety and directory kind on root, then acquires
// Lstat file-type bits for every direct child. Missing roots return
// (empty map, present=false, nil). Partial facts are never returned on error.
func EnumerateDir(root string, safety policy.PathSafety) (map[string]os.FileMode, bool, error) {
	entry, err := Inspect(root, KindDir, safety)
	if err != nil {
		return nil, false, err
	}
	if !entry.Present {
		return map[string]os.FileMode{}, false, nil
	}
	dirEntries, err := os.ReadDir(root)
	if err != nil {
		return nil, false, err
	}
	facts, err := enumerateDirEntries(root, dirEntries)
	if err != nil {
		return nil, false, err
	}
	return facts, true, nil
}

// enumerateDirEntries discards partial facts if any listed entry cannot be stated.
func enumerateDirEntries(root string, dirEntries []os.DirEntry) (map[string]os.FileMode, error) {
	facts := make(map[string]os.FileMode, len(dirEntries))
	for _, item := range dirEntries {
		info, err := os.Lstat(filepath.Join(root, item.Name()))
		if err != nil {
			return nil, err
		}
		facts[item.Name()] = info.Mode().Type()
	}
	return facts, nil
}
