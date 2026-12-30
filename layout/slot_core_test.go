package layout

import (
	"errors"
	"iter"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/composition/binding"
	"github.com/qlustra/conduit/policy"
)

func TestSlotMemberConstructionFailureRacingSuccess(t *testing.T) {
	var slot Slot[File]
	started := make(chan struct{})
	release := make(chan struct{})
	want := errors.New("construction failed")
	composer := func(_ string, _ string, target any) error {
		close(started)
		<-release
		return want
	}
	binding.Bind(&slot, binding.Binding{Path: t.TempDir(), Base: t.TempDir(), MemberComposer: composer})
	type result struct {
		item *File
		err  error
	}
	done := make(chan result, 1)
	go func() { item, err := slot.At("x"); done <- result{item, err} }()
	<-started
	inserted := new(File)
	if err := slot.Put("x", inserted); err != nil {
		t.Fatal(err)
	}
	close(release)
	got := <-done
	if got.item != nil || !errors.Is(got.err, want) {
		t.Fatalf("got %p, %v", got.item, got.err)
	}
	if item, err := slot.At("x"); err != nil || item != inserted {
		t.Fatalf("cached item %p, %v", item, err)
	}
}

func TestSlotComposerResetOnComposePath(t *testing.T) {
	var slot Slot[File]
	called := false
	binding.Bind(&slot, binding.Binding{Path: t.TempDir(), Base: t.TempDir(), MemberComposer: func(_, _ string, _ any) error { called = true; return nil }})
	slot.ComposePath(t.TempDir())
	if _, err := slot.At("x"); err == nil {
		t.Fatal("unconfigured slot accepted cold construction")
	}
	if called {
		t.Fatal("raw rebind retained old composer")
	}
}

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

func TestUnaccountedEnumerationKindsAndMembership(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "dir"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	dirs := NewSlot[struct{}](NewDir(root))
	files := NewFileSlot[struct{}](NewDir(root))
	links := NewLinkSlot[Link](NewDir(root))
	for _, tc := range []struct {
		name      string
		enumerate func(Context) ([]string, error)
		want      []string
	}{
		{"directories", dirs.Unaccounted, []string{"dir"}},
		{"files", files.Unaccounted, []string{"file"}},
		{"links", links.Unaccounted, []string{"link"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.enumerate(DefaultContext())
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %v, %v; want %v", got, err, tc.want)
			}
		})
	}
	if dirs.Len() != 0 || files.Len() != 0 || links.Len() != 0 {
		t.Fatal("enumeration changed membership")
	}
	if err := dirs.Put("dir", &struct{}{}); err != nil {
		t.Fatal(err)
	}
	got, err := dirs.Unaccounted(DefaultContext())
	if err != nil || len(got) != 0 {
		t.Fatalf("cached entry: %v, %v", got, err)
	}
}

