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

type ensureNestedGroup struct {
	Items seededSlot `conduit:"file-slot" path:"items"`
}

type ensureOuterSlot struct {
	layout.Slot[ensureNestedGroup]
	child *ensureNestedGroup
	calls int
}

func (s *ensureOuterSlot) Seed(layout.Context) error {
	s.calls++
	return s.Put("group", s.child)
}

type ensureCustomValue struct {
	cacheDefault
	seedCalls int
}

type ensureRaceCodec struct{}

func (ensureRaceCodec) Marshal(path string) ([]byte, error) {
	return []byte("intent"), os.WriteFile(path, []byte("competing"), 0600)
}
func (ensureRaceCodec) Unmarshal([]byte) (string, error) { return "", nil }

func TestEnsureCreationCollisionDoesNotSync(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	var f layout.Format[string, ensureRaceCodec]
	f.ComposePath(path)
	f.Set(path)
	var report layout.Report
	ctx := layout.DefaultContext()
	ctx.Reporter = &report
	completion, err := conduit.Ensure(&f, ctx)
	if completion != layout.CompletionComplete || err != nil {
		t.Fatalf("collision = %v, %v", completion, err)
	}
	if f.MemoryState() != layout.MemoryDirty || f.Baseline().DiskState() != layout.DiskUnknown {
		t.Fatal("collision accepted initialization")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "competing" {
		t.Fatalf("content = %q, %v", data, err)
	}
	if report.Len() != 1 || report.Entries()[0].Result != layout.EffectAlreadySatisfied {
		t.Fatalf("report = %+v", report.Entries())
	}
}

type ensureFileCollection struct {
	layout.File
	layout.FileSlot[layout.File]
	calls int
}

func (s *ensureFileCollection) Path() string { return s.File.Path() }
func (s *ensureFileCollection) Observe(ctx layout.Context) (layout.Observation, error) {
	return s.File.Observe(ctx)
}
func (s *ensureFileCollection) EnsureWithResult(ctx layout.Context) (layout.ResultCode, error) {
	return s.File.EnsureWithResult(ctx)
}
func (s *ensureFileCollection) Seed(layout.Context) error { s.calls++; return nil }

type ensureOverride struct{ layout.File }

func (*ensureOverride) EnsureWithResult(layout.Context) (layout.ResultCode, error) {
	return layout.EnsureFailed, opFailure
}

func TestEnsureOverlapAndOverride(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	s := &ensureFileCollection{File: layout.NewFile(path)}
	var report layout.Report
	ctx := layout.DefaultContext()
	ctx.Reporter = &report
	if completion, err := conduit.Ensure(s, ctx); completion != layout.CompletionComplete || err != nil || s.calls != 1 {
		t.Fatalf("overlap = %v, %v, calls %d", completion, err, s.calls)
	}
	if report.Len() != 1 {
		t.Fatalf("overlap report = %+v", report.Entries())
	}
	o := &ensureOverride{File: layout.NewFile(filepath.Join(t.TempDir(), "other"))}
	completion, err := conduit.Ensure(o, layout.DefaultContext())
	if completion != layout.CompletionIncomplete || !errors.Is(err, opFailure) {
		t.Fatalf("override = %v, %v", completion, err)
	}
}

func TestEnsureWrongKindAndMissingLink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "directory")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	var f cacheDefault
	f.ComposePath(path)
	if completion, err := conduit.Ensure(&f, layout.DefaultContext()); completion != layout.CompletionIncomplete || err == nil || f.calls != 0 {
		t.Fatalf("wrong kind = %v, %v, calls %d", completion, err, f.calls)
	}
	l := layout.NewLink(filepath.Join(t.TempDir(), "link"))
	if completion, err := conduit.Ensure(&l, layout.DefaultContext()); completion != layout.CompletionIncomplete || !errors.Is(err, layout.ErrEnsureNoTarget) {
		t.Fatalf("missing target = %v, %v", completion, err)
	}
}

func (f *ensureCustomValue) Seed(layout.Context) error {
	f.seedCalls++
	f.Set(0)
	return nil
}

func TestEnsureNestedSeededCollections(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	outer := &ensureOuterSlot{child: &ensureNestedGroup{}}
	outer.ComposePath(root)
	outer.child.Items.ComposePath(filepath.Join(root, "group", "items"))
	outer.child.Items.child = &cacheDefault{}
	outer.child.Items.child.ComposePath(filepath.Join(root, "group", "items", "child"))
	completion, err := conduit.Ensure(outer, layout.DefaultContext())
	if completion != layout.CompletionComplete || err != nil {
		t.Fatalf("ensure = %v, %v", completion, err)
	}
	if outer.calls != 1 || outer.child.Items.calls != 1 {
		t.Fatalf("calls = %d, %d", outer.calls, outer.child.Items.calls)
	}
	if member, ok := outer.Get("group"); !ok || member != outer.child {
		t.Fatal("outer identity lost")
	}
	if data, err := os.ReadFile(outer.child.Items.child.Path()); err != nil || string(data) != "77\n" {
		t.Fatalf("child = %q, %v", data, err)
	}
}

