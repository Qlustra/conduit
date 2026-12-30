package layout

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit/policy"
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
	if err := added.Config.Ensure(DefaultContext()); err != nil {
		t.Fatalf("Config.Ensure() error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(slot.Path(), "api")); err != nil {
		t.Fatalf("os.Stat(item root) error = %v", err)
	}
	if _, err := os.Stat(added.Config.Path()); err != nil {
		t.Fatalf("os.Stat(config file) error = %v", err)
	}

	if err := slot.Delete("api", DefaultContext()); err != nil {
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
		if ok, err := slot.Has(name, DefaultContext()); err == nil || ok {
			t.Fatalf("Has(%q) = %v, %v; want false, error", name, ok, err)
		}
		if _, err := slot.At(name); err == nil {
			t.Fatalf("At(%q) error = nil, want non-nil", name)
		}
		if _, err := slot.Require(name, DefaultContext()); err == nil {
			t.Fatalf("Require(%q) error = nil, want non-nil", name)
		}
		if err := slot.Delete(name, DefaultContext()); err == nil {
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
		if ok, err := slot.Has(bad, DefaultContext()); err != nil || ok {
			t.Errorf("Has(%q) = %v, %v; want false, nil", bad, ok, err)
		}
		if _, err := slot.Require(bad, DefaultContext()); err == nil {
			t.Errorf("Require(%q) error = nil, want error", bad)
		}
	}
	if ok, err := slot.Has("valid", DefaultContext()); err != nil || !ok {
		t.Fatalf("Has(valid) = %v, %v; want true, nil", ok, err)
	}
	if _, err := slot.Require("valid", DefaultContext()); err != nil {
		t.Fatalf("Require(valid) error = %v", err)
	}
}

func TestFileSlotAtCachesComposedItems(t *testing.T) {
	var slot FileSlot[testMapFile]
	composeTest(t, filepath.Join(t.TempDir(), "configs"), &slot)

	first, err := slot.At("api.json")
	if err != nil {
		t.Fatalf("At() error = %v", err)
	}
	second, err := slot.At("api.json")
	if err != nil {
		t.Fatalf("At() error = %v", err)
	}

	if first != second {
		t.Fatalf("At() returned different cached items for the same key")
	}
	if got := first.Path(); got != filepath.Join(slot.Path(), "api.json") {
		t.Fatalf("Path() = %q", got)
	}
	if keys := slot.Keys(); len(keys) != 1 || keys[0] != "api.json" {
		t.Fatalf("Keys() = %v, want [api.json]", keys)
	}
}

func TestFileSlotDeleteRemovesDiskAndCache(t *testing.T) {
	var slot FileSlot[testMapFile]
	composeTest(t, filepath.Join(t.TempDir(), "configs"), &slot)

	added, err := slot.At("api.json")
	if err != nil {
		t.Fatalf("At() error = %v", err)
	}
	if err := added.Ensure(DefaultContext()); err != nil {
		t.Fatalf("Ensure() error = %v", err)
	}
	if _, err := os.Stat(slot.Path()); err != nil {
		t.Fatalf("os.Stat(slot root) error = %v", err)
	}
	if _, err := os.Stat(added.Path()); err != nil {
		t.Fatalf("os.Stat(item file) error = %v", err)
	}

	if err := slot.Delete("api.json", DefaultContext()); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	if _, err := os.Stat(added.Path()); !os.IsNotExist(err) {
		t.Fatalf("os.Stat(item file) error = %v, want not-exist", err)
	}
	if _, ok := slot.Get("api.json"); ok {
		t.Fatalf("Get(\"api.json\") ok = true after Delete(), want false")
	}
}

func TestFileSlotEntriesReturnSortedSnapshot(t *testing.T) {
	var slot FileSlot[int]
	slot.ComposePath(filepath.Join(t.TempDir(), "configs"))

	if err := slot.Put("worker.json", new(2)); err != nil {
		t.Fatal(err)
	}
	if err := slot.Put("api.json", new(1)); err != nil {
		t.Fatal(err)
	}

	entries := slot.Entries()
	if len(entries) != 2 {
		t.Fatalf("len(Entries()) = %d, want 2", len(entries))
	}
	if entries[0].Name != "api.json" || *entries[0].Item != 1 {
		t.Fatalf("Entries()[0] = {%q, %d}, want {%q, %d}", entries[0].Name, *entries[0].Item, "api.json", 1)
	}
	if entries[1].Name != "worker.json" || *entries[1].Item != 2 {
		t.Fatalf("Entries()[1] = {%q, %d}, want {%q, %d}", entries[1].Name, *entries[1].Item, "worker.json", 2)
	}

	slot.Remove("api.json")
	if len(entries) != 2 {
		t.Fatalf("len(Entries()) after Remove() = %d, want snapshot to stay 2", len(entries))
	}
}

func TestFileSlotAllIteratesSortedCachedItems(t *testing.T) {
	var slot FileSlot[int]
	slot.ComposePath(filepath.Join(t.TempDir(), "configs"))

	if err := slot.Put("worker.json", new(2)); err != nil {
		t.Fatal(err)
	}
	if err := slot.Put("api.json", new(1)); err != nil {
		t.Fatal(err)
	}

	var gotNames []string
	var gotItems []int
	for name, item := range slot.All() {
		gotNames = append(gotNames, name)
		gotItems = append(gotItems, *item)
	}

	if len(gotNames) != 2 {
		t.Fatalf("len(names from All()) = %d, want 2", len(gotNames))
	}
	if gotNames[0] != "api.json" || gotItems[0] != 1 {
		t.Fatalf("first All() item = {%q, %d}, want {%q, %d}", gotNames[0], gotItems[0], "api.json", 1)
	}
	if gotNames[1] != "worker.json" || gotItems[1] != 2 {
		t.Fatalf("second All() item = {%q, %d}, want {%q, %d}", gotNames[1], gotItems[1], "worker.json", 2)
	}
}

func TestFileSlotLenTracksCachedItems(t *testing.T) {
	var slot FileSlot[int]
	slot.ComposePath(filepath.Join(t.TempDir(), "configs"))

	if got := slot.Len(); got != 0 {
		t.Fatalf("Len() = %d, want 0", got)
	}

	if err := slot.Put("api.json", new(1)); err != nil {
		t.Fatal(err)
	}
	if err := slot.Put("worker.json", new(2)); err != nil {
		t.Fatal(err)
	}
	if got := slot.Len(); got != 2 {
		t.Fatalf("Len() after Put() = %d, want 2", got)
	}

	slot.Remove("api.json")
	if got := slot.Len(); got != 1 {
		t.Fatalf("Len() after Remove() = %d, want 1", got)
	}

	slot.Empty()
	if got := slot.Len(); got != 0 {
		t.Fatalf("Len() after Clear() = %d, want 0", got)
	}
}

func TestFileSlotRequireNeedsExistingFile(t *testing.T) {
	var slot FileSlot[testMapFile]
	composeTest(t, filepath.Join(t.TempDir(), "configs"), &slot)

	if _, err := slot.Require("missing.json", DefaultContext()); err == nil {
		t.Fatal("Require() error = nil, want error for missing file")
	}

	if err := os.MkdirAll(slot.Path(), 0o755); err != nil {
		t.Fatalf("os.MkdirAll(slot root) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(slot.Path(), "api.json"), []byte(`{"name":"api"}`), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	item, err := slot.Require("api.json", DefaultContext())
	if err != nil {
		t.Fatalf("Require() error = %v", err)
	}
	if got := item.Path(); got != filepath.Join(slot.Path(), "api.json") {
		t.Fatalf("Path() = %q", got)
	}
}

func TestFileSlotHasAndRequireRejectSymlinkChildren(t *testing.T) {
	var slot FileSlot[testMapFile]
	base := t.TempDir()
	slot.ComposePath(filepath.Join(base, "configs"))

	if err := os.MkdirAll(slot.Path(), 0o755); err != nil {
		t.Fatalf("os.MkdirAll(slot root) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(base, "target.json"), []byte(`{"name":"target"}`), 0o644); err != nil {
		t.Fatalf("os.WriteFile(target) error = %v", err)
	}
	if err := os.Symlink(filepath.Join(base, "target.json"), filepath.Join(slot.Path(), "linked.json")); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	if ok, err := slot.Has("linked.json", DefaultContext()); err != nil || ok {
		t.Fatalf("Has(linked.json) = %v, %v; want false, nil for symlink", ok, err)
	}
	if _, err := slot.Require("linked.json", DefaultContext()); err == nil {
		t.Fatal("Require(linked.json) error = nil, want non-nil")
	}
}

func TestFileSlotRejectsNamesOutsideDirectChildren(t *testing.T) {
	var slot FileSlot[testMapFile]
	slot.ComposePath(filepath.Join(t.TempDir(), "configs"))

	invalid := []string{"", ".", "..", "nested/api.json", "../api.json", `/tmp/api.json`}
	for _, name := range invalid {
		if ok, err := slot.Has(name, DefaultContext()); err == nil || ok {
			t.Fatalf("Has(%q) = %v, %v; want false, error", name, ok, err)
		}
		if _, err := slot.At(name); err == nil {
			t.Fatalf("At(%q) error = nil, want non-nil", name)
		}
		if _, err := slot.Require(name, DefaultContext()); err == nil {
			t.Fatalf("Require(%q) error = nil, want non-nil", name)
		}
		if err := slot.Delete(name, DefaultContext()); err == nil {
			t.Fatalf("Delete(%q) error = nil, want non-nil", name)
		}
	}
}

func TestLinkSlotAtCachesComposedItems(t *testing.T) {
	var slot LinkSlot[Link]
	composeTest(t, filepath.Join(t.TempDir(), "context"), &slot)

	first, err := slot.At("README")
	if err != nil {
		t.Fatalf("At() error = %v", err)
	}
	second, err := slot.At("README")
	if err != nil {
		t.Fatalf("At() error = %v", err)
	}

	if first != second {
		t.Fatalf("At() returned different cached items for the same key")
	}
	if got := first.Path(); got != filepath.Join(slot.Path(), "README") {
		t.Fatalf("Path() = %q", got)
	}
	if keys := slot.Keys(); len(keys) != 1 || keys[0] != "README" {
		t.Fatalf("Keys() = %v, want [README]", keys)
	}
}

func TestLinkSlotDeleteRemovesSymlinkAndCache(t *testing.T) {
	var slot LinkSlot[Link]
	composeTest(t, filepath.Join(t.TempDir(), "context"), &slot)

	item, err := slot.At("README")
	if err != nil {
		t.Fatalf("At() error = %v", err)
	}
	item.SetTarget("docs/README.md")

	if _, err := item.Save(DefaultContext()); err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	if err := slot.Delete("README", DefaultContext()); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}

	if _, err := os.Lstat(item.Path()); !os.IsNotExist(err) {
		t.Fatalf("os.Lstat(item path) err = %v, want not-exist", err)
	}
	if _, ok := slot.Get("README"); ok {
		t.Fatalf("Get(\"README\") ok = true after Delete(), want false")
	}
}

func TestLinkSlotHasAndRequireUseSymlinkSemantics(t *testing.T) {
	var slot LinkSlot[Link]
	composeTest(t, filepath.Join(t.TempDir(), "context"), &slot)

	if ok, err := slot.Has("missing", DefaultContext()); err != nil || ok {
		t.Fatalf("Has(missing) = %v, %v; want false, nil", ok, err)
	}
	if _, err := slot.Require("missing", DefaultContext()); err == nil {
		t.Fatal("Require() error = nil, want error for missing symlink")
	}

	if err := os.MkdirAll(slot.Path(), 0o755); err != nil {
		t.Fatalf("os.MkdirAll(slot root) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(slot.Path(), "plain.txt"), []byte("plain"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}
	if ok, err := slot.Has("plain.txt", DefaultContext()); err != nil || ok {
		t.Fatalf("Has(plain.txt) = %v, %v; want false, nil for regular file", ok, err)
	}
	if _, err := slot.Require("plain.txt", DefaultContext()); err == nil {
		t.Fatal("Require(plain.txt) error = nil, want non-symlink error")
	}

	if err := os.Symlink("docs/README.md", filepath.Join(slot.Path(), "README")); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}
	if ok, err := slot.Has("README", DefaultContext()); err != nil || !ok {
		t.Fatalf("Has(README) = %v, %v; want true, nil", ok, err)
	}

	item, err := slot.Require("README", DefaultContext())
	if err != nil {
		t.Fatalf("Require(README) error = %v", err)
	}
	if got := item.Path(); got != filepath.Join(slot.Path(), "README") {
		t.Fatalf("Path() = %q", got)
	}
}

func TestLinkLoadReadsDanglingAndDirectoryTargets(t *testing.T) {
	dir := t.TempDir()
	linkPath := filepath.Join(dir, "README")
	if err := os.Symlink("docs/README.md", linkPath); err != nil {
		t.Fatalf("os.Symlink(README) error = %v", err)
	}
	var readme Link
	readme.ComposePath(linkPath)
	loaded, err := readme.Load(DefaultContext())
	if err != nil {
		t.Fatalf("Load(dangling link) error = %v", err)
	}
	if loaded != EffectApplied || readme.MustTarget() != "docs/README.md" {
		t.Fatalf("Load(dangling link) = (%v, %q), want (true, docs/README.md)", loaded, readme.MustTarget())
	}
	if got := readme.MemoryState(); got != MemoryLoaded {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryLoaded)
	}

	if err := os.MkdirAll(filepath.Join(dir, "shared", "assets"), 0o755); err != nil {
		t.Fatalf("os.MkdirAll(assets target) error = %v", err)
	}
	assetsPath := filepath.Join(dir, "assets")
	if err := os.Symlink("shared/assets", assetsPath); err != nil {
		t.Fatalf("os.Symlink(assets) error = %v", err)
	}
	var assets Link
	assets.ComposePath(assetsPath)
	loaded, err = assets.Load(DefaultContext())
	if err != nil {
		t.Fatalf("Load(directory target) error = %v", err)
	}
	if loaded != EffectApplied || assets.MustTarget() != "shared/assets" {
		t.Fatalf("Load(directory target) = (%v, %q), want (true, shared/assets)", loaded, assets.MustTarget())
	}
	if got := assets.MemoryState(); got != MemoryLoaded {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryLoaded)
	}
}

func TestLinkObservePreservesTargetWithoutLoading(t *testing.T) {
	dir := t.TempDir()
	cachedPath := filepath.Join(dir, "README")
	if err := os.Symlink("docs/README.md", cachedPath); err != nil {
		t.Fatalf("os.Symlink(README) error = %v", err)
	}
	var cached Link
	cached.ComposePath(cachedPath)
	cached.SetTarget("cached/README.md")
	state, err := cached.Observe(DefaultContext())
	if err != nil {
		t.Fatalf("Observe(cached) error = %v", err)
	}
	if state.DiskState() != DiskPresent || cached.MustTarget() != "cached/README.md" {
		t.Fatalf("Observe(cached) = (%v, %q), want (present, cached target)", state.DiskState(), cached.MustTarget())
	}
	if got := cached.MemoryState(); got != MemoryDirty {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryDirty)
	}
	if got := cached.DiskState(); got != DiskPresent {
		t.Fatalf("DiskState() = %v, want %v", got, DiskPresent)
	}

	uncachedPath := filepath.Join(dir, "assets")
	if err := os.Symlink("../shared/assets", uncachedPath); err != nil {
		t.Fatalf("os.Symlink(assets) error = %v", err)
	}
	var uncached Link
	uncached.ComposePath(uncachedPath)
	state, err = uncached.Observe(DefaultContext())
	if err != nil {
		t.Fatalf("Observe(uncached) error = %v", err)
	}
	if state.DiskState() != DiskPresent || uncached.HasTarget() {
		t.Fatalf("Observe(uncached) = (%v, has target %v), want (present, false)", state.DiskState(), uncached.HasTarget())
	}
	if got := uncached.MemoryState(); got != MemoryUnknown {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryUnknown)
	}
	if got := uncached.DiskState(); got != DiskPresent {
		t.Fatalf("DiskState() = %v, want %v", got, DiskPresent)
	}
}

