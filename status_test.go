package conduit_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
)

func TestStatusPreservesContentAndBaseline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.json")
	if err := os.WriteFile(path, []byte(`{"value":"disk"}`), 0600); err != nil {
		t.Fatal(err)
	}
	f := &formats.JSONFile[map[string]string]{}
	f.ComposePath(path)
	f.Set(map[string]string{"value": "memory"})
	baseline, err := f.Observe(layout.DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(baseline); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"value":"changed"}`), 0600); err != nil {
		t.Fatal(err)
	}
	report := &layout.Report{}
	ctx := layout.DefaultContext()
	ctx.Reporter = report
	completion, err := conduit.Status(f, ctx)
	if err != nil || completion != layout.CompletionComplete {
		t.Fatalf("%v, %v", completion, err)
	}
	value, ok := f.Get()
	if !ok || value["value"] != "memory" {
		t.Fatalf("content changed: %v", value)
	}
	if f.Baseline() != baseline {
		t.Fatal("baseline changed")
	}
	if f.Observation().Checksum() == baseline.Checksum() {
		t.Fatal("observation was not refreshed")
	}
	if report.Len() != 1 || report.Entries()[0].Op != layout.OpStatus {
		t.Fatalf("report: %v", report.Entries())
	}
}
