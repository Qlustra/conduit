package recipe_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
	"github.com/qlustra/conduit/recipe"
)

type updateConfig struct {
	Name string            `json:"name"`
	Tags []string          `json:"tags"`
	Meta map[string]string `json:"meta"`
}

func TestUpdateSingleNodeIsolationValidationAndPersistence(t *testing.T) {
	root := t.TempDir()
	var cfg formats.JSONFile[updateConfig]
	if err := conduit.ComposeLayout(filepath.Join(root, "config.json"), &cfg); err != nil {
		t.Fatal(err)
	}

	// Missing file fails Load (never silently invents a new file).
	out, err := recipe.Update(&cfg, func(c *updateConfig) error {
		c.Name = "new"
		return nil
	}, recipe.UpdateOptions[updateConfig]{Context: layout.DefaultContext()})
	cfgExists, cfgExistsErr := cfg.Exists(layout.DefaultContext())
	if err == nil || out.FailedPhase != recipe.PhaseLoad || out.Applied || cfgExistsErr != nil || cfgExists {
		t.Fatalf("missing file Update: out=%+v err=%v exists=%v(%v)", out, err, cfgExists, cfgExistsErr)
	}

	// Write initial valid config on disk.
	if err := os.WriteFile(cfg.Path(), []byte(`{"name":"v1","tags":["a"],"meta":{"k":"1"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Failing edit mutating slice & map on candidate MUST NOT corrupt cached cfg!
	editErr := errors.New("bad edit")
	out, err = recipe.Update(&cfg, func(c *updateConfig) error {
		c.Name = "corrupted"
		c.Tags[0] = "MUTATED"
		c.Meta["k"] = "MUTATED"
		return editErr
	}, recipe.UpdateOptions[updateConfig]{Context: layout.DefaultContext()})
	if !errors.Is(err, editErr) || out.FailedPhase != recipe.PhaseEdit || out.Applied {
		t.Fatalf("failed edit: out=%+v err=%v", out, err)
	}
	cached := cfg.MustGet()
	if cached.Name != "v1" || !reflect.DeepEqual(cached.Tags, []string{"a"}) || cached.Meta["k"] != "1" {
		t.Fatalf("cache corrupted by failed edit: %+v", cached)
	}

	// 2. Failing opts.Validate MUST NOT touch cache or disk!
	valErr := errors.New("invalid name")
	out, err = recipe.Update(&cfg, func(c *updateConfig) error {
		c.Name = ""
		return nil
	}, recipe.UpdateOptions[updateConfig]{
		Context: layout.DefaultContext(),
		Validate: func(c updateConfig) error {
			if c.Name == "" {
				return valErr
			}
			return nil
		},
	})
	if !errors.Is(err, valErr) || out.FailedPhase != recipe.PhaseValidate || out.Applied {
		t.Fatalf("failed validate: out=%+v err=%v", out, err)
	}
	if cfg.MustGet().Name != "v1" {
		t.Fatalf("cache mutated after failed validate: %+v", cfg.MustGet())
	}

	// 3. Successful Update persists and records entries across Load/Validate/Save.
	callerReport := &layout.Report{}
	ctx := layout.DefaultContext()
	ctx.Reporter = callerReport
	out, err = recipe.Update(&cfg, func(c *updateConfig) error {
		c.Name = "v2"
		c.Tags = append(c.Tags, "b")
		c.Meta["k"] = "2"
		return nil
	}, recipe.UpdateOptions[updateConfig]{Context: ctx})
	if err != nil || !out.OK() || !out.Applied || callerReport.Len() != 3 {
		t.Fatalf("successful Update: out=%+v err=%v report=%d", out, err, callerReport.Len())
	}
	onDisk, err := cfg.Read(layout.DefaultContext())
	if err != nil || onDisk.Name != "v2" || !reflect.DeepEqual(onDisk.Tags, []string{"a", "b"}) || onDisk.Meta["k"] != "2" {
		t.Fatalf("on disk = %+v err=%v", onDisk, err)
	}

	// 4. Dirty cache conflict rejected by default ConflictFail.
	cfg.Set(updateConfig{Name: "unsaved-draft"})
	out, err = recipe.Update(&cfg, func(c *updateConfig) error { return nil }, recipe.UpdateOptions[updateConfig]{
		Context: layout.DefaultContext(),
	})
	if !errors.Is(err, layout.ErrLoadConflict) || out.FailedPhase != recipe.PhaseLoad || out.Applied {
		t.Fatalf("dirty conflict: out=%+v err=%v", out, err)
	}
	if cfg.MustGet().Name != "unsaved-draft" {
		t.Fatalf("dirty draft lost on conflict: %+v", cfg.MustGet())
	}
}

func TestUpdateOuterWrapperValidatorRestoresCacheOnFailure(t *testing.T) {
	root := t.TempDir()
	var m scaffoldManifestFile
	if err := conduit.ComposeLayout(filepath.Join(root, "manifest.json"), &m); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(m.Path(), []byte(`{"title":"Original"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Setting empty title triggers outer scaffoldManifestFile.Validate -> fails PhaseValidate & restores "Original".
	out, err := recipe.Update(&m, func(v *scaffoldManifest) error {
		v.Title = "   "
		return nil
	}, recipe.UpdateOptions[scaffoldManifest]{Context: layout.DefaultContext()})
	if err == nil || out.FailedPhase != recipe.PhaseValidate || out.Applied {
		t.Fatalf("outer validator failure: out=%+v err=%v", out, err)
	}
	if m.MustGet().Title != "Original" {
		t.Fatalf("outer validator did not restore cache: %+v", m.MustGet())
	}
	if m.MemoryState() != layout.MemoryLoaded {
		t.Fatalf("outer validator rollback leaked MemoryState = %v, want MemoryLoaded", m.MemoryState())
	}
	if m.Baseline().DiskState() != layout.DiskUnknown {
		t.Fatalf("failed Update mutated Baseline = %v, want DiskUnknown", m.Baseline().DiskState())
	}
}

func TestUpdateFreshNodeRMWDetectsConcurrentModificationAndPreservesExistingBaseline(t *testing.T) {
	root := t.TempDir()
	var cfg formats.JSONFile[updateConfig]
	if err := conduit.ComposeLayout(filepath.Join(root, "config.json"), &cfg); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg.Path(), []byte(`{"name":"v1"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Simulate an external writer changing the file during PhaseEdit on a fresh node.
	out, err := recipe.Update(&cfg, func(c *updateConfig) error {
		c.Name = "v2-local"
		return os.WriteFile(cfg.Path(), []byte(`{"name":"v2-external"}`), 0o644)
	}, recipe.UpdateOptions[updateConfig]{Context: layout.DefaultContext()})
	if !errors.Is(err, layout.ErrSaveConflict) || out.FailedPhase != recipe.PhaseSave {
		t.Fatalf("concurrent RMW: out=%+v err=%v, want ErrSaveConflict at PhaseSave", out, err)
	}
	onDisk, err := cfg.Read(layout.DefaultContext())
	if err != nil || onDisk.Name != "v2-external" {
		t.Fatalf("concurrent external edit clobbered: %+v err=%v", onDisk, err)
	}

	// Existing baseline must never be silently rebased by PhaseLoad.
	var cfg2 formats.JSONFile[updateConfig]
	if err := conduit.ComposeLayout(filepath.Join(root, "config2.json"), &cfg2); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg2.Path(), []byte(`{"name":"base"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	baseObs, err := cfg2.Observe(layout.DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg2.AcceptBaseline(baseObs); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg2.Path(), []byte(`{"name":"external-before-update"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Update(&cfg2, func(c *updateConfig) error {
		c.Name = "edited"
		return nil
	}, recipe.UpdateOptions[updateConfig]{Context: layout.DefaultContext()})
	if !errors.Is(err, layout.ErrSaveConflict) || out.FailedPhase != recipe.PhaseSave {
		t.Fatalf("existing baseline conflict: out=%+v err=%v, want ErrSaveConflict at PhaseSave", out, err)
	}
	if cfg2.Baseline() != baseObs {
		t.Fatal("Update rebased existing baseline")
	}
}

func TestUpdateLinkSupportsTypedLinksRMWConflictAndCleanRollback(t *testing.T) {
	root := t.TempDir()
	targetFile := filepath.Join(root, "target.txt")
	targetDir := filepath.Join(root, "target-dir")
	if err := os.WriteFile(targetFile, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}

	var fl layout.FileLink
	if err := conduit.ComposeLayout(filepath.Join(root, "current.link"), &fl); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target.txt", fl.Path()); err != nil {
		t.Fatal(err)
	}

	// FileLink.Validate rejects switching target to a directory and restores clean MemoryLoaded state.
	out, err := recipe.UpdateLink(&fl, func(target *string) error {
		*target = "target-dir"
		return nil
	}, recipe.UpdateOptions[string]{Context: layout.DefaultContext()})
	if err == nil || out.FailedPhase != recipe.PhaseValidate || out.Applied {
		t.Fatalf("FileLink dir target: out=%+v err=%v, want PhaseValidate error", out, err)
	}
	if got, _ := fl.Target(); got != "target.txt" {
		t.Fatalf("FileLink target after rollback = %q, want target.txt", got)
	}
	if fl.MemoryState() != layout.MemoryLoaded {
		t.Fatalf("FileLink MemoryState after rollback = %v, want MemoryLoaded", fl.MemoryState())
	}
	if fl.Baseline().DiskState() != layout.DiskUnknown {
		t.Fatalf("failed UpdateLink mutated Baseline = %v, want DiskUnknown", fl.Baseline().DiskState())
	}

	// Fresh-node RMW conflict detection on UpdateLink.
	out, err = recipe.UpdateLink(&fl, func(target *string) error {
		*target = "next.txt"
		if err := os.Remove(fl.Path()); err != nil {
			return err
		}
		return os.Symlink("external.txt", fl.Path())
	}, recipe.UpdateOptions[string]{Context: layout.DefaultContext()})
	if !errors.Is(err, layout.ErrSaveConflict) || out.FailedPhase != recipe.PhaseSave {
		t.Fatalf("UpdateLink concurrent RMW: out=%+v err=%v, want ErrSaveConflict at PhaseSave", out, err)
	}
	if got, err := fl.Readlink(layout.DefaultContext()); err != nil || got != "external.txt" {
		t.Fatalf("concurrent symlink edit clobbered: readlink=%q err=%v", got, err)
	}

	// DirLink works directly too.
	var dl layout.DirLink
	if err := conduit.ComposeLayout(filepath.Join(root, "dir.link"), &dl); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target-dir", dl.Path()); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.UpdateLink(&dl, func(target *string) error {
		*target = "target.txt"
		return nil
	}, recipe.UpdateOptions[string]{Context: layout.DefaultContext()})
	if err == nil || out.FailedPhase != recipe.PhaseValidate {
		t.Fatalf("DirLink file target: out=%+v err=%v, want PhaseValidate error", out, err)
	}
}

func TestUpdateLink(t *testing.T) {
	root := t.TempDir()
	var lnk layout.Link
	if err := conduit.ComposeLayout(filepath.Join(root, "current"), &lnk); err != nil {
		t.Fatal(err)
	}

	// Missing link fails Load.
	if out, err := recipe.UpdateLink(&lnk, func(target *string) error {
		*target = "v2"
		return nil
	}, recipe.UpdateOptions[string]{Context: layout.DefaultContext()}); err == nil || out.FailedPhase != recipe.PhaseLoad {
		t.Fatalf("missing link: out=%+v err=%v", out, err)
	}

	if err := os.Symlink("v1", lnk.Path()); err != nil {
		t.Fatal(err)
	}

	// Validation failure leaves link untouched on disk and in cache.
	if out, err := recipe.UpdateLink(&lnk, func(target *string) error {
		*target = ""
		return nil
	}, recipe.UpdateOptions[string]{
		Context: layout.DefaultContext(),
		Validate: func(target string) error {
			if target == "" {
				return errors.New("empty target")
			}
			return nil
		},
	}); err == nil || out.FailedPhase != recipe.PhaseValidate || out.Applied {
		t.Fatalf("invalid link target: out=%+v err=%v", out, err)
	}
	if got, _ := lnk.Target(); got != "v1" {
		t.Fatalf("cached link target changed: %q", got)
	}

	// Valid UpdateLink updates symlink on disk.
	out, err := recipe.UpdateLink(&lnk, func(target *string) error {
		*target = "v2"
		return nil
	}, recipe.UpdateOptions[string]{Context: layout.DefaultContext()})
	if err != nil || !out.OK() || !out.Applied {
		t.Fatalf("UpdateLink success: out=%+v err=%v", out, err)
	}
	if got, err := lnk.Readlink(layout.DefaultContext()); err != nil || got != "v2" {
		t.Fatalf("link on disk = %q err=%v", got, err)
	}
}

func TestEndToEndRecipeCLIWorkflow(t *testing.T) {
	// Realistic CLI flow:
	// 1. Scaffold fresh project (AdmitNewRootOnly)
	// 2. Detect project root from a nested subdirectory (DetectWalkUpward)
	// 3. ScaffoldMember to create a notebook
	// 4. Update manifest title + explicitly Generate auto-generated Summary
	root := filepath.Join(t.TempDir(), "workspace")

	var proj scaffoldProject
	if err := conduit.ComposeLayout(root, &proj); err != nil {
		t.Fatal(err)
	}
	prepProj := func(p *scaffoldProject) error {
		p.Summary.SetContext(p.Manifest.MustGet())
		return nil
	}

	if out, err := recipe.Scaffold(&proj, recipe.ScaffoldOptions[scaffoldProject]{
		Context:   layout.DefaultContext(),
		Admission: recipe.AdmitNewRootOnly,
		Root:      root,
		Prepare:   prepProj,
	}); err != nil || !out.OK() {
		t.Fatalf("step 1 Scaffold: out=%+v err=%v", out, err)
	}

	nested := filepath.Join(root, "cache")
	det, err := recipe.Detect[scaffoldProject](nested, recipe.DetectOptions{
		Context: layout.DefaultContext(),
		Search:  recipe.DetectWalkUpward,
		Match:   recipe.DetectAll,
	})
	if err != nil || !det.Matched || det.Root != root {
		t.Fatalf("step 2 Detect: det=%+v err=%v", det, err)
	}

	nb, out, err := recipe.ScaffoldMember(&proj.Notes, "research", recipe.MemberOptions[scaffoldNotebook]{
		Parent: recipe.ParentEnsureMissing,
		Scaffold: recipe.ScaffoldOptions[scaffoldNotebook]{
			Context: layout.DefaultContext(),
			Prepare: func(n *scaffoldNotebook) error {
				n.Manifest.Set(scaffoldManifest{Title: "Research"})
				n.Summary.SetContext(n.Manifest.MustGet())
				return nil
			},
		},
	})
	if err != nil || !out.OK() || nb == nil {
		t.Fatalf("step 3 ScaffoldMember: nb=%v out=%+v err=%v", nb, out, err)
	}

	// Step 4: Update manifest + explicitly Generate derived Summary.
	if out, err := recipe.Update(&proj.Manifest, func(m *scaffoldManifest) error {
		m.Title = "Updated Project"
		return nil
	}, recipe.UpdateOptions[scaffoldManifest]{Context: layout.DefaultContext()}); err != nil || !out.OK() {
		t.Fatalf("step 4a Update: out=%+v err=%v", out, err)
	}

	genCtx := layout.DefaultContext()
	genCtx.ConflictPolicy = policy.ConflictFail
	if out, err := recipe.Generate(&proj, recipe.GenerateOptions[scaffoldProject]{
		Context: genCtx,
		Prepare: prepProj,
	}); err != nil || !out.OK() {
		t.Fatalf("step 4b Generate: out=%+v err=%v", out, err)
	}

	gotSummary, err := proj.Summary.ReadBytes(layout.DefaultContext())
	if err != nil || string(gotSummary) != "# Updated Project\n" {
		t.Fatalf("final summary = %q err=%v", string(gotSummary), err)
	}
}
