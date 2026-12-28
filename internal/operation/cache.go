package operation

import "github.com/qlustra/conduit/layout"

type emptier interface{ Empty() }

func addSeedEncounters(g *encounters, ctx layout.Context) {
	g.Apply[layout.Seeder]("Seed", func(n layout.Seeder) error {
		return n.Seed(ctx)
	})
	g.ApplyIf[any]("default", func(n any) (bool, error) {
		return layout.SeedDefault(n), nil
	})
}

func configureSeed(w *walk, ctx layout.Context) {
	addSeedEncounters(w.EncounterHandler(), ctx)
	addSeedEncounters(w.EncounterCollection(), ctx)
}

func configureClear(w *walk) {
	clear := func(n layout.ContentClearer) error {
		n.ClearContents()
		return nil
	}
	w.EncounterHandler().Apply[layout.ContentClearer]("ClearContents", clear)
	w.EncounterCollection().Apply[layout.ContentClearer]("ClearContents", clear)
}

// Seed populates empty cached content and seeds collections before descending.
func Seed(target any, ctx layout.Context) (layout.Completion, error) {
	w, err := newWalk(layout.OpSeed, "seed", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	configureSeed(w, ctx)
	return w.Execute(target)
}

// Clear clears cached content on handlers and collections without changing membership.
func Clear(target any, ctx layout.Context) (layout.Completion, error) {
	w, err := newWalk(layout.OpClear, "clear", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	configureClear(w)
	return w.Execute(target)
}

// Empty clears cached membership on collections without mutating disk.
func Empty(target any, ctx layout.Context) (layout.Completion, error) {
	w, err := newWalk(layout.OpEmpty, "empty", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	w.EncounterCollection().Apply[emptier]("Empty", func(c emptier) error {
		c.Empty()
		return nil
	})
	return w.Execute(target)
}

// Reset clears cached content across the topology, then seeds it in a second pass.
func Reset(target any, ctx layout.Context) (layout.Completion, error) {
	exec, err := newExecution(layout.OpReset, "reset", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	clearPass := exec.Pass()
	configureClear(clearPass)
	if _, err := clearPass.Execute(target); err != nil {
		return layout.CompletionIncomplete, err
	}
	seedPass := exec.Pass()
	configureSeed(seedPass, ctx)
	return seedPass.Execute(target)
}
