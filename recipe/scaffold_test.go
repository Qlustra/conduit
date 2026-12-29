package recipe_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/recipe"
	"github.com/qlustra/conduit/scope"
)

type scaffoldManifest struct {
	Title string `json:"title"`
}

type scaffoldManifestFile struct {
	formats.JSONFile[scaffoldManifest]
}

func (*scaffoldManifestFile) Default() scaffoldManifest {
	return scaffoldManifest{Title: "Default Title"}
}

func (m *scaffoldManifestFile) Validate(opts layout.ValidateOptions) error {
	if err := m.JSONFile.Validate(opts); err != nil {
		return err
	}
	if v, ok := m.Get(); ok && strings.TrimSpace(v.Title) == "" {
		return errors.New("manifest title must not be empty")
	}
	return nil
}

type scaffoldSummaryTemplate struct {
	layout.TextTemplate[scaffoldManifest]
}

func (*scaffoldSummaryTemplate) Template() string {
	return "# {{.Title}}\n"
}

type scaffoldProject struct {
	Root     layout.Dir                            `conduit:"dir,marker" path:"."`
	Cache    layout.Dir                            `conduit:"dir" path:"cache" scope:"infra"`
	Ready    layout.File                           `conduit:"file" path:"ready" steward:"seeded"`
	UserNote formats.JSONFile[map[string]string]   `conduit:"format" path:"user.json"`
	Manifest scaffoldManifestFile                  `conduit:"format,marker" path:"project.json" scope:"core" steward:"seeded"`
	Summary  scaffoldSummaryTemplate               `conduit:"template" path:"SUMMARY.md" scope:"docs" steward:"auto-generated"`
	Notes    layout.Slot[scaffoldNotebook]         `conduit:"dir-slot" path:"notes"`
	Configs  layout.FileSlot[scaffoldManifestFile] `conduit:"file-slot" path:"configs"`
	Links    layout.LinkSlot[layout.Link]          `conduit:"link-slot" path:"links"`
}

type scaffoldNotebook struct {
	Root     layout.Dir              `conduit:"dir" path:"."`
	Manifest scaffoldManifestFile    `conduit:"format" path:"notebook.json" steward:"seeded"`
	Summary  scaffoldSummaryTemplate `conduit:"template" path:"SUMMARY.md" steward:"auto-generated"`
}

