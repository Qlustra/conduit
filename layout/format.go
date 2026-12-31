package layout

import (
	"bytes"
	"fmt"

	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

// Format is a codec-backed typed file with explicit disk and memory state.
//
// Format combines a file path with cached typed content and tracks the two
// independent axes that matter in Conduit:
//   - what is currently known about the file on disk
//   - what is currently known about the cached in-memory value
//
// Concrete wrappers such as formats.JSONFile, formats.YAMLFile,
// formats.TOMLFile, and formats.EnvFile embed Format with a fixed codec.
type Format[T any, C Codec[T]] struct {
	File
	formatRole
	content *T
	cacheState
}

// Ops

// Get returns the cached typed value, if any.
func (f Format[T, C]) Get() (T, bool) {
	if f.content == nil {
		var zero T
		return zero, false
	}
	return *f.content, true
}

// MustGet returns the cached typed value or panics when no value is loaded.
func (f *Format[T, C]) MustGet() T {
	if f.content == nil {
		panic("file content is not loaded")
	}
	return *f.content
}

// Set replaces the cached typed value and marks memory state dirty.
func (f *Format[T, C]) Set(value T) {
	f.content = &value
	f.setMemory(MemoryDirty)
}

// SetDefault stores value only when no cached content is present.
//
// It returns whether the default was applied.
func (f *Format[T, C]) SetDefault(value T) bool {
	if f.content != nil {
		return false
	}
	f.Set(value)
	return true
}

// Clear removes cached content and resets memory state to MemoryUnknown.
//
// It preserves the current disk-state metadata.
func (f *Format[T, C]) Clear() {
	f.content = nil
	f.setMemory(MemoryUnknown)
}

// ClearContents removes cached content while preserving disk knowledge.
func (f *Format[T, C]) ClearContents() { f.Clear() }

// IsEmpty reports whether cached content is absent.
func (f Format[T, C]) IsEmpty() bool { return !f.HasContent() }

func (f *Format[T, C]) hasDefault(subject any) bool {
	_, ok := subject.(DefaultProvider[T])
	return ok
}

func (f *Format[T, C]) seedDefault(subject any) bool {
	if !f.HasContent() {
		if provider, ok := subject.(DefaultProvider[T]); ok {
			return f.SetDefault(provider.Default())
		}
	}
	return false
}

// Delete removes the file from disk when it exists, clears cached content, and
// marks disk state missing.
func (f *Format[T, C]) Delete(ctx Context) error {
	if err := f.File.DeleteIfExists(ctx); err != nil {
		return err
	}
	f.Clear()
	f.applyPresenceObservation(expectFile, DiskMissing)
	return nil
}

// Codec

// Codec converts between typed values and raw file bytes for Format.
type Codec[T any] interface {
	Marshal(T) ([]byte, error)
	Unmarshal([]byte) (T, error)
}

func (f Format[T, C]) codec() C {
	var c C
	return c
}

// Codec returns the node's Codec[T] implementation.
func (f Format[T, C]) Codec() Codec[T] {
	var c C
	return c
}

// Write marshals value and writes it directly to disk.
//
// Write does not update cached content, observation, or the protective baseline.
// Retained evidence may no longer describe disk after the attempt.
func (f *Format[T, C]) Write(value T, ctx Context) error {
	if err := validateWritePolicies(ctx); err != nil {
		return err
	}
	data, err := f.codec().Marshal(value)
	if err != nil {
		return err
	}
	return f.File.WriteBytes(data, ctx)
}

// Read reads and unmarshals the file from disk under ctx.PathSafetyPolicy
// without changing cached state.
func (f Format[T, C]) Read(ctx Context) (T, error) {
	data, err := f.File.ReadBytes(ctx)
	if err != nil {
		var zero T
		return zero, err
	}
	return f.codec().Unmarshal(data)
}

// ReadIfExists reads and unmarshals the file when it exists under
// ctx.PathSafetyPolicy.
//
// It returns ok == false for a missing file and does not change cached state.
func (f Format[T, C]) ReadIfExists(ctx Context) (T, bool, error) {
	data, ok, err := f.File.ReadBytesIfExists(ctx)
	if err != nil || !ok {
		var zero T
		return zero, ok, err
	}

	value, err := f.codec().Unmarshal(data)
	return value, true, err
}

// LoadOrInit loads existing content or installs defaultValue in memory when
// the file is missing.
//
// Because [DefaultContext] sets [policy.LoadStaleIgnore] (which returns
// [LoadPreservedMissing] on absent files), set ctx.LoadStalePolicy to
// [policy.LoadStaleClear] when calling LoadOrInit to initialize missing files.
// When stale-clear is selected and the source is missing, the cleared cache
// receives defaultValue and becomes dirty. Preserved results and errors from
// Load are returned without initializing the cache.
// Nothing is written until Save is called.
func (f *Format[T, C]) LoadOrInit(defaultValue T, ctx Context) (ResultCode, error) {
	result, err := f.Load(ctx)
	if err != nil {
		return result, err
	}
	if result == EffectApplied && f.Observation().DiskState() == DiskMissing && !f.HasContent() {
		f.Set(defaultValue)
		return EffectApplied, nil
	}
	return result, nil
}

// Compose

// ComposePath binds the format to path and resets its cached content and state.
func (f *Format[T, C]) ComposePath(path string) {
	f.File = NewFile(path)
	f.content = nil
	f.cacheState = cacheState{}
}

// Load

// HasContent reports whether a typed value is currently cached in memory.
func (f Format[T, C]) HasContent() bool {
	return f.content != nil
}

// Unload clears cached content and resets memory state to MemoryUnknown.
//
// It preserves the current disk-state metadata.
func (f *Format[T, C]) Unload() {
	f.content = nil
	f.setMemory(MemoryUnknown)
}

// States

// Baseline returns the independent retained protective evidence without IO.
func (f Format[T, C]) Baseline() Observation { return f.cacheState.baseline }

// AcceptBaseline accepts evidence for this subject, without IO or syncing memory.
func (f *Format[T, C]) AcceptBaseline(o Observation) error {
	if o.disk == DiskUnknown || o.kind != expectFile || o.path != f.Path() {
		return fmt.Errorf("baseline does not describe file %s", f.Path())
	}
	f.acceptBaseline(o)
	return nil
}

// DiskState returns the last known disk-state metadata.
func (f Format[T, C]) DiskState() DiskState {
	return f.current.disk
}

// MemoryState returns the last known memory-state metadata.
func (f Format[T, C]) MemoryState() MemoryState {
	return f.memoryState()
}

// HasKnownDiskState reports whether disk state is something other than
// DiskUnknown.
func (f Format[T, C]) HasKnownDiskState() bool {
	return f.current.disk != DiskUnknown
}

// WasObservedOnDisk reports whether the last known disk state is DiskPresent.
func (f Format[T, C]) WasObservedOnDisk() bool {
	return f.current.disk == DiskPresent
}

// HasKnownMemoryState reports whether memory state is something other than
// MemoryUnknown. It does not imply a cached value is present; use HasContent.
func (f Format[T, C]) HasKnownMemoryState() bool {
	return f.memoryState() != MemoryUnknown
}

// IsDirty reports whether the cached value was set or changed in memory since
// the last load or sync.
func (f Format[T, C]) IsDirty() bool {
	return f.memoryState() == MemoryDirty
}

func (Format[T, C]) ensureKind() policy.Ensure { return policy.EnsureStateful }

// Ensure materializes cached content without invoking Seed.
func (f *Format[T, C]) Ensure(ctx Context) error {
	_, err := f.EnsureWithResult(ctx)
	return err
}

// EnsureWithResult creates a missing backing file and accepts its observed baseline.
func (f *Format[T, C]) EnsureWithResult(ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.Validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.EnsurePolicy.Has(f.ensureKind()) {
		return EnsureSkippedPolicy, nil
	}
	o, err := f.Observe(ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if o.disk == DiskPresent {
		return EffectAlreadySatisfied, nil
	}
	if err := validateWritePolicies(ctx); err != nil {
		return EnsureFailed, err
	}
	var data []byte
	if f.content != nil {
		data, err = f.codec().Marshal(*f.content)
		if err != nil {
			return EnsureFailed, fmt.Errorf("encode intent %s: %w", f.Path(), err)
		}
	}
	created, err := fsys.CreateFileOnly(f.Path(), data, ctx.writeOptions())
	if err != nil {
		return EnsureFailed, err
	}
	if !created {
		return EffectAlreadySatisfied, nil
	}
	post, err := f.Observe(ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if post.disk != DiskPresent {
		return EnsureFailed, fmt.Errorf("created file missing during observation: %s", f.Path())
	}
	f.acceptBaseline(post)
	f.markSynced()
	return EnsureEnsured, nil
}

// Load observes and loads disk content according to ctx without accepting a baseline.
func (f *Format[T, C]) Load(ctx Context) (ResultCode, error) {
	if err := validateLocalLoad(ctx); err != nil {
		return EffectFailed, err
	}
	o, err := f.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	if o.disk == DiskMissing {
		return loadMissing(ctx, f.Path(), f.ClearContents)
	}
	data, err := readFileContent(f.Path(), ctx.PathSafetyPolicy)
	if err != nil {
		return EffectFailed, fmt.Errorf("load %s: %w", f.Path(), err)
	}
	if f.memoryState() == MemoryDirty && f.content != nil {
		intended, err := f.codec().Marshal(*f.content)
		if err != nil {
			return EffectFailed, fmt.Errorf("encode intent %s: %w", f.Path(), err)
		}
		if !bytes.Equal(intended, data) {
			result, err := loadConflict(ctx, f.Path())
			if err != nil || result != EffectApplied {
				return result, err
			}
		}
	}
	value, err := f.codec().Unmarshal(data)
	if err != nil {
		return EffectFailed, fmt.Errorf("decode %s: %w", f.Path(), err)
	}
	f.content = &value
	f.setMemory(MemoryLoaded)
	return EffectApplied, nil
}

// Save writes cached typed content, or an empty file when content is absent.
func (f *Format[T, C]) Save(ctx Context) (ResultCode, error) {
	if err := validateLocalSave(ctx); err != nil {
		return EffectFailed, err
	}
	o, err := f.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	var data []byte
	if f.content != nil {
		data, err = f.codec().Marshal(*f.content)
		if err != nil {
			return EffectFailed, fmt.Errorf("encode intent %s: %w", f.Path(), err)
		}
	}
	if o.disk == DiskPresent {
		disk, err := readFileContent(f.Path(), ctx.PathSafetyPolicy)
		if err != nil {
			return EffectFailed, err
		}
		if bytes.Equal(data, disk) {
			f.acceptBaseline(o)
			f.markSynced()
			return EffectAlreadySatisfied, nil
		}
	}
	result, err := saveMutationAllowed(ctx, f.Path(), f.Baseline(), o)
	if err != nil || result != EffectApplied {
		return result, err
	}
	if err := f.File.WriteBytes(data, ctx); err != nil {
		return EffectFailed, err
	}
	post, err := f.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	if post.disk != DiskPresent {
		return EffectFailed, fmt.Errorf("saved file missing during observation: %s", f.Path())
	}
	f.acceptBaseline(post)
	f.markSynced()
	return EffectApplied, nil
}
