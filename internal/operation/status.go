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
	if err := ctx.ObservationPolicy.Validate(); err != nil {
		return layout.CompletionIncomplete, err
	}
	if err := ctx.PathSafetyPolicy.Validate(); err != nil {
		return layout.CompletionIncomplete, err
	}
	var hooks traversal.Hooks
	hooks.OnHandler().Match[observer]("Observe", func(v traversal.HandlerVisit[observer]) error {
		_, err := v.Value.Observe(ctx)
		return err
	}).Outcome(func(v observer, err error) {
		report(ctx, layout.OpStatus, v, err)
	})
	return run(target, "status", hooks)
}
