package operation

import "github.com/qlustra/conduit/layout"

// Render renders applicable handlers through the existing cached topology.
func Render(target any, ctx layout.Context) (layout.Completion, error) {
	w, err := newWalk(layout.OpRender, "render", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	nodes := w.EncounterNode()
	nodes.Apply[layout.Renderable]("Render", func(n layout.Renderable) error {
		text, err := n.Render()
		if err != nil {
			return err
		}
		n.SetRendered(text)
		return nil
	})
	nodes.Apply[layout.Templatable]("RenderTemplate", func(n layout.Templatable) error {
		text, err := n.RenderTemplate(n.Template())
		if err != nil {
			return err
		}
		n.SetRendered(text)
		return nil
	})
	return w.Execute(target)
}

// Validate invokes local validators through the existing cached topology.
func Validate(target any, ctx layout.Context) (layout.Completion, error) {
	w, err := newWalk(layout.OpValidate, "validate", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	w.EncounterNode().Apply[layout.Validator]("Validate", func(n layout.Validator) error {
		return n.Validate(layout.ValidateOptions{Reporter: ctx.Reporter, PathSafetyPolicy: ctx.PathSafetyPolicy})
	})
	return w.Execute(target)
}
