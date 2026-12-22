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
	ConduitUnaccounted(layout.Context) ([]string, error)
	Path() string
}

func Load(target any, ctx layout.Context) (layout.Completion, error) {
	for _, validate := range []func() error{
		ctx.ObservationPolicy.Validate,
		ctx.PathSafetyPolicy.Validate,
		ctx.LoadStalePolicy.Validate,
		ctx.LoadUnaccountedPolicy.Validate,
		ctx.ConflictPolicy.Validate,
	} {
		if err := validate(); err != nil {
			return layout.CompletionIncomplete, fmt.Errorf("load: %w", err)
		}
	}
	engine, err := traversal.New()
	if err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("load: %w", err)
	}
	var preflight traversal.Hooks
	preflight.OnHandler().Match[loadObserver]("Observe", func(v traversal.HandlerVisit[loadObserver]) error {
		o, err := v.Value.Observe(ctx)
		if err == nil && o.DiskState() == layout.DiskMissing && ctx.LoadStalePolicy == policy.LoadStaleFail {
			return fmt.Errorf("%s: %w", v.Value.Path(), layout.ErrLoadStale)
		}
		return err
	}).Outcome(func(v loadObserver, err error) {
		if err != nil {
			report(ctx, layout.OpLoad, v, fmt.Errorf("%w: %w", layout.ErrLoadPreflight, err))
		}
	})
	preflight.OnCollection[loadCollection]("ConduitUnaccounted", func(v traversal.HandlerVisit[loadCollection]) error {
		names, err := v.Value.ConduitUnaccounted(ctx)
		if err == nil && len(names) != 0 && ctx.LoadUnaccountedPolicy == policy.LoadUnaccountedFail {
			return fmt.Errorf("%s: %q: %w", v.Value.Path(), names[0], layout.ErrLoadUnaccounted)
		}
		return err
	}).Outcome(func(v loadCollection, err error) {
		if err != nil {
			report(ctx, layout.OpLoad, v, fmt.Errorf("%w: %w", layout.ErrLoadPreflight, err))
		}
	})
	if err := engine.Run(target, preflight); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("%w: %w", layout.ErrLoadPreflight, err)
	}
	complete := layout.CompletionComplete
	var result layout.ResultCode
	var apply traversal.Hooks
	apply.OnHandler().Match[loader]("Load", func(v traversal.HandlerVisit[loader]) error {
		result = layout.EffectFailed
		var err error
		result, err = v.Value.Load(ctx)
		if result == layout.LoadPreservedMissing {
			result = layout.EffectPreservedPolicy
		}
		return err
	}).Outcome(func(v loader, err error) {
		if err != nil {
			result = layout.EffectFailed
		}
		if result == layout.EffectPreservedPolicy || result == layout.EffectPreservedConflict || err != nil {
			complete = layout.CompletionIncomplete
		}
		if ctx.Reporter != nil {
			ctx.Reporter.Record(layout.Entry{Op: layout.OpLoad, Path: v.Path(), Result: result, Err: err})
		}
	})
	apply.OnHandler().Match[loadObserver]("Observe", func(v traversal.HandlerVisit[loadObserver]) error {
		result = layout.EffectFailed
		o, err := v.Value.Observe(ctx)
		if err != nil {
			return err
		}
		if o.DiskState() == layout.DiskMissing {
			switch ctx.LoadStalePolicy {
			case policy.LoadStaleFail:
				return fmt.Errorf("%s: %w", v.Value.Path(), layout.ErrLoadStale)
			case policy.LoadStaleIgnore:
				result = layout.EffectPreservedPolicy
			case policy.LoadStaleClear:
				result = layout.LoadMissing
			}
		} else {
			result = layout.LoadTraversed
		}
		return nil
	}).Outcome(func(v loadObserver, err error) {
		if err != nil {
			result = layout.EffectFailed
		}
		if result == layout.EffectPreservedPolicy || err != nil {
			complete = layout.CompletionIncomplete
		}
		if ctx.Reporter != nil {
			ctx.Reporter.Record(layout.Entry{Op: layout.OpLoad, Path: v.Path(), Result: result, Err: err})
		}
	})
	if err := engine.Run(target, apply); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("load: %w", err)
	}
	return complete, nil
}
