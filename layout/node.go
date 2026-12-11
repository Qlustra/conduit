package layout

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/qlustra/conduit/internal/composition/binding"
)

// Node

// Node is the minimal filesystem-handle contract shared by concrete node
// types.
type Node interface {
	Path() string
	Exists() bool
}

// Pather is the minimal contract for values that expose a filesystem path.
type Pather interface {
	Path() string
}

type node struct {
	observationState
	path         string
	composeBase  string
	composedBase bool
	declaredPath string
	hasDeclared  bool
}

// IO/FS

// Path returns the bound filesystem path.
func (n node) Path() string {
	return n.path
}

// Base returns the final path element.
func (n node) Base() string {
	return filepath.Base(n.path)
}

// Stat returns os.Stat for the node path.
func (f node) Stat() (os.FileInfo, error) {
	return os.Stat(f.Path())
}

// Stem returns the final path element without its final extension.
func (n node) Stem() string {
	stem, _ := splitBaseExt(n.Base())
	return stem
}

// ParentPath returns filepath.Dir(Path()).
func (n node) ParentPath() string {
	return filepath.Dir(n.Path())
}

// ParentDir returns the parent directory handle.
func (n node) ParentDir() Dir {
	return newDirWithCompose(n.ParentPath(), n.composeBase, n.composedBase)
}

// ComposedBaseDir returns the root directory that anchored composition, when
// the handle belongs to a composed tree.
func (n node) ComposedBaseDir() (Dir, bool) {
	if !n.composedBase {
		return Dir{}, false
	}
	return newDirWithCompose(n.composeBase, n.composeBase, true), true
}

// DeclaredPath returns the node's own path tag fragment when the handle was
// attached through a declaration.
func (n node) DeclaredPath() (string, bool) {
	if !n.hasDeclared {
		return "", false
	}
	return n.declaredPath, true
}

// JoinDeclaredPath joins parts onto the node's declared layout fragment.
func (n node) JoinDeclaredPath(parts ...string) (string, bool) {
	declared, ok := n.DeclaredPath()
	if !ok {
		return "", false
	}
	return joinDeclaredPath(declared, parts...), true
}

func joinDeclaredPath(base string, parts ...string) string {
	if len(parts) == 0 {
		return base
	}
	if base == "." || base == "" {
		return filepath.Join(parts...)
	}
	return filepath.Join(append([]string{base}, parts...)...)
}

// ComposedRelativePath returns the path relative to the tree's compose base.
func (n node) ComposedRelativePath() (string, bool) {
	if !n.composedBase {
		return "", false
	}
	rel, err := filepath.Rel(n.composeBase, n.path)
	if err != nil {
		return "", false
	}
	return rel, true
}

// JoinComposedPath joins parts onto the compose-base-relative path.
func (n node) JoinComposedPath(parts ...string) (string, bool) {
	rel, ok := n.ComposedRelativePath()
	if !ok {
		return "", false
	}
	if len(parts) == 0 {
		return rel, true
	}
	return filepath.Join(append([]string{rel}, parts...)...), true
}

// RelTo returns the path relative to base.
func (n node) RelTo(base Pather) (string, error) {
	if base == nil {
		return "", fmt.Errorf("base path must not be nil")
	}
	return filepath.Rel(base.Path(), n.Path())
}

// JoinRelTo joins parts onto the path relative to base.
func (n node) JoinRelTo(base Pather, parts ...string) (string, error) {
	rel, err := n.RelTo(base)
	if err != nil {
		return "", err
	}
	if len(parts) == 0 {
		return rel, nil
	}
	return filepath.Join(append([]string{rel}, parts...)...), nil
}

// RelToPath returns the path relative to base.
func (n node) RelToPath(base string) (string, error) {
	return filepath.Rel(filepath.Clean(base), n.Path())
}

// JoinRelToPath joins parts onto the path relative to base.
func (n node) JoinRelToPath(base string, parts ...string) (string, error) {
	rel, err := n.RelToPath(base)
	if err != nil {
		return "", err
	}
	if len(parts) == 0 {
		return rel, nil
	}
	return filepath.Join(append([]string{rel}, parts...)...), nil
}

// RelPathTo returns the target path relative to Path().
func (n node) RelPathTo(target string) (string, error) {
	return filepath.Rel(n.Path(), filepath.Clean(target))
}

// JoinRelPathTo joins parts onto the target path relative to Path().
func (n node) JoinRelPathTo(target string, parts ...string) (string, error) {
	rel, err := n.RelPathTo(target)
	if err != nil {
		return "", err
	}
	if len(parts) == 0 {
		return rel, nil
	}
	return filepath.Join(append([]string{rel}, parts...)...), nil
}

// Exists reports whether a filesystem entry currently exists at Path.
func (n node) Exists() bool {
	_, err := os.Stat(n.Path())
	return err == nil
}

func (n node) chown(uid int, gid int, ctx Context, kind expectedNodeKind) error {
	if err := guardPathMutation(n.Path(), ctx.pathSafetyPolicy(), kind); err != nil {
		return err
	}
	return os.Chown(n.Path(), uid, gid)
}

// Chmod changes the node mode using os.Chmod.
func (f node) chmod(mode os.FileMode, ctx Context, kind expectedNodeKind) error {
	if err := guardPathMutation(f.Path(), ctx.pathSafetyPolicy(), kind); err != nil {
		return err
	}
	return os.Chmod(f.Path(), mode)
}

// Compose

// ComposePath binds the handle to path and resets composition metadata.
func (n *node) ComposePath(path string) {
	n.observationState = observationState{}
	n.path = filepath.Clean(path)
	n.composeBase = ""
	n.composedBase = false
	// reset full composition metadata on recompose
	n.declaredPath = ""
	n.hasDeclared = false
}

func (n *node) setComposeBase(path string) {
	n.composeBase = filepath.Clean(path)
	n.composedBase = true
}

func (n *node) setDeclaredPath(path string) {
	n.declaredPath = path
	n.hasDeclared = true
}

// ConduitBindMetadata attaches composition metadata after ComposePath resets it.
func (n *node) ConduitBindMetadata(b binding.Binding) {
	n.setComposeBase(b.Base)
	if !b.Root {
		n.setDeclaredPath(b.DeclaredPath)
	}
}
