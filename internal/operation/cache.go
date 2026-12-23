package operation

import (
	"fmt"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
)

type emptier interface{ Empty() }

// seedSubject is the adapter boundary for subjects that can also be handlers.
func seedSubject(subject any, ctx layout.Context, applied *bool) error {
	if s, ok := subject.(layout.Seeder); ok {
		*applied = true
		return s.Seed(ctx)
	}
	if layout.HasDefault(subject) {
		*applied = true // Retain evidence if the provider panics.
		*applied = layout.SeedDefault(subject)
	}
	return nil
}

func seedHooks(ctx layout.Context, op layout.Operation) traversal.Hooks {
	var hooks traversal.Hooks
	var applied bool
	// Collections are delivered independently, before descent, even when they are handlers.
	hooks.OnAny().Match[carrier.Collection]("collection", func(traversal.HandlerVisit[carrier.Collection]) error {
		return nil
	})
	hooks.OnAny().Match[layout.Seeder]("Seed", func(v traversal.HandlerVisit[layout.Seeder]) error {
		return v.Value.Seed(ctx)
	}).Outcome(func(v layout.Seeder, err error) {
		report(ctx, op, v, err)
	})
	hooks.OnAny().Match[any]("default", func(v traversal.HandlerVisit[any]) error {
		applied = false
		if layout.HasDefault(v.Value) {
			applied = true
			applied = layout.SeedDefault(v.Value)
		}
		return nil
	}).Outcome(func(v any, err error) {
		if applied || err != nil {
			report(ctx, op, v, err)
		}
	})
	hooks.OnCollection().Match[carrier.Collection]("Seed", func(v traversal.HandlerVisit[carrier.Collection]) error {
		applied = false
		return seedSubject(v.Value, ctx, &applied)
	}).Outcome(func(v carrier.Collection, err error) {
		if applied || err != nil {
			report(ctx, op, v, err)
		}
	})
	return hooks
}

func clearHooks(ctx layout.Context, op layout.Operation) traversal.Hooks {
	var hooks traversal.Hooks
	hooks.OnAny().Match[carrier.Collection]("collection", func(traversal.HandlerVisit[carrier.Collection]) error {
		return nil
	})
	hooks.OnAny().Match[layout.ContentClearer]("ClearContents", func(v traversal.HandlerVisit[layout.ContentClearer]) error {
		v.Value.ClearContents()
		return nil
	}).Outcome(func(v layout.ContentClearer, err error) {
		report(ctx, op, v, err)
	})
	hooks.OnCollection().Match[layout.ContentClearer]("ClearContents", func(v traversal.HandlerVisit[layout.ContentClearer]) error {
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
	hooks.OnCollection().Match[emptier]("Empty", func(v traversal.HandlerVisit[emptier]) error {
		v.Value.Empty()
		return nil
	}).Outcome(func(v emptier, err error) {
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
