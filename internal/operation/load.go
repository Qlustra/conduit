package operation

import (
	"fmt"

	"github.com/qlustra/conduit/internal/traversal"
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

func loadContentSubject(v loader, ctx layout.Context) (layout.ResultCode, error) {
	result, err := v.Load(ctx)
	if err == nil && result == layout.LoadPreservedMissing {
		return layout.EffectPreservedPolicy, nil
	}
	return result, err
}

func loadObservedSubject(v loadObserver, ctx layout.Context) (layout.ResultCode, error) {
	o, err := v.Observe(ctx)
	if err != nil {
		return layout.EffectFailed, err
	}
	if o.DiskState() != layout.DiskMissing {
		return layout.LoadTraversed, nil
	}
	switch ctx.LoadStalePolicy {
	case policy.LoadStaleFail:
		return layout.EffectFailed, fmt.Errorf("%s: %w", v.Path(), layout.ErrLoadStale)
	case policy.LoadStaleIgnore:
		return layout.EffectPreservedPolicy, nil
	default:
		return layout.LoadMissing, nil
	}
}

// Load reads disk state into the cached view after preflight policy checks.
func Load(target any, ctx layout.Context) (layout.Completion, error) {
	if err := ctx.ValidateFor(layout.OpLoad); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("load: %w", err)
	}
	t := newRunTracker(layout.OpLoad, ctx)

	var preflight traversal.Hooks
	preflight.OnAny().Match[loadObserver]("Observe", func(v traversal.HandlerVisit[loadObserver]) error {
		o, err := v.Value.Observe(ctx)
		if err == nil && o.DiskState() == layout.DiskMissing && ctx.LoadStalePolicy == policy.LoadStaleFail {
			return fmt.Errorf("%s: %w", v.Value.Path(), layout.ErrLoadStale)
		}
		return err
	}).Outcome(func(v loadObserver, err error) {
		if err != nil {
			t.recordErr(v, fmt.Errorf("%w: %w", layout.ErrLoadPreflight, err))
		}
	})
	preflight.OnCollection().Match[loadCollection]("Unaccounted", func(v traversal.HandlerVisit[loadCollection]) error {
		names, err := v.Value.Unaccounted(ctx)
		if err == nil && len(names) != 0 && ctx.LoadUnaccountedPolicy == policy.LoadUnaccountedFail {
			return fmt.Errorf("%s: %q: %w", v.Value.Path(), names[0], layout.ErrLoadUnaccounted)
		}
		return err
	}).Outcome(func(v loadCollection, err error) {
		if err != nil {
			t.recordErr(v, fmt.Errorf("%w: %w", layout.ErrLoadPreflight, err))
		}
	})
	if err := traversal.Run(target, preflight); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("%w: %w", layout.ErrLoadPreflight, err)
	}

	var apply traversal.Hooks
	apply.OnAny().MatchResult[loader, layout.ResultCode]("Load", func(v traversal.HandlerVisit[loader]) (layout.ResultCode, error) {
		return loadContentSubject(v.Value, ctx)
	}).Outcome(recordOutcome[loader](t))
	apply.OnAny().MatchResult[loadObserver, layout.ResultCode]("Observe", func(v traversal.HandlerVisit[loadObserver]) (layout.ResultCode, error) {
		return loadObservedSubject(v.Value, ctx)
	}).Outcome(recordOutcome[loadObserver](t))

	if err := traversal.Run(target, apply); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("load: %w", err)
	}
	return t.complete, nil
}
