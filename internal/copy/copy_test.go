package copy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qlustra/conduit/policy"
)

func testCopyOptions() Options {
	return Options{
		Overwrite:       policy.CopyOverwriteFail,
		Symlinks:        policy.CopySymlinkPreserve,
		Safety:          policy.RejectSymlinkParents,
		PreserveMode:    true,
		DefaultFileMode: 0o644,
		DefaultDirMode:  0o755,
	}
}

func TestDirRejectsRelativeAbsoluteAndSymlinkSelfContainment(t *testing.T) {
	base := t.TempDir()
	src := filepath.Join(base, "project")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "file.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Relative src vs absolute dst inside src.
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(base); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	dstAbs := filepath.Join(src, "nested", "copy")
	if err := Dir("project", dstAbs, testCopyOptions()); err == nil || !strings.Contains(err.Error(), "inside source") {
		t.Fatalf("Dir(relative, abs inside src) = %v, want inside-source error", err)
	}

	// Symlinked dst parent resolving inside src (with FollowSymlinks enabled).
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(src, alias); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	opts := testCopyOptions()
	opts.Safety = policy.FollowSymlinks
	if err := Dir(src, filepath.Join(alias, "sub"), opts); err == nil || !strings.Contains(err.Error(), "inside source") {
		t.Fatalf("Dir(src, symlink-to-src/sub) = %v, want inside-source error", err)
	}
	if err := Dir(src, alias, opts); err == nil {
		t.Fatal("Dir(src, symlink-to-src) succeeded, want error")
	}
}

func TestCopyRejectsSourceSymlinkParentUnderRejectPolicy(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	srcFile := filepath.Join(realDir, "a.txt")
	if err := os.WriteFile(srcFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	srcSub := filepath.Join(realDir, "sub")
	if err := os.Mkdir(srcSub, 0o755); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(realDir, alias); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	opts := testCopyOptions()
	if err := File(filepath.Join(alias, "a.txt"), filepath.Join(base, "out.txt"), opts); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("File(symlink parent src) = %v, want symlink-parent error", err)
	}
	if err := Dir(filepath.Join(alias, "sub"), filepath.Join(base, "out-dir"), opts); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("Dir(symlink parent src) = %v, want symlink-parent error", err)
	}

	opts.Safety = policy.FollowSymlinks
	if err := File(filepath.Join(alias, "a.txt"), filepath.Join(base, "out.txt"), opts); err != nil {
		t.Fatalf("File(FollowSymlinks) error = %v", err)
	}
	if err := Dir(filepath.Join(alias, "sub"), filepath.Join(base, "out-dir"), opts); err != nil {
		t.Fatalf("Dir(FollowSymlinks) error = %v", err)
	}
}
