package operation

import (
	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
)

type observer interface {
	Observe(layout.Context) (layout.Observation, error)
}

// Status observes each represented subject without accepting a protective baseline.
func Status(target any, ctx layout.Context) (layout.Completion, error) {
	return runTracked(target, layout.OpStatus, "status", ctx, func(t *runTracker) traversal.Hooks {
		var hooks traversal.Hooks
		hooks.OnAny().Match[observer]("Observe", func(v traversal.HandlerVisit[observer]) error {
			_, err := v.Value.Observe(ctx)
			return err
		}).Outcome(recordErrOutcome[observer](t))
		return hooks
	})
}
