package operation

import (
	"errors"
	"path/filepath"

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

// memberReportedError marks a collection refresh error already emitted as a
// per-member Reporter entry so the collection guard does not double-report it.
type memberReportedError struct{ err error }

func (e memberReportedError) Error() string { return e.err.Error() }
func (e memberReportedError) Unwrap() error { return e.err }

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

func refreshHandlerContent(n loader, ctx layout.Context) (layout.ResultCode, error) {
	result, err := n.Load(ctx)
	if err == nil && result == layout.LoadPreservedMissing {
		return layout.EffectAlreadySatisfied, nil
	}
	return result, err
}

func refreshCollectionMembers(c refreshCollection, ctx layout.Context, reporter layout.Reporter) error {
	if _, err := c.Observe(ctx); err != nil {
		return err
	}
	result, err := c.RefreshMembers(ctx)
	memberFailure := false
	for _, member := range result.Members {
		if member.Err != nil {
			memberFailure = true
		}
		if reporter != nil {
			reporter.Record(layout.Entry{
				Op:                layout.OpRefresh,
				Path:              filepath.Join(c.Path(), member.Name),
				Result:            refreshMemberCode(member.Action),
				Err:               member.Err,
				HasMemberEvidence: true,
				MemberEvidence:    member.Evidence,
			})
		}
	}
	if err != nil && memberFailure {
		return memberReportedError{err: err}
	}
	return err
}

// Refresh reconciles membership and observations, optionally loading content.
func Refresh(target any, ctx layout.Context) (layout.Completion, error) {
	w, err := newWalk(layout.OpRefresh, "refresh", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	if ctx.RefreshContentPolicy == policy.RefreshContentOn {
		loadCtx := ctx
		loadCtx.LoadStalePolicy = policy.LoadStaleIgnore
		w.EncounterHandler().Record[loader]("Load", func(n loader) (layout.ResultCode, error) {
			return refreshHandlerContent(n, loadCtx)
		})
	}
	w.EncounterHandler().Apply[loadObserver]("Observe", func(n loadObserver) error {
		_, err := n.Observe(ctx)
		return err
	})
	w.EncounterCollection().Guard[refreshCollection]("RefreshMembers", func(c refreshCollection) error {
		return refreshCollectionMembers(c, ctx, w.exec.reporter)
	}, func(c refreshCollection, err error) {
		var reported memberReportedError
		if !errors.As(err, &reported) {
			w.exec.recordErr(c, err)
		}
	})
	w.EncounterMember[refreshSelector]("MemberEligible", func(c refreshSelector, name string) (bool, error) {
		return c.MemberEligible(name), nil
	})
	return w.Execute(target)
}
