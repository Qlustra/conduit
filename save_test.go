package conduit_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

type saveCodec struct{}

func (saveCodec) Marshal(s string) ([]byte, error)   { return []byte(s), nil }
func (saveCodec) Unmarshal(b []byte) (string, error) { return string(b), nil }

type saveLayout struct {
	First  layout.Format[string, saveCodec] `conduit:"format" path:"first"`
	Second layout.Format[string, saveCodec] `conduit:"format" path:"second"`
}

type nestedSaveMember struct {
	Files layout.FileSlot[layout.Format[string, saveCodec]] `conduit:"file-slot" path:"files"`
	Links layout.LinkSlot[layout.Link]                      `conduit:"link-slot" path:"links"`
}

type panicSaveFile struct{ layout.File }

func (*panicSaveFile) Save(layout.Context) (layout.ResultCode, error) {
	panic("save handler panic")
}

type panicSaveMember struct {
	First  layout.Format[string, saveCodec] `conduit:"format" path:"first"`
	Broken panicSaveFile                    `conduit:"file" path:"broken"`
	Later  layout.Format[string, saveCodec] `conduit:"format" path:"later"`
}

type panicSaveCollection struct {
	layout.FileSlot[layout.Format[string, saveCodec]]
}

func (*panicSaveCollection) ConduitCachedMembers(func(string, any) error) error {
	panic("cached collection panic")
}

type panicCollectionMember struct {
	First  layout.Format[string, saveCodec] `conduit:"format" path:"first"`
	Broken panicSaveCollection              `conduit:"file-slot" path:"broken"`
	Later  layout.Format[string, saveCodec] `conduit:"format" path:"later"`
}

func TestSaveCachedCollectionPanicStopsTraversal(t *testing.T) {
	root := t.TempDir()
	var child panicCollectionMember
	if err := conduit.ComposeLayout(filepath.Join(root, "member"), &child); err != nil {
		t.Fatal(err)
	}
	child.First.Set("first")
	child.Later.Set("later")
	slot := layout.NewSlot[panicCollectionMember](layout.NewDir(root))
	if err := slot.Put("member", &child); err != nil {
		t.Fatal(err)
	}
	report := &layout.Report{}
	ctx := layout.DefaultContext
	ctx.Reporter = report
	completion, err := conduit.Save(&slot, ctx)
	if completion != layout.CompletionIncomplete || err == nil || !strings.Contains(err.Error(), "cached collection panic") {
		t.Fatalf("%v %v", completion, err)
	}
	entries := report.Entries()
	if len(entries) != 1 || entries[0].Path != child.First.Path() || entries[0].Result != layout.EffectApplied {
		t.Fatalf("%+v", entries)
	}
	if child.First.Baseline().DiskState() != layout.DiskPresent {
		t.Fatal("earlier success not retained")
	}
	if _, err := os.Stat(child.Later.Path()); !os.IsNotExist(err) {
		t.Fatalf("later subject visited: %v", err)
	}
}

func TestSaveHandlerPanicInCachedCollection(t *testing.T) {
	root := t.TempDir()
	var child panicSaveMember
	if err := conduit.ComposeLayout(filepath.Join(root, "member"), &child); err != nil {
		t.Fatal(err)
	}
	child.First.Set("first")
	child.Later.Set("later")
	slot := layout.NewSlot[panicSaveMember](layout.NewDir(root))
	if err := slot.Put("member", &child); err != nil {
		t.Fatal(err)
	}
	report := &layout.Report{}
	ctx := layout.DefaultContext
	ctx.Reporter = report
	completion, err := conduit.Save(&slot, ctx)
	if completion != layout.CompletionIncomplete || err == nil || !strings.Contains(err.Error(), "save handler panic") {
		t.Fatalf("%v %v", completion, err)
	}
	entries := report.Entries()
	if len(entries) != 2 || entries[0].Path != child.First.Path() || entries[0].Result != layout.EffectApplied || entries[1].Path != child.Broken.Path() || entries[1].Result != layout.EffectFailed || entries[1].Err == nil {
		t.Fatalf("%+v", entries)
	}
	if child.First.Baseline().DiskState() != layout.DiskPresent || child.First.MemoryState() != layout.MemorySynced {
		t.Fatal("earlier success not retained")
	}
	if _, err := os.Stat(child.Later.Path()); !os.IsNotExist(err) {
		t.Fatalf("later subject visited: %v", err)
	}
	if child.Later.Baseline().DiskState() != layout.DiskUnknown || child.Later.MemoryState() != layout.MemoryDirty {
		t.Fatal("later state changed")
	}
}

