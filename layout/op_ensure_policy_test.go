package layout

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit/policy"
)

func TestNodeEnsurePolicies(t *testing.T) {
	base := t.TempDir()
	dirAllowed := NewDir(filepath.Join(base, "dir-allowed"))
	dirDenied := NewDir(filepath.Join(base, "dir-denied"))
	fileAllowed := NewFile(filepath.Join(base, "file-allowed"))
	fileDenied := NewFile(filepath.Join(base, "file-denied"))

	if err := dirAllowed.Ensure(Context{DirMode: 0o755, EnsurePolicy: policy.EnsureDirs, PathSafetyPolicy: policy.RejectSymlinkParents}); err != nil {
		t.Fatalf("allowed Dir.Ensure() error = %v", err)
	}
	if err := dirDenied.Ensure(Context{DirMode: 0o755, EnsurePolicy: policy.EnsureFiles}); err != nil {
		t.Fatalf("denied Dir.Ensure() error = %v", err)
	}
	if _, err := os.Stat(dirAllowed.Path()); err != nil {
		t.Fatalf("allowed directory missing: %v", err)
	}
	if _, err := os.Stat(dirDenied.Path()); !os.IsNotExist(err) {
		t.Fatalf("denied directory stat error = %v, want not-exist", err)
	}

	if err := fileAllowed.Ensure(Context{FileMode: 0o644, EnsurePolicy: policy.EnsureFiles, PathSafetyPolicy: policy.RejectSymlinkParents, WritePolicy: policy.WriteDirect}); err != nil {
		t.Fatalf("allowed File.Ensure() error = %v", err)
	}
	if err := fileDenied.Ensure(Context{FileMode: 0o644, EnsurePolicy: policy.EnsureDirs}); err != nil {
		t.Fatalf("denied File.Ensure() error = %v", err)
	}
	if _, err := os.Stat(fileAllowed.Path()); err != nil {
		t.Fatalf("allowed file missing: %v", err)
	}
	if _, err := os.Stat(fileDenied.Path()); !os.IsNotExist(err) {
		t.Fatalf("denied file stat error = %v, want not-exist", err)
	}
}
