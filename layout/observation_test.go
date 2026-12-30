package layout

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit/policy"
)

func TestObservationCoverageAndBaseline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	var f testMapFile
	f.ComposePath(path)
	ctx := DefaultContext()
	ctx.ObservationPolicy = policy.ObserveSize
	first, err := f.Observe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if first.Coverage()&policy.ObserveChecksum != 0 {
		t.Fatal("unexpected checksum")
	}
	if err := f.AcceptBaseline(first); err != nil {
		t.Fatal(err)
	}
	ctx.ObservationPolicy = policy.ObserveChecksum
	second, err := f.Observe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := CompareObservations(first, second, policy.ObserveChecksum); err != nil || got != Unverifiable {
		t.Fatalf("strengthened relation = %v, %v", got, err)
	}
	if got, err := CompareObservations(first, second, policy.ObserveSize); err != nil || got != Aligned {
		t.Fatalf("size relation = %v, %v", got, err)
	}
	f.ClearContents()
	if f.Baseline() != first || f.Observation() != second {
		t.Fatal("clear changed evidence")
	}
	f.ComposePath(path)
	if f.Baseline().DiskState() != DiskUnknown || f.Observation().DiskState() != DiskUnknown {
		t.Fatal("rebind retained evidence")
	}
}

func TestLinkObservationAndDetachedView(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "link")
	if err := os.Symlink("missing", path); err != nil {
		t.Fatal(err)
	}
	l := NewLink(path)
	first, err := l.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if first.DiskState() != DiskPresent || first.Size() != int64(len("missing")) {
		t.Fatalf("unexpected link evidence: %+v", first)
	}
	if err := l.AcceptBaseline(first); err != nil {
		t.Fatal(err)
	}
	view, err := l.AsFileLink(DefaultContext().PathSafetyPolicy)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := view.Observe(DefaultContext()); err != nil {
		t.Fatal(err)
	}
	if l.Observation() != first || view.Observation().DiskState() != DiskMissing {
		t.Fatal("detached view changed original")
	}
	if l.Baseline() != first {
		t.Fatal("baseline changed")
	}
}

func TestSlotRootObservation(t *testing.T) {
	root := NewDir(t.TempDir())
	a := NewSlot[int](root)
	b := NewFileSlot[int](root)
	c := NewLinkSlot[Link](root)
	for _, slot := range []interface {
		Observe(Context) (Observation, error)
		Observation() Observation
		ComposePath(string)
	}{&a, &b, &c} {
		before := slot.Observation()
		if before.DiskState() != DiskUnknown {
			t.Fatal("unexpected initial evidence")
		}
		if _, err := slot.Observe(DefaultContext()); err != nil {
			t.Fatal(err)
		}
		if slot.Observation().DiskState() != DiskPresent {
			t.Fatal("root not updated")
		}
		slot.ComposePath(root.Path())
		if slot.Observation().DiskState() != DiskUnknown {
			t.Fatal("slot rebind retained root observation")
		}
	}
}

