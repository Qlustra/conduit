package layout

import (
	"fmt"

	"github.com/qlustra/conduit/internal/cache"
	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

// DiskState records what a stateful node currently knows about the
// corresponding filesystem entry.
type DiskState uint8

const (
	// DiskUnknown means disk state has not been observed, or known state was
	// discarded during composition.
	DiskUnknown DiskState = iota

	// DiskMissing means the entry was checked and was absent on disk.
	DiskMissing

	// DiskPresent means the entry was checked and was present on disk.
	DiskPresent
)

// MemoryState records the state of a stateful node's in-memory intent.
// It does not by itself establish whether a cached value is present.
type MemoryState uint8

const (
	// MemoryUnknown means no meaningful in-memory content is currently loaded.
	MemoryUnknown MemoryState = iota

	// MemoryLoaded means in-memory content originated in a successful disk read;
	// it does not prove alignment with a separate observation or current disk state.
	MemoryLoaded

	// MemorySynced means Save fulfilled the intent, either by applying a write
	// and observing afterward or by verifying it was already satisfied. It does
	// not require a cached value or prove equality with current disk state.
	MemorySynced

	// MemoryDirty means in-memory content was set or changed after load or sync.
	MemoryDirty
)

type cacheState struct {
	baseline Observation
	memoryGuard
}

func (c *cacheState) acceptBaseline(o Observation) { c.baseline = o }
func (c cacheState) memoryState() MemoryState      { return MemoryState(cache.Read(c.memoryGuard)) }
func (c *cacheState) setMemory(m MemoryState)      { cache.Write(&c.memoryGuard, uint8(m)) }
func (c *cacheState) markSynced()                  { c.setMemory(MemorySynced) }

// ensurePresence checks path safety and kind in a single Lstat pass without
// publishing an observation.
func ensurePresence(path string, kind expectedNodeKind, ctx Context) (bool, error) {
	entry, err := fsys.Inspect(path, kind, ctx.PathSafetyPolicy)
	if err != nil {
		return false, err
	}
	return entry.Present, nil
}

func ensureFile(path string, ctx Context) (ResultCode, error) {
	present, err := ensurePresence(path, expectFile, ctx)
	if err != nil {
		return EnsureFailed, err
	}
	if present {
		return EffectAlreadySatisfied, nil
	}
	created, err := fsys.CreateFileOnly(path, nil, ctx.writeOptions())
	if err != nil {
		return EnsureFailed, err
	}
	if !created {
		return EffectAlreadySatisfied, nil
	}
	return EnsureEnsured, nil
}

func loadMissing(ctx Context, path string, clear func()) (ResultCode, error) {
	switch ctx.LoadStalePolicy {
	case policy.LoadStaleFail:
		return EffectFailed, fmt.Errorf("%s: %w", path, ErrLoadStale)
	case policy.LoadStaleIgnore:
		return LoadPreservedMissing, nil
	case policy.LoadStaleClear:
		clear()
		return EffectApplied, nil
	default:
		return EffectFailed, ctx.LoadStalePolicy.Validate()
	}
}

func loadConflict(ctx Context, path string) (ResultCode, error) {
	switch ctx.ConflictPolicy {
	case policy.ConflictFail:
		return EffectFailed, fmt.Errorf("%s: %w", path, ErrLoadConflict)
	case policy.ConflictPreferMemoryState:
		return EffectPreservedConflict, nil
	default:
		return EffectApplied, nil
	}
}

func validateLocalLoad(ctx Context) error {
	return validatePolicies(ctx.ObservationPolicy, ctx.PathSafetyPolicy, ctx.LoadStalePolicy, ctx.ConflictPolicy)
}

// readFileContent delegates safe regular-file reading to internal/fsys.
func readFileContent(path string, safety policy.PathSafety) ([]byte, error) {
	return fsys.ReadFile(path, safety)
}

func saveMutationAllowed(ctx Context, path string, baseline, fresh Observation) (ResultCode, error) {
	if fresh.disk == DiskPresent && ctx.SaveExistingPolicy == policy.SaveExistingPreserve {
		return EffectPreservedPolicy, nil
	}
	if baseline.disk == DiskUnknown {
		if fresh.disk == DiskMissing || ctx.SaveExistingPolicy == policy.SaveExistingOverwrite {
			return EffectApplied, nil
		}
		return saveConflict(path, ctx.ConflictPolicy, Unverifiable)
	}
	alignment, err := CompareObservations(baseline, fresh, ctx.ObservationPolicy)
	if err != nil {
		return EffectFailed, err
	}
	if alignment == Aligned {
		return EffectApplied, nil
	}
	return saveConflict(path, ctx.ConflictPolicy, alignment)
}

func saveConflict(path string, conflict policy.Conflict, alignment Alignment) (ResultCode, error) {
	switch conflict {
	case policy.ConflictPreferMemoryState:
		return EffectApplied, nil
	case policy.ConflictPreferDiskState:
		if alignment == Unverifiable {
			return EffectPreservedUnverifiable, nil
		}
		return EffectPreservedConflict, nil
	default:
		if alignment == Unverifiable {
			return EffectFailed, fmt.Errorf("%s: %w: %w", path, ErrSaveConflict, ErrSaveUnverifiable)
		}
		return EffectFailed, fmt.Errorf("%s: %w", path, ErrSaveConflict)
	}
}

func validateLocalSave(ctx Context) error { return ctx.ValidateFor(OpSave) }
