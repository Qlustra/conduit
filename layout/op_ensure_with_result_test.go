package layout

import (
	"os"
	"path/filepath"
	"testing"
)

var (
	_ EnsurerWithResult = Exec{}
	_ EnsurerWithResult = (*Exec)(nil)
	_ EnsurerWithResult = Format[map[string]string, testMapCodec]{}
	_ EnsurerWithResult = (*Format[map[string]string, testMapCodec])(nil)
)

func TestEnsureWithResultDirectCalls(t *testing.T) {
	t.Run("exec policy denied", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "exec")
		result, err := NewExec(path).EnsureWithResult(Context{EnsurePolicy: EnsureFiles})
		if err != nil || result != EnsureSkippedPolicy {
			t.Fatalf("EnsureWithResult() = %v, %v; want skipped, nil", result, err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("os.Stat() error = %v, want not-exist", err)
		}
	})

	t.Run("exec only", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "exec")
		ctx := DefaultContext
		ctx.EnsurePolicy = EnsureExecs
		result, err := NewExec(path).EnsureWithResult(ctx)
		if err != nil || result != EnsureEnsured {
			t.Fatalf("EnsureWithResult() = %v, %v; want ensured, nil", result, err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("ensure none", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "exec")
		result, err := NewExec(path).EnsureWithResult(Context{EnsurePolicy: EnsureNone})
		if err != nil || result != EnsureSkippedPolicy {
			t.Fatalf("EnsureWithResult() = %v, %v; want skipped, nil", result, err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("os.Stat() error = %v, want not-exist", err)
		}
	})

	t.Run("exec allowed", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "exec")
		result, err := NewExec(path).EnsureWithResult(DefaultContext)
		if err != nil || result != EnsureEnsured {
			t.Fatalf("EnsureWithResult() = %v, %v; want ensured, nil", result, err)
		}
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("os.Stat() error = %v", err)
		}
	})

	t.Run("exec error", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), "parent")
		if err := os.WriteFile(parent, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		result, err := NewExec(filepath.Join(parent, "exec")).EnsureWithResult(DefaultContext)
		if result != EnsureFailed || err == nil {
			t.Fatalf("EnsureWithResult() = %v, %v; want failed, error", result, err)
		}
	})

	t.Run("format policy denied preserves state", func(t *testing.T) {
		f := testMapFile{}
		f.ComposePath(filepath.Join(t.TempDir(), "format.json"))
		f.Set(map[string]string{"kept": "value"})
		f.applyObservation(Observation{kind: expectFile, disk: DiskPresent})
		result, err := f.EnsureWithResult(Context{EnsurePolicy: EnsureFiles})
		if err != nil || result != EnsureSkippedPolicy {
			t.Fatalf("EnsureWithResult() = %v, %v; want skipped, nil", result, err)
		}
		if !f.HasContent() || f.MustGet()["kept"] != "value" || f.DiskState() != DiskPresent || f.MemoryState() != MemoryDirty {
			t.Fatalf("format state changed: content=%v disk=%v memory=%v", f.HasContent(), f.DiskState(), f.MemoryState())
		}
		if _, err := os.Stat(f.Path()); !os.IsNotExist(err) {
			t.Fatalf("os.Stat() error = %v, want not-exist", err)
		}
	})

	t.Run("format allowed", func(t *testing.T) {
		f := testMapFile{}
		f.ComposePath(filepath.Join(t.TempDir(), "format.json"))
		f.Set(map[string]string{"keep": "value"})
		result, err := f.EnsureWithResult(Context{EnsurePolicy: EnsureSyncables, PathSafetyPolicy: PathSafetyRejectSymlinkParents})
		if err != nil || result != EnsureEnsured {
			t.Fatalf("EnsureWithResult() = %v, %v; want ensured, nil", result, err)
		}
		if f.MustGet()["keep"] != "value" || f.MemoryState() != MemoryDirty {
			t.Fatalf("format state changed: content=%v memory=%v", f.MustGet(), f.MemoryState())
		}
		if _, err := os.Stat(f.Path()); err != nil {
			t.Fatalf("os.Stat() error = %v", err)
		}
	})

	t.Run("format error", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), "parent")
		if err := os.WriteFile(parent, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		f := testMapFile{}
		f.ComposePath(filepath.Join(parent, "format.json"))
		result, err := f.EnsureWithResult(DefaultContext)
		if result != EnsureFailed || err == nil {
			t.Fatalf("EnsureWithResult() = %v, %v; want failed, error", result, err)
		}
	})
}

func TestEnsureWithResultDoesNotReport(t *testing.T) {
	var report Report
	ctx := DefaultContext
	ctx.Reporter = &report
	exec := NewExec(filepath.Join(t.TempDir(), "exec"))
	file := testMapFile{}
	file.ComposePath(filepath.Join(t.TempDir(), "file"))
	for _, node := range []EnsurerWithResult{exec, file} {
		if _, err := node.EnsureWithResult(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(report.Entries()) != 0 {
		t.Fatalf("direct hooks reported: %v", report.Entries())
	}
}
