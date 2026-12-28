package operation

import "github.com/qlustra/conduit/layout"

type observer interface {
	Observe(layout.Context) (layout.Observation, error)
}

// Status observes each represented node without accepting a protective baseline.
func Status(target any, ctx layout.Context) (layout.Completion, error) {
	w, err := newWalk(layout.OpStatus, "status", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	w.EncounterNode().Apply[observer]("Observe", func(n observer) error {
		_, err := n.Observe(ctx)
		return err
	})
	return w.Execute(target)
}
