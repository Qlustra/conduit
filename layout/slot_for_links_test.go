package layout

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit/policy"
)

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

func TestLinkSlotAddEnsuresOnlySlotRoot(t *testing.T) {
	var slot LinkSlot[Link]
	composeTest(t, filepath.Join(t.TempDir(), "context"), &slot)

	added, err := slot.Add("README", DefaultContext)
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}

	if _, err := os.Stat(slot.Path()); err != nil {
		t.Fatalf("os.Stat(slot root) error = %v", err)
	}
	if _, err := os.Lstat(added.Path()); !os.IsNotExist(err) {
		t.Fatalf("os.Lstat(item path) err = %v, want not-exist", err)
	}
	if cached, ok := slot.Get("README"); !ok || cached != added {
		t.Fatalf("Get(\"README\") did not return the cached item")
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

	if _, err := item.Save(DefaultContext); err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	if err := slot.Delete("README", DefaultContext); err != nil {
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

	if slot.Has("missing") {
		t.Fatal("Has(missing) = true, want false")
	}
	if _, err := slot.Require("missing"); err == nil {
		t.Fatal("Require() error = nil, want error for missing symlink")
	}

	if err := os.MkdirAll(slot.Path(), 0o755); err != nil {
		t.Fatalf("os.MkdirAll(slot root) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(slot.Path(), "plain.txt"), []byte("plain"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}
	if slot.Has("plain.txt") {
		t.Fatal("Has(plain.txt) = true, want false for regular file")
	}
	if _, err := slot.Require("plain.txt"); err == nil {
		t.Fatal("Require(plain.txt) error = nil, want non-symlink error")
	}

	if err := os.Symlink("docs/README.md", filepath.Join(slot.Path(), "README")); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}
	if !slot.Has("README") {
		t.Fatal("Has(README) = false, want true")
	}

	item, err := slot.Require("README")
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
	loaded, err := readme.Load(DefaultContext)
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
	loaded, err = assets.Load(DefaultContext)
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
	state, err := cached.Observe(DefaultContext)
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
	state, err = uncached.Observe(DefaultContext)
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

	if _, err := readme.Save(DefaultContext); err != nil {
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
		if slot.Has(name) {
			t.Fatalf("Has(%q) = true, want false", name)
		}
		if _, err := slot.At(name); err == nil {
			t.Fatalf("At(%q) error = nil, want non-nil", name)
		}
		if _, err := slot.Add(name, DefaultContext); err == nil {
			t.Fatalf("Add(%q) error = nil, want non-nil", name)
		}
		if _, err := slot.Require(name); err == nil {
			t.Fatalf("Require(%q) error = nil, want non-nil", name)
		}
		if err := slot.Delete(name, DefaultContext); err == nil {
			t.Fatalf("Delete(%q) error = nil, want non-nil", name)
		}
	}
}
