package conduit_test

import (
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/layout"
)

func checkUnconfigured[T any](t *testing.T, slot interface {
	At(string) (*T, error)
	Put(string, *T) error
	Len() int
}, item *T) {
	t.Helper()
	if got, err := slot.At("cold"); got != nil || err == nil || !strings.Contains(err.Error(), "ComposeLayout") || slot.Len() != 0 {
		t.Fatalf("unconfigured cold At: %v, %v, len %d", got, err, slot.Len())
	}
	if err := slot.Put("cached", item); err != nil {
		t.Fatal(err)
	}
	if got, err := slot.At("cached"); err != nil || got != item {
		t.Fatalf("cached At: %v, %v", got, err)
	}
}

func TestUnconfiguredSlotConstruction(t *testing.T) {
	dirs := layout.NewSlot[layout.File](layout.NewDir(t.TempDir()))
	files := layout.NewFileSlot[layout.File](layout.NewDir(t.TempDir()))
	links := layout.NewLinkSlot[layout.Link](layout.NewDir(t.TempDir()))
	checkUnconfigured(t, &dirs, new(layout.File))
	checkUnconfigured(t, &files, new(layout.File))
	checkUnconfigured(t, &links, new(layout.Link))
}

func TestMemberCompositionStandaloneSlots(t *testing.T) {
	root := t.TempDir()
	var dirs layout.Slot[layout.File]
	var files layout.FileSlot[layout.File]
	var links layout.LinkSlot[layout.FileLink]
	for _, target := range []any{&dirs, &files, &links} {
		if err := conduit.ComposeLayout(root, target); err != nil {
			t.Fatal(err)
		}
	}
	d, err := dirs.At("d")
	if err != nil {
		t.Fatal(err)
	}
	f, err := files.At("f")
	if err != nil {
		t.Fatal(err)
	}
	l, err := links.At("l")
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range []interface {
		Path() string
		ComposedBaseDir() (layout.Dir, bool)
		DeclaredPath() (string, bool)
	}{d, f, l} {
		if filepath.Dir(node.Path()) != root {
			t.Fatalf("path %q", node.Path())
		}
		if base, ok := node.ComposedBaseDir(); !ok || base.Path() != root {
			t.Fatalf("base %q %v", base.Path(), ok)
		}
		if _, ok := node.DeclaredPath(); ok {
			t.Fatal("direct root has a declared path")
		}
	}
	if again, _ := dirs.At("d"); again != d {
		t.Fatal("directory identity")
	}
	if again, _ := files.At("f"); again != f {
		t.Fatal("file identity")
	}
	if again, _ := links.At("l"); again != l {
		t.Fatal("link identity")
	}
	if err := files.Put("f", nil); err == nil {
		t.Fatal("nil Put succeeded")
	}
	if again, _ := files.At("f"); again != f {
		t.Fatal("nil Put replaced member")
	}
	if err := conduit.ComposeLayout(filepath.Join(root, "new"), &files); err != nil {
		t.Fatal(err)
	}
	if again, err := files.At("f"); err != nil || again == f || again.Path() != filepath.Join(root, "new", "f") {
		t.Fatalf("rebind: %v %v", again, err)
	}
}

func TestMemberCompositionNestedAndContainment(t *testing.T) {
	type leaf struct {
		File layout.File `conduit:"file" path:"../../../shared"`
	}
	type member struct {
		Nested layout.Slot[leaf] `conduit:"dir-slot" path:"nested"`
	}
	var top struct {
		Slots layout.Slot[member] `conduit:"dir-slot" path:"members"`
	}
	root := t.TempDir()
	if err := conduit.ComposeLayout(root, &top); err != nil {
		t.Fatal(err)
	}
	outer, err := top.Slots.At("one")
	if err != nil {
		t.Fatal(err)
	}
	inner, err := outer.Nested.At("two")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := inner.File.Path(), filepath.Join(root, "members", "shared"); got != want {
		t.Fatalf("path %q want %q", got, want)
	}
	if base, ok := inner.File.ComposedBaseDir(); !ok || base.Path() != root {
		t.Fatalf("base %q %v", base.Path(), ok)
	}
	if declared, ok := inner.File.DeclaredPath(); !ok || declared != "../../../shared" {
		t.Fatalf("declared %q %v", declared, ok)
	}
	type bad struct {
		File layout.File `conduit:"file" path:"../../../escape"`
	}
	var slot layout.Slot[bad]
	if err := conduit.ComposeLayout(root, &slot); err != nil {
		t.Fatal(err)
	}
	if item, err := slot.At("x"); err == nil || item != nil || slot.Len() != 0 {
		t.Fatalf("failed member cached: %v %v", item, err)
	}
}

func TestFileSlotLayoutMemberAndDirectNestedSlot(t *testing.T) {
	type document struct {
		File layout.File `conduit:"file" path:"content"`
	}
	root := t.TempDir()
	var files layout.FileSlot[document]
	if err := conduit.ComposeLayout(root, &files); err != nil {
		t.Fatal(err)
	}
	doc, err := files.At("one")
	if err != nil {
		t.Fatal(err)
	}
	if doc.File.Path() != filepath.Join(root, "one", "content") {
		t.Fatal(doc.File.Path())
	}
	var outer layout.Slot[layout.Slot[layout.File]]
	if err := conduit.ComposeLayout(root, &outer); err != nil {
		t.Fatal(err)
	}
	inner, err := outer.At("one")
	if err != nil {
		t.Fatal(err)
	}
	file, err := inner.At("two")
	if err != nil {
		t.Fatal(err)
	}
	if file.Path() != filepath.Join(root, "one", "two") {
		t.Fatal(file.Path())
	}
}

func TestMemberCompositionConcurrentIdentity(t *testing.T) {
	var slot layout.Slot[layout.File]
	if err := conduit.ComposeLayout(t.TempDir(), &slot); err != nil {
		t.Fatal(err)
	}
	const n = 64
	items := make([]*layout.File, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() { items[i], errs[i] = slot.At("same") })
	}
	wg.Wait()
	for i := range n {
		if errs[i] != nil || items[i] == nil || items[i] != items[0] {
			t.Fatalf("item %d: %p %v", i, items[i], errs[i])
		}
	}
}
