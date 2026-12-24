package operation

import (
	"fmt"

	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

type ensureNode interface {
	layout.EnsurerWithResult
	layout.Pather
	Observe(layout.Context) (layout.Observation, error)
}

type ensureSeededCollection interface {
	layout.EnsurerWithResult
	layout.Seeder
}

func seedable(subject any) bool {
	if _, ok := subject.(layout.Seeder); ok {
		return true
	}
	return layout.HasDefault(subject)
}

func seedLeaf(subject any, ctx layout.Context) error {
	if s, ok := subject.(layout.Seeder); ok {
		return s.Seed(ctx)
	}
	layout.SeedDefault(subject)
	return nil
}

func ensureLeaf(node ensureNode, ctx layout.Context) (layout.ResultCode, error) {
	if !ctx.AllowsEnsure(node) {
		return layout.EnsureSkippedPolicy, nil
	}
	if seedable(node) {
		o, err := node.Observe(ctx)
		if err != nil {
			return layout.EnsureFailed, err
		}
		if o.DiskState() == layout.DiskMissing {
			if err := seedLeaf(node, ctx); err != nil {
				return layout.EnsureFailed, err
			}
		}
	}
	result, err := node.EnsureWithResult(ctx)
	if result == layout.EnsureFailed && err == nil {
		return result, fmt.Errorf("local ensure failed for %s", node.Path())
	}
	return result, err
}

func ensureCollectionRoot(root layout.EnsurerWithResult, ctx layout.Context) (layout.ResultCode, error) {
	result, err := root.EnsureWithResult(ctx)
	if err != nil {
		return layout.EnsureFailed, err
	}
	if result == layout.EnsureFailed {
		return result, fmt.Errorf("collection root ensure failed")
	}
	return result, nil
}

// Ensure projects the existing view onto disk, seeding before materialization.
func Ensure(target any, ctx layout.Context) (layout.Completion, error) {
	if err := ctx.ValidateFor(layout.OpEnsure); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("ensure: %w", err)
	}
	if ctx.EnsurePolicy == policy.EnsureNone {
		return layout.CompletionComplete, nil
	}
	t := newRunTracker(layout.OpEnsure, ctx)
	var hooks traversal.Hooks
	hooks.OnLeaf().MatchResult[ensureNode, layout.ResultCode]("Ensure", func(v traversal.HandlerVisit[ensureNode]) (layout.ResultCode, error) {
		return ensureLeaf(v.Value, ctx)
	}).Outcome(recordOutcome[ensureNode](t))

	collections := hooks.OnCollection()
	collections.MatchResult[ensureSeededCollection, layout.ResultCode]("Ensure", func(v traversal.HandlerVisit[ensureSeededCollection]) (layout.ResultCode, error) {
		result, err := ensureCollectionRoot(v.Value, ctx)
		if err != nil {
			return result, err
		}
		if err := v.Value.Seed(ctx); err != nil {
			return layout.EnsureFailed, err
		}
		return result, nil
	}).Outcome(recordOutcome[ensureSeededCollection](t))
	collections.MatchResult[layout.EnsurerWithResult, layout.ResultCode]("Ensure", func(v traversal.HandlerVisit[layout.EnsurerWithResult]) (layout.ResultCode, error) {
		result, err := ensureCollectionRoot(v.Value, ctx)
		if err != nil {
			return result, err
		}
		layout.SeedDefault(v.Value)
		return result, nil
	}).Outcome(recordOutcome[layout.EnsurerWithResult](t))
	collections.MatchResult[layout.Seeder, layout.ResultCode]("Seed", func(v traversal.HandlerVisit[layout.Seeder]) (layout.ResultCode, error) {
		if err := v.Value.Seed(ctx); err != nil {
			return layout.EnsureFailed, err
		}
		return layout.EffectApplied, nil
	}).Outcome(recordOutcome[layout.Seeder](t))

	if err := traversal.Run(target, hooks); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("ensure: %w", err)
	}
	return t.complete, nil
}
