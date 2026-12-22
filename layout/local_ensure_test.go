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
	direct := DefaultContext
	atomic := DefaultContext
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
	ctx := DefaultContext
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
	if result, err := f.EnsureWithResult(DefaultContext); result != EnsureEnsured || err != nil {
		t.Fatalf("ensure = %v, %v", result, err)
	}
	if data, err := os.ReadFile(f.Path()); err != nil || string(data) != "cached" {
		t.Fatalf("content = %q, %v", data, err)
	}
	var bad Format[string, ensureFailCodec]
	bad.ComposePath(filepath.Join(dir, "bad"))
	bad.Set("value")
	if result, err := bad.EnsureWithResult(DefaultContext); result != EnsureFailed || !errors.Is(err, errEnsureCodec) {
		t.Fatalf("codec failure = %v, %v", result, err)
	}
	if bad.MemoryState() != MemoryDirty || bad.Baseline().DiskState() != DiskUnknown || bad.Observation().DiskState() != DiskMissing {
		t.Fatal("codec failure changed baseline or memory, or lost observation")
	}
	if err := os.WriteFile(bad.Path(), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if result, err := bad.EnsureWithResult(DefaultContext); result != EffectAlreadySatisfied || err != nil {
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
	ctx := DefaultContext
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
	result, err := l.EnsureWithResult(DefaultContext)
	if result != EnsureFailed || !errors.Is(err, ErrEnsureNoTarget) {
		t.Fatalf("no target = %v, %v", result, err)
	}
	l.SetTarget("missing")
	result, err = l.EnsureWithResult(DefaultContext)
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
	result, err = l.EnsureWithResult(DefaultContext)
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
	ctx = DefaultContext
	ctx.WritePolicy = 99
	result, err := NewFile(path).EnsureWithResult(ctx)
	if result != EffectAlreadySatisfied || err != nil {
		t.Fatalf("existing = %v, %v", result, err)
	}
}

func TestLocalEnsureSlotRoot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slot")
	s := NewSlot[struct{}](NewDir(path))
	result, err := s.EnsureWithResult(DefaultContext)
	if result != EnsureEnsured || err != nil {
		t.Fatalf("ensure = %v, %v", result, err)
	}
	if result, err = s.EnsureWithResult(DefaultContext); result != EffectAlreadySatisfied || err != nil {
		t.Fatalf("repeat = %v, %v", result, err)
	}
}
