package conduit_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

type refreshNested struct {
	Files layout.FileSlot[formats.JSONFile[string]] `conduit:"file-slot" path:"files"`
}
type refreshTree struct {
	Dirs     layout.Slot[refreshNested]                `conduit:"dir-slot" path:"dirs"`
	Files    layout.FileSlot[formats.JSONFile[string]] `conduit:"file-slot" path:"files"`
	Links    layout.LinkSlot[layout.Link]              `conduit:"link-slot" path:"links"`
	Declared formats.JSONFile[string]                  `conduit:"format" path:"missing.json"`
}

func TestRefreshPopulationAndStaleSubtree(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"dirs/new/files", "files", "links"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "dirs/new/files/n.json"), []byte(`"nested"`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "files/new.json"), []byte(`"disk"`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("absent", filepath.Join(root, "links/new")); err != nil {
		t.Fatal(err)
	}
	var tree refreshTree
	if err := conduit.ComposeLayout(root, &tree); err != nil {
		t.Fatal(err)
	}
	stale, err := tree.Dirs.At("wrong")
	if err != nil {
		t.Fatal(err)
	}
	staleNested := stale.Files.Observation()
	if err := os.WriteFile(filepath.Join(root, "dirs/wrong"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	tree.Declared.Set("keep")
	report := &layout.Report{}
	ctx := layout.DefaultContext()
	ctx.Reporter = report
	ctx.LoadStalePolicy = 0
	ctx.LoadUnaccountedPolicy = 0
	ctx.ConflictPolicy = 0 // irrelevant when content is off
	result, err := conduit.Refresh(&tree, ctx)
	if err != nil || result != layout.CompletionComplete {
		t.Fatalf("%v %v", result, err)
	}
	if got, _ := tree.Dirs.Get("wrong"); got != stale || stale.Files.Observation() != staleNested {
		t.Fatal("stale subtree visited or replaced")
	}
	if e, ok := tree.Dirs.MemberEvidence("wrong"); !ok || e.State != layout.DiskPresent || !e.Mode.IsRegular() {
		t.Fatalf("wrong evidence %#v %v", e, ok)
	}
	child, ok := tree.Dirs.Get("new")
	if !ok || child.Files.Len() != 1 || tree.Files.Len() != 1 || tree.Links.Len() != 1 {
		t.Fatal("nested or direct adoption missing")
	}
	file, _ := child.Files.Get("n.json")
	base, ok := file.ComposedBaseDir()
	if !ok || base.Path() != root || file.Path() != filepath.Join(root, "dirs/new/files/n.json") {
		t.Fatalf("binding %s %s", base.Path(), file.Path())
	}
	if tree.Declared.Observation().DiskState() != layout.DiskMissing {
		t.Fatal("fixed missing declaration not observed")
	}
	if v, ok := tree.Declared.Get(); !ok || v != "keep" {
		t.Fatal("content changed with loading off")
	}
	var marked bool
	for _, e := range report.Entries() {
		if e.Path == filepath.Join(root, "dirs/wrong") && e.Result == layout.RefreshMarked && e.HasMemberEvidence && e.MemberEvidence.State == layout.DiskPresent {
			marked = true
		}
	}
	if !marked {
		t.Fatalf("missing marked report: %#v", report.Entries())
	}
	ctx.RefreshContentPolicy = policy.RefreshContentOn
	ctx.ConflictPolicy = policy.ConflictFail
	if completion, err := conduit.Refresh(&tree, ctx); err != nil || completion != layout.CompletionComplete {
		t.Fatalf("content refresh: %v %v", completion, err)
	}
	if got, _ := file.Get(); got != "nested" {
		t.Fatalf("nested content %q", got)
	}
	if existing, _ := tree.Dirs.Get("new"); existing != child {
		t.Fatal("content refresh replaced member")
	}
	ctx.RefreshStalePolicy = policy.RefreshStalePrune
	if _, err := conduit.Refresh(&tree, ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := tree.Dirs.Get("wrong"); ok {
		t.Fatal("stale not pruned")
	}
	if _, err := os.Stat(filepath.Join(root, "dirs/wrong")); err != nil {
		t.Fatal("prune deleted disk")
	}
}

func TestRefreshContentPolicies(t *testing.T) {
	for _, tc := range []struct {
		conflict policy.Conflict
		want     string
		complete layout.Completion
		hasErr   bool
	}{
		{policy.ConflictFail, "memory", layout.CompletionIncomplete, true},
		{policy.ConflictPreferMemoryState, "memory", layout.CompletionIncomplete, false},
		{policy.ConflictPreferDiskState, "disk", layout.CompletionComplete, false},
	} {
		t.Run(fmt.Sprint(tc.conflict), func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "value.json")
			if err := os.WriteFile(path, []byte(`"disk"`), 0600); err != nil {
				t.Fatal(err)
			}
			var f formats.JSONFile[string]
			if err := conduit.ComposeLayout(path, &f); err != nil {
				t.Fatal(err)
			}
			if _, err := conduit.AcceptBaseline(&f, layout.DefaultContext()); err != nil {
				t.Fatal(err)
			}
			f.Set("memory")
			baseline := f.Baseline()
			ctx := layout.DefaultContext()
			ctx.RefreshContentPolicy = policy.RefreshContentOn
			ctx.ConflictPolicy = tc.conflict
			ctx.LoadStalePolicy = 0
			ctx.LoadUnaccountedPolicy = 0
			complete, err := conduit.Refresh(&f, ctx)
			if complete != tc.complete || errors.Is(err, layout.ErrLoadConflict) != tc.hasErr {
				t.Fatalf("%v %v", complete, err)
			}
			if got, _ := f.Get(); got != tc.want {
				t.Fatalf("content %q", got)
			}
			if f.Baseline() != baseline {
				t.Fatal("baseline changed")
			}
		})
	}
}

type ensureBare struct {
	layout.Slot[layout.File]
}

// Shadow EnsureWithResult with an incompatible signature so the collection has
// no root EnsurerWithResult capability while keeping sealed member traversal.
func (*ensureBare) EnsureWithResult() {}

func TestEnsureBareCollectionDoesNotReportApplied(t *testing.T) {
	root := t.TempDir()
	file := layout.NewFile(filepath.Join(root, "child"))
	c := &ensureBare{Slot: layout.NewSlot[layout.File](layout.NewDir(root))}
	if err := c.Put("child", &file); err != nil {
		t.Fatal(err)
	}
	report := &layout.Report{}
	ctx := layout.DefaultContext()
	ctx.Reporter = report
	if _, err := conduit.Ensure(c, ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file.Path()); err != nil {
		t.Fatal(err)
	}
	for _, e := range report.Entries() {
		if e.Path == root {
			t.Fatalf("traversal reported applied: %#v", e)
		}
	}
}

func TestRefreshMissingRootAndDeclarationRetainDirtyContent(t *testing.T) {
	root := t.TempDir()
	var tree refreshTree
	if err := conduit.ComposeLayout(root, &tree); err != nil {
		t.Fatal(err)
	}
	link, err := tree.Links.At("stale")
	if err != nil {
		t.Fatal(err)
	}
	link.SetTarget("unsaved")
	tree.Declared.Set("keep")
	ctx := layout.DefaultContext()
	ctx.RefreshContentPolicy = policy.RefreshContentOn
	ctx.LoadStalePolicy = policy.LoadStaleClear
	ctx.LoadUnaccountedPolicy = policy.LoadUnaccountedFail
	complete, err := conduit.Refresh(&tree, ctx)
	if err != nil || complete != layout.CompletionComplete {
		t.Fatalf("%v %v", complete, err)
	}
	if got, _ := tree.Links.Get("stale"); got != link || link.MustTarget() != "unsaved" {
		t.Fatal("stale payload or pointer lost")
	}
	if e, _ := tree.Links.MemberEvidence("stale"); e.State != layout.DiskMissing {
		t.Fatalf("evidence %#v", e)
	}
	if got, _ := tree.Declared.Get(); got != "keep" || tree.Declared.Observation().DiskState() != layout.DiskMissing {
		t.Fatal("missing declaration changed")
	}
}

func TestLocalLoadPreservedMissingFacade(t *testing.T) {
	root := t.TempDir()
	var file formats.JSONFile[string]
	file.ComposePath(filepath.Join(root, "file"))
	file.Set("dirty")
	link := layout.NewLink(filepath.Join(root, "link"))
	link.SetTarget("dirty")
	for _, load := range []func(layout.Context) (layout.ResultCode, error){file.Load, link.Load} {
		result, err := load(layout.DefaultContext())
		if err != nil || result != layout.LoadPreservedMissing {
			t.Fatalf("local Load: %v %v", result, err)
		}
		entry := layout.Entry{Op: layout.OpLoad, Result: result}
		if !entry.IsSkipped() || entry.ResultName() != "preserved_missing" {
			t.Fatalf("result name: %#v", entry)
		}
	}
	if file.MustGet() != "dirty" || link.MustTarget() != "dirty" {
		t.Fatal("local Load did not preserve content")
	}
}

func TestRefreshWrongKindRootDoesNotPrune(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "slot")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	var slot layout.FileSlot[layout.File]
	if err := conduit.ComposeLayout(path, &slot); err != nil {
		t.Fatal(err)
	}
	member, err := slot.At("cached")
	if err != nil {
		t.Fatal(err)
	}
	ctx := layout.DefaultContext()
	ctx.RefreshStalePolicy = policy.RefreshStalePrune
	completion, err := conduit.Refresh(&slot, ctx)
	if err == nil || completion != layout.CompletionIncomplete {
		t.Fatalf("%v %v", completion, err)
	}
	if got, ok := slot.Get("cached"); !ok || got != member {
		t.Fatal("failed root observation pruned member")
	}
}

