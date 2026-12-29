//go:build unix

package fsys

import (
	"path/filepath"
	"syscall"
	"testing"
)

func TestMeasureFileRejectsFIFOWithoutBlocking(t *testing.T) {
	fifoPath := filepath.Join(t.TempDir(), "pipe")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}
	for _, withChecksum := range []bool{false, true} {
		if _, err := MeasureFile(fifoPath, withChecksum, nil); err == nil {
			t.Fatalf("MeasureFile(fifo, checksum=%v) succeeded, want error", withChecksum)
		}
	}
}
