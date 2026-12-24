package operation

import (
	"path/filepath"

	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

type refreshCollection interface {
	Observe(layout.Context) (layout.Observation, error)
	RefreshMembers(layout.Context) (layout.RefreshMembersResult, error)
	Path() string
}

type refreshSelector interface {
	MemberEligible(string) bool
	Path() string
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

func refreshLeafContent(v loader, ctx layout.Context) (layout.ResultCode, error) {
	result, err := v.Load(ctx)
	if err == nil && result == layout.LoadPreservedMissing {
		return layout.EffectAlreadySatisfied, nil
	}
	return result, err
}

func refreshCollectionMembers(v refreshCollection, ctx layout.Context, t *runTracker) (bool, error) {
	if _, err := v.Observe(ctx); err != nil {
		return false, err
	}
	result, err := v.RefreshMembers(ctx)
	memberFailure := false
	for _, member := range result.Members {
		if member.Err != nil {
			memberFailure = true
		}
		if t.reporter != nil {
			t.reporter.Record(layout.Entry{
				Op:                layout.OpRefresh,
				Path:              filepath.Join(v.Path(), member.Name),
				Result:            refreshMemberCode(member.Action),
				Err:               member.Err,
				HasMemberEvidence: true,
				MemberEvidence:    member.Evidence,
			})
		}
	}
	return memberFailure, err
}

// Refresh reconciles membership and observations, optionally loading content.
func Refresh(target any, ctx layout.Context) (layout.Completion, error) {
	return runTracked(target, layout.OpRefresh, "refresh", ctx, func(t *runTracker) traversal.Hooks {
		var hooks traversal.Hooks
		if ctx.RefreshContentPolicy == policy.RefreshContentOn {
			loadCtx := ctx
			loadCtx.LoadStalePolicy = policy.LoadStaleIgnore
			hooks.OnLeaf().MatchResult[loader, layout.ResultCode]("Load", func(v traversal.HandlerVisit[loader]) (layout.ResultCode, error) {
				return refreshLeafContent(v.Value, loadCtx)
			}).Outcome(recordOutcome[loader](t))
		}
		hooks.OnLeaf().Match[loadObserver]("Observe", func(v traversal.HandlerVisit[loadObserver]) error {
			_, err := v.Value.Observe(ctx)
			return err
		}).Outcome(recordErrOutcome[loadObserver](t))

		hooks.OnCollection().MatchResult[refreshCollection, bool]("RefreshMembers", func(v traversal.HandlerVisit[refreshCollection]) (bool, error) {
			return refreshCollectionMembers(v.Value, ctx, t)
		}).Outcome(func(v refreshCollection, memberFailure bool, err error) {
			if err != nil {
				t.complete = layout.CompletionIncomplete
				if !memberFailure {
					t.recordErr(v, err)
				}
			}
		})
		hooks.OnMember[refreshSelector]("MemberEligible", func(c refreshSelector, name string) (bool, error) {
			return c.MemberEligible(name), nil
		}).Outcome(func(c refreshSelector, name string, err error) {
			if err != nil {
				t.recordPath(filepath.Join(c.Path(), name), layout.EffectFailed, err)
			}
		})
		return hooks
	})
}
