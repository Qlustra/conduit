package layout

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/qlustra/conduit/internal/composition/binding"
	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

// Link models a symlink entry with explicit disk and memory state.
//
// Link manages only the symlink node at its own path. It does not create,
// validate, or synchronize the target payload beyond resolving and observing
// the target path when asked.
type Link struct {
	node
	anyLinkRole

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
			path: cleanBoundPath(path),
		},
	}
	if composed {
		link.compositionAnchor = binding.WithBase(composeBase)
	}
	return link
}

// Ext returns the final extension of the link path.
func (l Link) Ext() string {
	_, ext := splitBaseExt(l.Base())
	return ext
}

// Readlink reads the raw symlink target under ctx.PathSafetyPolicy without
// following referents.
func (l Link) Readlink(ctx Context) (string, error) {
	if err := ctx.PathSafetyPolicy.Validate(); err != nil {
		return "", err
	}
	return fsys.ReadLink(l.Path(), ctx.PathSafetyPolicy)
}

// Stat inspects the symlink entry itself under ctx.PathSafetyPolicy, including
// when it is dangling, and returns its os.FileInfo.
func (l Link) Stat(ctx Context) (os.FileInfo, error) {
	return l.node.stat(ctx, expectLink)
}

// Exists reports whether a symlink exists at Path under ctx.PathSafetyPolicy.
//
// Dangling symlinks still count as existing.
func (l Link) Exists(ctx Context) (bool, error) {
	if err := guardPathParents(l.Path(), ctx.pathSafetyPolicy()); err != nil {
		return false, err
	}
	return l.isSymlink()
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
	l.setMemory(MemoryDirty)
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
	l.setMemory(MemoryUnknown)
}

// ClearContents removes the cached target without changing disk knowledge.
func (l *Link) ClearContents() { l.ClearTarget() }

// IsEmpty reports whether a target is absent.
func (l Link) IsEmpty() bool { return !l.HasTarget() }

func (l *Link) hasDefault(subject any) bool {
	_, ok := subject.(DefaultProvider[string])
	return ok
}

