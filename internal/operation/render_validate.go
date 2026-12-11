package operation

import (
	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
)

// Render renders applicable handlers through the existing cached topology.
func Render(target any, ctx layout.Context) (layout.Completion, error) {
	var hooks traversal.Hooks
	hooks.OnHandler().Match[layout.Renderable]("Render", func(v traversal.HandlerVisit[layout.Renderable]) error {
		text, err := v.Value.Render()
		if err != nil {
			return err
		}
		v.Value.SetRendered(text)
		return nil
	}).Outcome(func(v layout.Renderable, err error) { report(ctx, layout.OpRender, v, err) })
	hooks.OnHandler().Match[layout.Templatable]("RenderTemplate", func(v traversal.HandlerVisit[layout.Templatable]) error {
		text, err := v.Value.RenderTemplate(v.Value.Template())
		if err != nil {
			return err
		}
		v.Value.SetRendered(text)
		return nil
	}).Outcome(func(v layout.Templatable, err error) { report(ctx, layout.OpRender, v, err) })
	return run(target, "render", hooks)
}

// Validate invokes local validators through the existing cached topology.
func Validate(target any, ctx layout.Context) (layout.Completion, error) {
	var hooks traversal.Hooks
	hooks.OnHandler().Match[layout.Validator]("Validate", func(v traversal.HandlerVisit[layout.Validator]) error {
		return v.Value.Validate(layout.ValidateOptions{Reporter: ctx.Reporter, PathSafetyPolicy: ctx.PathSafetyPolicy})
	}).Outcome(func(v layout.Validator, err error) { report(ctx, layout.OpValidate, v, err) })
	return run(target, "validate", hooks)
}
