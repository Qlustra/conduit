package layout

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit/policy"
)

var errEnsureCodec = errors.New("ensure codec")

func createContexts() map[string]Context {
	direct := DefaultContext()
	atomic := DefaultContext()
	atomic.WritePolicy = policy.WriteAtomicReplace
	atomic.TempFilePlacement = policy.TempAdjacent
	return map[string]Context{"direct": direct, "atomic": atomic}
}

type ensureFailCodec struct{}

func (ensureFailCodec) Marshal(string) ([]byte, error)   { return nil, errEnsureCodec }
func (ensureFailCodec) Unmarshal([]byte) (string, error) { return "", nil }

type ensureRacingCodec struct{}

func (ensureRacingCodec) Marshal(path string) ([]byte, error) {
	return []byte("intent"), os.WriteFile(path, []byte("competitor"), 0600)
}
func (ensureRacingCodec) Unmarshal([]byte) (string, error) { return "", nil }

func TestLocalEnsureFormatCreationCollision(t *testing.T) {
	for name, ctx := range createContexts() {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state")
			var f Format[string, ensureRacingCodec]
			f.ComposePath(path)
			f.Set(path)
			result, err := f.EnsureWithResult(ctx)
			if result != EffectAlreadySatisfied || err != nil {
				t.Fatalf("collision = %v, %v", result, err)
			}
			if f.MemoryState() != MemoryDirty || f.Baseline().DiskState() != DiskUnknown {
				t.Fatal("collision accepted initialization")
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != "competitor" {
				t.Fatalf("content = %q, %v", data, err)
			}
		})
	}
}

func TestLocalEnsurePostObservationFailure(t *testing.T) {
	dir := t.TempDir()
	probe := filepath.Join(dir, "probe")
	if err := os.WriteFile(probe, []byte("x"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(probe); err == nil {
		t.Skip("filesystem permits reading mode-000 files")
	} else if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	var f Format[string, stringCodec]
	f.ComposePath(filepath.Join(dir, "file"))
	f.Set("value")
	ctx := DefaultContext()
	ctx.FileMode = 0
	result, err := f.EnsureWithResult(ctx)
	if result != EnsureFailed || !errors.Is(err, os.ErrPermission) {
		t.Fatalf("ensure = %v, %v", result, err)
	}
	if f.Observation().DiskState() != DiskMissing || f.Baseline().DiskState() != DiskUnknown || f.MemoryState() != MemoryDirty {
		t.Fatal("failed observation changed baseline or memory")
	}
}

func TestLocalEnsureFormatCodecAndFailure(t *testing.T) {
	dir := t.TempDir()
	var f Format[string, stringCodec]
	f.ComposePath(filepath.Join(dir, "content"))
	f.Set("cached")
	if result, err := f.EnsureWithResult(DefaultContext()); result != EnsureEnsured || err != nil {
		t.Fatalf("ensure = %v, %v", result, err)
	}
	if data, err := os.ReadFile(f.Path()); err != nil || string(data) != "cached" {
		t.Fatalf("content = %q, %v", data, err)
	}
	var bad Format[string, ensureFailCodec]
	bad.ComposePath(filepath.Join(dir, "bad"))
	bad.Set("value")
	if result, err := bad.EnsureWithResult(DefaultContext()); result != EnsureFailed || !errors.Is(err, errEnsureCodec) {
		t.Fatalf("codec failure = %v, %v", result, err)
	}
	if bad.MemoryState() != MemoryDirty || bad.Baseline().DiskState() != DiskUnknown || bad.Observation().DiskState() != DiskMissing {
		t.Fatal("codec failure changed baseline or memory, or lost observation")
	}
	if err := os.WriteFile(bad.Path(), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if result, err := bad.EnsureWithResult(DefaultContext()); result != EffectAlreadySatisfied || err != nil {
		t.Fatalf("existing must not encode = %v, %v", result, err)
	}
}

func TestLocalEnsureFormat(t *testing.T) {
	for name, ctx := range createContexts() {
		for _, hasContent := range []bool{false, true} {
			t.Run(name+map[bool]string{false: "/absent", true: "/present-zero"}[hasContent], func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "state")
				var f Format[string, stringCodec]
				f.ComposePath(path)
				if hasContent {
					f.Set("")
				}
				result, err := f.EnsureWithResult(ctx)
				if result != EnsureEnsured || err != nil {
					t.Fatalf("ensure = %v, %v", result, err)
				}
				if f.HasContent() != hasContent || f.MemoryState() != MemorySynced || f.Baseline().DiskState() != DiskPresent {
					t.Fatalf("state: content=%v memory=%v baseline=%v", f.HasContent(), f.MemoryState(), f.Baseline().DiskState())
				}
				if data, err := os.ReadFile(path); err != nil || len(data) != 0 {
					t.Fatalf("file = %q, %v", data, err)
				}
			})
		}
	}
}

func TestLocalEnsureFormatPreservesExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	var f Format[string, stringCodec]
	f.ComposePath(path)
	f.Set("cached")
	ctx := DefaultContext()
	ctx.WritePolicy = 99
	result, err := f.EnsureWithResult(ctx)
	if result != EffectAlreadySatisfied || err != nil {
		t.Fatalf("ensure = %v, %v", result, err)
	}
	if f.MemoryState() != MemoryDirty || f.Baseline().DiskState() != DiskUnknown || f.Observation().DiskState() != DiskPresent {
		t.Fatal("incorrect preservation state")
	}
	if data, err := os.ReadFile(path); err != nil || len(data) != 0 {
		t.Fatalf("file = %q, %v", data, err)
	}
}

