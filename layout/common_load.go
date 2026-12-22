package layout

import (
	"fmt"

	"github.com/qlustra/conduit/internal/fsys"
)

func loadMissing(ctx Context, path string, clear func()) (ResultCode, error) {
	switch ctx.LoadStalePolicy {
	case LoadStaleFail:
		return EffectFailed, fmt.Errorf("%s: %w", path, ErrLoadStale)
	case LoadStaleIgnore:
		return LoadPreservedMissing, nil
	case LoadStaleClear:
		clear()
		return EffectApplied, nil
	default:
		return EffectFailed, ctx.LoadStalePolicy.Validate()
	}
}

func loadConflict(ctx Context, path string) (ResultCode, error) {
	switch ctx.ConflictPolicy {
	case ConflictFail:
		return EffectFailed, fmt.Errorf("%s: %w", path, ErrLoadConflict)
	case ConflictPreferMemoryState:
		return EffectPreservedConflict, nil
	default:
		return EffectApplied, nil
	}
}

func validateLocalLoad(ctx Context) error {
	if err := ctx.ObservationPolicy.Validate(); err != nil {
		return err
	}
	if err := ctx.LoadStalePolicy.Validate(); err != nil {
		return err
	}
	return ctx.ConflictPolicy.Validate()
}

// readFileContent delegates safe regular-file reading to internal/fsys.
func readFileContent(path string) ([]byte, error) {
	return fsys.ReadFile(path, 0)
}
