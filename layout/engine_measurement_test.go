package layout

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFileMeasurementIsIndependentAndDemandDriven(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	metadata, err := measureFile(path, false)
	if err != nil {
		t.Fatal(err)
	}
	if metadata.disk != DiskPresent || metadata.size != 4 || metadata.content || metadata.checksum != "" {
		t.Fatalf("unexpected metadata measurement: %+v", metadata)
	}
	if metadata.permissions != 0o600 {
		t.Fatalf("permissions = %v, want 0600", metadata.permissions)
	}
	content, err := measureFile(path, true)
	if err != nil {
		t.Fatal(err)
	}
	if !content.content || content.checksum == "" || content.permissions != metadata.permissions {
		t.Fatalf("unexpected content measurement: %+v", content)
	}
	if metadata.content || metadata.checksum != "" {
		t.Fatal("later acquisition changed earlier value")
	}
	missing, err := measureFile(path+"-missing", true)
	if err != nil || missing.disk != DiskMissing || !missing.content {
		t.Fatalf("missing measurement = %+v, %v", missing, err)
	}
}