func (l *Link) seedDefault(subject any) bool {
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

// TargetExists reports whether the resolved cached target currently exists
// under ctx.PathSafetyPolicy.
func (l Link) TargetExists(ctx Context) (bool, error) {
	if err := ctx.PathSafetyPolicy.Validate(); err != nil {
		return false, err
	}
	targetPath, ok := l.ResolvedTargetPath()
	if !ok {
		return false, nil
	}
	if err := guardPathParents(targetPath, ctx.PathSafetyPolicy); err != nil {
		return false, err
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
// filesystem entry under ctx.PathSafetyPolicy.
func (l Link) IsDangling(ctx Context) (bool, error) {
	if err := ctx.PathSafetyPolicy.Validate(); err != nil {
		return false, err
	}
	if !l.HasTarget() {
		return false, nil
	}
	exists, err := l.TargetExists(ctx)
	if err != nil {
		return false, err
	}
	return !exists, nil
}

// Validate reports an error when Path is empty, when Path exists but is not a
// symlink, or when validation policy rejects any symlink parent in the path.
func (l Link) Validate(opts ValidateOptions) error {
	return l.node.validate(opts, expectLink)
}

// AsFileLink validates and narrows the link without loading or changing its state.
func (l Link) AsFileLink(safety policy.PathSafety) (FileLink, error) {
	typed := FileLink{Link: l}
	if err := typed.Validate(ValidateOptions{PathSafetyPolicy: safety}); err != nil {
		return FileLink{}, err
	}
	return typed, nil
}

// AsDirLink validates and narrows the link without loading or changing its state.
func (l Link) AsDirLink(safety policy.PathSafety) (DirLink, error) {
	typed := DirLink{Link: l}
	if err := typed.Validate(ValidateOptions{PathSafetyPolicy: safety}); err != nil {
		return DirLink{}, err
	}
	return typed, nil
}

func (l Link) validateTarget(safety policy.PathSafety, kind expectedNodeKind) error {
	path, ok := l.ResolvedTargetPath()
	if !ok {
		return nil
	}
	return guardPathMutation(path, safety, kind)
}

// Delete removes the symlink when it exists, clears cached target state, and
// marks disk state missing.
//
// Delete fails if Path exists but is not a symlink.
func (l *Link) Delete(ctx Context) error {
	entry, err := fsys.Inspect(l.Path(), expectLink, ctx.pathSafetyPolicy())
	if err != nil {
		return err
	}
	if !entry.Present {
		l.ClearTarget()
		l.applyPresenceObservation(expectLink, DiskMissing)
		return nil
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
	return l.memoryState()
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

// HasKnownMemoryState reports whether memory state is something other than
// MemoryUnknown. Use HasContent to check whether a target is cached.
func (l Link) HasKnownMemoryState() bool {
	return l.memoryState() != MemoryUnknown
}

// IsDirty reports whether the cached target has changed since load or sync.
func (l Link) IsDirty() bool {
	return l.memoryState() == MemoryDirty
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
	l.setMemory(MemoryUnknown)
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

func validateLinkTarget(target string) error {
	if target == "" {
		return fmt.Errorf("invalid link target: target must not be empty")
	}
	if strings.ContainsRune(target, 0) {
		return fmt.Errorf("invalid link target %q: target must not contain NUL bytes", target)
	}
	return nil
}

func (Link) ensureKind() policy.Ensure { return policy.EnsureStateful }

// Ensure creates a missing link from its cached target without invoking Seed.
func (l *Link) Ensure(ctx Context) error {
	_, err := l.EnsureWithResult(ctx)
	return err
}

// EnsureWithResult preserves an existing link and never creates its referent.
func (l *Link) EnsureWithResult(ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.Validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.EnsurePolicy.Has(l.ensureKind()) {
		return EnsureSkippedPolicy, nil
	}
	o, err := l.Observe(ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if o.disk == DiskPresent {
		return EffectAlreadySatisfied, nil
	}
	if l.target == nil {
		return EnsureFailed, ErrEnsureNoTarget
	}
	if err := validateLinkTarget(*l.target); err != nil {
		return EnsureFailed, err
	}
	if err := guardPathMutation(l.Path(), ctx.PathSafetyPolicy, expectLink); err != nil {
		return EnsureFailed, err
	}
	if err := os.MkdirAll(filepath.Dir(l.Path()), ctx.DirMode); err != nil {
		return EnsureFailed, err
	}
	if err := os.Symlink(*l.target, l.Path()); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return EnsureFailed, err
		}
		present, checkErr := ensurePresence(l.Path(), expectLink, ctx)
		if checkErr != nil {
			return EnsureFailed, checkErr
		}
		if !present {
			return EnsureFailed, err
		}
		return EffectAlreadySatisfied, nil
	}
	post, err := l.Observe(ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if post.disk != DiskPresent {
		return EnsureFailed, fmt.Errorf("created link missing during observation: %s", l.Path())
	}
	l.acceptBaseline(post)
	l.markSynced()
	return EnsureEnsured, nil
}

// Load reads a link's raw target, including dangling links, under ctx.
func (l *Link) Load(ctx Context) (ResultCode, error) {
	if err := validateLocalLoad(ctx); err != nil {
		return EffectFailed, err
	}
	o, err := l.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	if o.disk == DiskMissing {
		return loadMissing(ctx, l.Path(), l.ClearContents)
	}
	target, err := fsys.ReadLink(l.Path(), ctx.PathSafetyPolicy)
	if err != nil {
		return EffectFailed, fmt.Errorf("read link %s: %w", l.Path(), err)
	}
	if l.memoryState() == MemoryDirty && l.target != nil && *l.target != target {
		result, err := loadConflict(ctx, l.Path())
		if err != nil || result != EffectApplied {
			return result, err
		}
	}
	l.target = &target
	l.setMemory(MemoryLoaded)
	return EffectApplied, nil
}

// Save writes the cached raw link target.
func (l *Link) Save(ctx Context) (ResultCode, error) {
	if err := validateLocalSave(ctx); err != nil {
		return EffectFailed, err
	}
	o, err := l.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	if l.target == nil {
		return EffectFailed, ErrSaveNoTarget
	}
	if o.disk == DiskPresent {
		target, err := fsys.ReadLink(l.Path(), ctx.PathSafetyPolicy)
		if err != nil {
			return EffectFailed, err
		}
		if target == *l.target {
			l.acceptBaseline(o)
			l.markSynced()
			return EffectAlreadySatisfied, nil
		}
	}
	result, err := saveMutationAllowed(ctx, l.Path(), l.Baseline(), o)
	if err != nil || result != EffectApplied {
		return result, err
	}
	if err := fsys.ReplaceSymlink(l.Path(), *l.target, ctx.writeOptions()); err != nil {
		return EffectFailed, err
	}
	post, err := l.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	if post.disk != DiskPresent {
		return EffectFailed, fmt.Errorf("saved link missing during observation: %s", l.Path())
	}
	l.acceptBaseline(post)
	l.markSynced()
	return EffectApplied, nil
}

// FileLink is a Link that exposes the resolved target as a File handle.
//
// Trust boundary: TargetFile resolves the cached symlink target relative to
// the link's parent directory and intentionally allows targets outside
// ComposedBaseDir (for example, shared external assets). Callers handling
// untrusted symlink targets should verify containment explicitly before
// operating on the returned File.
type FileLink struct {
	Link
	fileLinkRole
}

// TargetFile returns a checked handle for the cached target, even if it is missing.
func (l FileLink) TargetFile(safety policy.PathSafety) (File, error) {
	path, ok := l.ResolvedTargetPath()
	if !ok {
		return File{}, fmt.Errorf("link target is not loaded")
	}
	if err := l.validateTarget(safety, expectFile); err != nil {
		return File{}, err
	}
	return NewFile(path), nil
}

// MustTargetFile returns the checked target or panics on error.
func (l FileLink) MustTargetFile(safety policy.PathSafety) File {
	target, err := l.TargetFile(safety)
	if err != nil {
		panic(err)
	}
	return target
}

// Validate checks the link and any cached target without loading either.
func (l FileLink) Validate(opts ValidateOptions) error {
	if err := l.Link.Validate(opts); err != nil {
		return err
	}
	return l.validateTarget(opts.PathSafetyPolicy, expectFile)
}

// DirLink is a Link that exposes the resolved target as a Dir handle.
//
// Trust boundary: TargetDir resolves the cached symlink target relative to
// the link's parent directory and intentionally allows targets outside
// ComposedBaseDir. Callers handling untrusted symlink targets should verify
// containment explicitly before operating on the returned Dir.
type DirLink struct {
	Link
	dirLinkRole
}

// TargetDir returns a checked handle for the cached target, even if it is missing.
func (l DirLink) TargetDir(safety policy.PathSafety) (Dir, error) {
	path, ok := l.ResolvedTargetPath()
	if !ok {
		return Dir{}, fmt.Errorf("link target is not loaded")
	}
	if err := l.validateTarget(safety, expectDir); err != nil {
		return Dir{}, err
	}
	return NewDir(path), nil
}

// MustTargetDir returns the checked target or panics on error.
func (l DirLink) MustTargetDir(safety policy.PathSafety) Dir {
	target, err := l.TargetDir(safety)
	if err != nil {
		panic(err)
	}
	return target
}

// Validate checks the link and any cached target without loading either.
func (l DirLink) Validate(opts ValidateOptions) error {
	if err := l.Link.Validate(opts); err != nil {
		return err
	}
	return l.validateTarget(opts.PathSafetyPolicy, expectDir)
}
