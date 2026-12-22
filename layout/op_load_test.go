package layout

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit/policy"
)

func TestFormatLoadMissingUpdatesState(t *testing.T) {
	var f testMapFile
	f.ComposePath(filepath.Join(t.TempDir(), "missing.json"))
	f.Set(map[string]string{"stale": "value"})

	ctx := DefaultContext
	ctx.LoadStalePolicy = policy.LoadStaleClear
	loaded, err := f.Load(ctx)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded != EffectApplied {
		t.Fatalf("Load() loaded = true, want false")
	}
	if f.HasContent() {
		t.Fatalf("HasContent() = true, want false")
	}
	if got := f.DiskState(); got != DiskMissing {
		t.Fatalf("DiskState() = %v, want %v", got, DiskMissing)
	}
	if got := f.MemoryState(); got != MemoryUnknown {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryUnknown)
	}
}

func TestLoadOrInitMissingHonorsStalePolicy(t *testing.T) {
	for _, stale := range []policy.LoadStale{policy.LoadStaleIgnore, policy.LoadStaleClear, policy.LoadStaleFail} {
		for _, cached := range []bool{false, true} {
			var f testMapFile
			f.ComposePath(filepath.Join(t.TempDir(), "missing"))
			if cached {
				f.Set(map[string]string{"name": "existing"})
			}
			ctx := DefaultContext
			ctx.LoadStalePolicy = stale
			result, err := f.LoadOrInit(map[string]string{"name": "default"}, ctx)
			switch stale {
			case policy.LoadStaleFail:
				if result != EffectFailed || !errors.Is(err, ErrLoadStale) {
					t.Fatalf("fail: %v %v", result, err)
				}
				if f.HasContent() != cached {
					t.Fatal("fail changed cache")
				}
			case policy.LoadStaleIgnore:
				if result != LoadPreservedMissing || err != nil || f.HasContent() != cached {
					t.Fatalf("ignore: %v %v", result, err)
				}
				if cached && f.MustGet()["name"] != "existing" {
					t.Fatal("ignore replaced cache")
				}
			case policy.LoadStaleClear:
				if result != EffectApplied || err != nil || f.MustGet()["name"] != "default" {
					t.Fatalf("clear: %v %v", result, err)
				}
			}
		}
	}
}

func TestFormatLoadPresentUpdatesState(t *testing.T) {
	var f testMapFile
	f.ComposePath(filepath.Join(t.TempDir(), "present.json"))

	if err := os.WriteFile(f.Path(), []byte(`{"name":"value"}`), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	loaded, err := f.Load(DefaultContext)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded != EffectApplied {
		t.Fatalf("Load() loaded = false, want true")
	}
	if got := f.DiskState(); got != DiskPresent {
		t.Fatalf("DiskState() = %v, want %v", got, DiskPresent)
	}
	if got := f.MemoryState(); got != MemoryLoaded {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryLoaded)
	}

	value, ok := f.Get()
	if !ok {
		t.Fatalf("Get() ok = false, want true")
	}
	if got := value["name"]; got != "value" {
		t.Fatalf("Get()[\"name\"] = %q, want %q", got, "value")
	}
}

func TestFormatLoadOrInitUsesDefaultOnlyWhenMissing(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		var f testMapFile
		f.ComposePath(filepath.Join(t.TempDir(), "missing.json"))

		ctx := DefaultContext
		ctx.LoadStalePolicy = policy.LoadStaleClear
		if _, err := f.LoadOrInit(map[string]string{"name": "default"}, ctx); err != nil {
			t.Fatalf("LoadOrInit() error = %v", err)
		}

		value, ok := f.Get()
		if !ok {
			t.Fatalf("Get() ok = false, want true")
		}
		if got := value["name"]; got != "default" {
			t.Fatalf("Get()[\"name\"] = %q, want %q", got, "default")
		}
		if got := f.MemoryState(); got != MemoryDirty {
			t.Fatalf("MemoryState() = %v, want %v", got, MemoryDirty)
		}
	})

	t.Run("present", func(t *testing.T) {
		var f testMapFile
		f.ComposePath(filepath.Join(t.TempDir(), "present.json"))
		if err := os.WriteFile(f.Path(), []byte(`{"name":"disk"}`), 0o644); err != nil {
			t.Fatalf("os.WriteFile() error = %v", err)
		}

		if _, err := f.LoadOrInit(map[string]string{"name": "default"}, DefaultContext); err != nil {
			t.Fatalf("LoadOrInit() error = %v", err)
		}

		value, ok := f.Get()
		if !ok {
			t.Fatalf("Get() ok = false, want true")
		}
		if got := value["name"]; got != "disk" {
			t.Fatalf("Get()[\"name\"] = %q, want %q", got, "disk")
		}
		if got := f.MemoryState(); got != MemoryLoaded {
			t.Fatalf("MemoryState() = %v, want %v", got, MemoryLoaded)
		}
	})
}
