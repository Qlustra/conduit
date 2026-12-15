package layout

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNodeEnsurePolicies(t *testing.T) {
	base := t.TempDir()
	dirAllowed := NewDir(filepath.Join(base, "dir-allowed"))
	dirDenied := NewDir(filepath.Join(base, "dir-denied"))
	fileAllowed := NewFile(filepath.Join(base, "file-allowed"))
	fileDenied := NewFile(filepath.Join(base, "file-denied"))

	if err := dirAllowed.Ensure(Context{DirMode: 0o755, EnsurePolicy: EnsureDirs, PathSafetyPolicy: PathSafetyRejectSymlinkParents}); err != nil {
		t.Fatalf("allowed Dir.Ensure() error = %v", err)
	}
	if err := dirDenied.Ensure(Context{DirMode: 0o755, EnsurePolicy: EnsureFiles}); err != nil {
		t.Fatalf("denied Dir.Ensure() error = %v", err)
	}
	if _, err := os.Stat(dirAllowed.Path()); err != nil {
		t.Fatalf("allowed directory missing: %v", err)
	}
	if _, err := os.Stat(dirDenied.Path()); !os.IsNotExist(err) {
		t.Fatalf("denied directory stat error = %v, want not-exist", err)
	}

	if err := fileAllowed.Ensure(Context{FileMode: 0o644, EnsurePolicy: EnsureFiles, PathSafetyPolicy: PathSafetyRejectSymlinkParents, WritePolicy: WriteDirect}); err != nil {
		t.Fatalf("allowed File.Ensure() error = %v", err)
	}
	if err := fileDenied.Ensure(Context{FileMode: 0o644, EnsurePolicy: EnsureDirs}); err != nil {
		t.Fatalf("denied File.Ensure() error = %v", err)
	}
	if _, err := os.Stat(fileAllowed.Path()); err != nil {
		t.Fatalf("allowed file missing: %v", err)
	}
	if _, err := os.Stat(fileDenied.Path()); !os.IsNotExist(err) {
		t.Fatalf("denied file stat error = %v, want not-exist", err)
	}
}

func TestEnsurePolicyHelpers(t *testing.T) {
	policy := EnsureNone.
		Allow(EnsureDirs | EnsureStateful).
		Deny(EnsureDirs)

	if policy != EnsureStateful {
		t.Fatalf("policy = %v, want EnsureStateful", policy)
	}
	if policy.Has(EnsureStateful) != true {
		t.Fatal("policy.Has(EnsureStateful) = false, want true")
	}
	if policy.Has(EnsureDirs) != false {
		t.Fatal("policy.Has(EnsureDirs) = true, want false")
	}

	policy = EnsureScaffold.Deny(EnsureDirs | EnsureFiles | EnsureExecs)
	if policy != EnsureNone {
		t.Fatalf("policy after Deny(all scaffold bits) = %v, want EnsureNone", policy)
	}

	policy = EnsureNone.Allow(EnsureDirs | EnsurePolicy(1<<7))
	if policy.validate() == nil {
		t.Fatalf("policy with unknown bits = %v, want validation error", policy)
	}
}

func TestEnsurePolicyRejectsMalformedRequestedBits(t *testing.T) {
	for _, initial := range []EnsurePolicy{0, EnsureNone, EnsureFiles} {
		for _, bits := range []EnsurePolicy{EnsureNone, EnsureNone | EnsureDirs, 1 << 7} {
			for _, result := range []EnsurePolicy{initial.Allow(bits), initial.Deny(bits)} {
				if result.validate() == nil || result.Allow(EnsureFiles).validate() == nil || result.Deny(EnsureDirs).validate() == nil {
					t.Errorf("initial=%d bits=%d result=%d unexpectedly valid", initial, bits, result)
				}
			}
		}
	}
	if got := EnsurePolicy(0).Allow(EnsureFiles); got != EnsureFiles {
		t.Fatalf("zero builder = %d, want EnsureFiles", got)
	}
}
