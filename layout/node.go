package layout

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/qlustra/conduit/internal/cache"
	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/composition/binding"
	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

// Node

// Node is the minimal filesystem-handle contract shared by concrete node
// types.
type Node interface {
	Path() string
	Exists(ctx Context) (bool, error)
}

// Pather is the minimal contract for values that expose a filesystem path.
type Pather interface {
	Path() string
}

type node struct {
	observationState
	compositionAnchor
	path string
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

func (n node) stat(ctx Context, kind expectedNodeKind) (os.FileInfo, error) {
	entry, err := fsys.Inspect(n.Path(), kind, ctx.pathSafetyPolicy())
	if err != nil {
		return nil, err
	}
	if !entry.Present {
		return nil, &os.PathError{Op: "lstat", Path: n.Path(), Err: os.ErrNotExist}
	}
	return entry.Info, nil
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
	base, ok := binding.Base(n.compositionAnchor)
	return newDirWithCompose(n.ParentPath(), base, ok)
}

// ComposedBaseDir returns the root directory that anchored composition, when
// the handle belongs to a composed tree.
func (n node) ComposedBaseDir() (Dir, bool) {
	base, ok := binding.Base(n.compositionAnchor)
	if !ok {
		return Dir{}, false
	}
	return newDirWithCompose(base, base, true), true
}

// DeclaredPath returns the node's own path tag fragment when the handle was
// attached through a declaration.
func (n node) DeclaredPath() (string, bool) {
	return binding.Declared(n.compositionAnchor)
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
	base, ok := binding.Base(n.compositionAnchor)
	if !ok {
		return "", false
	}
	rel, err := filepath.Rel(base, n.path)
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

// Exists reports whether a filesystem entry currently exists at Path under
// ctx.PathSafetyPolicy. It uses os.Lstat and does not validate entry kind.
func (n node) Exists(ctx Context) (bool, error) {
	if err := guardPathParents(n.Path(), ctx.pathSafetyPolicy()); err != nil {
		return false, err
	}
	_, err := os.Lstat(n.Path())
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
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
// An empty path leaves the handle unbound rather than normalizing to ".".
func (n *node) ComposePath(path string) {
	n.observationState = observationState{}
	n.compositionAnchor = compositionAnchor{}
	n.path = cleanBoundPath(path)
}

func cleanBoundPath(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Clean(path)
}

type observationState struct{ current Observation }

// Observation returns the latest successfully published evidence, without IO.
func (n node) Observation() Observation { return n.current }

func (n *node) applyObservation(o Observation) { n.current = o }
func (n *node) applyPresenceObservation(kind expectedNodeKind, state DiskState) {
	n.applyObservation(Observation{path: n.Path(), kind: kind, disk: state})
}

func (n *node) updateObservation(kind expectedNodeKind, ctx Context) (Observation, error) {
	o, err := acquireObservation(n.Path(), kind, ctx)
	if err == nil {
		n.applyObservation(o)
	}
	return o, err
}

func (n node) validate(opts ValidateOptions, kind expectedNodeKind) error {
	return guardPathMutation(n.Path(), opts.PathSafetyPolicy, kind)
}

// Unexported aliases hide embedded Carrier role witnesses, composition anchors,
// and sealed collection stores from the public Handler surface while keeping
// them compiler-sealed.
type (
	directoryRole  = carrier.DirectoryRole
	fileRole       = carrier.FileRole
	executableRole = carrier.ExecutableRole
	formatRole     = carrier.FormatRole
	templateRole   = carrier.TemplateRole
	anyLinkRole    = carrier.AnyLinkRole
	fileLinkRole   = carrier.FileLinkRole
	dirLinkRole    = carrier.DirLinkRole
	dirSlotRole    = carrier.DirSlotRole
	fileSlotRole   = carrier.FileSlotRole
	linkSlotRole   = carrier.LinkSlotRole

	compositionAnchor  = binding.Anchor
	memoryGuard        = cache.Guard
	memberStore[T any] = carrier.MemberStore[T]
)

func splitBaseExt(base string) (stem string, ext string) {
	switch base {
	case "", ".", "..":
		return base, ""
	}

	if strings.HasPrefix(base, ".") && strings.Count(base, ".") == 1 {
		return base, ""
	}

	ext = filepath.Ext(base)
	return base[:len(base)-len(ext)], ext
}

type expectedNodeKind = fsys.Kind

const (
	expectFile = fsys.KindFile
	expectDir  = fsys.KindDir
	expectLink = fsys.KindLink
)

func guardPathMutation(path string, safety policy.PathSafety, kind expectedNodeKind) error {
	_, err := fsys.Inspect(path, kind, safety)
	return err
}

func guardPathParents(path string, safety policy.PathSafety) error {
	return fsys.GuardParents(path, safety)
}

func guardNodeKind(path string, kind expectedNodeKind) error {
	return fsys.GuardKind(path, kind)
}
