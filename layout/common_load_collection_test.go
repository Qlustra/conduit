package layout

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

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
		{"directories", dirs.ConduitUnaccounted, []string{"dir"}},
		{"files", files.ConduitUnaccounted, []string{"file"}},
		{"links", links.ConduitUnaccounted, []string{"link"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.enumerate(DefaultContext)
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
	got, err := dirs.ConduitUnaccounted(DefaultContext)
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
	if _, err := slot.ConduitUnaccounted(DefaultContext); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("unreadable directory: %v", err)
	}
}

func TestUnaccountedMissingAndWrongKindRoot(t *testing.T) {
	root := t.TempDir()
	missing := NewSlot[struct{}](NewDir(filepath.Join(root, "missing")))
	if got, err := missing.ConduitUnaccounted(DefaultContext); err != nil || len(got) != 0 {
		t.Fatalf("%v, %v", got, err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	wrong := NewSlot[struct{}](NewDir(file))
	if _, err := wrong.ConduitUnaccounted(DefaultContext); err == nil {
		t.Fatal("wrong-kind root accepted")
	}
}
