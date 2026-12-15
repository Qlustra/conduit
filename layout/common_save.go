package layout

import "fmt"

func saveMutationAllowed(ctx Context, path string, baseline, fresh Observation) (ResultCode, error) {
	if fresh.disk == DiskPresent && ctx.SaveExistingPolicy == SaveExistingPreserve {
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

func saveConflict(path string, policy ConflictPolicy, alignment Alignment) (ResultCode, error) {
	switch policy {
	case ConflictPreferMemoryState:
		return EffectApplied, nil
	case ConflictPreferDiskState:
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
