package operation

import (
	"fmt"

	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
)

type emptier interface{ Empty() }

func addSeedRoutes(lane *traversal.Lane, ctx layout.Context, t *runTracker) {
	lane.Match[layout.Seeder]("Seed", func(v traversal.HandlerVisit[layout.Seeder]) error {
		return v.Value.Seed(ctx)
	}).Outcome(recordErrOutcome[layout.Seeder](t))
	lane.MatchResult[any, layout.ResultCode]("default", func(v traversal.HandlerVisit[any]) (layout.ResultCode, error) {
		if layout.SeedDefault(v.Value) {
			return layout.EffectApplied, nil
		}
		return 0, nil
	}).Outcome(recordOutcome[any](t))
}

func seedHooks(ctx layout.Context, t *runTracker) traversal.Hooks {
	var hooks traversal.Hooks
	addSeedRoutes(hooks.OnLeaf(), ctx, t)
	addSeedRoutes(hooks.OnCollection(), ctx, t)
	return hooks
}

func clearHooks(t *runTracker) traversal.Hooks {
	var hooks traversal.Hooks
	hooks.OnLeaf().Match[layout.ContentClearer]("ClearContents", func(v traversal.HandlerVisit[layout.ContentClearer]) error {
		v.Value.ClearContents()
		return nil
	}).Outcome(recordErrOutcome[layout.ContentClearer](t))
	hooks.OnCollection().Match[layout.ContentClearer]("ClearContents", func(v traversal.HandlerVisit[layout.ContentClearer]) error {
		v.Value.ClearContents()
		return nil
	}).Outcome(recordErrOutcome[layout.ContentClearer](t))
	return hooks
}

// Seed populates empty cached content and seeds collections before descending.
func Seed(target any, ctx layout.Context) (layout.Completion, error) {
	return runTracked(target, layout.OpSeed, "seed", ctx, func(t *runTracker) traversal.Hooks {
		return seedHooks(ctx, t)
	})
}

// Clear clears cached content on handlers and collections without changing membership.
func Clear(target any, ctx layout.Context) (layout.Completion, error) {
	return runTracked(target, layout.OpClear, "clear", ctx, func(t *runTracker) traversal.Hooks {
		return clearHooks(t)
	})
}

// Empty clears cached membership on collections without mutating disk.
func Empty(target any, ctx layout.Context) (layout.Completion, error) {
	return runTracked(target, layout.OpEmpty, "empty", ctx, func(t *runTracker) traversal.Hooks {
		var hooks traversal.Hooks
		hooks.OnCollection().Match[emptier]("Empty", func(v traversal.HandlerVisit[emptier]) error {
			v.Value.Empty()
			return nil
		}).Outcome(recordErrOutcome[emptier](t))
		return hooks
	})
}

// Reset clears cached content across the topology, then seeds it in a second pass.
func Reset(target any, ctx layout.Context) (layout.Completion, error) {
	if err := ctx.ValidateFor(layout.OpReset); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("reset: %w", err)
	}
	t := newRunTracker(layout.OpReset, ctx)
	if err := traversal.Run(target, clearHooks(t)); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("reset: %w", err)
	}
	if err := traversal.Run(target, seedHooks(ctx, t)); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("reset: %w", err)
	}
	return t.complete, nil
}
