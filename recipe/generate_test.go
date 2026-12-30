package recipe_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
	"github.com/qlustra/conduit/recipe"
	"github.com/qlustra/conduit/scope"
)

type genDoc struct {
	Name string `json:"name"`
}

type genSeededConfig struct {
	formats.JSONFile[genDoc]
}

func (*genSeededConfig) Default() genDoc { return genDoc{Name: "default-cfg"} }

type genSummary struct {
	layout.TextTemplate[genDoc]
}

func (*genSummary) Template() string { return "summary:{{.Name}}" }

type genLayout struct {
	ExtraDir layout.Dir               `conduit:"dir" path:"extra-dir"`
	UserFile formats.JSONFile[genDoc] `conduit:"format" path:"user.json" scope:"core"`
	Seeded   genSeededConfig          `conduit:"format" path:"config.json" scope:"core" steward:"seeded"`
	BareSeed layout.File              `conduit:"file" path:"ready" scope:"core" steward:"seeded"`
	Summary  genSummary               `conduit:"template" path:"SUMMARY.md" scope:"docs" steward:"auto-generated"`
	Index    genSummary               `conduit:"template" path:"INDEX.md" scope:"other" steward:"auto-generated"`
}

func TestGenerateDefaultMissingSeededPreservesExistingAndSkipsDirs(t *testing.T) {
	root := t.TempDir()
	var g genLayout
	if err := conduit.ComposeLayout(root, &g); err != nil {
		t.Fatal(err)
	}
	// Create user input file on disk; leave ExtraDir, Seeded, BareSeed, Summary, Index absent.
	if err := os.WriteFile(g.UserFile.Path(), []byte(`{"name":"alpha"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := recipe.Generate(&g, recipe.GenerateOptions[genLayout]{
		Context: layout.DefaultContext(),
		Prepare: func(l *genLayout) error {
			in := l.UserFile.MustGet()
			l.Summary.SetContext(in)
			l.Index.SetContext(in)
			return nil
		},
	})
	if err != nil || !out.OK() || !out.Applied {
		t.Fatalf("Generate default: out=%+v err=%v", out, err)
	}

	// ExtraDir must NOT be created by Generate (Generate only touches generatable files!).
	if exists, err := g.ExtraDir.Exists(layout.DefaultContext()); err != nil || exists {
		t.Fatalf("Generate must not scaffold unrelated directories: exists=%v err=%v", exists, err)
	}
	// Missing seeded files were created.
	seededOK, seededErr := g.Seeded.Exists(layout.DefaultContext())
	bareOK, bareErr := g.BareSeed.Exists(layout.DefaultContext())
	if seededErr != nil || bareErr != nil || !seededOK || !bareOK {
		t.Fatalf("missing seeded files were not created: seeded=%v(%v) bare=%v(%v)", seededOK, seededErr, bareOK, bareErr)
	}
	// Auto-generated files were rendered from authoritative user input and written.
	gotSum, _ := g.Summary.ReadBytes(layout.DefaultContext())
	if string(gotSum) != "summary:alpha" {
		t.Fatalf("Summary = %q, want summary:alpha", string(gotSum))
	}

	// Edit UserFile and hand-edit Seeded on disk; re-run default Generate:
	// - Seeded MUST stay hand-edited (preserved!)
	// - Summary MUST update to "summary:beta"
	if err := os.WriteFile(g.UserFile.Path(), []byte(`{"name":"beta"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(g.Seeded.Path(), []byte(`{"name":"human-edit"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err = recipe.Generate(&g, recipe.GenerateOptions[genLayout]{
		Context: layout.DefaultContext(),
		Prepare: func(l *genLayout) error {
			in := l.UserFile.MustGet()
			l.Summary.SetContext(in)
			l.Index.SetContext(in)
			return nil
		},
	})
	if err != nil || !out.OK() {
		t.Fatalf("Generate second run: out=%+v err=%v", out, err)
	}
	gotSeeded, _ := g.Seeded.ReadBytes(layout.DefaultContext())
	if string(gotSeeded) != `{"name":"human-edit"}` {
		t.Fatalf("default Generate overwrote existing seeded file: %q", string(gotSeeded))
	}
	gotSum, _ = g.Summary.ReadBytes(layout.DefaultContext())
	if string(gotSum) != "summary:beta" {
		t.Fatalf("Summary not regenerated: %q", string(gotSum))
	}
}

func TestGenerateConflictForceResetSeededDryRunAndScope(t *testing.T) {
	root := t.TempDir()
	var g genLayout
	if err := conduit.ComposeLayout(root, &g); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(g.UserFile.Path(), []byte(`{"name":"v1"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	prep := func(l *genLayout) error {
		in := l.UserFile.MustGet()
		l.Summary.SetContext(in)
		l.Index.SetContext(in)
		return nil
	}

	// 1. DryRun runs Load/Seed/Prepare/Render/Validate without writing to disk.
	out, err := recipe.Generate(&g, recipe.GenerateOptions[genLayout]{
		Context: layout.DefaultContext(),
		DryRun:  true,
		Prepare: prep,
	})
	if err != nil || !out.OK() || out.Applied {
		t.Fatalf("DryRun: out=%+v err=%v", out, err)
	}
	sumExists, sumErr := g.Summary.Exists(layout.DefaultContext())
	seedExists, seedErr := g.Seeded.Exists(layout.DefaultContext())
	if sumErr != nil || seedErr != nil || sumExists || seedExists {
		t.Fatalf("DryRun must not write to disk: summary=%v(%v) seeded=%v(%v)", sumExists, sumErr, seedExists, seedErr)
	}
	if got, _ := g.Summary.Get(); got != "summary:v1" {
		t.Fatalf("DryRun rendered = %q, want summary:v1", got)
	}

	// 2. Real Generate establishes baselines on auto-generated Summary.
	if out, err = recipe.Generate(&g, recipe.GenerateOptions[genLayout]{
		Context: layout.DefaultContext(),
		Prepare: prep,
	}); err != nil || !out.OK() {
		t.Fatalf("initial Generate: out=%+v err=%v", out, err)
	}

	// 3. Externally tamper with Summary AND update UserFile -> normal Generate with ConflictFail catches tampering!
	if err := os.WriteFile(g.Summary.Path(), []byte("manual-tamper"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(g.UserFile.Path(), []byte(`{"name":"v2"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Generate(&g, recipe.GenerateOptions[genLayout]{
		Context: layout.DefaultContext(),
		Prepare: prep,
	})
	if err == nil || out.FailedPhase != recipe.PhaseSave {
		t.Fatalf("expected ConflictFail on tampered auto-generated file, got out=%+v err=%v", out, err)
	}

	// 4. Force overrides conflict on auto-generated AND ResetSeeded resets hand-edited Seeded back to defaults,
	//    while STILL never overwriting UserFile!
	if err := os.WriteFile(g.Seeded.Path(), []byte(`{"name":"human-edit"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Generate(&g, recipe.GenerateOptions[genLayout]{
		Context:     layout.DefaultContext(),
		ResetSeeded: true,
		Force:       true,
		Prepare:     prep,
	})
	if err != nil || !out.OK() || !out.Applied {
		t.Fatalf("Force+ResetSeeded: out=%+v err=%v", out, err)
	}
	gotSum, _ := g.Summary.ReadBytes(layout.DefaultContext())
	if string(gotSum) != "summary:v2" {
		t.Fatalf("Force did not overwrite Summary: %q", string(gotSum))
	}
	gotSeeded, err := g.Seeded.Read(layout.DefaultContext())
	if err != nil || gotSeeded.Name != "default-cfg" {
		t.Fatalf("ResetSeeded did not reset Seeded: %+v err=%v", gotSeeded, err)
	}
	gotUser, err := g.UserFile.Read(layout.DefaultContext())
	if err != nil || gotUser.Name != "v2" {
		t.Fatalf("UserFile was clobbered: %+v err=%v", gotUser, err)
	}

	// 5. Scope composes orthogonally: regenerate only scope:"docs" (Summary), leaving scope:"other" (Index) untouched.
	if err := os.WriteFile(g.UserFile.Path(), []byte(`{"name":"v3"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	docsCtx := layout.DefaultContext()
	docsCtx.Scope = scope.Has("docs")
	loadAll := layout.DefaultContext()
	out, err = recipe.Generate(&g, recipe.GenerateOptions[genLayout]{
		Context:  docsCtx,
		Contexts: recipe.GenerateContexts{Load: &loadAll},
		Prepare:  prep,
	})
	if err != nil || !out.OK() {
		t.Fatalf("scoped Generate: out=%+v err=%v", out, err)
	}
	gotSum, _ = g.Summary.ReadBytes(layout.DefaultContext())
	gotIdx, _ := g.Index.ReadBytes(layout.DefaultContext())
	if string(gotSum) != "summary:v3" || string(gotIdx) != "summary:v2" {
		t.Fatalf("scoped Generate: summary=%q index=%q", string(gotSum), string(gotIdx))
	}

	// 6. Fresh struct with DefaultContext (SaveExistingRequireBaseline) refuses
	//    to blindly overwrite an existing divergent auto-generated file without
	//    a baseline, while explicit SaveExistingOverwrite (or Force) regenerates
	//    it cleanly. Malformed user input still fails PhaseLoad.
	var fresh genLayout
	if err := conduit.ComposeLayout(root, &fresh); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fresh.Summary.Path(), []byte("corrupted\x00bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err = recipe.Generate(&fresh, recipe.GenerateOptions[genLayout]{
		Context: layout.DefaultContext(),
		Prepare: prep,
	}); err == nil || out.FailedPhase != recipe.PhaseSave {
		t.Fatalf("fresh Generate with DefaultContext over unbaselined file: out=%+v err=%v, want PhaseSave error", out, err)
	}
	ctxOverwrite := layout.DefaultContext()
	ctxOverwrite.SaveExistingPolicy = policy.SaveExistingOverwrite
	if out, err = recipe.Generate(&fresh, recipe.GenerateOptions[genLayout]{
		Context: ctxOverwrite,
		Prepare: prep,
	}); err != nil || !out.OK() {
		t.Fatalf("fresh Generate over corrupted auto-generated: out=%+v err=%v", out, err)
	}
	if err := os.WriteFile(fresh.UserFile.Path(), []byte("{broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err = recipe.Generate(&fresh, recipe.GenerateOptions[genLayout]{
		Context: layout.DefaultContext(),
		Prepare: prep,
	}); err == nil || out.FailedPhase != recipe.PhaseLoad {
		t.Fatalf("expected PhaseLoad failure on malformed user file: out=%+v err=%v", out, err)
	}
	_ = filepath.Base(root)
}