type panicRefreshSelector struct{ layout.FileSlot[layout.File] }

func (*panicRefreshSelector) MemberEligible(string) bool { panic("selector failure") }

type policyRefreshLoader struct {
	layout.File
	result layout.ResultCode
}

type unobservedRefreshLoader struct{ layout.File }

// This outer method hides File.Observe, so the loader has no matching evidence capability.
func (*unobservedRefreshLoader) Observe(int) {}
func (*unobservedRefreshLoader) Load(layout.Context) (layout.ResultCode, error) {
	return layout.EffectPreservedPolicy, nil
}

func (l *policyRefreshLoader) Load(layout.Context) (layout.ResultCode, error) {
	return l.result, nil
}

func TestRefreshCustomPreservationIsIncomplete(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "file")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, result := range []layout.ResultCode{
		layout.EffectPreservedPolicy, layout.EffectPreserved, layout.EffectPreservedUnverifiable,
	} {
		f := &policyRefreshLoader{File: layout.NewFile(path), result: result}
		report := &layout.Report{}
		ctx := layout.DefaultContext()
		ctx.RefreshContentPolicy = policy.RefreshContentOn
		ctx.Reporter = report
		complete, err := conduit.Refresh(f, ctx)
		if complete != layout.CompletionIncomplete || err != nil || len(report.Entries()) != 1 || report.Entries()[0].Result != result {
			t.Fatalf("result %v: completion=%v err=%v entries=%#v", result, complete, err, report.Entries())
		}
	}
	f := &unobservedRefreshLoader{File: layout.NewFile(path)}
	ctx := layout.DefaultContext()
	ctx.RefreshContentPolicy = policy.RefreshContentOn
	complete, err := conduit.Refresh(f, ctx)
	if complete != layout.CompletionIncomplete || err != nil {
		t.Fatalf("unobserved preservation: %v %v", complete, err)
	}
	missing := &policyRefreshLoader{File: layout.NewFile(filepath.Join(root, "missing")), result: layout.EffectPreservedPolicy}
	complete, err = conduit.Refresh(missing, ctx)
	if complete != layout.CompletionIncomplete || err != nil {
		t.Fatalf("unrelated preservation on missing path: %v %v", complete, err)
	}
}