func TestEnsureCustomSeedAndEmptyIntent(t *testing.T) {
	var f ensureCustomValue
	f.ComposePath(filepath.Join(t.TempDir(), "custom"))
	f.Set(30)
	if completion, err := conduit.Ensure(&f, layout.DefaultContext()); completion != layout.CompletionComplete || err != nil {
		t.Fatalf("custom = %v, %v", completion, err)
	}
	if f.seedCalls != 1 || f.calls != 0 {
		t.Fatalf("custom/default calls = %d/%d", f.seedCalls, f.calls)
	}
	if value, ok := f.Get(); !ok || value != 0 {
		t.Fatalf("value = %d, %v", value, ok)
	}
	var empty formats.JSONFile[int]
	empty.ComposePath(filepath.Join(t.TempDir(), "empty"))
	if completion, err := conduit.Ensure(&empty, layout.DefaultContext()); completion != layout.CompletionComplete || err != nil {
		t.Fatalf("empty = %v, %v", completion, err)
	}
	if empty.HasContent() || empty.MemoryState() != layout.MemorySynced {
		t.Fatal("empty intent installed a value or did not sync")
	}
	if data, err := os.ReadFile(empty.Path()); err != nil || len(data) != 0 {
		t.Fatalf("empty bytes = %q, %v", data, err)
	}
}

func TestEnsureCollectionRootFailureStopsSeed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "root")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	s := &seededSlot{}
	s.ComposePath(path)
	var report layout.Report
	ctx := layout.DefaultContext()
	ctx.Reporter = &report
	completion, err := conduit.Ensure(s, ctx)
	if completion != layout.CompletionIncomplete || err == nil || s.calls != 0 {
		t.Fatalf("root failure = %v, %v, calls %d", completion, err, s.calls)
	}
	if report.Len() != 1 || report.Entries()[0].Result != layout.EnsureFailed {
		t.Fatalf("report = %+v", report.Entries())
	}
}

func TestEnsureTemplateUsesCachedRenderingWithoutRendering(t *testing.T) {
	var tmpl cacheTemplate
	tmpl.ComposePath(filepath.Join(t.TempDir(), "template"))
	tmpl.SetRendered("already rendered")
	completion, err := conduit.Ensure(&tmpl, layout.DefaultContext())
	if completion != layout.CompletionComplete || err != nil {
		t.Fatalf("ensure = %v, %v", completion, err)
	}
	if value, ok := tmpl.GetContext(); !ok || value != 7 || tmpl.calls != 1 {
		t.Fatalf("context = %d, %v, calls %d", value, ok, tmpl.calls)
	}
	if data, err := os.ReadFile(tmpl.Path()); err != nil || string(data) != "already rendered" {
		t.Fatalf("content = %q, %v", data, err)
	}
}

