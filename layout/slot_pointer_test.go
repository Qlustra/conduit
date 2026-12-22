package layout

import (
	"iter"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qlustra/conduit/internal/carrier"
)

func testSlotPointers[T any](t *testing.T, slot interface {
	Put(string, *T) error
	Get(string) (*T, bool)
	Len() int
	At(string) (*T, error)
	All() iter.Seq2[string, *T]
	carrier.Collection
}, item *T, entries func()) {
	t.Helper()
	if got, ok := slot.Get("missing"); ok || got != nil {
		t.Fatalf("missing lookup = %v, %v", got, ok)
	}
	if err := slot.Put("existing", item); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"existing", "new"} {
		if err := slot.Put(key, nil); err == nil || !strings.Contains(err.Error(), "nil") || !strings.Contains(err.Error(), key) {
			t.Fatalf("Put(%q, nil) = %v", key, err)
		}
		if got, ok := slot.Get("existing"); !ok || got != item || slot.Len() != 1 {
			t.Fatalf("membership changed after nil insertion: %v, %v, len %d", got, ok, slot.Len())
		}
		if got, ok := slot.Get("new"); ok || got != nil {
			t.Fatalf("nil item inserted: %v, %v", got, ok)
		}
	}
	entries()
	count := 0
	for key, got := range slot.All() {
		if key != "existing" || got != item || got == nil {
			t.Fatalf("All() = %q, %p; want existing, %p", key, got, item)
		}
		count++
	}
	if count != 1 {
		t.Fatalf("All() visited %d members", count)
	}
	count = 0
	if err := carrier.WalkMembers(slot, func(key string, got any) error {
		if key != "existing" || got != item {
			t.Fatalf("visit = %q, %v; want existing, %p", key, got, item)
		}
		count++
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("visitor visited %d members", count)
	}
	first, err := slot.At("composed")
	if err != nil || first == nil {
		t.Fatalf("At() = %p, %v", first, err)
	}
	second, err := slot.At("composed")
	if err != nil || second != first {
		t.Fatalf("repeat At() = %p, %v; want %p", second, err, first)
	}
}

func TestNestedSlotsComposeThroughMemberPointer(t *testing.T) {
	type member struct {
		Children Slot[File] `conduit:"dir-slot" path:"children"`
	}
	var outer Slot[member]
	composeTest(t, t.TempDir(), &outer)
	parent, err := outer.At("parent")
	if err != nil {
		t.Fatal(err)
	}
	child, err := parent.Children.At("child")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := child.Path(), filepath.Join(outer.Path(), "parent", "children", "child"); got != want {
		t.Fatalf("child path = %q, want %q", got, want)
	}
	if cached, ok := outer.Get("parent"); !ok || cached != parent {
		t.Fatal("outer member identity changed")
	}
	if cached, ok := parent.Children.Get("child"); !ok || cached != child {
		t.Fatal("nested member identity changed")
	}
}

func TestSlotPointerMembership(t *testing.T) {
	t.Run("directory", func(t *testing.T) {
		var slot Slot[struct{ Value int }]
		composeTest(t, t.TempDir(), &slot)
		item := &struct{ Value int }{Value: 1}
		testSlotPointers(t, &slot, item, func() {
			entries := slot.Entries()
			if len(entries) != 1 || entries[0].Name != "existing" || entries[0].Item != item || entries[0].Item == nil {
				t.Fatalf("Entries() = %v", entries)
			}
		})
	})
	t.Run("file", func(t *testing.T) {
		var slot FileSlot[File]
		composeTest(t, t.TempDir(), &slot)
		item := &File{}
		testSlotPointers(t, &slot, item, func() {
			entries := slot.Entries()
			if len(entries) != 1 || entries[0].Name != "existing" || entries[0].Item != item || entries[0].Item == nil {
				t.Fatalf("Entries() = %v", entries)
			}
		})
	})
	t.Run("link", func(t *testing.T) {
		var slot LinkSlot[Link]
		composeTest(t, t.TempDir(), &slot)
		item := &Link{}
		testSlotPointers(t, &slot, item, func() {
			entries := slot.Entries()
			if len(entries) != 1 || entries[0].Name != "existing" || entries[0].Item != item || entries[0].Item == nil {
				t.Fatalf("Entries() = %v", entries)
			}
		})
	})
}
