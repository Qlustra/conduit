package layout

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/qlustra/conduit/internal/carrier"
)

// Link models a symlink entry with explicit disk and memory state.
//
// Link manages only the symlink node at its own path. It does not create,
// validate, or synchronize the target payload beyond resolving and observing
// the target path when asked.
type Link struct {
	node
	carrier.AnyLinkRole
	//path         string
	//composeBase  string
	//composedBase bool
	//declaredPath string
	//hasDeclared  bool

	target *string
	cacheState
}

// NewLink returns a standalone symlink handle for path.
func NewLink(path string) Link {
	return newLinkWithCompose(path, "", false)
}

func newLinkWithCompose(path string, composeBase string, composed bool) Link {
	link := Link{
		node: node{
			path: filepath.Clean(path),
		},
	}
	if composed {
		link.composeBase = filepath.Clean(composeBase)
		link.composedBase = true
	}
	return link
}

// Ext returns the final extension of the link path.
func (l Link) Ext() string {
	_, ext := splitBaseExt(l.Base())
	return ext
}

// Readlink returns os.Readlink for the symlink path.
func (l Link) Readlink() (string, error) {
	return os.Readlink(l.Path())
}

// Stat returns information about the link itself, including when it is dangling.
func (l Link) Stat() (os.FileInfo, error) {
	return os.Lstat(l.Path())
}

// Exists reports whether a symlink exists at Path.
//
// Dangling symlinks still count as existing.
func (l Link) Exists() bool {
	ok, _ := l.isSymlink()
	return ok
}

// Target returns the cached raw symlink target string, if any.
func (l Link) Target() (string, bool) {
	if l.target == nil {
		return "", false
	}
	return *l.target, true
}

// MustTarget returns the cached target string or panics when it is absent.
func (l *Link) MustTarget() string {
	if l.target == nil {
		panic("link target is not loaded")
	}
	return *l.target
}

// SetTarget stores a raw symlink target string in memory and marks the link
// dirty.
func (l *Link) SetTarget(target string) {
	l.target = &target
	l.memory = MemoryDirty
}

// SetDefaultTarget stores target only when no cached target is present.
//
// It returns whether the default was applied.
func (l *Link) SetDefaultTarget(target string) bool {
	if l.target != nil {
		return false
	}
	l.SetTarget(target)
	return true
}

// HasTarget reports whether a target string is currently cached.
func (l Link) HasTarget() bool {
	return l.target != nil
}

// HasContent reports whether a target string is currently cached.
func (l Link) HasContent() bool {
	return l.HasTarget()
}

// ClearTarget removes the cached target string and resets memory state.
func (l *Link) ClearTarget() {
	l.target = nil
	l.memory = MemoryUnknown
}

// ClearContents removes the cached target without changing disk knowledge.
func (l *Link) ClearContents() { l.ClearTarget() }

// IsEmpty reports whether a target is absent.
func (l Link) IsEmpty() bool { return !l.HasTarget() }

// ConduitSeedDefault installs a target from the encountered outer subject.
func (l *Link) ConduitSeedDefault(subject any) bool {
	if !l.HasTarget() {
		if provider, ok := subject.(DefaultProvider[string]); ok {
			return l.SetDefaultTarget(provider.Default())
		}
	}
	return false
}

// ResolvedTargetPath resolves the cached target against the link's parent
// directory when it is relative.
func (l Link) ResolvedTargetPath() (string, bool) {
	target, ok := l.Target()
	if !ok {
		return "", false
	}
	if filepath.IsAbs(target) {
		return filepath.Clean(target), true
	}
	return filepath.Clean(filepath.Join(filepath.Dir(l.path), target)), true
}

// TargetExists reports whether the resolved target currently exists.
func (l Link) TargetExists() (bool, error) {
	targetPath, ok := l.ResolvedTargetPath()
	if !ok {
		return false, nil
	}
	_, err := os.Stat(targetPath)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}
	return false, err
}

// IsDangling reports whether the cached target currently resolves to a missing
// filesystem entry.
func (l Link) IsDangling() (bool, error) {
	if !l.HasTarget() {
		return false, nil
	}
	exists, err := l.TargetExists()
	if err != nil {
		return false, err
	}
	return !exists, nil
}

// Validate reports an error when Path exists but is not a symlink, or when
// validation policy rejects any symlink parent in the path.
func (l Link) Validate(opts ValidateOptions) error {
	if err := validatePathSafetyPolicy(opts.PathSafetyPolicy); err != nil {
		return err
	}
	if l.Path() == "" {
		return nil
	}
	return l.node.validate(opts, expectLink)
}

// AsFileLink validates and narrows the link without loading or changing its state.
func (l Link) AsFileLink(policy PathSafetyPolicy) (FileLink, error) {
	typed := FileLink{Link: l}
	if err := typed.Validate(ValidateOptions{PathSafetyPolicy: policy}); err != nil {
		return FileLink{}, err
	}
	return typed, nil
}

// AsDirLink validates and narrows the link without loading or changing its state.
func (l Link) AsDirLink(policy PathSafetyPolicy) (DirLink, error) {
	typed := DirLink{Link: l}
	if err := typed.Validate(ValidateOptions{PathSafetyPolicy: policy}); err != nil {
		return DirLink{}, err
	}
	return typed, nil
}

func (l Link) validateTarget(policy PathSafetyPolicy, kind expectedNodeKind) error {
	path, ok := l.ResolvedTargetPath()
	if !ok {
		return nil
	}
	return guardPathMutation(path, policy, kind)
}

