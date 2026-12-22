package layout

import (
	"fmt"

	"github.com/qlustra/conduit/policy"
)

func saveMutationAllowed(ctx Context, path string, baseline, fresh Observation) (ResultCode, error) {
	if fresh.disk == DiskPresent && ctx.SaveExistingPolicy == policy.SaveExistingPreserve {
		return EffectPreservedPolicy, nil
	}
	if baseline.disk == DiskUnknown {
		return EffectApplied, nil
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

func validateLocalSave(ctx Context) error { return ctx.validateSavePolicies() }