func TestUnaccountedUnreadableRootIsNotMissing(t *testing.T) {
	root := t.TempDir()
	if err := os.Chmod(root, 0); err != nil {
		t.Skipf("chmod unavailable: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0700) })
	if _, err := os.ReadDir(root); err == nil {
		t.Skip("directory permissions are not enforced for this process")
	} else if !errors.Is(err, os.ErrPermission) {
		t.Fatalf("unexpected probe error: %v", err)
	}
	slot := NewSlot[struct{}](NewDir(root))
	if _, err := slot.Unaccounted(DefaultContext()); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("unreadable directory: %v", err)
	}
}

func TestUnaccountedMissingAndWrongKindRoot(t *testing.T) {
	root := t.TempDir()
	missing := NewSlot[struct{}](NewDir(filepath.Join(root, "missing")))
	if got, err := missing.Unaccounted(DefaultContext()); err != nil || len(got) != 0 {
		t.Fatalf("%v, %v", got, err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	wrong := NewSlot[struct{}](NewDir(file))
	if _, err := wrong.Unaccounted(DefaultContext()); err == nil {
		t.Fatal("wrong-kind root accepted")
	}
}

type refreshTestCollection interface {
	RefreshMembers(Context) (RefreshMembersResult, error)
	MemberEvidence(string) (MemberEvidence, bool)
	Remove(string)
	Empty()
	Len() int
}

type refreshChild struct {
	Nested FileSlot[File] `conduit:"file-slot" path:"nested"`
}

func TestRefreshCollectionKindsAndEvidence(t *testing.T) {
	for _, kind := range []string{"directory", "file", "link"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			var slot refreshTestCollection
			var put func(string) any
			var get func(string) any
			switch kind {
			case "directory":
				s := &Slot[refreshChild]{}
				composeTest(t, root, s)
				slot = s
				put = func(name string) any {
					p := &refreshChild{}
					if err := s.Put(name, p); err != nil {
						t.Fatal(err)
					}
					return p
				}
				get = func(name string) any { p, _ := s.Get(name); return p }
				if err := os.Mkdir(filepath.Join(root, "new"), 0700); err != nil {
					t.Fatal(err)
				}
			case "file":
				s := &FileSlot[File]{}
				composeTest(t, root, s)
				slot = s
				put = func(name string) any {
					p := &File{}
					if err := s.Put(name, p); err != nil {
						t.Fatal(err)
					}
					return p
				}
				get = func(name string) any { p, _ := s.Get(name); return p }
				if err := os.WriteFile(filepath.Join(root, "new"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			case "link":
				s := &LinkSlot[Link]{}
				composeTest(t, root, s)
				slot = s
				put = func(name string) any {
					p := &Link{}
					if err := s.Put(name, p); err != nil {
						t.Fatal(err)
					}
					return p
				}
				get = func(name string) any { p, _ := s.Get(name); return p }
				if err := os.Symlink("absent", filepath.Join(root, "new")); err != nil {
					t.Fatal(err)
				}
			}
			old := put("missing")
			put("wrong")
			// A directory is wrong for file/link; a regular file is wrong for directory.
			if kind == "directory" {
				if err := os.WriteFile(filepath.Join(root, "wrong"), nil, 0600); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Mkdir(filepath.Join(root, "wrong"), 0700); err != nil {
				t.Fatal(err)
			}
			result, err := slot.RefreshMembers(DefaultContext())
			if err != nil || !result.Enumerated || len(result.Members) != 3 {
				t.Fatalf("result %#v error %v", result, err)
			}
			if get("missing") != old {
				t.Fatal("cached pointer replaced")
			}
			missing, ok := slot.MemberEvidence("missing")
			if !ok || missing.State != DiskMissing {
				t.Fatalf("missing evidence %#v %v", missing, ok)
			}
			wrong, ok := slot.MemberEvidence("wrong")
			if !ok || wrong.State != DiskPresent || (kind == "directory") == wrong.Mode.IsDir() {
				t.Fatalf("wrong-kind evidence %#v %v", wrong, ok)
			}
			present, ok := slot.MemberEvidence("new")
			if !ok || present.State != DiskPresent {
				t.Fatalf("adopted evidence %#v %v", present, ok)
			}
			if kind == "directory" {
				child := get("new").(*refreshChild)
				if child.Nested.Path() != filepath.Join(root, "new", "nested") {
					t.Fatalf("nested path %s", child.Nested.Path())
				}
				if _, err := child.Nested.At("file"); err != nil {
					t.Fatalf("nested composer: %v", err)
				}
			}
			put("missing")
			if e, ok := slot.MemberEvidence("missing"); !ok || e.State != DiskUnknown {
				t.Fatalf("Put did not reset evidence: %#v %v", e, ok)
			}
			ctx := DefaultContext()
			ctx.RefreshStalePolicy = policy.RefreshStalePrune
			result, err = slot.RefreshMembers(ctx)
			if err != nil || slot.Len() != 1 {
				t.Fatalf("prune %#v %v len %d", result, err, slot.Len())
			}
			if _, ok := slot.MemberEvidence("wrong"); ok {
				t.Fatal("pruned evidence retained")
			}
			if _, err := os.Lstat(filepath.Join(root, "wrong")); err != nil {
				t.Fatalf("prune touched disk: %v", err)
			}
			slot.Remove("new")
			if _, ok := slot.MemberEvidence("new"); ok {
				t.Fatal("removed evidence retained")
			}
		})
	}
}

func TestRefreshCollectionMissingRootAndFailurePreserveEvidence(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "root")
	s := NewSlot[struct{}](NewDir(root))
	item := &struct{}{}
	if err := s.Put("cached", item); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RefreshMembers(DefaultContext()); err != nil {
		t.Fatal(err)
	}
	before, _ := s.MemberEvidence("cached")
	if before.State != DiskMissing {
		t.Fatalf("missing root: %#v", before)
	}
	if err := os.WriteFile(root, nil, 0600); err != nil {
		t.Fatal(err)
	}
	ctx := DefaultContext()
	ctx.RefreshStalePolicy = policy.RefreshStalePrune
	result, err := s.RefreshMembers(ctx)
	if err == nil || result.Enumerated {
		t.Fatalf("wrong root: %#v %v", result, err)
	}
	after, ok := s.MemberEvidence("cached")
	if !ok || after != before {
		t.Fatalf("lost evidence: %#v %v", after, ok)
	}
	if got, _ := s.Get("cached"); got != item {
		t.Fatal("failed enumeration changed membership")
	}
	s.Empty()
	if _, ok := s.MemberEvidence("cached"); ok {
		t.Fatal("Empty retained evidence")
	}
}

func TestRefreshCollectionPartialAdoptionAndRetry(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", `z\bad`} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := &FileSlot[File]{}
	composeTest(t, root, s)
	result, err := s.RefreshMembers(DefaultContext())
	if err == nil || !result.Enumerated || len(result.Members) != 2 || result.Members[0].Action != RefreshMemberAdopted || result.Members[1].Action != RefreshMemberFailed || result.Members[1].Err == nil {
		t.Fatalf("partial %#v %v", result, err)
	}
	first, ok := s.Get("a")
	if !ok || s.Len() != 1 {
		t.Fatal("partial adoption not retained")
	}
	if err := os.Remove(filepath.Join(root, `z\bad`)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RefreshMembers(DefaultContext()); err != nil {
		t.Fatal(err)
	}
	again, _ := s.Get("a")
	if again != first {
		t.Fatal("retry replaced member")
	}
}

func TestRefreshCollectionCompositionFailureKeepsEarlierInsertion(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := &FileSlot[File]{}
	composeTest(t, root, s)
	composer := binding.Composer(s.compositionAnchor)
	sentinel := errors.New("composition failed")
	binding.Bind(s, binding.Binding{
		Path: root,
		Base: root,
		Root: true,
		MemberComposer: func(path, base string, target any) error {
			if filepath.Base(path) == "b" {
				return sentinel
			}
			return composer(path, base, target)
		},
	})
	result, err := s.RefreshMembers(DefaultContext())
	if !errors.Is(err, sentinel) || len(result.Members) != 2 || !errors.Is(result.Members[1].Err, sentinel) {
		t.Fatalf("result %#v error %v", result, err)
	}
	if _, ok := s.Get("a"); !ok || s.Len() != 1 {
		t.Fatal("earlier insertion was not retained")
	}
	if _, ok := s.Get("b"); ok {
		t.Fatal("failed construction was cached")
	}
}

func TestRefreshCollectionCompositionPanicRetainsOutcomes(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := &FileSlot[File]{}
	composeTest(t, root, s)
	composer := binding.Composer(s.compositionAnchor)
	sentinel := errors.New("panic during compose")
	binding.Bind(s, binding.Binding{
		Path: root,
		Base: root,
		Root: true,
		MemberComposer: func(path, base string, target any) error {
			if filepath.Base(path) == "b" {
				panic(sentinel)
			}
			return composer(path, base, target)
		},
	})
	result, err := s.RefreshMembers(DefaultContext())
	if !errors.Is(err, sentinel) || len(result.Members) != 2 || result.Members[0].Action != RefreshMemberAdopted || !errors.Is(result.Members[1].Err, sentinel) {
		t.Fatalf("result %#v error %v", result, err)
	}
}

func TestRefreshCollectionUnreadableRoot(t *testing.T) {
	root := t.TempDir()
	s := NewSlot[struct{}](NewDir(root))
	if err := s.Put("x", &struct{}{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RefreshMembers(DefaultContext()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0700) })
	if _, err := os.ReadDir(root); err == nil {
		t.Skip("permissions not enforced")
	}
	ctx := DefaultContext()
	ctx.RefreshStalePolicy = policy.RefreshStalePrune
	result, err := s.RefreshMembers(ctx)
	if !errors.Is(err, os.ErrPermission) || result.Enumerated || s.Len() != 1 {
		t.Fatalf("%#v %v", result, err)
	}
	if e, ok := s.MemberEvidence("x"); !ok || e.State != DiskMissing {
		t.Fatalf("evidence %#v %v", e, ok)
	}
}

func TestRefreshMarkAndPrunePreserveDirtyLinkAndCachedTraversal(t *testing.T) {
	root := t.TempDir()
	s := &LinkSlot[Link]{}
	composeTest(t, root, s)
	link, err := s.At("missing")
	if err != nil {
		t.Fatal(err)
	}
	link.SetTarget("unsaved")
	before := link.Observation()
	baseline := link.Baseline()
	if _, err := s.RefreshMembers(DefaultContext()); err != nil {
		t.Fatal(err)
	}
	visited := false
	if err := carrier.WalkMembers(s, func(name string, value any) error {
		visited = name == "missing" && value == link
		return nil
	}); err != nil || !visited {
		t.Fatalf("cached traversal: visited=%v err=%v", visited, err)
	}
	if target, ok := link.Target(); !ok || target != "unsaved" || link.Observation() != before {
		t.Fatal("mark changed content or observation")
	}
	if after := link.Baseline(); after != baseline {
		t.Fatal("mark changed baseline")
	}
	ctx := DefaultContext()
	ctx.RefreshStalePolicy = policy.RefreshStalePrune
	if _, err := s.RefreshMembers(ctx); err != nil {
		t.Fatal(err)
	}
	if s.Len() != 0 || link.MustTarget() != "unsaved" {
		t.Fatal("prune did not preserve detached dirty object")
	}
}

func TestRefreshEvidenceResetOnDeleteAndRebind(t *testing.T) {
	root := t.TempDir()
	s := &FileSlot[File]{}
	composeTest(t, root, s)
	if err := os.WriteFile(filepath.Join(root, "file"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RefreshMembers(DefaultContext()); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("file", DefaultContext()); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.MemberEvidence("file"); ok {
		t.Fatal("Delete retained evidence")
	}
	if err := s.Put("x", &File{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RefreshMembers(DefaultContext()); err != nil {
		t.Fatal(err)
	}
	s.ComposePath(root)
	if _, ok := s.MemberEvidence("x"); ok || s.Len() != 0 {
		t.Fatal("rebind retained membership evidence")
	}
}

func TestSlotPutRejectsInvalidMemberNames(t *testing.T) {
	var slot Slot[File]
	composeTest(t, t.TempDir(), &slot)
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "/abs", "bad\x00name"} {
		if err := slot.Put(bad, &File{}); err == nil {
			t.Errorf("Put(%q) succeeded, want error", bad)
		}
	}
	if slot.Len() != 0 {
		t.Fatalf("slot.Len() = %d, want 0 after rejected puts", slot.Len())
	}
}
