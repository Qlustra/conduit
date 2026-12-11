package layout

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFormatLegacyRejectsWrongKindWithoutPublishing(t *testing.T) {
	for _, kind := range []string{"directory", "link", "dangling"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "subject")
			if err := os.WriteFile(path, []byte(`{"a":"b"}`), 0o600); err != nil {
				t.Fatal(err)
			}
			var f testMapFile
			f.ComposePath(path)
			old, err := f.Observe(DefaultContext)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.AcceptBaseline(old); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			switch kind {
			case "directory":
				err = os.Mkdir(path, 0o700)
			case "link":
				target := filepath.Join(dir, "target")
				if err := os.WriteFile(target, []byte(`{}`), 0o600); err != nil {
					t.Fatal(err)
				}
				err = os.Symlink(target, path)
			case "dangling":
				err = os.Symlink("missing", path)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Scan(); err == nil {
				t.Fatal("Scan accepted wrong kind")
			}
			if _, err := f.Load(DefaultContext); err == nil {
				t.Fatal("Load accepted wrong kind")
			}
			if f.Observation() != old || f.Baseline() != old {
				t.Fatal("wrong-kind operation changed evidence")
			}
		})
	}
}

func TestLegacyPresenceSnapshotsCanBeAccepted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "subject")
	var f testMapFile
	f.ComposePath(path)
	previousFile := f.Baseline()
	checkFile := func(state DiskState) {
		t.Helper()
		if f.Baseline() != previousFile {
			t.Fatal("file operation implicitly changed baseline")
		}
		if f.Observation().DiskState() != state {
			t.Fatal("wrong file presence")
		}
		if f.Observation().Coverage() != 0 {
			t.Fatal("invented file facts")
		}
		if err := f.AcceptBaseline(f.Observation()); err != nil {
			t.Fatal(err)
		}
		previousFile = f.Baseline()
	}
	if _, err := f.Scan(); err != nil {
		t.Fatal(err)
	}
	checkFile(DiskMissing)
	if _, err := f.Load(DefaultContext); err != nil {
		t.Fatal(err)
	}
	checkFile(DiskMissing)
	f.Set(map[string]string{"a": "b"})
	if err := f.Save(DefaultContext); err != nil {
		t.Fatal(err)
	}
	checkFile(DiskPresent)
	if _, err := f.Scan(); err != nil {
		t.Fatal(err)
	}
	checkFile(DiskPresent)
	if _, err := f.Load(DefaultContext); err != nil {
		t.Fatal(err)
	}
	if f.Observation().DiskState() != DiskPresent || f.Baseline() != previousFile {
		t.Fatal("load evidence or baseline")
	}
	if err := f.AcceptBaseline(f.Observation()); err != nil {
		t.Fatal(err)
	}
	previousFile = f.Baseline()
	f.Set(map[string]string{"a": "c"})
	if _, err := f.Sync(DefaultContext); err != nil {
		t.Fatal(err)
	}
	checkFile(DiskPresent)
	if err := f.Delete(DefaultContext); err != nil {
		t.Fatal(err)
	}
	checkFile(DiskMissing)

	l := NewLink(path)
	previousLink := l.Baseline()
	checkLink := func(state DiskState) {
		t.Helper()
		if l.Baseline() != previousLink {
			t.Fatal("link operation implicitly changed baseline")
		}
		if l.Observation().DiskState() != state {
			t.Fatal("wrong link presence")
		}
		if l.Observation().Coverage() != 0 {
			t.Fatal("invented link facts")
		}
		if err := l.AcceptBaseline(l.Observation()); err != nil {
			t.Fatal(err)
		}
		previousLink = l.Baseline()
	}
	if _, err := l.Scan(); err != nil {
		t.Fatal(err)
	}
	checkLink(DiskMissing)
	if _, err := l.Load(DefaultContext); err != nil {
		t.Fatal(err)
	}
	checkLink(DiskMissing)
	l.SetTarget("missing")
	if _, err := l.Sync(DefaultContext); err != nil {
		t.Fatal(err)
	}
	checkLink(DiskPresent)
	if _, err := l.Scan(); err != nil {
		t.Fatal(err)
	}
	checkLink(DiskPresent)
	if _, err := l.Load(DefaultContext); err != nil {
		t.Fatal(err)
	}
	if l.Observation().DiskState() != DiskPresent || l.Baseline() != previousLink {
		t.Fatal("load evidence or baseline")
	}
	if err := l.AcceptBaseline(l.Observation()); err != nil {
		t.Fatal(err)
	}
	previousLink = l.Baseline()
	if err := l.Delete(DefaultContext); err != nil {
		t.Fatal(err)
	}
	checkLink(DiskMissing)
}

type failingObservationCodec struct{}

func (failingObservationCodec) Marshal(string) ([]byte, error)   { return nil, errors.New("marshal") }
func (failingObservationCodec) Unmarshal([]byte) (string, error) { return "", nil }

func TestSavePreflightKeepsEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	var f Format[string, failingObservationCodec]
	f.ComposePath(path)
	old, err := f.Observe(DefaultContext)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(old); err != nil {
		t.Fatal(err)
	}
	f.Set("new")
	ctx := DefaultContext
	ctx.WritePolicy = 0
	if err := f.Save(ctx); err == nil {
		t.Fatal("invalid policy accepted")
	}
	if f.Observation() != old || f.Baseline() != old {
		t.Fatal("policy failure changed evidence")
	}
	if err := f.Save(DefaultContext); err == nil {
		t.Fatal("marshal succeeded")
	}
	if f.Observation() != old || f.Baseline() != old {
		t.Fatal("marshal failure changed evidence")
	}

	var writable testMapFile
	writable.ComposePath(path)
	old, err = writable.Observe(DefaultContext)
	if err != nil {
		t.Fatal(err)
	}
	if err := writable.AcceptBaseline(old); err != nil {
		t.Fatal(err)
	}
	writable.Set(map[string]string{"x": "y"})
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writable.Save(DefaultContext); err == nil {
		t.Fatal("expected write failure")
	}
	if writable.Observation().DiskState() != DiskUnknown || writable.Baseline() != old {
		t.Fatal("write failure did not invalidate only current evidence")
	}
}
