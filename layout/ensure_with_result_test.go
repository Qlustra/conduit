package layout

import (
	"errors"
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
		if err != nil || result != EnsureEnsured {
			t.Fatalf("EnsureWithResult() = %v, %v; want ensured, nil", result, err)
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
		f.disk = DiskPresent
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
		result, err := f.EnsureWithResult(Context{EnsurePolicy: EnsureSyncables})
		if err != nil || result != EnsureEnsured {
			t.Fatalf("EnsureWithResult() = %v, %v; want ensured, nil", result, err)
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

type ensureResultNode struct {
	path   string
	result ResultCode
	err    error
}

func (n ensureResultNode) Path() string                                 { return n.path }
func (n ensureResultNode) EnsureWithResult(Context) (ResultCode, error) { return n.result, n.err }

type deepEnsureResultNode struct{ calls int }

func (n *deepEnsureResultNode) EnsureDeep(Context) (ResultCode, error) {
	n.calls++
	return EnsureEnsured, nil
}

type embeddedEnsureNode struct {
	Format[map[string]string, testMapCodec]
	calls int
}

func (n *embeddedEnsureNode) EnsureDeep(Context) (ResultCode, error) {
	n.calls++
	return EnsureSkippedPolicy, nil
}

func TestEnsureDeepDispatchesEnsureWithResultOnce(t *testing.T) {
	t.Run("pointer root", func(t *testing.T) {
		target := &ensureResultNode{path: "root", result: EnsureFailed, err: errors.New("ensure failed")}
		var report Report
		ctx := DefaultContext
		ctx.Reporter = &report
		result, err := EnsureDeep(target, ctx)
		if result != EnsureFailed || !errors.Is(err, target.err) {
			t.Fatalf("EnsureDeep() = %v, %v; want failed, original error", result, err)
		}
		assertEntries(t, report.Entries(), []Entry{{Op: OpEnsure, Path: "root", Result: result, Err: err}})
	})

	t.Run("addressable field and deep override", func(t *testing.T) {
		type root struct {
			Node    deepEnsureResultNode `layout:"node"`
			Wrapped embeddedEnsureNode   `layout:"wrapped"`
		}
		var layout root
		layout.Wrapped.ComposePath(filepath.Join(t.TempDir(), "ignored"))
		var report Report
		ctx := DefaultContext
		ctx.Reporter = &report
		if _, err := EnsureDeep(&layout, ctx); err != nil {
			t.Fatal(err)
		}
		if layout.Node.calls != 1 || layout.Wrapped.calls != 1 {
			t.Fatalf("calls: node=%d wrapped=%d; want one each", layout.Node.calls, layout.Wrapped.calls)
		}
		if len(report.Entries()) != 1 {
			t.Fatalf("report entries = %d, want 1", len(report.Entries()))
		}
	})

	t.Run("no reporter", func(t *testing.T) {
		result, err := EnsureDeep(&ensureResultNode{path: "root", result: EnsureEnsured}, DefaultContext)
		if result != EnsureEnsured || err != nil {
			t.Fatalf("EnsureDeep() = %v, %v; want ensured, nil", result, err)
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

func TestEnsureDeepLocalHooks(t *testing.T) {
	type root struct {
		Exec   Exec        `layout:"exec"`
		Format testMapFile `layout:"format"`
	}
	dir := t.TempDir()
	r := root{Exec: NewExec(filepath.Join(dir, "exec"))}
	r.Format.ComposePath(filepath.Join(dir, "format"))
	r.Format.Set(map[string]string{"keep": "value"})
	var report Report
	ctx := DefaultContext
	ctx.Reporter = &report
	if _, err := EnsureDeep(&r, ctx); err != nil {
		t.Fatal(err)
	}
	assertEntries(t, report.Entries(), []Entry{
		{Op: OpEnsure, Path: r.Exec.Path(), Result: EnsureEnsured},
		{Op: OpEnsure, Path: r.Format.Path(), Result: EnsureEnsured},
	})
	if r.Format.MustGet()["keep"] != "value" || r.Format.MemoryState() != MemoryDirty {
		t.Fatal("format state changed")
	}
	for _, path := range []string{r.Exec.Path(), r.Format.Path()} {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestEnsureDeepLocalHookRootsAndOverride(t *testing.T) {
	dir := t.TempDir()
	exec := NewExec(filepath.Join(dir, "exec"))
	file := testMapFile{}
	file.ComposePath(filepath.Join(dir, "format"))
	wrapped := &embeddedEnsureNode{}
	wrapped.ComposePath(filepath.Join(dir, "override"))
	for _, tc := range []struct {
		target any
		path   string
		want   ResultCode
	}{
		{&exec, exec.Path(), EnsureEnsured},
		{&file, file.Path(), EnsureEnsured},
		{wrapped, wrapped.Path(), EnsureSkippedPolicy},
	} {
		var report Report
		ctx := DefaultContext
		ctx.Reporter = &report
		result, err := EnsureDeep(tc.target, ctx)
		if err != nil || result != tc.want {
			t.Fatalf("EnsureDeep(%T) = %v, %v", tc.target, result, err)
		}
		assertEntries(t, report.Entries(), []Entry{{Op: OpEnsure, Path: tc.path, Result: tc.want}})
	}
	if wrapped.calls != 1 {
		t.Fatalf("override calls = %d", wrapped.calls)
	}
	if _, err := os.Stat(wrapped.Path()); !os.IsNotExist(err) {
		t.Fatalf("override created file: %v", err)
	}
}
