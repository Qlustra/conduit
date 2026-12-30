package policy

import "testing"

func TestEnsureHelpers(t *testing.T) {
	p := EnsureNone.
		Allow(EnsureDirs | EnsureStateful).
		Deny(EnsureDirs)

	if p != EnsureStateful {
		t.Fatalf("policy = %v, want EnsureStateful", p)
	}
	if !p.Has(EnsureStateful) {
		t.Fatal("policy.Has(EnsureStateful) = false, want true")
	}
	if p.Has(EnsureDirs) {
		t.Fatal("policy.Has(EnsureDirs) = true, want false")
	}

	p = EnsureScaffold.Deny(EnsureDirs | EnsureFiles | EnsureExecs)
	if p != EnsureNone {
		t.Fatalf("policy after Deny(all scaffold bits) = %v, want EnsureNone", p)
	}

	p = EnsureNone.Allow(EnsureDirs | Ensure(1<<7))
	if p.Validate() == nil {
		t.Fatalf("policy with unknown bits = %v, want validation error", p)
	}
}

func TestEnsureRejectsMalformedRequestedBits(t *testing.T) {
	for _, initial := range []Ensure{0, EnsureNone, EnsureFiles} {
		for _, bits := range []Ensure{EnsureNone, EnsureNone | EnsureDirs, 1 << 7} {
			for _, result := range []Ensure{initial.Allow(bits), initial.Deny(bits)} {
				if result.Validate() == nil || result.Allow(EnsureFiles).Validate() == nil || result.Deny(EnsureDirs).Validate() == nil {
					t.Errorf("initial=%d bits=%d result=%d unexpectedly valid", initial, bits, result)
				}
			}
		}
	}
	if got := Ensure(0).Allow(EnsureFiles); got != EnsureFiles {
		t.Fatalf("zero builder = %d, want EnsureFiles", got)
	}
}

func TestPolicyValidators(t *testing.T) {
	if err := RejectSymlinkParents.Validate(); err != nil {
		t.Fatalf("RejectSymlinkParents.Validate() = %v", err)
	}
	if err := PathSafety(0).Validate(); err == nil {
		t.Fatal("PathSafety(0).Validate() = nil")
	}
	if err := WriteDirect.Validate(); err != nil {
		t.Fatalf("WriteDirect.Validate() = %v", err)
	}
	if err := Write(0).Validate(); err == nil {
		t.Fatal("Write(0).Validate() = nil")
	}
	if err := TempSystem.Validate(); err != nil {
		t.Fatalf("TempSystem.Validate() = %v", err)
	}
	if err := TempPlacement(0).Validate(); err == nil {
		t.Fatal("TempPlacement(0).Validate() = nil")
	}
	if err := ObserveAll.Validate(); err != nil {
		t.Fatalf("ObserveAll.Validate() = %v", err)
	}
	if err := Observation(0).Validate(); err == nil {
		t.Fatal("Observation(0).Validate() = nil")
	}
	if err := ConflictFail.Validate(); err != nil {
		t.Fatalf("ConflictFail.Validate() = %v", err)
	}
	if err := Conflict(0).Validate(); err == nil {
		t.Fatal("Conflict(0).Validate() = nil")
	}
	for _, valid := range []SaveExisting{SaveExistingPreserve, SaveExistingRequireBaseline, SaveExistingOverwrite} {
		if err := valid.Validate(); err != nil {
			t.Fatalf("SaveExisting(%d).Validate() = %v", valid, err)
		}
	}
	for _, bad := range []SaveExisting{0, 99} {
		if err := bad.Validate(); err == nil {
			t.Fatalf("SaveExisting(%d).Validate() = nil", bad)
		}
	}
	for _, valid := range []Open{OpenExisting, OpenOrCreate, OpenOrCreateExclusive} {
		if err := valid.Validate(); err != nil {
			t.Fatalf("Open(%d).Validate() = %v", valid, err)
		}
		if _, err := valid.Flags(); err != nil {
			t.Fatalf("Open(%d).Flags() = %v", valid, err)
		}
	}
	for _, bad := range []Open{0, 99} {
		if err := bad.Validate(); err == nil {
			t.Fatalf("Open(%d).Validate() = nil", bad)
		}
		if _, err := bad.Flags(); err == nil {
			t.Fatalf("Open(%d).Flags() = nil", bad)
		}
	}
	for _, valid := range []CopySymlink{CopySymlinkPreserve, CopySymlinkFollow, CopySymlinkReject} {
		if err := valid.Validate(); err != nil {
			t.Fatalf("CopySymlink(%d).Validate() = %v", valid, err)
		}
	}
	for _, bad := range []CopySymlink{0, 99} {
		if err := bad.Validate(); err == nil {
			t.Fatalf("CopySymlink(%d).Validate() = nil", bad)
		}
	}
	for _, valid := range []CopyOverwrite{CopyOverwriteFail, CopyOverwriteReplace} {
		if err := valid.Validate(); err != nil {
			t.Fatalf("CopyOverwrite(%d).Validate() = %v", valid, err)
		}
	}
	for _, bad := range []CopyOverwrite{0, 99} {
		if err := bad.Validate(); err == nil {
			t.Fatalf("CopyOverwrite(%d).Validate() = nil", bad)
		}
	}
}