// Delete removes the symlink when it exists, clears cached target state, and
// marks disk state missing.
//
// Delete fails if Path exists but is not a symlink.
func (l *Link) Delete(ctx Context) error {
	if err := guardPathMutation(l.Path(), ctx.pathSafetyPolicy(), expectLink); err != nil {
		return err
	}
	info, err := os.Lstat(l.Path())
	if err != nil {
		if os.IsNotExist(err) {
			l.ClearTarget()
			l.applyPresenceObservation(expectLink, DiskMissing)
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return fmt.Errorf("path %s is not a symlink", l.Path())
	}
	if err := os.Remove(l.Path()); err != nil {
		return err
	}
	l.ClearTarget()
	l.applyPresenceObservation(expectLink, DiskMissing)
	return nil
}

// Observe acquires and publishes fresh link-entry evidence without following the target.
func (l *Link) Observe(ctx Context) (Observation, error) {
	return l.node.updateObservation(expectLink, ctx)
}

// Baseline returns the independent retained protective evidence without IO.
func (l Link) Baseline() Observation { return l.cacheState.baseline }

// AcceptBaseline accepts evidence for this subject, without IO or syncing memory.
func (l *Link) AcceptBaseline(o Observation) error {
	if o.disk == DiskUnknown || o.kind != expectLink || o.path != l.Path() {
		return fmt.Errorf("baseline does not describe link %s", l.Path())
	}
	l.acceptBaseline(o)
	return nil
}

// DiskState returns the last known disk-state metadata.
func (l Link) DiskState() DiskState {
	return l.current.disk
}

// MemoryState returns the last known memory-state metadata.
func (l Link) MemoryState() MemoryState {
	return l.memory
}

// HasKnownDiskState reports whether disk state is something other than
// DiskUnknown.
func (l Link) HasKnownDiskState() bool {
	return l.current.disk != DiskUnknown
}

// WasObservedOnDisk reports whether the last known disk state is DiskPresent.
func (l Link) WasObservedOnDisk() bool {
	return l.current.disk == DiskPresent
}

// HasBeenLoaded reports whether memory state has progressed beyond
// MemoryUnknown.
func (l Link) HasBeenLoaded() bool {
	return l.memory == MemoryLoaded || l.memory == MemorySynced || l.memory == MemoryDirty
}

// IsDirty reports whether the cached target has changed since load or sync.
func (l Link) IsDirty() bool {
	return l.memory == MemoryDirty
}

// Compose

// ComposePath binds the link to path and resets cached target and state.
func (l *Link) ComposePath(path string) {
	l.node.ComposePath(path)
	l.target = nil
	l.cacheState = cacheState{}
}

// Load

// Unload clears the cached target and resets memory state.
//
// It preserves the current disk-state metadata.
func (l *Link) Unload() {
	l.target = nil
	l.memory = MemoryUnknown
}

// Discover

// Discover refreshes disk-state metadata without replacing the cached target.
//
// For Link, Discover has the same local effect as Scan.
func (l *Link) Discover() (DiskState, error) {
	return l.Scan()
}

// Sync

// Sync creates or rewrites the symlink from the cached target when policy
// allows the current state.
//
// Sync ensures the parent directory for the link itself but does not create or
// validate the link target payload.
func (l *Link) Sync(ctx Context) (ResultCode, error) {
	if l.target == nil {
		return SyncSkippedNoContent, nil
	}
	if err := ctx.SyncPolicy.validate(); err != nil {
		return SyncFailed, err
	}
	if !ctx.syncPolicy().allows(l.memory, l.current.disk) {
		return SyncSkippedPolicy, nil
	}
	if err := guardPathMutation(l.Path(), ctx.pathSafetyPolicy(), expectLink); err != nil {
		return SyncFailed, err
	}
	if err := os.MkdirAll(filepath.Dir(l.path), ctx.DirMode); err != nil {
		return SyncFailed, err
	}
	l.applyObservation(Observation{})
	if err := l.replace(*l.target); err != nil {
		return SyncFailed, err
	}
	l.applyPresenceObservation(expectLink, DiskPresent)
	l.markSynced()
	return SyncWritten, nil
}

// Scan

// Scan refreshes disk-state metadata without replacing the cached target.
//
// Scan fails if Path exists but is not a symlink.
func (l *Link) Scan() (DiskState, error) {
	_, state, err := l.readTarget()
	if err != nil {
		return state, err
	}
	l.applyPresenceObservation(expectLink, state)
	return state, nil
}

func (l Link) isSymlink() (bool, error) {
	info, err := os.Lstat(l.Path())
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return info.Mode()&os.ModeSymlink != 0, nil
}

func (l *Link) readTarget() (string, DiskState, error) {
	info, err := os.Lstat(l.Path())
	if err != nil {
		if os.IsNotExist(err) {
			return "", DiskMissing, nil
		}
		return "", DiskUnknown, err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return "", DiskUnknown, fmt.Errorf("path %s is not a symlink", l.Path())
	}
	target, err := os.Readlink(l.Path())
	if err != nil {
		return "", DiskUnknown, err
	}
	return target, DiskPresent, nil
}

func (l Link) replace(target string) error {
	info, err := os.Lstat(l.Path())
	if err == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("path %s is not a symlink", l.Path())
		}
		if err := os.Remove(l.Path()); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	return os.Symlink(target, l.Path())
}