func TestRefreshSelectorPanicReportsFailure(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	var slot panicRefreshSelector
	if err := conduit.ComposeLayout(root, &slot); err != nil {
		t.Fatal(err)
	}
	report := &layout.Report{}
	ctx := layout.DefaultContext()
	ctx.Reporter = report
	complete, err := conduit.Refresh(&slot, ctx)
	if complete != layout.CompletionIncomplete || err == nil || !report.HasErrors() {
		t.Fatalf("%v %v %#v", complete, err, report.Entries())
	}
}

type partialRefreshCollection struct{ layout.Slot[layout.File] }

func (*partialRefreshCollection) RefreshMembers(layout.Context) (layout.RefreshMembersResult, error) {
	return layout.RefreshMembersResult{Enumerated: true, Members: []layout.RefreshMemberResult{
		{Name: "adopted", Action: layout.RefreshMemberAdopted, Evidence: layout.MemberEvidence{State: layout.DiskPresent}},
		{Name: "failed", Action: layout.RefreshMemberFailed, Err: opFailure},
	}}, opFailure
}

func TestRefreshPartialMembershipReportsErrorOnce(t *testing.T) {
	dir := layout.NewDir(t.TempDir())
	collection := &partialRefreshCollection{Slot: layout.NewSlot[layout.File](dir)}
	report := &layout.Report{}
	ctx := layout.DefaultContext()
	ctx.Reporter = report
	complete, err := conduit.Refresh(collection, ctx)
	entries := report.Entries()
	if complete != layout.CompletionIncomplete || !errors.Is(err, opFailure) || len(entries) != 2 {
		t.Fatalf("%v %v %#v", complete, err, entries)
	}
	if entries[0].Result != layout.RefreshAdopted || entries[1].Result != layout.RefreshMemberFailure || !errors.Is(entries[1].Err, opFailure) {
		t.Fatalf("reports %#v", entries)
	}
}