func TestSaveAndAcceptBaselineNestedCachedSlots(t *testing.T) {
	root := t.TempDir()
	var child nestedSaveMember
	if err := conduit.ComposeLayout(filepath.Join(root, "member"), &child); err != nil {
		t.Fatal(err)
	}
	outer := layout.NewSlot[nestedSaveMember](layout.NewDir(root))
	if err := outer.Put("member", &child); err != nil {
		t.Fatal(err)
	}
	file := &layout.Format[string, saveCodec]{}
	file.ComposePath(filepath.Join(root, "member", "files", "a"))
	file.Set("data")
	link := &layout.Link{}
	link.ComposePath(filepath.Join(root, "member", "links", "b"))
	link.SetTarget("missing-target")
	if err := child.Files.Put("a", file); err != nil {
		t.Fatal(err)
	}
	if err := child.Links.Put("b", link); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(file.Path()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(file.Path()), "uncached"), []byte("untouched"), 0o600); err != nil {
		t.Fatal(err)
	}
	report := &layout.Report{}
	ctx := layout.DefaultContext
	ctx.Reporter = report
	completion, err := conduit.AcceptBaseline(&outer, ctx)
	if err != nil || completion != layout.CompletionComplete || report.Len() != 2 {
		t.Fatalf("%v %v %v", completion, err, report.Entries())
	}
	if file.Baseline().DiskState() != layout.DiskMissing || link.Baseline().DiskState() != layout.DiskMissing || file.MemoryState() != layout.MemoryDirty || link.MemoryState() != layout.MemoryDirty {
		t.Fatal("acceptance changed memory or failed to accept missing")
	}
	report = &layout.Report{}
	ctx.Reporter = report
	completion, err = conduit.Save(&outer, ctx)
	if err != nil || completion != layout.CompletionComplete || report.Len() != 2 {
		t.Fatalf("%v %v %v", completion, err, report.Entries())
	}
	if got, err := os.ReadFile(file.Path()); err != nil || string(got) != "data" {
		t.Fatalf("%q %v", got, err)
	}
	if got, err := os.Readlink(link.Path()); err != nil || got != "missing-target" {
		t.Fatalf("%q %v", got, err)
	}
	if child.Files.Len() != 1 || child.Links.Len() != 1 || outer.Len() != 1 {
		t.Fatal("membership changed")
	}
	got, err := os.ReadFile(filepath.Join(filepath.Dir(file.Path()), "uncached"))
	if err != nil || string(got) != "untouched" {
		t.Fatal("unaccounted file changed")
	}
}

