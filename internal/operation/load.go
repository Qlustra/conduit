package operation

import (
	"fmt"

	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

type loadObserver interface {
	observer
	Path() string
}

type loader interface {
	Load(layout.Context) (layout.ResultCode, error)
	Path() string
}

type loadCollection interface {
	Unaccounted(layout.Context) ([]string, error)
	Path() string
}

func loadContentNode(n loader, ctx layout.Context) (layout.ResultCode, error) {
	result, err := n.Load(ctx)
	if err == nil && result == layout.LoadPreservedMissing {
		return layout.EffectPreservedPolicy, nil
	}
	return result, err
}

func loadObservedNode(n loadObserver, ctx layout.Context) (layout.ResultCode, error) {
	o, err := n.Observe(ctx)
	if err != nil {
		return layout.EffectFailed, err
	}
	if o.DiskState() != layout.DiskMissing {
		return layout.LoadTraversed, nil
	}
	switch ctx.LoadStalePolicy {
	case policy.LoadStaleFail:
		return layout.EffectFailed, fmt.Errorf("%s: %w", n.Path(), layout.ErrLoadStale)
	case policy.LoadStaleIgnore:
		return layout.EffectPreservedPolicy, nil
	default:
		return layout.LoadMissing, nil
	}
}

// Load reads disk state into the cached view after preflight policy checks.
func Load(target any, ctx layout.Context) (layout.Completion, error) {
	exec, err := newExecution(layout.OpLoad, "load", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}

	preflight := exec.Pass()
	preflight.EncounterNode().Guard[loadObserver]("Observe", func(n loadObserver) error {
		o, err := n.Observe(ctx)
		if err == nil && o.DiskState() == layout.DiskMissing && ctx.LoadStalePolicy == policy.LoadStaleFail {
			return fmt.Errorf("%s: %w", n.Path(), layout.ErrLoadStale)
		}
		return err
	}, func(n loadObserver, err error) {
		exec.recordErr(n, fmt.Errorf("%w: %w", layout.ErrLoadPreflight, err))
	})
	preflight.EncounterCollection().Guard[loadCollection]("Unaccounted", func(c loadCollection) error {
		names, err := c.Unaccounted(ctx)
		if err == nil && len(names) != 0 && ctx.LoadUnaccountedPolicy == policy.LoadUnaccountedFail {
			return fmt.Errorf("%s: %q: %w", c.Path(), names[0], layout.ErrLoadUnaccounted)
		}
		return err
	}, func(c loadCollection, err error) {
		exec.recordErr(c, fmt.Errorf("%w: %w", layout.ErrLoadPreflight, err))
	})
	if err := preflight.ExecuteRaw(target); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("%w: %w", layout.ErrLoadPreflight, err)
	}

	apply := exec.Pass()
	apply.EncounterNode().Record[loader]("Load", func(n loader) (layout.ResultCode, error) {
		return loadContentNode(n, ctx)
	})
	apply.EncounterNode().Record[loadObserver]("Observe", func(n loadObserver) (layout.ResultCode, error) {
		return loadObservedNode(n, ctx)
	})
	return apply.Execute(target)
}
