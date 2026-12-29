//go:build unix

package copy

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/qlustra/conduit/policy"
)

func TestDirCopyRejectsSpecialFilesWithoutBlocking(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	fifoPath := filepath.Join(src, "pipe")
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Skipf("mkfifo unavailable: %v", err)
	}

	dst := filepath.Join(base, "dst")
	if err := Dir(src, dst, testCopyOptions()); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("Dir(with fifo) = %v, want unsupported-entry error", err)
	}

	// Also reject symlink-to-FIFO under CopySymlinkFollow.
	srcLink := filepath.Join(base, "src-link")
	if err := os.Mkdir(srcLink, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(fifoPath, filepath.Join(srcLink, "pipe-link")); err != nil {
		t.Fatal(err)
	}
	opts := testCopyOptions()
	opts.Symlinks = policy.CopySymlinkFollow
	if err := Dir(srcLink, filepath.Join(base, "dst-link"), opts); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Fatalf("Dir(follow symlink to fifo) = %v, want non-regular error", err)
	}
}