func TestObservationChangesAndErrors(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	if err := os.WriteFile(path, []byte("aaa"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := NewFile(path)
	first, err := f.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("bbb"), 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := f.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := CompareObservations(first, second, policy.ObserveChecksum); err != nil || got != Diverged {
		t.Fatalf("checksum relation = %v, %v", got, err)
	}
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	third, err := f.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := CompareObservations(second, third, policy.ObservePermissions); err != nil || got != Diverged {
		t.Fatalf("permissions relation = %v, %v", got, err)
	}
	ctx := DefaultContext()
	ctx.ObservationPolicy = 0
	if _, err := f.Observe(ctx); err == nil {
		t.Fatal("accepted invalid policy")
	}
	if f.Observation() != third {
		t.Fatal("failed acquisition changed evidence")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other", path); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Observe(DefaultContext()); err == nil {
		t.Fatal("accepted link as file")
	}
	if f.Observation() != third {
		t.Fatal("wrong-kind acquisition changed evidence")
	}
	missing := NewFile(filepath.Join(dir, "missing"))
	o, err := missing.Observe(DefaultContext())
	if err != nil || o.DiskState() != DiskMissing {
		t.Fatalf("missing: %+v, %v", o, err)
	}
}

func TestObservationRelationBoundaries(t *testing.T) {
	a := Observation{kind: expectFile, disk: DiskPresent, coverage: policy.ObserveSize, size: 1}
	b := Observation{kind: expectFile, disk: DiskPresent, coverage: policy.ObserveSize, size: 2}
	got, err := CompareObservations(a, b, policy.ObserveSize|policy.ObserveChecksum)
	if err != nil || got != Diverged {
		t.Fatalf("mismatch with missing coverage: %v, %v", got, err)
	}
	b.kind = expectLink
	if _, err := CompareObservations(a, b, policy.ObserveSize); err == nil {
		t.Fatal("accepted different kinds")
	}
	b = Observation{kind: expectFile, disk: DiskMissing}
	if got, _ := CompareObservations(a, b, policy.ObserveAll); got != Diverged {
		t.Fatal("presence mismatch")
	}
	if got, _ := CompareObservations(b, b, policy.ObserveAll); got != Aligned {
		t.Fatal("known absence")
	}
	if got, _ := CompareObservations(Observation{}, b, policy.ObserveAll); got != Unverifiable {
		t.Fatal("unknown presence")
	}
}

func TestObservationParentPolicyAndCopies(t *testing.T) {
	dir := t.TempDir()
	parent := filepath.Join(dir, "real")
	if err := os.Mkdir(parent, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(parent, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(parent, alias); err != nil {
		t.Fatal(err)
	}
	f := NewFile(filepath.Join(alias, "file"))
	if _, err := f.Observe(DefaultContext()); err == nil {
		t.Fatal("accepted symlink parent")
	}
	ctx := DefaultContext()
	ctx.PathSafetyPolicy = policy.FollowSymlinks
	old, err := f.Observe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	copy := f
	copy.ComposePath(filepath.Join(dir, "missing"))
	if _, err := copy.Observe(ctx); err != nil {
		t.Fatal(err)
	}
	if f.Observation() != old || copy.Observation().DiskState() != DiskMissing {
		t.Fatal("copied file state shared")
	}
	d := NewDir(parent)
	oldDir, err := d.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	dcopy := d
	dcopy.ComposePath(filepath.Join(dir, "missing"))
	if _, err := dcopy.Observe(DefaultContext()); err != nil {
		t.Fatal(err)
	}
	if d.Observation() != oldDir {
		t.Fatal("copied directory state shared")
	}
}

func TestLinkReferentAndRebind(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "link")
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	l := NewLink(path)
	first, err := l.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AcceptBaseline(first); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("different"), 0o600); err != nil {
		t.Fatal(err)
	}
	second, err := l.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if got, err := CompareObservations(first, second, policy.ObserveAll); err != nil || got != Aligned {
		t.Fatalf("referent affected link evidence: %v, %v", got, err)
	}
	l.ClearContents()
	if l.Observation() != second || l.Baseline() != first {
		t.Fatal("clear changed evidence")
	}
	l.ComposePath(path)
	if l.Observation().DiskState() != DiskUnknown || l.Baseline().DiskState() != DiskUnknown {
		t.Fatal("link rebind retained evidence")
	}
}

type failingObservationCodec struct{}

func (failingObservationCodec) Marshal(string) ([]byte, error)   { return nil, errors.New("marshal") }
func (failingObservationCodec) Unmarshal([]byte) (string, error) { return "", nil }

func TestFormatRejectsWrongKindWithoutPublishing(t *testing.T) {
	for _, kind := range []string{"directory", "link", "dangling"} {
		t.Run(kind, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "subject")
			if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
				t.Fatal(err)
			}
			var f testMapFile
			f.ComposePath(path)
			old, err := f.Observe(DefaultContext())
			if err != nil {
				t.Fatal(err)
			}
			if err := f.AcceptBaseline(old); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if kind == "directory" {
				err = os.Mkdir(path, 0o700)
			} else {
				err = os.Symlink("missing", path)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Observe(DefaultContext()); err == nil {
				t.Fatal("Observe accepted wrong kind")
			}
			if _, err := f.Load(DefaultContext()); err == nil {
				t.Fatal("Load accepted wrong kind")
			}
			if _, err := f.Save(DefaultContext()); err == nil {
				t.Fatal("Save accepted wrong kind")
			}
			if f.Observation() != old || f.Baseline() != old {
				t.Fatal("wrong-kind operation changed evidence")
			}
		})
	}
}

func TestSaveEncodeFailureKeepsBaseline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	var f Format[string, failingObservationCodec]
	f.ComposePath(path)
	old, err := f.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(old); err != nil {
		t.Fatal(err)
	}
	f.Set("new")
	if _, err := f.Save(DefaultContext()); err == nil {
		t.Fatal("marshal succeeded")
	}
	if f.Baseline() != old {
		t.Fatal("failure changed baseline")
	}
	if f.Observation() != old {
		t.Fatal("marshal failure discarded fresh observation")
	}
}

func TestLoadDoesNotAcceptBaseline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(path, []byte(`{"a":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var f testMapFile
	f.ComposePath(path)
	old, err := f.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"a":"new"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Load(DefaultContext()); err != nil {
		t.Fatal(err)
	}
	if f.Baseline() != old {
		t.Fatal("load changed baseline")
	}
}

func TestFormatObserveUpdatesDiskStateAndPreservesMemory(t *testing.T) {
	var f testMapFile
	f.ComposePath(filepath.Join(t.TempDir(), "missing.json"))
	f.Set(map[string]string{"stale": "value"})

	observation, err := f.Observe(DefaultContext())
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

	observation, err := f.Observe(DefaultContext())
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
