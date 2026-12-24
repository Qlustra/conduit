package operation

import (
	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
)

type saver interface {
	Save(layout.Context) (layout.ResultCode, error)
	Path() string
}

type baselineAcceptor interface {
	Observe(layout.Context) (layout.Observation, error)
	AcceptBaseline(layout.Observation) error
	Path() string
}

// Save writes cached stateful content back to disk under conflict and existing-entry policies.
func Save(target any, ctx layout.Context) (layout.Completion, error) {
	return runTracked(target, layout.OpSave, "save", ctx, func(t *runTracker) traversal.Hooks {
		var hooks traversal.Hooks
		hooks.OnAny().MatchResult[saver, layout.ResultCode]("Save", func(v traversal.HandlerVisit[saver]) (layout.ResultCode, error) {
			return v.Value.Save(ctx)
		}).Outcome(recordOutcome[saver](t))
		return hooks
	})
}

// AcceptBaseline observes each stateful subject and accepts the fresh observation as its baseline.
func AcceptBaseline(target any, ctx layout.Context) (layout.Completion, error) {
	return runTracked(target, layout.OpAcceptBaseline, "accept baseline", ctx, func(t *runTracker) traversal.Hooks {
		var hooks traversal.Hooks
		hooks.OnAny().Match[baselineAcceptor]("AcceptBaseline", func(v traversal.HandlerVisit[baselineAcceptor]) error {
			o, err := v.Value.Observe(ctx)
			if err != nil {
				return err
			}
			return v.Value.AcceptBaseline(o)
		}).Outcome(recordErrOutcome[baselineAcceptor](t))
		return hooks
	})
}
