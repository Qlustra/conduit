package layout

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type refreshTestCollection interface {
	ConduitRefreshMembers(Context) (RefreshMembersResult, error)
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
			result, err := slot.ConduitRefreshMembers(DefaultContext)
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
			ctx := DefaultContext
			ctx.RefreshStalePolicy = RefreshStalePrune
			result, err = slot.ConduitRefreshMembers(ctx)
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
	if _, err := s.ConduitRefreshMembers(DefaultContext); err != nil {
		t.Fatal(err)
	}
	before, _ := s.MemberEvidence("cached")
	if before.State != DiskMissing {
		t.Fatalf("missing root: %#v", before)
	}
	if err := os.WriteFile(root, nil, 0600); err != nil {
		t.Fatal(err)
	}
	ctx := DefaultContext
	ctx.RefreshStalePolicy = RefreshStalePrune
	result, err := s.ConduitRefreshMembers(ctx)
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
	result, err := s.ConduitRefreshMembers(DefaultContext)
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
	if _, err := s.ConduitRefreshMembers(DefaultContext); err != nil {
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
	composer := s.composer
	sentinel := errors.New("composition failed")
	s.composer = func(path, base string, target any) error {
		if filepath.Base(path) == "b" {
			return sentinel
		}
		return composer(path, base, target)
	}
	result, err := s.ConduitRefreshMembers(DefaultContext)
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
	composer := s.composer
	sentinel := errors.New("panic during compose")
	s.composer = func(path, base string, target any) error {
		if filepath.Base(path) == "b" {
			panic(sentinel)
		}
		return composer(path, base, target)
	}
	result, err := s.ConduitRefreshMembers(DefaultContext)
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
	if _, err := s.ConduitRefreshMembers(DefaultContext); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0700) })
	if _, err := os.ReadDir(root); err == nil {
		t.Skip("permissions not enforced")
	}
	ctx := DefaultContext
	ctx.RefreshStalePolicy = RefreshStalePrune
	result, err := s.ConduitRefreshMembers(ctx)
	if !errors.Is(err, os.ErrPermission) || result.Enumerated || s.Len() != 1 {
		t.Fatalf("%#v %v", result, err)
	}
	if e, ok := s.MemberEvidence("x"); !ok || e.State != DiskMissing {
		t.Fatalf("evidence %#v %v", e, ok)
	}
}

func TestRefreshEntryKindsDiscardsPartialAcquisition(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "b")); err != nil {
		t.Fatal(err)
	}
	facts, err := refreshEntryKinds(root, entries)
	if !errors.Is(err, os.ErrNotExist) || facts != nil {
		t.Fatalf("partial facts %#v error %v", facts, err)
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
	if _, err := s.ConduitRefreshMembers(DefaultContext); err != nil {
		t.Fatal(err)
	}
	visited := false
	if err := s.ConduitCachedMembers(func(name string, value any) error {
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
	ctx := DefaultContext
	ctx.RefreshStalePolicy = RefreshStalePrune
	if _, err := s.ConduitRefreshMembers(ctx); err != nil {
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
	if _, err := s.ConduitRefreshMembers(DefaultContext); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("file", DefaultContext); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.MemberEvidence("file"); ok {
		t.Fatal("Delete retained evidence")
	}
	if err := s.Put("x", &File{}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConduitRefreshMembers(DefaultContext); err != nil {
		t.Fatal(err)
	}
	s.ComposePath(root)
	if _, ok := s.MemberEvidence("x"); ok || s.Len() != 0 {
		t.Fatal("rebind retained membership evidence")
	}
}
