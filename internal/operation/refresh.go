package operation

import (
	"fmt"
	"path/filepath"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

type refreshCollection interface {
	Observe(layout.Context) (layout.Observation, error)
	ConduitRefreshMembers(layout.Context) (layout.RefreshMembersResult, error)
	Path() string
}

type refreshSelector interface {
	ConduitRefreshEligible(string) bool
	Path() string
}

func refreshLoadRoute[C loader](
	hooks *traversal.Hooks, ctx layout.Context, complete *layout.Completion,
	load func(C) (layout.ResultCode, error),
) {
	var result layout.ResultCode
	hooks.OnHandler().Match[C]("Load", func(v traversal.HandlerVisit[C]) error {
		result = layout.EffectFailed
		var err error
		result, err = load(v.Value)
		return err
	}).Outcome(func(v C, err error) {
		if err != nil {
			result = layout.EffectFailed
		}
		switch result {
		case layout.EffectPreserved, layout.EffectPreservedPolicy,
			layout.EffectPreservedConflict, layout.EffectPreservedUnverifiable:
			*complete = layout.CompletionIncomplete
		}
		if err != nil {
			*complete = layout.CompletionIncomplete
		}
		if ctx.Reporter != nil {
			ctx.Reporter.Record(layout.Entry{Op: layout.OpRefresh, Path: v.Path(), Result: result, Err: err})
		}
	})
}

func refreshMemberCode(action layout.RefreshMemberAction) layout.ResultCode {
	switch action {
	case layout.RefreshMemberRetained:
		return layout.RefreshRetained
	case layout.RefreshMemberMarked:
		return layout.RefreshMarked
	case layout.RefreshMemberPruned:
		return layout.RefreshPruned
	case layout.RefreshMemberAdopted:
		return layout.RefreshAdopted
	default:
		return layout.RefreshMemberFailure
	}
}

// Refresh reconciles membership and observations, optionally loading content.
func Refresh(target any, ctx layout.Context) (layout.Completion, error) {
	checks := []func() error{
		ctx.ObservationPolicy.Validate, ctx.PathSafetyPolicy.Validate,
		ctx.RefreshStalePolicy.Validate, ctx.RefreshContentPolicy.Validate,
	}
	if ctx.RefreshContentPolicy == policy.RefreshContentOn {
		checks = append(checks, ctx.ConflictPolicy.Validate)
	}
	for _, check := range checks {
		if err := check(); err != nil {
			return layout.CompletionIncomplete, fmt.Errorf("refresh: %w", err)
		}
	}
	complete := layout.CompletionComplete
	var hooks traversal.Hooks
	hooks.OnHandler().Match[carrier.Collection]("collection", func(traversal.HandlerVisit[carrier.Collection]) error {
		return nil
	})
	if ctx.RefreshContentPolicy == policy.RefreshContentOn {
		loadCtx := ctx
		loadCtx.LoadStalePolicy = policy.LoadStaleIgnore
		refreshLoadRoute[loader](&hooks, ctx, &complete, func(v loader) (layout.ResultCode, error) {
			result, err := v.Load(loadCtx)
			if err == nil && result == layout.LoadPreservedMissing {
				return layout.EffectAlreadySatisfied, nil
			}
			return result, err
		})
	}
	hooks.OnHandler().Match[loadObserver]("Observe", func(v traversal.HandlerVisit[loadObserver]) error {
		_, err := v.Value.Observe(ctx)
		return err
	}).Outcome(func(v loadObserver, err error) {
		if err != nil {
			complete = layout.CompletionIncomplete
		}
		report(ctx, layout.OpRefresh, v, err)
	})
	var memberFailure bool
	hooks.OnCollection[refreshCollection]("RefreshMembers", func(v traversal.HandlerVisit[refreshCollection]) error {
		memberFailure = false
		if _, err := v.Value.Observe(ctx); err != nil {
			return err
		}
		result, err := v.Value.ConduitRefreshMembers(ctx)
		for _, member := range result.Members {
			if member.Err != nil {
				memberFailure = true
			}
			if ctx.Reporter != nil {
				ctx.Reporter.Record(layout.Entry{
					Op: layout.OpRefresh, Path: filepath.Join(v.Value.Path(), member.Name),
					Result: refreshMemberCode(member.Action), Err: member.Err,
					HasMemberEvidence: true, MemberEvidence: member.Evidence,
				})
			}
		}
		return err
	}).Outcome(func(v refreshCollection, err error) {
		if err != nil {
			complete = layout.CompletionIncomplete
			if !memberFailure {
				report(ctx, layout.OpRefresh, v, err)
			}
		}
	})
	hooks.OnMember[refreshSelector]("RefreshEligible", func(c refreshSelector, name string) (bool, error) {
		return c.ConduitRefreshEligible(name), nil
	}).Outcome(func(c refreshSelector, name string, err error) {
		if err != nil {
			complete = layout.CompletionIncomplete
			if ctx.Reporter != nil {
				ctx.Reporter.Record(layout.Entry{Op: layout.OpRefresh, Path: filepath.Join(c.Path(), name), Result: layout.EffectFailed, Err: err})
			}
		}
	})
	engine, err := traversal.New()
	if err == nil {
		err = engine.Run(target, hooks)
	}
	if err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("refresh: %w", err)
	}
	return complete, nil
}
