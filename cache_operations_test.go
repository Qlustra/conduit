package conduit_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
)

type cacheDefault struct {
	formats.JSONFile[int]
	calls        int
	panicDefault bool
}

func (f *cacheDefault) Default() int {
	f.calls++
	if f.panicDefault {
		panic("default panic")
	}
	return 42
}

type cacheTemplate struct {
	layout.TextTemplate[int]
	calls int
}

func (f *cacheTemplate) Default() int { f.calls++; return 7 }

type cacheLink struct {
	layout.Link
	calls int
}

func TestResetPreservesObservationAndBaseline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "value.json")
	if err := os.WriteFile(path, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	var f cacheDefault
	f.ComposePath(path)
	observed, err := f.Observe(layout.DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(observed); err != nil {
		t.Fatal(err)
	}
	f.Set(2)
	if _, err := conduit.Reset(&f, layout.DefaultContext()); err != nil {
		t.Fatal(err)
	}
	if f.Observation() != observed || f.Baseline() != observed {
		t.Fatal("reset changed observation evidence")
	}
}

func TestResetPreservesLinkEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink("missing", path); err != nil {
		t.Fatal(err)
	}
	var l cacheLink
	l.ComposePath(path)
	observed, err := l.Observe(layout.DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AcceptBaseline(observed); err != nil {
		t.Fatal(err)
	}
	l.SetTarget("other")
	if _, err := conduit.Reset(&l, layout.DefaultContext()); err != nil {
		t.Fatal(err)
	}
	if l.Observation() != observed || l.Baseline() != observed {
		t.Fatal("reset changed link evidence")
	}
}

func (f *cacheLink) Default() string { f.calls++; return "target" }

type cacheCustom struct {
	cacheDefault
	err       error
	panicSeed bool
}

func (f *cacheCustom) Seed(layout.Context) error {
	if f.panicSeed {
		panic("seed panic")
	}
	return f.err
}

type seededSlot struct {
	layout.FileSlot[cacheDefault]
	calls     int
	child     *cacheDefault
	fail      bool
	panicSeed bool
}

func (s *seededSlot) Seed(layout.Context) error {
	s.calls++
	if s.panicSeed {
		panic("slot panic")
	}
	if s.fail {
		return opFailure
	}
	if s.child != nil {
		s.child.Set(77)
		return s.Put("child", s.child)
	}
	return nil
}

type bareSeed struct {
	layout.Slot[struct{}]
	calls     int
	panicSeed bool
}

// Shadow EnsureWithResult so bareSeed acts as a Collection + Seeder without root Ensure.
func (*bareSeed) EnsureWithResult() {}

func (b *bareSeed) Seed(layout.Context) error {
	b.calls++
	if b.panicSeed {
		panic("bare panic")
	}
	return nil
}

func TestCacheDefaultsAndTemplate(t *testing.T) {
	var tree struct {
		File     cacheDefault  `conduit:"format" path:"file"`
		Template cacheTemplate `conduit:"template" path:"template"`
		Link     cacheLink     `conduit:"any-link" path:"link"`
	}
	if _, err := conduit.Seed(&tree, layout.Context{}); err != nil {
		t.Fatal(err)
	}
	if v, ok := tree.File.Get(); !ok || v != 42 || tree.File.calls != 1 {
		t.Fatalf("file %d %v calls %d", v, ok, tree.File.calls)
	}
	if v, ok := tree.Template.GetContext(); !ok || v != 7 || tree.Template.HasContent() {
		t.Fatalf("template %d %v", v, ok)
	}
	if v, ok := tree.Link.Target(); !ok || v != "target" {
		t.Fatalf("link %q %v", v, ok)
	}
	tree.File.Set(0)
	tree.Template.SetContext(0)
	tree.Link.SetTarget("")
	if _, err := conduit.Seed(&tree, layout.Context{}); err != nil {
		t.Fatal(err)
	}
	if tree.File.calls != 1 || tree.Template.calls != 1 || tree.Link.calls != 1 {
		t.Fatal("provider called for present zero")
	}
	tree.Template.SetRendered("rendered")
	if _, err := conduit.Clear(&tree, layout.Context{}); err != nil {
		t.Fatal(err)
	}
	if !tree.File.IsEmpty() || !tree.Template.IsEmpty() || !tree.Link.IsEmpty() {
		t.Fatal("caches not cleared")
	}
	var noProvider formats.JSONFile[int]
	noProvider.Set(1)
	if _, err := conduit.Reset(&noProvider, layout.Context{}); err != nil || noProvider.HasContent() {
		t.Fatalf("no provider: %v", err)
	}
}

func TestSeedPrecedenceAndCheckedFailures(t *testing.T) {
	f := &cacheCustom{err: opFailure}
	f.ComposePath(filepath.Join(t.TempDir(), "f"))
	r := &layout.Report{}
	result, err := conduit.Seed(f, layout.Context{Reporter: r})
	if result != layout.CompletionIncomplete || !errors.Is(err, opFailure) || f.calls != 0 || r.Len() != 1 || r.Entries()[0].Result != layout.EffectFailed {
		t.Fatalf("custom %v %v %v", result, err, r.Entries())
	}
	f.err = nil
	f.panicSeed = true
	r = &layout.Report{}
	_, err = conduit.Seed(f, layout.Context{Reporter: r})
	if err == nil || !strings.Contains(err.Error(), "seed panic") || r.Len() != 1 || r.Entries()[0].Err == nil {
		t.Fatalf("panic %v %v", err, r.Entries())
	}
	p := &cacheDefault{panicDefault: true}
	p.ComposePath(filepath.Join(t.TempDir(), "p"))
	r = &layout.Report{}
	_, err = conduit.Seed(p, layout.Context{Reporter: r})
	if err == nil || !strings.Contains(err.Error(), "default panic") || r.Len() != 1 || r.Entries()[0].Err == nil {
		t.Fatalf("default panic %v %v", err, r.Entries())
	}
	s := &seededSlot{panicSeed: true}
	s.ComposePath(filepath.Join(t.TempDir(), "slot"))
	r = &layout.Report{}
	_, err = conduit.Seed(s, layout.Context{Reporter: r})
	if err == nil || !strings.Contains(err.Error(), "slot panic") || s.calls != 1 || r.Len() != 1 || r.Entries()[0].Err == nil {
		t.Fatalf("slot panic %v %v", err, r.Entries())
	}
	b := &bareSeed{}
	if _, err := conduit.Seed(b, layout.Context{}); err != nil || b.calls != 1 {
		t.Fatalf("bare %v %d", err, b.calls)
	}
}

func TestResetTwoPassMembershipAndEmptyDisk(t *testing.T) {
	root := t.TempDir()
	disk := filepath.Join(root, "keep")
	if err := os.WriteFile(disk, []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	child := &cacheDefault{}
	child.ComposePath(disk)
	if _, err := child.Load(layout.DefaultContext()); err != nil {
		t.Fatal(err)
	}
	parent := &seededSlot{child: child}
	parent.ComposePath(root)
	if err := parent.Put("child", child); err != nil {
		t.Fatal(err)
	}
	if _, err := conduit.Reset(parent, layout.Context{}); err != nil {
		t.Fatal(err)
	}
	got, ok := parent.Get("child")
	if !ok || got != child || child.MustGet() != 77 || child.calls != 0 || child.DiskState() != layout.DiskPresent || parent.calls != 1 {
		t.Fatalf("reset: %#v %v value %d calls %d disk %v", got, ok, child.MustGet(), child.calls, child.DiskState())
	}
	if _, err := conduit.Empty(parent, layout.Context{}); err != nil || !parent.IsEmpty() {
		t.Fatalf("empty: %v", err)
	}
	if _, err := os.Stat(disk); err != nil || child.MustGet() != 77 {
		t.Fatalf("disk or retained child: %v", err)
	}
}

type cacheNested struct {
	Children layout.FileSlot[cacheDefault] `conduit:"file-slot" path:"children"`
}

func TestNestedClearAndLinkDiskKnowledge(t *testing.T) {
	var outer layout.Slot[cacheNested]
	nested := &cacheNested{}
	child := &cacheDefault{}
	child.Set(9)
	if err := nested.Children.Put("child", child); err != nil {
		t.Fatal(err)
	}
	if err := outer.Put("nested", nested); err != nil {
		t.Fatal(err)
	}
	if _, err := conduit.Clear(&outer, layout.Context{}); err != nil {
		t.Fatal(err)
	}
	if got, ok := nested.Children.Get("child"); !ok || got != child || child.HasContent() {
		t.Fatal("clear changed membership or retained content")
	}
	if _, err := conduit.Seed(&outer, layout.Context{}); err != nil || child.MustGet() != 42 {
		t.Fatalf("nested seed: %v", err)
	}
	if _, err := conduit.Empty(&outer, layout.Context{}); err != nil || !outer.IsEmpty() || nested.Children.IsEmpty() {
		t.Fatalf("parent empty reachability: %v", err)
	}
	root := t.TempDir()
	path := filepath.Join(root, "link")
	if err := os.Symlink("missing", path); err != nil {
		t.Fatal(err)
	}
	l := &cacheLink{}
	l.ComposePath(path)
	if _, err := l.Load(layout.DefaultContext()); err != nil {
		t.Fatal(err)
	}
	if _, err := conduit.Clear(l, layout.Context{}); err != nil || l.HasTarget() || l.DiskState() != layout.DiskPresent {
		t.Fatalf("link clear %v disk %v", err, l.DiskState())
	}
}

func TestResetFailureLeavesClearedContent(t *testing.T) {
	child := &cacheDefault{}
	child.Set(5)
	s := &seededSlot{child: child, fail: true}
	if err := s.Put("child", child); err != nil {
		t.Fatal(err)
	}
	completion, err := conduit.Reset(s, layout.Context{})
	if completion != layout.CompletionIncomplete || !errors.Is(err, opFailure) || child.HasContent() || s.IsEmpty() {
		t.Fatalf("reset failure %v %v", completion, err)
	}
}

type clearingCollection struct {
	layout.FileSlot[cacheDefault]
	child               *cacheDefault
	content             bool
	clears, seeds       int
	panicClear          bool
	seedSawChildContent bool
}

func initClearingCollection(c *clearingCollection, path string, child *cacheDefault, content, panicClear bool) {
	c.FileSlot = layout.NewFileSlot[cacheDefault](layout.NewDir(path))
	c.child = child
	c.content = content
	c.panicClear = panicClear
	if err := c.Put("child", child); err != nil {
		panic(err)
	}
}

func (c *clearingCollection) ClearContents() {
	c.clears++
	if c.panicClear {
		panic("collection clear panic")
	}
	c.content = false
}
func (c *clearingCollection) Seed(layout.Context) error {
	c.seeds++
	c.seedSawChildContent = c.child.HasContent()
	c.content = true
	c.child.Set(77)
	return nil
}

type overlappingClearingCollection struct {
	layout.File
	clearingCollection
}

func (c *overlappingClearingCollection) Path() string { return c.clearingCollection.Path() }

func TestCollectionClearAndResetDelivery(t *testing.T) {
	for _, overlap := range []bool{false, true} {
		name := "bare"
		if overlap {
			name = "overlap"
		}
		t.Run(name, func(t *testing.T) {
			child := &cacheDefault{}
			child.ComposePath(filepath.Join(t.TempDir(), "child"))
			child.Set(1)
			parentPath := filepath.Join(t.TempDir(), "parent")
			if overlap {
				wrapped := &overlappingClearingCollection{}
				initClearingCollection(&wrapped.clearingCollection, parentPath, child, true, false)
				verifyCollectionClearReset(t, wrapped, &wrapped.clearingCollection)
				return
			}
			base := &clearingCollection{}
			initClearingCollection(base, parentPath, child, true, false)
			verifyCollectionClearReset(t, base, base)
		})
	}
}

func verifyCollectionClearReset(t *testing.T, subject any, c *clearingCollection) {
	t.Helper()
	report := &layout.Report{}
	if _, err := conduit.Clear(subject, layout.Context{Reporter: report}); err != nil {
		t.Fatal(err)
	}
	if c.clears != 1 || c.content || c.child.HasContent() || report.Len() != 2 {
		t.Fatalf("clear calls=%d content=%v child=%v entries=%v", c.clears, c.content, c.child.HasContent(), report.Entries())
	}
	c.content = true
	c.child.Set(3)
	report = &layout.Report{}
	if _, err := conduit.Reset(subject, layout.Context{Reporter: report}); err != nil {
		t.Fatal(err)
	}
	if c.clears != 2 || c.seeds != 1 || !c.content || c.seedSawChildContent || c.child.MustGet() != 77 || report.Len() != 3 {
		t.Fatalf("reset clears=%d seeds=%d content=%v child-seen=%v entries=%v", c.clears, c.seeds, c.content, c.seedSawChildContent, report.Entries())
	}
	for _, entry := range report.Entries() {
		if entry.Op != layout.OpReset {
			t.Fatalf("wrong report operation: %v", entry)
		}
	}
}

func TestCollectionClearPanicReportsOnce(t *testing.T) {
	for _, overlap := range []bool{false, true} {
		child := &cacheDefault{}
		child.Set(1)
		var subject any
		if overlap {
			wrapped := &overlappingClearingCollection{}
			initClearingCollection(&wrapped.clearingCollection, "parent", child, false, true)
			subject = wrapped
		} else {
			c := &clearingCollection{}
			initClearingCollection(c, "parent", child, false, true)
			subject = c
		}
		for _, reset := range []bool{false, true} {
			report := &layout.Report{}
			ctx := layout.Context{Reporter: report}
			op := layout.OpClear
			var completion layout.Completion
			var err error
			if reset {
				op = layout.OpReset
				completion, err = conduit.Reset(subject, ctx)
			} else {
				completion, err = conduit.Clear(subject, ctx)
			}
			if completion != layout.CompletionIncomplete || err == nil || !strings.Contains(err.Error(), "collection clear panic") || report.Len() != 1 || report.Entries()[0].Result != layout.EffectFailed || report.Entries()[0].Op != op || !child.HasContent() {
				t.Fatalf("overlap=%v reset=%v completion=%v err=%v entries=%v", overlap, reset, completion, err, report.Entries())
			}
		}
	}
}
