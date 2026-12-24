package operation

import (
	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
)

// Render renders applicable handlers through the existing cached topology.
func Render(target any, ctx layout.Context) (layout.Completion, error) {
	return runTracked(target, layout.OpRender, "render", ctx, func(t *runTracker) traversal.Hooks {
		var hooks traversal.Hooks
		hooks.OnAny().Match[layout.Renderable]("Render", func(v traversal.HandlerVisit[layout.Renderable]) error {
			text, err := v.Value.Render()
			if err != nil {
				return err
			}
			v.Value.SetRendered(text)
			return nil
		}).Outcome(recordErrOutcome[layout.Renderable](t))
		hooks.OnAny().Match[layout.Templatable]("RenderTemplate", func(v traversal.HandlerVisit[layout.Templatable]) error {
			text, err := v.Value.RenderTemplate(v.Value.Template())
			if err != nil {
				return err
			}
			v.Value.SetRendered(text)
			return nil
		}).Outcome(recordErrOutcome[layout.Templatable](t))
		return hooks
	})
}

// Validate invokes local validators through the existing cached topology.
func Validate(target any, ctx layout.Context) (layout.Completion, error) {
	return runTracked(target, layout.OpValidate, "validate", ctx, func(t *runTracker) traversal.Hooks {
		var hooks traversal.Hooks
		hooks.OnAny().Match[layout.Validator]("Validate", func(v traversal.HandlerVisit[layout.Validator]) error {
			return v.Value.Validate(layout.ValidateOptions{Reporter: ctx.Reporter, PathSafetyPolicy: ctx.PathSafetyPolicy})
		}).Outcome(recordErrOutcome[layout.Validator](t))
		return hooks
	})
}