func TestLocalEnsureLink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "link")
	l := NewLink(path)
	result, err := l.EnsureWithResult(DefaultContext())
	if result != EnsureFailed || !errors.Is(err, ErrEnsureNoTarget) {
		t.Fatalf("no target = %v, %v", result, err)
	}
	l.SetTarget("missing")
	result, err = l.EnsureWithResult(DefaultContext())
	if result != EnsureEnsured || err != nil {
		t.Fatalf("create = %v, %v", result, err)
	}
	if l.MemoryState() != MemorySynced || l.Baseline().DiskState() != DiskPresent {
		t.Fatal("link state not synced")
	}
	if target, err := os.Readlink(path); err != nil || target != "missing" {
		t.Fatalf("target = %q, %v", target, err)
	}
	l.ClearTarget()
	baseline := l.Baseline()
	result, err = l.EnsureWithResult(DefaultContext())
	if result != EffectAlreadySatisfied || err != nil || l.MemoryState() != MemoryUnknown || l.Baseline() != baseline {
		t.Fatalf("preserve = %v, %v", result, err)
	}
}

func TestLocalEnsureExclusionsAndRawExisting(t *testing.T) {
	dir := t.TempDir()
	ctx := Context{EnsurePolicy: policy.EnsureNone, PathSafetyPolicy: 99, ObservationPolicy: 0, WritePolicy: 99}
	var f Format[string, stringCodec]
	f.ComposePath(filepath.Join(dir, "format"))
	l := NewLink(filepath.Join(dir, "link"))
	for _, node := range []EnsurerWithResult{NewFile(filepath.Join(dir, "file")), NewDir(filepath.Join(dir, "dir")), NewExec(filepath.Join(dir, "exec")), &f, &l} {
		result, err := node.EnsureWithResult(ctx)
		if result != EnsureSkippedPolicy || err != nil {
			t.Fatalf("skip = %v, %v", result, err)
		}
	}
	path := filepath.Join(dir, "existing")
	if err := os.WriteFile(path, []byte("user"), 0600); err != nil {
		t.Fatal(err)
	}
	ctx = DefaultContext()
	ctx.WritePolicy = 99
	result, err := NewFile(path).EnsureWithResult(ctx)
	if result != EffectAlreadySatisfied || err != nil {
		t.Fatalf("existing = %v, %v", result, err)
	}
}

func TestLocalEnsureSlotRoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slot")
	s := NewSlot[struct{}](NewDir(path))
	result, err := s.EnsureWithResult(DefaultContext())
	if result != EnsureEnsured || err != nil {
		t.Fatalf("ensure = %v, %v", result, err)
	}
	if result, err = s.EnsureWithResult(DefaultContext()); result != EffectAlreadySatisfied || err != nil {
		t.Fatalf("repeat = %v, %v", result, err)
	}
}

