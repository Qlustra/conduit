package layout

import (
	"fmt"

	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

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
func readFileContent(path string) ([]byte, error) {
	return fsys.ReadFile(path, 0)
}
