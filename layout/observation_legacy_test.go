package layout

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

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
			if kind == "directory" {
				err = os.Mkdir(path, 0o700)
			} else {
				err = os.Symlink("missing", path)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.Observe(DefaultContext); err == nil {
				t.Fatal("Observe accepted wrong kind")
			}
			if _, err := f.Load(DefaultContext); err == nil {
				t.Fatal("Load accepted wrong kind")
			}
			if _, err := f.Save(DefaultContext); err == nil {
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
	old, err := f.Observe(DefaultContext)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(old); err != nil {
		t.Fatal(err)
	}
	f.Set("new")
	if _, err := f.Save(DefaultContext); err == nil {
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
	old, err := f.Observe(DefaultContext)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(old); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"a":"new"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Load(DefaultContext); err != nil {
		t.Fatal(err)
	}
	if f.Baseline() != old {
		t.Fatal("load changed baseline")
	}
}
