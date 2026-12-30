package conduit_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

type workflowSlot struct {
	layout.FileSlot[formats.JSONFile[int]]
	resetSeed       bool
	sawPriorContent bool
}

func (s *workflowSlot) Seed(layout.Context) error {
	if !s.resetSeed {
		return nil
	}
	prior, ok := s.Get("prior")
	if ok {
		s.sawPriorContent = prior.HasContent()
		prior.Set(13)
	}
	added, err := s.At("added")
	if err != nil {
		return err
	}
	added.Set(19)
	return nil
}

func TestDeepOperationsRolloutWorkflow(t *testing.T) {
	root := t.TempDir()
	var tree struct {
		Main    cacheDefault `conduit:"format" path:"main.json"`
		Members workflowSlot `conduit:"file-slot" path:"members"`
	}
	if err := conduit.ComposeLayout(root, &tree); err != nil {
		t.Fatal(err)
	}
	ctx := layout.DefaultContext()
	check := func(name string, completion layout.Completion, err error) {
		t.Helper()
		if err != nil || completion != layout.CompletionComplete {
			t.Fatalf("%s: %v %v", name, completion, err)
		}
	}
	c, err := conduit.Seed(&tree, ctx)
	check("Seed", c, err)
	c, err = conduit.Ensure(&tree, ctx)
	check("Ensure", c, err)
	baseline := tree.Main.Baseline()
	if baseline.DiskState() != layout.DiskPresent || tree.Main.MustGet() != 42 {
		t.Fatal("seed/ensure handoff missing")
	}
	if err := os.WriteFile(tree.Main.Path(), []byte("7\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tree.Main.Set(99)
	c, err = conduit.Status(&tree, ctx)
	check("Status", c, err)
	if tree.Main.Baseline() != baseline {
		t.Fatal("Status rebased Save")
	}
	c, err = conduit.Save(&tree.Main, ctx)
	if c != layout.CompletionIncomplete || !errors.Is(err, layout.ErrSaveConflict) || tree.Main.Baseline() != baseline {
		t.Fatalf("failed guarded Save: %v %v", c, err)
	}
	ctx.ConflictPolicy = policy.ConflictPreferDiskState
	for i := 0; i < 2; i++ {
		c, err = conduit.Save(&tree.Main, ctx)
		if err != nil || c != layout.CompletionIncomplete || tree.Main.Baseline() != baseline {
			t.Fatalf("preserved save %d: %v %v", i, c, err)
		}
	}
	c, err = conduit.AcceptBaseline(&tree.Main, ctx)
	check("AcceptBaseline", c, err)
	c, err = conduit.Save(&tree.Main, ctx)
	check("Save", c, err)
	data, err := os.ReadFile(tree.Main.Path())
	if err != nil || string(data) != "99\n" {
		t.Fatalf("saved data %q %v", data, err)
	}
	ctx = layout.DefaultContext()
	memberPath := filepath.Join(tree.Members.Path(), "external.json")
	if err := os.WriteFile(memberPath, []byte("7\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx.RefreshContentPolicy = policy.RefreshContentOn
	c, err = conduit.Refresh(&tree, ctx)
	check("Refresh adopt", c, err)
	member, ok := tree.Members.Get("external.json")
	if !ok || member.MustGet() != 7 {
		t.Fatal("Refresh did not adopt/load")
	}
	member.Set(8)
	ctx.ConflictPolicy = policy.ConflictPreferMemoryState
	c, err = conduit.Refresh(&tree, ctx)
	if err != nil || c != layout.CompletionIncomplete || member.MustGet() != 8 {
		t.Fatalf("Refresh conflict %v %v", c, err)
	}
	if err := os.Remove(memberPath); err != nil {
		t.Fatal(err)
	}
	c, err = conduit.Refresh(&tree, ctx)
	check("Refresh mark", c, err)
	if e, ok := tree.Members.MemberEvidence("external.json"); !ok || e.State != layout.DiskMissing {
		t.Fatalf("stale evidence %#v %v", e, ok)
	}
	memberBaseline := member.Baseline()
	ctx = layout.DefaultContext()
	c, err = conduit.Load(&tree, ctx)
	if err != nil || c != layout.CompletionIncomplete || member.MustGet() != 8 {
		t.Fatalf("Load ignore %v %v", c, err)
	}
	ctx.LoadStalePolicy = policy.LoadStaleClear
	c, err = conduit.Load(&tree, ctx)
	check("Load clear", c, err)
	if member.HasContent() || member.Baseline() != memberBaseline {
		t.Fatal("Load clear changed baseline or retained content")
	}
	ctx.RefreshStalePolicy = policy.RefreshStalePrune
	c, err = conduit.Refresh(&tree, ctx)
	check("Refresh prune", c, err)
	if _, ok := tree.Members.Get("external.json"); ok {
		t.Fatal("stale member not pruned")
	}
	prior, err := tree.Members.At("prior")
	if err != nil {
		t.Fatal(err)
	}
	prior.Set(4)
	tree.Members.resetSeed = true
	c, err = conduit.Reset(&tree, layout.DefaultContext())
	check("Reset", c, err)
	added, ok := tree.Members.Get("added")
	if tree.Members.sawPriorContent || prior.MustGet() != 13 || !ok || added.MustGet() != 19 {
		t.Fatal("Reset did not complete Clear before parent Seed")
	}
	c, err = conduit.Render(&tree, layout.DefaultContext())
	check("Render", c, err)
	c, err = conduit.Validate(&tree, layout.DefaultContext())
	check("Validate", c, err)
	c, err = conduit.Clear(&tree, layout.DefaultContext())
	check("Clear", c, err)
	c, err = conduit.Empty(&tree.Members, layout.DefaultContext())
	check("Empty", c, err)
}
