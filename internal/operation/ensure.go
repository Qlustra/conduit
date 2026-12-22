package operation

import (
	"fmt"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

type ensureNode interface {
	layout.EnsurerWithResult
	layout.Pather
	Observe(layout.Context) (layout.Observation, error)
}
type ensureFormat interface {
	ensureNode
	carrier.Format
}
type ensureLink interface {
	ensureNode
	carrier.AnyLink
}
type ensureExec interface {
	ensureNode
	carrier.Executable
}
type ensureFile interface {
	ensureNode
	carrier.File
}
type ensureDir interface {
	ensureNode
	carrier.Directory
}

func seedable(subject any) bool {
	if _, ok := subject.(layout.Seeder); ok {
		return true
	}
	_, ok := subject.(carrier.DefaultSeed)
	return ok
}

func ensureLeaf(node ensureNode, ctx layout.Context, kind policy.Ensure) (layout.ResultCode, error) {
	if !ctx.EnsurePolicy.Has(kind) {
		return layout.EnsureSkippedPolicy, nil
	}
	if seedable(node) {
		o, err := node.Observe(ctx)
		if err != nil {
			return layout.EnsureFailed, err
		}
		if o.DiskState() == layout.DiskMissing {
			var applied bool
			if err := seedSubject(node, ctx, &applied); err != nil {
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

func ensureReport(ctx layout.Context, subject any, result layout.ResultCode, err error) {
	if ctx.Reporter == nil {
		return
	}
	if path, ok := subject.(layout.Pather); ok {
		if err != nil {
			result = layout.EnsureFailed
		}
		ctx.Reporter.Record(layout.Entry{Op: layout.OpEnsure, Path: path.Path(), Result: result, Err: err})
	}
}

func ensureIncomplete(result layout.ResultCode) bool {
	switch result {
	case layout.EnsureFailed, layout.EffectPreserved, layout.EffectPreservedPolicy,
		layout.EffectPreservedConflict, layout.EffectPreservedUnverifiable:
		return true
	default:
		return false
	}
}

func ensureRoute[C ensureNode](hooks *traversal.Hooks, ctx layout.Context, kind policy.Ensure, complete *layout.Completion) {
	var result layout.ResultCode
	hooks.OnHandler().Match[C]("Ensure", func(v traversal.HandlerVisit[C]) error {
		result = layout.EnsureFailed
		var err error
		result, err = ensureLeaf(v.Value, ctx, kind)
		return err
	}).Outcome(func(v C, err error) {
		if err != nil || ensureIncomplete(result) {
			*complete = layout.CompletionIncomplete
		}
		ensureReport(ctx, v, result, err)
	})
}

// Ensure projects the existing view onto disk, seeding before materialization.
func Ensure(target any, ctx layout.Context) (layout.Completion, error) {
	if err := ctx.EnsurePolicy.Validate(); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("ensure: %w", err)
	}
	if ctx.EnsurePolicy == policy.EnsureNone {
		return layout.CompletionComplete, nil
	}
	complete := layout.CompletionComplete
	var hooks traversal.Hooks
	hooks.OnHandler().Match[carrier.Collection]("collection", func(traversal.HandlerVisit[carrier.Collection]) error { return nil })
	ensureRoute[ensureFormat](&hooks, ctx, policy.EnsureStateful, &complete)
	ensureRoute[ensureLink](&hooks, ctx, policy.EnsureStateful, &complete)
	ensureRoute[ensureExec](&hooks, ctx, policy.EnsureExecs, &complete)
	ensureRoute[ensureFile](&hooks, ctx, policy.EnsureFiles, &complete)
	ensureRoute[ensureDir](&hooks, ctx, policy.EnsureDirs, &complete)
	var result layout.ResultCode
	var performed bool
	hooks.OnCollection[carrier.Collection]("Ensure", func(v traversal.HandlerVisit[carrier.Collection]) error {
		result = layout.EffectApplied
		performed = false
		if root, ok := v.Value.(layout.EnsurerWithResult); ok {
			performed = true
			result = layout.EnsureFailed
			var err error
			result, err = root.EnsureWithResult(ctx)
			if err != nil {
				return err
			}
			if result == layout.EnsureFailed {
				return fmt.Errorf("collection root ensure failed")
			}
			if ensureIncomplete(result) {
				complete = layout.CompletionIncomplete
			}
		}
		var applied bool
		defer func() { performed = performed || applied }()
		return seedSubject(v.Value, ctx, &applied)
	}).Outcome(func(v carrier.Collection, err error) {
		if err != nil {
			complete = layout.CompletionIncomplete
		}
		if performed || err != nil {
			ensureReport(ctx, v, result, err)
		}
	})
	engine, err := traversal.New()
	if err == nil {
		err = engine.Run(target, hooks)
	}
	if err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("ensure: %w", err)
	}
	return complete, nil
}