func TestNodeEnsurePolicies(t *testing.T) {
	base := t.TempDir()
	dirAllowed := NewDir(filepath.Join(base, "dir-allowed"))
	dirDenied := NewDir(filepath.Join(base, "dir-denied"))
	fileAllowed := NewFile(filepath.Join(base, "file-allowed"))
	fileDenied := NewFile(filepath.Join(base, "file-denied"))

	if err := dirAllowed.Ensure(Context{DirMode: 0o755, EnsurePolicy: policy.EnsureDirs, PathSafetyPolicy: policy.RejectSymlinkParents}); err != nil {
		t.Fatalf("allowed Dir.Ensure() error = %v", err)
	}
	if err := dirDenied.Ensure(Context{DirMode: 0o755, EnsurePolicy: policy.EnsureFiles}); err != nil {
		t.Fatalf("denied Dir.Ensure() error = %v", err)
	}
	if _, err := os.Stat(dirAllowed.Path()); err != nil {
		t.Fatalf("allowed directory missing: %v", err)
	}
	if _, err := os.Stat(dirDenied.Path()); !os.IsNotExist(err) {
		t.Fatalf("denied directory stat error = %v, want not-exist", err)
	}

	if err := fileAllowed.Ensure(Context{FileMode: 0o644, EnsurePolicy: policy.EnsureFiles, PathSafetyPolicy: policy.RejectSymlinkParents, WritePolicy: policy.WriteDirect}); err != nil {
		t.Fatalf("allowed File.Ensure() error = %v", err)
	}
	if err := fileDenied.Ensure(Context{FileMode: 0o644, EnsurePolicy: policy.EnsureDirs}); err != nil {
		t.Fatalf("denied File.Ensure() error = %v", err)
	}
	if _, err := os.Stat(fileAllowed.Path()); err != nil {
		t.Fatalf("allowed file missing: %v", err)
	}
	if _, err := os.Stat(fileDenied.Path()); !os.IsNotExist(err) {
		t.Fatalf("denied file stat error = %v, want not-exist", err)
	}
}

var (
	_ EnsurerWithResult = Exec{}
	_ EnsurerWithResult = (*Exec)(nil)
	_ EnsurerWithResult = (*Format[map[string]string, testMapCodec])(nil)
)

func TestEnsureWithResultDirectCalls(t *testing.T) {
	t.Run("exec policy denied", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "exec")
		result, err := NewExec(path).EnsureWithResult(Context{EnsurePolicy: policy.EnsureFiles})
		if err != nil || result != EnsureSkippedPolicy {
			t.Fatalf("EnsureWithResult() = %v, %v; want skipped, nil", result, err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("os.Stat() error = %v, want not-exist", err)
		}
	})

	t.Run("exec only", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "exec")
		ctx := DefaultContext()
		ctx.EnsurePolicy = policy.EnsureExecs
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
		result, err := NewExec(path).EnsureWithResult(Context{EnsurePolicy: policy.EnsureNone})
		if err != nil || result != EnsureSkippedPolicy {
			t.Fatalf("EnsureWithResult() = %v, %v; want skipped, nil", result, err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("os.Stat() error = %v, want not-exist", err)
		}
	})

	t.Run("exec allowed", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "exec")
		result, err := NewExec(path).EnsureWithResult(DefaultContext())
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
		result, err := NewExec(filepath.Join(parent, "exec")).EnsureWithResult(DefaultContext())
		if result != EnsureFailed || err == nil {
			t.Fatalf("EnsureWithResult() = %v, %v; want failed, error", result, err)
		}
	})

	t.Run("format policy denied preserves state", func(t *testing.T) {
		f := testMapFile{}
		f.ComposePath(filepath.Join(t.TempDir(), "format.json"))
		f.Set(map[string]string{"kept": "value"})
		f.applyObservation(Observation{kind: expectFile, disk: DiskPresent})
		result, err := f.EnsureWithResult(Context{EnsurePolicy: policy.EnsureFiles})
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
		ctx := DefaultContext()
		ctx.EnsurePolicy = policy.EnsureStateful
		result, err := f.EnsureWithResult(ctx)
		if err != nil || result != EnsureEnsured {
			t.Fatalf("EnsureWithResult() = %v, %v; want ensured, nil", result, err)
		}
		if f.MustGet()["keep"] != "value" || f.MemoryState() != MemorySynced {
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
		result, err := f.EnsureWithResult(DefaultContext())
		if result != EnsureFailed || err == nil {
			t.Fatalf("EnsureWithResult() = %v, %v; want failed, error", result, err)
		}
	})
}

func TestEnsureWithResultDoesNotReport(t *testing.T) {
	var report Report
	ctx := DefaultContext()
	ctx.Reporter = &report
	exec := NewExec(filepath.Join(t.TempDir(), "exec"))
	file := testMapFile{}
	file.ComposePath(filepath.Join(t.TempDir(), "file"))
	for _, node := range []EnsurerWithResult{exec, &file} {
		if _, err := node.EnsureWithResult(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(report.Entries()) != 0 {
		t.Fatalf("direct hooks reported: %v", report.Entries())
	}
}
