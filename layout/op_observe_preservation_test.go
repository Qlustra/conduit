package layout

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFormatObserveUpdatesDiskStateAndPreservesMemory(t *testing.T) {
	var f testMapFile
	f.ComposePath(filepath.Join(t.TempDir(), "missing.json"))
	f.Set(map[string]string{"stale": "value"})

	observation, err := f.Observe(DefaultContext)
	if err != nil {
		t.Fatalf("Observe() error = %v", err)
	}
	if observation.DiskState() != DiskMissing {
		t.Fatalf("Observe() state = %v, want %v", observation.DiskState(), DiskMissing)
	}
	if got := f.DiskState(); got != DiskMissing {
		t.Fatalf("DiskState() = %v, want %v", got, DiskMissing)
	}
	if got := f.MemoryState(); got != MemoryDirty {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryDirty)
	}

	value, ok := f.Get()
	if !ok {
		t.Fatalf("Get() ok = false, want true")
	}
	if got := value["stale"]; got != "value" {
		t.Fatalf("Get()[\"stale\"] = %q, want %q", got, "value")
	}
}

func TestFormatObservePresentPreservesDirtyMemory(t *testing.T) {
	var f testMapFile
	f.ComposePath(filepath.Join(t.TempDir(), "config.json"))
	f.Set(map[string]string{"memory": "value"})
	if err := os.WriteFile(f.Path(), []byte(`{"disk":"value"}`), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	observation, err := f.Observe(DefaultContext)
	if err != nil {
		t.Fatalf("Observe() error = %v", err)
	}
	if observation.DiskState() != DiskPresent || f.DiskState() != DiskPresent {
		t.Fatalf("Observe() state = %v, DiskState() = %v, want %v", observation.DiskState(), f.DiskState(), DiskPresent)
	}
	if got := f.MemoryState(); got != MemoryDirty {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryDirty)
	}
	value, ok := f.Get()
	if !ok || len(value) != 1 || value["memory"] != "value" {
		t.Fatalf("Get() = (%v, %v), want ({memory:value}, true)", value, ok)
	}
}
