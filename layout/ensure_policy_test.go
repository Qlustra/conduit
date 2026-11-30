package layout

import (
	"os"
	"testing"
)

func TestEnsureDeepPolicyCanLimitMaterializedNodeKinds(t *testing.T) {
	type root struct {
		Assets Dir         `layout:"assets"`
		Readme File        `layout:"README.md"`
		Config testMapFile `layout:"config.json"`
	}

	var layout root
	base := t.TempDir()

	if err := Compose(base, &layout); err != nil {
		t.Fatalf("Compose() error = %v", err)
	}

	var report Report
	ctx := DefaultContext
	ctx.EnsurePolicy = EnsureDirs
	ctx.Reporter = &report

	if _, err := EnsureDeep(&layout, ctx); err != nil {
		t.Fatalf("EnsureDeep() error = %v", err)
	}

	if _, err := os.Stat(layout.Assets.Path()); err != nil {
		t.Fatalf("os.Stat(assets) error = %v", err)
	}
	if _, err := os.Stat(layout.Readme.Path()); !os.IsNotExist(err) {
		t.Fatalf("os.Stat(readme) err = %v, want not-exist", err)
	}
	if _, err := os.Stat(layout.Config.Path()); !os.IsNotExist(err) {
		t.Fatalf("os.Stat(config) err = %v, want not-exist", err)
	}

	assertEntries(t, report.Entries(), []Entry{
		{Op: OpEnsure, Path: layout.Assets.Path(), Result: EnsureEnsured},
		{Op: OpEnsure, Path: layout.Readme.Path(), Result: EnsureSkippedPolicy},
		{Op: OpEnsure, Path: layout.Config.Path(), Result: EnsureSkippedPolicy},
	})
}

func TestEnsurePolicyHelpers(t *testing.T) {
	policy := EnsureNone.
		Allow(EnsureDirs | EnsureSyncables).
		Deny(EnsureDirs)

	if policy != EnsureSyncables {
		t.Fatalf("policy = %v, want EnsureSyncables", policy)
	}
	if policy.Has(EnsureSyncables) != true {
		t.Fatal("policy.Has(EnsureSyncables) = false, want true")
	}
	if policy.Has(EnsureDirs) != false {
		t.Fatal("policy.Has(EnsureDirs) = true, want false")
	}

	policy = EnsureScaffold.Deny(EnsureDirs | EnsureFiles | EnsureExecs)
	if policy != EnsureNone {
		t.Fatalf("policy after Deny(all scaffold bits) = %v, want EnsureNone", policy)
	}

	policy = EnsureNone.Allow(EnsureDirs | EnsurePolicy(1<<7))
	if policy != EnsureDirs {
		t.Fatalf("policy with unknown bits allowed = %v, want EnsureDirs", policy)
	}
}

func TestEnsureDeepPolicyCanEnsureSyncablesWithoutRawFiles(t *testing.T) {
	type root struct {
		Readme File        `layout:"README.md"`
		Config testMapFile `layout:"config.json"`
	}

	var layout root
	base := t.TempDir()

	if err := Compose(base, &layout); err != nil {
		t.Fatalf("Compose() error = %v", err)
	}

	var report Report
	ctx := DefaultContext
	ctx.EnsurePolicy = EnsureSyncables
	ctx.Reporter = &report

	if _, err := EnsureDeep(&layout, ctx); err != nil {
		t.Fatalf("EnsureDeep() error = %v", err)
	}

	if _, err := os.Stat(layout.Readme.Path()); !os.IsNotExist(err) {
		t.Fatalf("os.Stat(readme) err = %v, want not-exist", err)
	}
	if _, err := os.Stat(layout.Config.Path()); err != nil {
		t.Fatalf("os.Stat(config) error = %v", err)
	}

	assertEntries(t, report.Entries(), []Entry{
		{Op: OpEnsure, Path: layout.Readme.Path(), Result: EnsureSkippedPolicy},
		{Op: OpEnsure, Path: layout.Config.Path(), Result: EnsureEnsured},
	})
}
