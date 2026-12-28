package operation

import "github.com/qlustra/conduit/layout"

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
	t, err := newTraversal(layout.OpSave, "save", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	var p pass
	p.EncounterNode().Record[saver]("Save", func(n saver) (layout.ResultCode, error) {
		return n.Save(ctx)
	})
	return t.Run(target, p)
}

// AcceptBaseline observes each stateful node and accepts the fresh observation as its baseline.
func AcceptBaseline(target any, ctx layout.Context) (layout.Completion, error) {
	t, err := newTraversal(layout.OpAcceptBaseline, "accept baseline", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	var p pass
	p.EncounterNode().Apply[baselineAcceptor]("AcceptBaseline", func(n baselineAcceptor) error {
		o, err := n.Observe(ctx)
		if err != nil {
			return err
		}
		return n.AcceptBaseline(o)
	})
	return t.Run(target, p)
}