func TestSaveCachedSlotFailsFastAndReportsOnce(t *testing.T) {
	root := t.TempDir()
	slot := layout.NewFileSlot[layout.Format[string, saveCodec]](layout.NewDir(root))
	first := &layout.Format[string, saveCodec]{}
	first.ComposePath(filepath.Join(root, "a"))
	first.Set("one")
	second := &layout.Format[string, saveCodec]{}
	second.ComposePath(filepath.Join(root, "b"))
	second.Set("two")
	if err := slot.Put("a", first); err != nil {
		t.Fatal(err)
	}
	if err := slot.Put("b", second); err != nil {
		t.Fatal(err)
	}
	if _, err := conduit.AcceptBaseline(&slot, layout.DefaultContext); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(first.Path(), []byte("external"), 0o600); err != nil {
		t.Fatal(err)
	}
	report := &layout.Report{}
	ctx := layout.DefaultContext
	ctx.Reporter = report
	completion, err := conduit.Save(&slot, ctx)
	if completion != layout.CompletionIncomplete || !errors.Is(err, layout.ErrSaveConflict) || report.Len() != 1 {
		t.Fatalf("%v %v %v", completion, err, report.Entries())
	}
	entry := report.Entries()[0]
	if entry.Path != first.Path() || entry.Result != layout.EffectFailed || !errors.Is(entry.Err, layout.ErrSaveConflict) {
		t.Fatalf("%+v", entry)
	}
	if _, err := os.Stat(second.Path()); !os.IsNotExist(err) {
		t.Fatalf("later member visited: %v", err)
	}
	if err := os.Remove(first.Path()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(first.Path(), 0o700); err != nil {
		t.Fatal(err)
	}
	report = &layout.Report{}
	ctx.Reporter = report
	completion, err = conduit.AcceptBaseline(&slot, ctx)
	if completion != layout.CompletionIncomplete || err == nil || report.Len() != 1 {
		t.Fatalf("%v %v %v", completion, err, report.Entries())
	}
	entry = report.Entries()[0]
	if entry.Path != first.Path() || entry.Op != layout.OpAcceptBaseline || entry.Result != layout.EffectFailed || entry.Err == nil {
		t.Fatalf("%+v", entry)
	}
	if second.Baseline().DiskState() != layout.DiskMissing {
		t.Fatal("later baseline changed")
	}
}

func TestSaveTraversesAndReportsPreservation(t *testing.T) {
	root := t.TempDir()
	var tree saveLayout
	if err := conduit.ComposeLayout(root, &tree); err != nil {
		t.Fatal(err)
	}
	tree.First.Set("A")
	tree.Second.Set("B")
	if _, err := conduit.Save(&tree, layout.DefaultContext); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tree.First.Path(), []byte("X"), 0o600); err != nil {
		t.Fatal(err)
	}
	tree.First.Set("C")
	tree.Second.Set("D")
	ctx := layout.DefaultContext
	ctx.ConflictPolicy = policy.ConflictPreferDiskState
	report := &layout.Report{}
	ctx.Reporter = report
	completion, err := conduit.Save(&tree, ctx)
	if err != nil || completion != layout.CompletionIncomplete || report.Len() != 2 {
		t.Fatalf("%v %v %v", completion, err, report.Entries())
	}
	data, err := os.ReadFile(tree.Second.Path())
	if err != nil || string(data) != "D" {
		t.Fatalf("%q %v", data, err)
	}
}

func TestSaveAndAcceptBaseline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(path, []byte("A"), 0o600); err != nil {
		t.Fatal(err)
	}
	var f layout.Format[string, saveCodec]
	f.ComposePath(path)
	f.Set("B")
	report := &layout.Report{}
	ctx := layout.DefaultContext
	ctx.Reporter = report
	completion, err := conduit.AcceptBaseline(&f, ctx)
	if completion != layout.CompletionComplete || err != nil || report.Len() != 1 {
		t.Fatalf("%v %v %v", completion, err, report.Entries())
	}
	if f.MemoryState() != layout.MemoryDirty {
		t.Fatal("acceptance synchronized memory")
	}
	if err := os.WriteFile(path, []byte("X"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := conduit.Status(&f, ctx); err != nil {
		t.Fatal(err)
	}
	completion, err = conduit.Save(&f, ctx)
	if completion != layout.CompletionIncomplete || !errors.Is(err, layout.ErrSaveConflict) {
		t.Fatalf("%v %v", completion, err)
	}
	ctx.ConflictPolicy = policy.ConflictPreferDiskState
	completion, err = conduit.Save(&f, ctx)
	if completion != layout.CompletionIncomplete || err != nil {
		t.Fatalf("%v %v", completion, err)
	}
	completion, err = conduit.AcceptBaseline(&f, ctx)
	if completion != layout.CompletionComplete || err != nil {
		t.Fatalf("%v %v", completion, err)
	}
	completion, err = conduit.Save(&f, ctx)
	if completion != layout.CompletionComplete || err != nil {
		t.Fatalf("%v %v", completion, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "B" {
		t.Fatalf("%q %v", data, err)
	}
}