func TestScaffoldNormativeBaselineAndIdempotence(t *testing.T) {
	root := filepath.Join(t.TempDir(), "proj")
	var proj scaffoldProject
	if err := conduit.ComposeLayout(root, &proj); err != nil {
		t.Fatal(err)
	}

	callerReport := &layout.Report{}
	ctx := layout.DefaultContext
	ctx.Reporter = callerReport

	out, err := recipe.Scaffold(&proj, recipe.ScaffoldOptions[scaffoldProject]{
		Context:   ctx,
		Admission: recipe.AdmitNewRootOnly,
		Root:      root,
		Prepare: func(p *scaffoldProject) error {
			if m, ok := p.Manifest.Get(); ok {
				p.Summary.SetContext(m)
			}
			return nil
		},
	})
	if err != nil || !out.OK() || !out.Applied {
		t.Fatalf("Scaffold fresh: out=%+v err=%v", out, err)
	}
	if callerReport.Len() == 0 || out.Report.Len() != callerReport.Len() {
		t.Fatalf("report mismatch: agg=%d caller=%d", out.Report.Len(), callerReport.Len())
	}

	// Structural dirs, seeded files, and auto-generated files materialized.
	if !proj.Cache.Exists() || !proj.Ready.Exists() || !proj.Manifest.Exists() || !proj.Summary.Exists() {
		t.Fatalf("missing expected scaffold outputs: cache=%v ready=%v manifest=%v summary=%v",
			proj.Cache.Exists(), proj.Ready.Exists(), proj.Manifest.Exists(), proj.Summary.Exists())
	}
	// Untagged user-managed file was NOT created as an empty placeholder!
	if proj.UserNote.Exists() {
		t.Fatal("untagged user-managed file must not be created empty by Scaffold")
	}
	gotSummary, err := proj.Summary.ReadBytes()
	if err != nil || string(gotSummary) != "# Default Title\n" {
		t.Fatalf("summary = %q err=%v", string(gotSummary), err)
	}

	// Edit existing Manifest on disk, delete Summary, edit Ready on disk, then re-run Scaffold:
	// - Existing Manifest & Ready MUST be preserved (never overwritten)
	// - Re-created Summary MUST render from the authoritative existing Manifest on disk!
	if err := os.WriteFile(proj.Manifest.Path(), []byte(`{"title":"Human Title"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proj.Ready.Path(), []byte("hand-edited"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(proj.Summary.Path()); err != nil {
		t.Fatal(err)
	}

	var proj2 scaffoldProject
	if err := conduit.ComposeLayout(root, &proj2); err != nil {
		t.Fatal(err)
	}
	out2, err := recipe.Scaffold(&proj2, recipe.ScaffoldOptions[scaffoldProject]{
		Context: layout.DefaultContext,
		Prepare: func(p *scaffoldProject) error {
			if m, ok := p.Manifest.Get(); ok {
				p.Summary.SetContext(m)
			}
			return nil
		},
	})
	if err != nil || !out2.OK() || !out2.Applied {
		t.Fatalf("Scaffold second run: out=%+v err=%v", out2, err)
	}
	gotReady, _ := proj2.Ready.ReadBytes()
	if string(gotReady) != "hand-edited" {
		t.Fatalf("seeded Ready overwritten: %q", string(gotReady))
	}
	gotSummary, _ = proj2.Summary.ReadBytes()
	if string(gotSummary) != "# Human Title\n" {
		t.Fatalf("summary did not use authoritative existing manifest: %q", string(gotSummary))
	}

	// Third run when everything is already present -> OK, Applied == false.
	out3, err := recipe.Scaffold(&proj2, recipe.ScaffoldOptions[scaffoldProject]{
		Context: layout.DefaultContext,
		Prepare: func(p *scaffoldProject) error {
			if m, ok := p.Manifest.Get(); ok {
				p.Summary.SetContext(m)
			}
			return nil
		},
	})
	if err != nil || !out3.OK() || out3.Applied {
		t.Fatalf("Scaffold idempotent third run: out=%+v err=%v", out3, err)
	}
}

func TestScaffoldAdmissionMalformedExistingAndPreWriteValidation(t *testing.T) {
	// Missing explicit Root when Admission != AdmitExisting fails loudly.
	existing := t.TempDir()
	var p1 scaffoldProject
	if err := conduit.ComposeLayout(existing, &p1); err != nil {
		t.Fatal(err)
	}
	out, err := recipe.Scaffold(&p1, recipe.ScaffoldOptions[scaffoldProject]{
		Context:   layout.DefaultContext,
		Admission: recipe.AdmitNewRootOnly,
	})
	if err == nil || !strings.Contains(err.Error(), "explicit ScaffoldOptions.Root") || out.FailedPhase != recipe.PhaseAdmit {
		t.Fatalf("missing Root: out=%+v err=%v", out, err)
	}

	// AdmitNewRootOnly rejects existing directory.
	out, err = recipe.Scaffold(&p1, recipe.ScaffoldOptions[scaffoldProject]{
		Context:   layout.DefaultContext,
		Admission: recipe.AdmitNewRootOnly,
		Root:      existing,
	})
	if !errors.Is(err, recipe.ErrRootExists) || out.FailedPhase != recipe.PhaseAdmit || out.Applied {
		t.Fatalf("AdmitNewRootOnly existing: out=%+v err=%v", out, err)
	}

	// AdmitEmptyRootOnly accepts empty directory, rejects non-empty directory.
	if err := os.WriteFile(filepath.Join(existing, "stray"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Scaffold(&p1, recipe.ScaffoldOptions[scaffoldProject]{
		Context:   layout.DefaultContext,
		Admission: recipe.AdmitEmptyRootOnly,
		Root:      existing,
	})
	if !errors.Is(err, recipe.ErrRootNotEmpty) || out.FailedPhase != recipe.PhaseAdmit || out.Applied {
		t.Fatalf("AdmitEmptyRootOnly non-empty: out=%+v err=%v", out, err)
	}

	emptyDir := t.TempDir()
	var pEmpty scaffoldProject
	if err := conduit.ComposeLayout(emptyDir, &pEmpty); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Scaffold(&pEmpty, recipe.ScaffoldOptions[scaffoldProject]{
		Context:   layout.DefaultContext,
		Admission: recipe.AdmitEmptyRootOnly,
		Root:      emptyDir,
		Prepare:   func(p *scaffoldProject) error { p.Summary.SetContext(p.Manifest.MustGet()); return nil },
	})
	if err != nil || !out.OK() {
		t.Fatalf("AdmitEmptyRootOnly empty: out=%+v err=%v", out, err)
	}

	// Malformed existing JSON fails during Load rather than being treated as missing.
	badRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(badRoot, "project.json"), []byte("{bad json"), 0o644); err != nil {
		t.Fatal(err)
	}
	var pBad scaffoldProject
	if err := conduit.ComposeLayout(badRoot, &pBad); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Scaffold(&pBad, recipe.ScaffoldOptions[scaffoldProject]{
		Context: layout.DefaultContext,
	})
	if err == nil || out.FailedPhase != recipe.PhaseLoad || out.Applied {
		t.Fatalf("malformed existing file: out=%+v err=%v", out, err)
	}

	// Failed validation stops before Ensure touches disk!
	valRoot := filepath.Join(t.TempDir(), "invalid")
	var pVal scaffoldProject
	if err := conduit.ComposeLayout(valRoot, &pVal); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Scaffold(&pVal, recipe.ScaffoldOptions[scaffoldProject]{
		Context: layout.DefaultContext,
		Prepare: func(p *scaffoldProject) error {
			p.Manifest.Set(scaffoldManifest{Title: "   "}) // fails Validate
			p.Summary.SetContext(p.Manifest.MustGet())
			return nil
		},
	})
	if err == nil || out.FailedPhase != recipe.PhaseValidate || out.Applied {
		t.Fatalf("invalid manifest: out=%+v err=%v", out, err)
	}
	if _, statErr := os.Stat(valRoot); !os.IsNotExist(statErr) {
		t.Fatalf("failed validation must not touch disk, stat=%v", statErr)
	}
}

func TestScaffoldRespectsCallerScopeOrthogonally(t *testing.T) {
	root := t.TempDir()
	var proj scaffoldProject
	if err := conduit.ComposeLayout(root, &proj); err != nil {
		t.Fatal(err)
	}
	ctx := layout.DefaultContext
	ctx.Scope = scope.Has("core")
	out, err := recipe.Scaffold(&proj, recipe.ScaffoldOptions[scaffoldProject]{
		Context: ctx,
	})
	if err != nil || !out.OK() {
		t.Fatalf("scoped scaffold: out=%+v err=%v", out, err)
	}
	if !proj.Manifest.Exists() {
		t.Fatal("scoped core Manifest should exist")
	}
	if proj.Summary.Exists() || proj.Cache.Exists() || proj.Ready.Exists() {
		t.Fatalf("unselected nodes materialized: summary=%v cache=%v ready=%v",
			proj.Summary.Exists(), proj.Cache.Exists(), proj.Ready.Exists())
	}
}

func TestScaffoldMemberDirFileLinkAndCacheHygiene(t *testing.T) {
	root := t.TempDir()
	var proj scaffoldProject
	if err := conduit.ComposeLayout(root, &proj); err != nil {
		t.Fatal(err)
	}

	// 1. ParentRequireExisting fails when slot root is absent.
	nb, out, err := recipe.ScaffoldMember(&proj.Notes, "field", recipe.MemberOptions[scaffoldNotebook]{
		Parent: recipe.ParentRequireExisting,
		Scaffold: recipe.ScaffoldOptions[scaffoldNotebook]{
			Context: layout.DefaultContext,
		},
	})
	if !errors.Is(err, recipe.ErrParentMissing) || nb != nil || out.FailedPhase != recipe.PhaseAdmit || proj.Notes.Len() != 0 {
		t.Fatalf("ParentRequireExisting: nb=%v out=%+v err=%v len=%d", nb, out, err, proj.Notes.Len())
	}

	// 2. Pre-write validation failure leaves slot cache and disk completely clean!
	nb, out, err = recipe.ScaffoldMember(&proj.Notes, "bad", recipe.MemberOptions[scaffoldNotebook]{
		Parent: recipe.ParentEnsureMissing,
		Scaffold: recipe.ScaffoldOptions[scaffoldNotebook]{
			Context: layout.DefaultContext,
			Prepare: func(n *scaffoldNotebook) error {
				n.Manifest.Set(scaffoldManifest{Title: ""})
				n.Summary.SetContext(n.Manifest.MustGet())
				return nil
			},
		},
	})
	if err == nil || nb != nil || out.FailedPhase != recipe.PhaseValidate || out.Applied || proj.Notes.Len() != 0 {
		t.Fatalf("validation failure hygiene: nb=%v out=%+v err=%v len=%d", nb, out, err, proj.Notes.Len())
	}
	if proj.Notes.Exists() {
		t.Fatal("slot root must not be created when candidate validation fails")
	}

	// 3. Valid ScaffoldMember with ParentEnsureMissing succeeds and caches shared pointer.
	nb, out, err = recipe.ScaffoldMember(&proj.Notes, "field", recipe.MemberOptions[scaffoldNotebook]{
		Parent: recipe.ParentEnsureMissing,
		Scaffold: recipe.ScaffoldOptions[scaffoldNotebook]{
			Context: layout.DefaultContext,
			Prepare: func(n *scaffoldNotebook) error {
				n.Manifest.Set(scaffoldManifest{Title: "Field Notes"})
				n.Summary.SetContext(n.Manifest.MustGet())
				return nil
			},
		},
	})
	if err != nil || !out.OK() || !out.Applied || nb == nil {
		t.Fatalf("ScaffoldMember success: nb=%v out=%+v err=%v", nb, out, err)
	}
	cached, ok := proj.Notes.Get("field")
	if !ok || cached != nb {
		t.Fatalf("slot did not cache exact returned pointer")
	}
	gotSum, err := nb.Summary.ReadBytes()
	if err != nil || string(gotSum) != "# Field Notes\n" {
		t.Fatalf("member summary = %q err=%v", string(gotSum), err)
	}

	// 4. Duplicate member (cached OR disk-only) rejected with ErrMemberExists.
	if _, _, err := recipe.ScaffoldMember(&proj.Notes, "field", recipe.MemberOptions[scaffoldNotebook]{
		Scaffold: recipe.ScaffoldOptions[scaffoldNotebook]{Context: layout.DefaultContext},
	}); !errors.Is(err, recipe.ErrMemberExists) {
		t.Fatalf("cached duplicate err = %v, want ErrMemberExists", err)
	}
	proj.Notes.Remove("field")
	if _, _, err := recipe.ScaffoldMember(&proj.Notes, "field", recipe.MemberOptions[scaffoldNotebook]{
		Scaffold: recipe.ScaffoldOptions[scaffoldNotebook]{Context: layout.DefaultContext},
	}); !errors.Is(err, recipe.ErrMemberExists) {
		t.Fatalf("disk duplicate err = %v, want ErrMemberExists", err)
	}

	// 5. ScaffoldFileMember works on FileSlot[T].
	cfg, out, err := recipe.ScaffoldFileMember(&proj.Configs, "prod.json", recipe.MemberOptions[scaffoldManifestFile]{
		Parent: recipe.ParentEnsureMissing,
		Scaffold: recipe.ScaffoldOptions[scaffoldManifestFile]{
			Context: layout.DefaultContext,
			Prepare: func(f *scaffoldManifestFile) error {
				f.Set(scaffoldManifest{Title: "Prod"})
				return nil
			},
		},
	})
	if err != nil || !out.OK() || cfg == nil || !cfg.Exists() {
		t.Fatalf("ScaffoldFileMember: cfg=%v out=%+v err=%v", cfg, out, err)
	}
	if got, ok := proj.Configs.Get("prod.json"); !ok || got != cfg {
		t.Fatal("FileSlot did not cache member")
	}

	// 6. ScaffoldLinkMember works on LinkSlot[T].
	lnk, out, err := recipe.ScaffoldLinkMember(&proj.Links, "current", recipe.MemberOptions[layout.Link]{
		Parent: recipe.ParentEnsureMissing,
		Scaffold: recipe.ScaffoldOptions[layout.Link]{
			Context: layout.DefaultContext,
			Prepare: func(l *layout.Link) error {
				l.SetTarget("../notes/field")
				return nil
			},
		},
	})
	if err != nil || !out.OK() || lnk == nil || !lnk.Exists() {
		t.Fatalf("ScaffoldLinkMember: lnk=%v out=%+v err=%v", lnk, out, err)
	}
	if target, err := lnk.Readlink(); err != nil || target != "../notes/field" {
		t.Fatalf("link target = %q err=%v", target, err)
	}
}
