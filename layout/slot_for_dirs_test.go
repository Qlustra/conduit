package layout

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSlotAtCachesComposedItems(t *testing.T) {
	type item struct {
		Config testMapFile `conduit:"format" path:"config.json"`
	}

	var slot Slot[item]
	composeTest(t, filepath.Join(t.TempDir(), "services"), &slot)

	first, err := slot.At("api")
	if err != nil {
		t.Fatalf("At() error = %v", err)
	}
	second, err := slot.At("api")
	if err != nil {
		t.Fatalf("At() error = %v", err)
	}

	if first != second {
		t.Fatalf("At() returned different cached items for the same key")
	}
	if got := first.Config.Path(); got != filepath.Join(slot.Path(), "api", "config.json") {
		t.Fatalf("Config.Path() = %q", got)
	}
	if keys := slot.Keys(); len(keys) != 1 || keys[0] != "api" {
		t.Fatalf("Keys() = %v, want [api]", keys)
	}
}

func TestSlotDeleteRemovesDiskAndCache(t *testing.T) {
	type item struct {
		Config testMapFile `conduit:"format" path:"config.json"`
	}

	var slot Slot[item]
	composeTest(t, filepath.Join(t.TempDir(), "services"), &slot)

	added, err := slot.At("api")
	if err != nil {
		t.Fatalf("At() error = %v", err)
	}
	if err := added.Config.Ensure(DefaultContext); err != nil {
		t.Fatalf("Config.Ensure() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(slot.Path(), "api")); err != nil {
		t.Fatalf("os.Stat(item root) error = %v", err)
	}
	if _, err := os.Stat(added.Config.Path()); err != nil {
		t.Fatalf("os.Stat(config file) error = %v", err)
	}

	if err := slot.Delete("api", DefaultContext); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(slot.Path(), "api")); !os.IsNotExist(err) {
		t.Fatalf("os.Stat(item root) error = %v, want not-exist", err)
	}
	if _, ok := slot.Get("api"); ok {
		t.Fatalf("Get(\"api\") ok = true after Delete(), want false")
	}
	if _, err := os.Stat(added.Config.Path()); !os.IsNotExist(err) {
		t.Fatalf("os.Stat(config file) error = %v, want not-exist", err)
	}
}

func TestSlotEntriesReturnSortedSnapshot(t *testing.T) {
	type item struct {
		Name string
	}

	var slot Slot[item]
	slot.ComposePath(filepath.Join(t.TempDir(), "services"))

	worker := &item{Name: "worker"}
	api := &item{Name: "api"}

	if err := slot.Put("worker", worker); err != nil {
		t.Fatal(err)
	}
	if err := slot.Put("api", api); err != nil {
		t.Fatal(err)
	}

	entries := slot.Entries()
	if len(entries) != 2 {
		t.Fatalf("len(Entries()) = %d, want 2", len(entries))
	}
	if entries[0].Name != "api" || entries[0].Item != api {
		t.Fatalf("Entries()[0] = {%q, %p}, want {%q, %p}", entries[0].Name, entries[0].Item, "api", api)
	}
	if entries[1].Name != "worker" || entries[1].Item != worker {
		t.Fatalf("Entries()[1] = {%q, %p}, want {%q, %p}", entries[1].Name, entries[1].Item, "worker", worker)
	}

	slot.Remove("api")
	if len(entries) != 2 {
		t.Fatalf("len(Entries()) after Remove() = %d, want snapshot to stay 2", len(entries))
	}
}

func TestSlotAllIteratesSortedCachedItems(t *testing.T) {
	type item struct {
		Name string
	}

	var slot Slot[item]
	slot.ComposePath(filepath.Join(t.TempDir(), "services"))

	worker := &item{Name: "worker"}
	api := &item{Name: "api"}

	if err := slot.Put("worker", worker); err != nil {
		t.Fatal(err)
	}
	if err := slot.Put("api", api); err != nil {
		t.Fatal(err)
	}

	var gotNames []string
	var gotItems []*item
	for name, item := range slot.All() {
		gotNames = append(gotNames, name)
		gotItems = append(gotItems, item)
	}

	if len(gotNames) != 2 {
		t.Fatalf("len(names from All()) = %d, want 2", len(gotNames))
	}
	if gotNames[0] != "api" || gotItems[0] != api {
		t.Fatalf("first All() item = {%q, %p}, want {%q, %p}", gotNames[0], gotItems[0], "api", api)
	}
	if gotNames[1] != "worker" || gotItems[1] != worker {
		t.Fatalf("second All() item = {%q, %p}, want {%q, %p}", gotNames[1], gotItems[1], "worker", worker)
	}
}

func TestSlotLenTracksCachedItems(t *testing.T) {
	var slot Slot[int]
	slot.ComposePath(filepath.Join(t.TempDir(), "services"))

	if got := slot.Len(); got != 0 {
		t.Fatalf("Len() = %d, want 0", got)
	}

	if err := slot.Put("api", new(1)); err != nil {
		t.Fatal(err)
	}
	if err := slot.Put("worker", new(2)); err != nil {
		t.Fatal(err)
	}
	if got := slot.Len(); got != 2 {
		t.Fatalf("Len() after Put() = %d, want 2", got)
	}

	slot.Remove("api")
	if got := slot.Len(); got != 1 {
		t.Fatalf("Len() after Remove() = %d, want 1", got)
	}

	slot.Empty()
	if got := slot.Len(); got != 0 {
		t.Fatalf("Len() after Clear() = %d, want 0", got)
	}
}

func TestSlotRejectsNamesOutsideDirectChildren(t *testing.T) {
	type item struct {
		Config testMapFile `conduit:"format" path:"config.json"`
	}

	var slot Slot[item]
	slot.ComposePath(filepath.Join(t.TempDir(), "services"))

	invalid := []string{"", ".", "..", "nested/api", "../api", `/tmp/api`}
	for _, name := range invalid {
		if slot.Has(name) {
			t.Fatalf("Has(%q) = true, want false", name)
		}
		if _, err := slot.At(name); err == nil {
			t.Fatalf("At(%q) error = nil, want non-nil", name)
		}
		if _, err := slot.Require(name); err == nil {
			t.Fatalf("Require(%q) error = nil, want non-nil", name)
		}
		if err := slot.Delete(name, DefaultContext); err == nil {
			t.Fatalf("Delete(%q) error = nil, want non-nil", name)
		}
	}
}

func TestSlotHasAndRequireRejectSymlinksAndFiles(t *testing.T) {
	var slot Slot[struct{}]
	base := t.TempDir()
	composeTest(t, filepath.Join(base, "services"), &slot)

	if err := os.MkdirAll(slot.Path(), 0o755); err != nil {
		t.Fatal(err)
	}
	realDir := filepath.Join(base, "real-service")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realDir, filepath.Join(slot.Path(), "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(slot.Path(), "plain"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(slot.Path(), "valid"), 0o755); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{"missing", "linked", "plain"} {
		if slot.Has(bad) {
			t.Errorf("Has(%q) = true, want false", bad)
		}
		if _, err := slot.Require(bad); err == nil {
			t.Errorf("Require(%q) error = nil, want error", bad)
		}
	}
	if !slot.Has("valid") {
		t.Fatal("Has(valid) = false, want true")
	}
	if _, err := slot.Require("valid"); err != nil {
		t.Fatalf("Require(valid) error = %v", err)
	}
}
