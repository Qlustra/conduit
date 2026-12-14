package layout

import (
	"fmt"
	"os"

	"github.com/qlustra/conduit/internal/carrier"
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
	carrier.FormatRole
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
	f.memory = MemoryDirty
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
	f.memory = MemoryUnknown
}

// ClearContents removes cached content while preserving disk knowledge.
func (f *Format[T, C]) ClearContents() { f.Clear() }

// IsEmpty reports whether cached content is absent.
func (f Format[T, C]) IsEmpty() bool { return !f.HasContent() }

// ConduitSeedDefault installs a typed default from the encountered outer subject.
func (f *Format[T, C]) ConduitSeedDefault(subject any) bool {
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

// Write marshals value and writes it directly to disk.
//
// Write does not update cached content or the protective baseline. It discards
// current evidence before attempting IO, which may partially change disk.
func (f *Format[T, C]) Write(value T, ctx Context) error {
	if err := validateWritePolicies(ctx); err != nil {
		return err
	}
	data, err := f.codec().Marshal(value)
	if err != nil {
		return err
	}
	f.applyObservation(Observation{})
	return f.File.WriteBytes(data, ctx)
}

// Read reads and unmarshals the file from disk without changing cached state.
func (f Format[T, C]) Read() (T, error) {
	data, err := f.File.ReadBytes()
	if err != nil {
		var zero T
		return zero, err
	}
	return f.codec().Unmarshal(data)
}

// ReadIfExists reads and unmarshals the file when it exists.
//
// It returns ok == false for a missing file and does not change cached state.
func (f Format[T, C]) ReadIfExists() (T, bool, error) {
	data, ok, err := f.File.ReadBytesIfExists()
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
// When stale-clear is selected and the source is missing, the cleared cache
// receives the default and becomes dirty. Preserved results and errors from Load
// are returned without initializing the cache.
// Nothing is written until Save or Sync is called.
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

// Save writes the currently cached value to disk.
//
// Save fails when no cached content is present. On success it marks disk state
// present and memory state synced.
func (f *Format[T, C]) Save(ctx Context) error {
	if f.content == nil {
		return fmt.Errorf("file content is not loaded")
	}
	return f.saveLoaded(ctx)
}

func (f *Format[T, C]) saveLoaded(ctx Context) error {
	if err := f.Write(*f.content, ctx); err != nil {
		return err
	}
	f.applyPresenceObservation(expectFile, DiskPresent)
	f.markSynced()
	return nil
}

// EnsureWithResult materializes the backing file when the ensure policy allows
// syncable nodes and returns its outcome without reporting it.
func (f Format[T, C]) EnsureWithResult(ctx Context) (ResultCode, error) {
	if err := ctx.EnsurePolicy.validate(); err != nil {
		return EnsureFailed, err
	}
	if !ctx.ensurePolicy().allowsSyncable() {
		return EnsureSkippedPolicy, nil
	}

	fileCtx := ctx.withEnsurePolicy(EnsureFiles)
	err := f.File.Ensure(fileCtx)
	result := EnsureEnsured
	if err != nil {
		result = EnsureFailed
	}
	return result, err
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
	f.memory = MemoryUnknown
}

// Discover

// Discover refreshes disk-state metadata without replacing cached content.
//
// For Format, Discover has the same local effect as Scan.
func (f *Format[T, C]) Discover() (DiskState, error) {
	return f.Scan()
}

// Sync

// Sync writes the cached value when content is present and ctx.SyncPolicy
// allows the current memory and disk state.
//
// Sync returns a skip result instead of an error when no content is cached or
// when policy excludes the current state.
func (f *Format[T, C]) Sync(ctx Context) (ResultCode, error) {
	if f.content == nil {
		return SyncSkippedNoContent, nil
	}
	if err := ctx.SyncPolicy.validate(); err != nil {
		return SyncFailed, err
	}
	if !ctx.syncPolicy().allows(f.memory, f.current.disk) {
		return SyncSkippedPolicy, nil
	}
	if err := f.saveLoaded(ctx); err != nil {
		return SyncFailed, err
	}
	return SyncWritten, nil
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
	return f.memory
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

// HasBeenLoaded reports whether memory state has progressed beyond
// MemoryUnknown.
func (f Format[T, C]) HasBeenLoaded() bool {
	return f.memory == MemoryLoaded || f.memory == MemorySynced || f.memory == MemoryDirty
}

// IsDirty reports whether the cached value was set or changed in memory since
// the last load or sync.
func (f Format[T, C]) IsDirty() bool {
	return f.memory == MemoryDirty
}

// Scan

// Scan refreshes disk-state metadata without replacing cached content.
func (f *Format[T, C]) Scan() (DiskState, error) {
	info, err := os.Lstat(f.Path())
	if err == nil {
		if !info.Mode().IsRegular() {
			return f.current.disk, fmt.Errorf("path %s is not a regular file", f.Path())
		}
		f.applyPresenceObservation(expectFile, DiskPresent)
		return f.current.disk, nil
	}
	if os.IsNotExist(err) {
		f.applyPresenceObservation(expectFile, DiskMissing)
		return f.current.disk, nil
	}
	return f.current.disk, err
}
