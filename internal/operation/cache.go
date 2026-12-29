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

func seedPass(ctx layout.Context) pass {
	var p pass
	addSeedEncounters(p.EncounterHandler(), ctx)
	addSeedEncounters(p.EncounterCollection(), ctx)
	return p
}

func clearPass() pass {
	var p pass
	clear := func(n layout.ContentClearer) error {
		n.ClearContents()
		return nil
	}
	p.EncounterHandler().Apply[layout.ContentClearer]("ClearContents", clear)
	p.EncounterCollection().Apply[layout.ContentClearer]("ClearContents", clear)
	return p
}

// Seed populates empty cached content and seeds collections before descending.
func Seed(target any, ctx layout.Context) (layout.Completion, error) {
	return SeedFiltered(target, ctx, nil)
}

// SeedFiltered runs Seed restricted to nodes matching filter (in addition to ctx.Scope).
func SeedFiltered(target any, ctx layout.Context, filter NodeFilter) (layout.Completion, error) {
	t, err := newFilteredTraversal(layout.OpSeed, "seed", ctx, filter)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	return t.Run(target, seedPass(ctx))
}

// Clear clears cached content on handlers and collections without changing membership.
func Clear(target any, ctx layout.Context) (layout.Completion, error) {
	return ClearFiltered(target, ctx, nil)
}

// ClearFiltered runs Clear restricted to nodes matching filter (in addition to ctx.Scope).
func ClearFiltered(target any, ctx layout.Context, filter NodeFilter) (layout.Completion, error) {
	t, err := newFilteredTraversal(layout.OpClear, "clear", ctx, filter)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	return t.Run(target, clearPass())
}

// Empty clears cached membership on collections without mutating disk.
func Empty(target any, ctx layout.Context) (layout.Completion, error) {
	t, err := newTraversal(layout.OpEmpty, "empty", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	var p pass
	p.EncounterCollection().Apply[emptier]("Empty", func(c emptier) error {
		c.Empty()
		return nil
	})
	return t.Run(target, p)
}

// Reset clears cached content across the topology, then seeds it in a second pass.
func Reset(target any, ctx layout.Context) (layout.Completion, error) {
	t, err := newTraversal(layout.OpReset, "reset", ctx)
	if err != nil {
		return layout.CompletionIncomplete, err
	}
	if _, err := t.Run(target, clearPass()); err != nil {
		return layout.CompletionIncomplete, err
	}
	return t.Run(target, seedPass(ctx))
}
