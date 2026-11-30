package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExecValidateRejectsNonExecutableFile(t *testing.T) {
	var run Exec
	base := t.TempDir()
	run.ComposePath(filepath.Join(base, "bin", "run"))
	if err := os.MkdirAll(filepath.Dir(run.Path()), 0o755); err != nil {
		t.Fatalf("os.MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(run.Path(), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	err := run.Validate(ValidateOptions{})
	if err == nil {
		t.Fatal("Validate() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "not an executable regular file") {
		t.Fatalf("Validate() error = %v, want executable validation error", err)
	}
}

func TestFileLinkValidateRejectsDirectoryTarget(t *testing.T) {
	var link FileLink
	base := t.TempDir()
	link.ComposePath(filepath.Join(base, "config.link"))

	targetDir := filepath.Join(base, "target")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll() error = %v", err)
	}
	link.SetTarget("target")

	err := link.Validate(ValidateOptions{})
	if err == nil {
		t.Fatal("Validate() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "is not a file") {
		t.Fatalf("Validate() error = %v, want file-link validation error", err)
	}
}

func TestFileValidateRejectsSymlinkParentByDefault(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkBase := filepath.Join(base, "alias")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.Symlink(realDir, linkBase); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	var config File
	config.ComposePath(filepath.Join(linkBase, "config.json"))
	err := config.Validate(ValidateOptions{})
	if err == nil {
		t.Fatal("Validate() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "is a symlink") {
		t.Fatalf("Validate() error = %v, want parent-symlink error", err)
	}
}

func TestFileValidateCanFollowSymlinkParentWhenEnabled(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkBase := filepath.Join(base, "alias")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.Symlink(realDir, linkBase); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	var config File
	config.ComposePath(filepath.Join(linkBase, "config.json"))

	opts := ValidateOptions{PathSafetyPolicy: PathSafetyFollowSymlinks}
	if err := config.Validate(opts); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestExecValidateRejectsSymlinkLeaf(t *testing.T) {
	base := t.TempDir()
	targetPath := filepath.Join(base, "target.sh")

	if err := os.WriteFile(targetPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("os.WriteFile(target) error = %v", err)
	}

	var run Exec
	run.ComposePath(filepath.Join(base, "run.sh"))
	if err := os.Symlink(targetPath, run.Path()); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	err := run.Validate(ValidateOptions{})
	if err == nil {
		t.Fatal("Validate() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "is a symlink, not a file") {
		t.Fatalf("Validate() error = %v, want symlink-leaf error", err)
	}
}
