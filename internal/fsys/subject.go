// Package fsys provides low-level filesystem primitives enforcing Conduit's
// subject-kind truth, parent-symlink safety, safe reads, raw measurement,
// directory enumeration, and atomic/create-only file writing.
package fsys

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/qlustra/conduit/policy"
)

// Kind identifies an expected filesystem entry kind without following symlinks.
type Kind uint8

const (
	KindFile Kind = iota + 1
	KindDir
	KindLink
)

// Matches reports whether mode represents an entry of kind k.
func (k Kind) Matches(mode os.FileMode) bool {
	switch k {
	case KindFile:
		return mode.IsRegular()
	case KindDir:
		return mode.IsDir()
	case KindLink:
		return mode&os.ModeSymlink != 0
	default:
		return false
	}
}

// Entry records the result of a single Lstat-based subject inspection.
type Entry struct {
	Present bool
	Info    os.FileInfo
}

// GuardParents checks every existing parent directory of path against safety.
func GuardParents(path string, safety policy.PathSafety) error {
	if err := safety.Validate(); err != nil {
		return err
	}
	if path == "" {
		return fmt.Errorf("path must not be empty")
	}
	if safety == policy.FollowSymlinks {
		return nil
	}
	current := filepath.Clean(filepath.Dir(path))
	for {
		info, err := os.Lstat(current)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("path parent %s is a symlink", current)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		parent := filepath.Dir(current)
		if parent == current {
			return nil
		}
		current = parent
	}
}

// GuardKind verifies that path, when present, matches the expected subject kind.
func GuardKind(path string, kind Kind) error {
	_, err := inspectEntry(path, kind)
	return err
}

// Inspect checks parent path safety and performs one Lstat on path, verifying
// that any existing entry matches kind. Missing entries return Present=false
// with a nil error.
func Inspect(path string, kind Kind, safety policy.PathSafety) (Entry, error) {
	if err := GuardParents(path, safety); err != nil {
		return Entry{}, err
	}
	return inspectEntry(path, kind)
}

func inspectEntry(path string, kind Kind) (Entry, error) {
	if path == "" {
		return Entry{}, fmt.Errorf("path must not be empty")
	}
	info, err := os.Lstat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Entry{}, nil
		}
		return Entry{}, err
	}
	if err := verifyKind(path, info.Mode(), kind); err != nil {
		return Entry{}, err
	}
	return Entry{Present: true, Info: info}, nil
}

func verifyKind(path string, mode os.FileMode, kind Kind) error {
	switch kind {
	case KindFile:
		if mode&os.ModeSymlink != 0 {
			return fmt.Errorf("path %s is a symlink, not a file", path)
		}
		if !mode.IsRegular() {
			return fmt.Errorf("path %s is not a file", path)
		}
	case KindDir:
		if mode&os.ModeSymlink != 0 {
			return fmt.Errorf("path %s is a symlink, not a directory", path)
		}
		if !mode.IsDir() {
			return fmt.Errorf("path %s is not a directory", path)
		}
	case KindLink:
		if mode&os.ModeSymlink == 0 {
			return fmt.Errorf("path %s is not a symlink", path)
		}
	default:
		return fmt.Errorf("unsupported node-kind guard %d", kind)
	}
	return nil
}

// SamePath reports whether a and b resolve to the same cleaned path.
func SamePath(a, b string) bool {
	return filepath.Clean(a) == filepath.Clean(b)
}

// PathWithin reports whether path equals root or lies beneath root lexically.
func PathWithin(path, root string) bool {
	path = filepath.Clean(path)
	root = filepath.Clean(root)
	if path == root {
		return true
	}
	sep := string(os.PathSeparator)
	if !strings.HasSuffix(root, sep) {
		root += sep
	}
	return strings.HasPrefix(path, root)
}

// ValidateChildName verifies that name identifies a single, clean direct child
// entry without path separators, NUL bytes, or volume prefixes.
func ValidateChildName(kind, name string) error {
	if name == "" {
		return fmt.Errorf("invalid %s name %q: name must not be empty", kind, name)
	}
	if strings.ContainsRune(name, 0) {
		return fmt.Errorf("invalid %s name %q: name must not contain NUL bytes", kind, name)
	}
	if filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return fmt.Errorf("invalid %s name %q: name must not be absolute or carry a volume prefix", kind, name)
	}
	if name == "." || name == ".." {
		return fmt.Errorf("invalid %s name %q: name must identify a direct child", kind, name)
	}
	if strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("invalid %s name %q: name must identify a single direct child", kind, name)
	}
	if clean := filepath.Clean(name); clean != name {
		return fmt.Errorf("invalid %s name %q: name must remain unchanged after path cleaning", kind, name)
	}
	return nil
}

// ValidateDeclaredRelativePath rejects NUL bytes, absolute paths, and volume
// prefixes on declared relative layout path fragments.
func ValidateDeclaredRelativePath(declared string) error {
	if strings.ContainsRune(declared, 0) {
		return fmt.Errorf("path %q must not contain NUL bytes", declared)
	}
	if filepath.IsAbs(declared) || filepath.VolumeName(declared) != "" {
		return fmt.Errorf("path %q must be relative", declared)
	}
	return nil
}