func TestEnsureDeclaredCarrierKinds(t *testing.T) {
	var tree struct {
		Dir    layout.Dir            `conduit:"dir" path:"dir"`
		File   layout.File           `conduit:"file" path:"file"`
		Exec   layout.Exec           `conduit:"executable" path:"exec"`
		Format formats.JSONFile[int] `conduit:"format" path:"format"`
		Link   layout.FileLink       `conduit:"file-link" path:"link"`
	}
	root := t.TempDir()
	if err := conduit.ComposeLayout(root, &tree); err != nil {
		t.Fatal(err)
	}
	tree.Format.Set(5)
	tree.Link.SetTarget("missing")
	if completion, err := conduit.Ensure(&tree, layout.DefaultContext()); completion != layout.CompletionComplete || err != nil {
		t.Fatalf("ensure = %v, %v", completion, err)
	}
	for _, name := range []string{"dir", "file", "exec", "format", "link"} {
		if _, err := os.Lstat(filepath.Join(root, name)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if target, err := os.Readlink(tree.Link.Path()); err != nil || target != "missing" {
		t.Fatalf("link = %q, %v", target, err)
	}
}

func TestEnsureSeededFormatAndPreservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	var f cacheDefault
	f.ComposePath(path)
	var report layout.Report
	ctx := layout.DefaultContext()
	ctx.Reporter = &report
	completion, err := conduit.Ensure(&f, ctx)
	if completion != layout.CompletionComplete || err != nil || f.calls != 1 {
		t.Fatalf("ensure = %v, %v, calls %d", completion, err, f.calls)
	}
	if f.MemoryState() != layout.MemorySynced || f.Baseline().DiskState() != layout.DiskPresent {
		t.Fatal("initialization not recorded")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "42\n" {
		t.Fatalf("data = %q, %v", data, err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	f.Set(99)
	baseline := f.Baseline()
	completion, err = conduit.Ensure(&f, ctx)
	if completion != layout.CompletionComplete || err != nil || f.calls != 1 {
		t.Fatalf("preserve = %v, %v, calls %d", completion, err, f.calls)
	}
	if f.MemoryState() != layout.MemoryDirty || f.Baseline() != baseline {
		t.Fatal("preservation changed memory or baseline")
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) != 0 {
		t.Fatalf("existing empty = %q, %v", data, err)
	}
	entries := report.Entries()
	if len(entries) != 2 || entries[0].Result != layout.EnsureEnsured || entries[1].Result != layout.EffectAlreadySatisfied {
		t.Fatalf("report = %+v", entries)
	}
}

func TestEnsureCollectionSeedAndPolicy(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "slot")
	s := &seededSlot{child: &cacheDefault{}}
	s.ComposePath(dir)
	s.child.ComposePath(filepath.Join(dir, "child"))
	ctx := layout.DefaultContext()
	ctx.EnsurePolicy = policy.EnsureStateful
	completion, err := conduit.Ensure(s, ctx)
	if completion != layout.CompletionComplete || err != nil || s.calls != 1 {
		t.Fatalf("ensure = %v, %v, seeds=%d", completion, err, s.calls)
	}
	member, ok := s.Get("child")
	if !ok || member != s.child || member.calls != 0 {
		t.Fatal("lost identity or overwrote handed-off content")
	}
	if data, err := os.ReadFile(member.Path()); err != nil || string(data) != "77\n" {
		t.Fatalf("child = %q, %v", data, err)
	}
	completion, err = conduit.Ensure(s, ctx)
	if completion != layout.CompletionComplete || err != nil || s.calls != 2 {
		t.Fatalf("repeat = %v, %v, seeds=%d", completion, err, s.calls)
	}
}

func TestEnsureNoneAndKindExclusion(t *testing.T) {
	ctx := layout.Context{EnsurePolicy: policy.EnsureNone, PathSafetyPolicy: 99, WritePolicy: 99}
	completion, err := conduit.Ensure(nil, ctx)
	if completion != layout.CompletionComplete || err != nil {
		t.Fatalf("none = %v, %v", completion, err)
	}
	var f cacheDefault
	f.ComposePath(filepath.Join(t.TempDir(), "file"))
	ctx = layout.DefaultContext()
	ctx.EnsurePolicy = policy.EnsureFiles
	var report layout.Report
	ctx.Reporter = &report
	completion, err = conduit.Ensure(&f, ctx)
	if completion != layout.CompletionComplete || err != nil || f.calls != 0 {
		t.Fatalf("excluded = %v, %v, calls %d", completion, err, f.calls)
	}
	if report.Len() != 1 || report.Entries()[0].Result != layout.EnsureSkippedPolicy {
		t.Fatalf("report = %+v", report.Entries())
	}
	if _, err := os.Lstat(f.Path()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("path = %v", err)
	}
}

func TestEnsureCustomSeedFailureAndPanic(t *testing.T) {
	for _, panicSeed := range []bool{false, true} {
		f := &cacheCustom{err: opFailure, panicSeed: panicSeed}
		f.ComposePath(filepath.Join(t.TempDir(), "file"))
		var report layout.Report
		ctx := layout.DefaultContext()
		ctx.Reporter = &report
		completion, err := conduit.Ensure(f, ctx)
		if completion != layout.CompletionIncomplete || err == nil || (!panicSeed && !errors.Is(err, opFailure)) {
			t.Fatalf("failure = %v, %v", completion, err)
		}
		if f.calls != 0 || report.Len() != 1 || report.Entries()[0].Result != layout.EnsureFailed {
			t.Fatalf("calls %d, report %+v", f.calls, report.Entries())
		}
		if _, err := os.Lstat(f.Path()); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("path = %v", err)
		}
	}
}

func TestEnsureBareCollectionAndLink(t *testing.T) {
	bare := &bareSeed{}
	if completion, err := conduit.Ensure(bare, layout.DefaultContext()); completion != layout.CompletionComplete || err != nil || bare.calls != 1 {
		t.Fatalf("bare = %v, %v, %d", completion, err, bare.calls)
	}
	var link cacheLink
	link.ComposePath(filepath.Join(t.TempDir(), "link"))
	if completion, err := conduit.Ensure(&link, layout.DefaultContext()); completion != layout.CompletionComplete || err != nil {
		t.Fatalf("link = %v, %v", completion, err)
	}
	if target, err := os.Readlink(link.Path()); err != nil || target != "target" || link.calls != 1 {
		t.Fatalf("target = %q, %v, %d", target, err, link.calls)
	}
	link.ClearTarget()
	baseline := link.Baseline()
	var report layout.Report
	ctx := layout.DefaultContext()
	ctx.Reporter = &report
	if completion, err := conduit.Ensure(&link, ctx); completion != layout.CompletionComplete || err != nil {
		t.Fatalf("existing link = %v, %v", completion, err)
	}
	if link.calls != 1 || link.HasTarget() || link.MemoryState() != layout.MemoryUnknown || link.Baseline() != baseline {
		t.Fatal("existing link changed cached target, memory or baseline")
	}
	if report.Len() != 1 || report.Entries()[0].Result != layout.EffectAlreadySatisfied {
		t.Fatalf("existing link report = %+v", report.Entries())
	}
}
