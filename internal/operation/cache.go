package operation

import (
	"fmt"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
)

// seedCollection is the adapter boundary for subjects that can also be handlers.
func seedCollection(subject carrier.Collection, ctx layout.Context, applied *bool) error {
	if s, ok := subject.(layout.Seeder); ok {
		*applied = true
		return s.Seed(ctx)
	}
	if s, ok := subject.(carrier.DefaultSeed); ok {
		*applied = true // Retain evidence if the provider panics.
		*applied = s.ConduitSeedDefault(subject)
	}
	return nil
}

func seedHooks(ctx layout.Context, op layout.Operation) traversal.Hooks {
	var hooks traversal.Hooks
	var applied bool
	// Collections are delivered independently, before descent, even when they are handlers.
	hooks.OnHandler().Match[carrier.Collection]("collection", func(traversal.HandlerVisit[carrier.Collection]) error {
		return nil
	})
	hooks.OnHandler().Match[layout.Seeder]("Seed", func(v traversal.HandlerVisit[layout.Seeder]) error {
		return v.Value.Seed(ctx)
	}).Outcome(func(v layout.Seeder, err error) {
		report(ctx, op, v, err)
	})
	hooks.OnHandler().Match[carrier.DefaultSeed]("default", func(v traversal.HandlerVisit[carrier.DefaultSeed]) error {
		applied = true
		applied = v.Value.ConduitSeedDefault(v.Value)
		return nil
	}).Outcome(func(v carrier.DefaultSeed, err error) {
		if applied || err != nil {
			report(ctx, op, v, err)
		}
	})
	hooks.OnCollection[carrier.Collection]("Seed", func(v traversal.HandlerVisit[carrier.Collection]) error {
		applied = false
		return seedCollection(v.Value, ctx, &applied)
	}).Outcome(func(v carrier.Collection, err error) {
		if applied || err != nil {
			report(ctx, op, v, err)
		}
	})
	return hooks
}

func clearHooks(ctx layout.Context, op layout.Operation) traversal.Hooks {
	var hooks traversal.Hooks
	hooks.OnHandler().Match[carrier.Collection]("collection", func(traversal.HandlerVisit[carrier.Collection]) error {
		return nil
	})
	hooks.OnHandler().Match[layout.ContentClearer]("ClearContents", func(v traversal.HandlerVisit[layout.ContentClearer]) error {
		v.Value.ClearContents()
		return nil
	}).Outcome(func(v layout.ContentClearer, err error) {
		report(ctx, op, v, err)
	})
	hooks.OnCollection[layout.ContentClearer]("ClearContents", func(v traversal.HandlerVisit[layout.ContentClearer]) error {
		v.Value.ClearContents()
		return nil
	}).Outcome(func(v layout.ContentClearer, err error) {
		report(ctx, op, v, err)
	})
	return hooks
}

func Seed(target any, ctx layout.Context) (layout.Completion, error) {
	return run(target, "seed", seedHooks(ctx, layout.OpSeed))
}
func Clear(target any, ctx layout.Context) (layout.Completion, error) {
	return run(target, "clear", clearHooks(ctx, layout.OpClear))
}
func Empty(target any, ctx layout.Context) (layout.Completion, error) {
	var hooks traversal.Hooks
	hooks.OnCollection[carrier.Emptier]("Empty", func(v traversal.HandlerVisit[carrier.Emptier]) error {
		v.Value.Empty()
		return nil
	}).Outcome(func(v carrier.Emptier, err error) {
		report(ctx, layout.OpEmpty, v, err)
	})
	return run(target, "empty", hooks)
}
func Reset(target any, ctx layout.Context) (layout.Completion, error) {
	e, err := traversal.New()
	if err == nil {
		err = e.Run(target, clearHooks(ctx, layout.OpReset))
	}
	if err == nil {
		err = e.Run(target, seedHooks(ctx, layout.OpReset))
	}
	if err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("reset: %w", err)
	}
	return layout.CompletionComplete, nil
}