func TestLinkSlotSupportsTypedLinkVariants(t *testing.T) {
	var files LinkSlot[FileLink]
	composeTest(t, filepath.Join(t.TempDir(), "context"), &files)

	readme, err := files.At("README")
	if err != nil {
		t.Fatalf("At() error = %v", err)
	}
	readme.SetTarget("docs/README.md")

	if _, err := readme.Save(DefaultContext()); err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	if got := files.MustAt("README").MemoryState(); got != MemorySynced {
		t.Fatalf("MemoryState() = %v, want %v", got, MemorySynced)
	}

	got, err := files.MustAt("README").TargetFile(policy.RejectSymlinkParents)
	if err != nil {
		t.Fatalf("TargetFile() error = %v", err)
	}
	if got.Path() != filepath.Join(files.Path(), "docs", "README.md") {
		t.Fatalf("TargetFile().Path() = %q", got.Path())
	}
}

func TestLinkSlotRejectsNamesOutsideDirectChildren(t *testing.T) {
	var slot LinkSlot[Link]
	slot.ComposePath(filepath.Join(t.TempDir(), "context"))

	invalid := []string{"", ".", "..", "nested/README", "../README", `/tmp/README`}
	for _, name := range invalid {
		if ok, err := slot.Has(name, DefaultContext()); err == nil || ok {
			t.Fatalf("Has(%q) = %v, %v; want false, error", name, ok, err)
		}
		if _, err := slot.At(name); err == nil {
			t.Fatalf("At(%q) error = nil, want non-nil", name)
		}
		if _, err := slot.Require(name, DefaultContext()); err == nil {
			t.Fatalf("Require(%q) error = nil, want non-nil", name)
		}
		if err := slot.Delete(name, DefaultContext()); err == nil {
			t.Fatalf("Delete(%q) error = nil, want non-nil", name)
		}
	}
}
