package operation

import (
	"fmt"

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

func seedHandler(subject any, ctx layout.Context) error {
	if s, ok := subject.(layout.Seeder); ok {
		return s.Seed(ctx)
	}
	layout.SeedDefault(subject)
	return nil
}

func ensureHandler(node ensureNode, ctx layout.Context) (layout.ResultCode, error) {
	if !ctx.AllowsEnsure(node) {
		return layout.EnsureSkippedPolicy, nil
	}
	if seedable(node) {
		o, err := node.Observe(ctx)
		if err != nil {
			return layout.EnsureFailed, err
		}
		if o.DiskState() == layout.DiskMissing {
			if err := seedHandler(node, ctx); err != nil {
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
	return EnsureFiltered(target, ctx, nil)
}

// EnsureFiltered runs Ensure restricted to nodes matching filter (in addition to ctx.Scope).
func EnsureFiltered(target any, ctx layout.Context, filter NodeFilter) (layout.Completion, error) {
	t, err := newFilteredTraversal(layout.OpEnsure, "ensure", ctx, filter)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	if ctx.EnsurePolicy == policy.EnsureNone {
		return layout.CompletionComplete, nil
	}
	var p pass
	p.EncounterHandler().Record[ensureNode]("Ensure", func(n ensureNode) (layout.ResultCode, error) {
		return ensureHandler(n, ctx)
	})

	collections := p.EncounterCollection()
	collections.Record[ensureSeededCollection]("Ensure", func(c ensureSeededCollection) (layout.ResultCode, error) {
		result, err := ensureCollectionRoot(c, ctx)
		if err != nil {
			return result, err
		}
		if err := c.Seed(ctx); err != nil {
			return layout.EnsureFailed, err
		}
		return result, nil
	})
	collections.Record[layout.EnsurerWithResult]("Ensure", func(c layout.EnsurerWithResult) (layout.ResultCode, error) {
		result, err := ensureCollectionRoot(c, ctx)
		if err != nil {
			return result, err
		}
		layout.SeedDefault(c)
		return result, nil
	})
	collections.Apply[layout.Seeder]("Seed", func(c layout.Seeder) error {
		return c.Seed(ctx)
	})

	return t.Run(target, p)
}
