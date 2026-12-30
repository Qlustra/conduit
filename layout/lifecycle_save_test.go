package layout

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit/policy"
)

type stringCodec struct{}

func (stringCodec) Marshal(s string) ([]byte, error)   { return []byte(s), nil }
func (stringCodec) Unmarshal(b []byte) (string, error) { return string(b), nil }

func TestSaveGuardAndConvergence(t *testing.T) {
	for _, tc := range []struct {
		name, disk, intent string
		conflict           policy.Conflict
		want               ResultCode
		hasErr             bool
	}{
		{"normal", "A", "B", policy.ConflictFail, EffectApplied, false},
		{"conflict", "X", "B", policy.ConflictFail, EffectFailed, true},
		{"converged", "X", "X", policy.ConflictFail, EffectAlreadySatisfied, false},
		{"prefer disk", "X", "B", policy.ConflictPreferDiskState, EffectPreservedConflict, false},
		{"prefer memory", "X", "B", policy.ConflictPreferMemoryState, EffectApplied, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state")
			if err := os.WriteFile(path, []byte("A"), 0o600); err != nil {
				t.Fatal(err)
			}
			var f Format[string, stringCodec]
			f.ComposePath(path)
			old, err := f.Observe(DefaultContext())
			if err != nil {
				t.Fatal(err)
			}
			if err := f.AcceptBaseline(old); err != nil {
				t.Fatal(err)
			}
			if tc.disk != "A" {
				if err := os.WriteFile(path, []byte(tc.disk), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			f.Set(tc.intent)
			ctx := DefaultContext()
			ctx.ConflictPolicy = tc.conflict
			result, err := f.Save(ctx)
			if result != tc.want || errors.Is(err, ErrSaveConflict) != tc.hasErr {
				t.Fatalf("got %v, %v", result, err)
			}
			if !tc.hasErr && err != nil {
				t.Fatal(err)
			}
			if tc.hasErr || result == EffectPreservedConflict {
				if f.Baseline() != old {
					t.Fatal("decline changed baseline")
				}
				result2, err2 := f.Save(ctx)
				if result2 != result || errors.Is(err2, ErrSaveConflict) != tc.hasErr {
					t.Fatal("retry changed outcome")
				}
			} else if f.Baseline().DiskState() != DiskPresent {
				t.Fatal("success did not accept evidence")
			}
		})
	}
}

func TestSaveEmptyAndCriteria(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "state")
	var f Format[string, stringCodec]
	f.ComposePath(path)
	if result, err := f.Save(DefaultContext()); err != nil || result != EffectApplied {
		t.Fatalf("%v %v", result, err)
	}
	if f.HasContent() || f.MemoryState() != MemorySynced || !f.HasKnownMemoryState() || f.IsDirty() {
		t.Fatal("empty intent did not sync without cached content")
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) != 0 {
		t.Fatalf("%q %v", data, err)
	}
	f.Clear()
	if f.HasContent() || f.MemoryState() != MemoryUnknown || f.HasKnownMemoryState() {
		t.Fatal("clear did not reset memory state")
	}
	if result, err := f.Save(DefaultContext()); err != nil || result != EffectAlreadySatisfied {
		t.Fatalf("%v %v", result, err)
	}
	if f.HasContent() || f.MemoryState() != MemorySynced || !f.HasKnownMemoryState() {
		t.Fatal("verified empty intent did not sync without cached content")
	}
	f.Set("")
	if result, err := f.Save(DefaultContext()); err != nil || result != EffectAlreadySatisfied || f.MemoryState() != MemorySynced || !f.HasContent() {
		t.Fatalf("%v %v", result, err)
	}

	weak := DefaultContext()
	weak.ObservationPolicy = policy.ObserveSize
	o, err := f.Observe(weak)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(o); err != nil {
		t.Fatal(err)
	}
	f.Set("x")
	if _, err := f.Save(DefaultContext()); !errors.Is(err, ErrSaveUnverifiable) {
		t.Fatalf("strengthened criteria: %v", err)
	}
	preferDisk := DefaultContext()
	preferDisk.ConflictPolicy = policy.ConflictPreferDiskState
	if result, err := f.Save(preferDisk); err != nil || result != EffectPreservedUnverifiable {
		t.Fatalf("unverifiable preservation: %v %v", result, err)
	}
	if f.Baseline() != o {
		t.Fatal("unverifiable decline advanced baseline")
	}
	if _, err := f.Save(weak); err != nil {
		t.Fatalf("reduced criteria: %v", err)
	}
}

func TestSaveMissingBaselineGuardsArrival(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	var f Format[string, stringCodec]
	f.ComposePath(path)
	missing, err := f.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(missing); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.Set("intended")
	if _, err := f.Save(DefaultContext()); !errors.Is(err, ErrSaveConflict) {
		t.Fatalf("%v", err)
	}
	if f.Baseline() != missing {
		t.Fatal("missing baseline changed")
	}
}

func TestSavePreserveAndFirstFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var f Format[string, stringCodec]
	f.ComposePath(path)
	f.Set("y")
	ctx := DefaultContext()
	ctx.SaveExistingPolicy = policy.SaveExistingPreserve
	if result, err := f.Save(ctx); err != nil || result != EffectPreservedPolicy {
		t.Fatalf("%v %v", result, err)
	}
	if f.Baseline().DiskState() != DiskUnknown {
		t.Fatal("preserve initialized baseline")
	}
	ctx.SaveExistingPolicy = policy.SaveExistingOverwrite
	ctx.WritePolicy = 0
	if _, err := f.Save(ctx); err == nil {
		t.Fatal("invalid write policy accepted")
	}
	if f.Baseline().DiskState() != DiskUnknown {
		t.Fatal("failure initialized baseline")
	}
	// DefaultContext uses SaveExistingRequireBaseline + ConflictFail, so an
	// unbaselined existing file is rejected as unverifiable.
	if result, err := f.Save(DefaultContext()); result != EffectFailed || !errors.Is(err, ErrSaveConflict) || !errors.Is(err, ErrSaveUnverifiable) {
		t.Fatalf("unbaselined Save(DefaultContext) = %v, %v; want ErrSaveUnverifiable", result, err)
	}
	if f.Baseline().DiskState() != DiskUnknown {
		t.Fatal("unverifiable rejection initialized baseline")
	}
	// PreferDiskState preserves unbaselined existing file as EffectPreservedUnverifiable.
	preferDisk := DefaultContext()
	preferDisk.ConflictPolicy = policy.ConflictPreferDiskState
	if result, err := f.Save(preferDisk); err != nil || result != EffectPreservedUnverifiable {
		t.Fatalf("unbaselined Save(PreferDiskState) = %v, %v; want EffectPreservedUnverifiable", result, err)
	}
	// Explicit SaveExistingOverwrite overwrites unbaselined existing file and establishes baseline.
	overwrite := DefaultContext()
	overwrite.SaveExistingPolicy = policy.SaveExistingOverwrite
	if result, err := f.Save(overwrite); err != nil || result != EffectApplied {
		t.Fatalf("unbaselined Save(SaveExistingOverwrite) = %v, %v; want EffectApplied", result, err)
	}
	if f.Baseline().DiskState() != DiskPresent {
		t.Fatal("SaveExistingOverwrite did not establish baseline")
	}
}

func TestSaveAbsentContentDeclineAndFailurePreserveMemory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(path, []byte("disk"), 0o600); err != nil {
		t.Fatal(err)
	}
	var f Format[string, stringCodec]
	f.ComposePath(path)
	ctx := DefaultContext()
	ctx.SaveExistingPolicy = policy.SaveExistingPreserve
	if result, err := f.Save(ctx); err != nil || result != EffectPreservedPolicy {
		t.Fatalf("%v %v", result, err)
	}
	ctx.SaveExistingPolicy = policy.SaveExistingOverwrite
	ctx.WritePolicy = 0
	if result, err := f.Save(ctx); err == nil || result != EffectFailed {
		t.Fatalf("%v %v", result, err)
	}
	if f.HasContent() || f.MemoryState() != MemoryUnknown || f.HasKnownMemoryState() {
		t.Fatal("decline or failure changed absent memory")
	}
}

func TestSaveInvalidWritePolicyRetainsBaseline(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	var f Format[string, stringCodec]
	f.ComposePath(path)
	old, err := f.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(old); err != nil {
		t.Fatal(err)
	}
	f.Set("new")
	ctx := DefaultContext()
	ctx.WritePolicy = 0
	if _, err := f.Save(ctx); err == nil {
		t.Fatal("invalid write policy accepted")
	}
	if f.Observation() != old || f.Baseline() != old || f.MemoryState() != MemoryDirty {
		t.Fatal("pre-mutation policy failure changed evidence or memory")
	}
}

func TestSaveInvalidWritePoliciesFailFastWithoutIO(t *testing.T) {
	for _, tc := range []struct {
		name      string
		configure func(*Context)
	}{
		{"write", func(ctx *Context) { ctx.WritePolicy = 0 }},
		{"staging", func(ctx *Context) { ctx.WritePolicy = policy.WriteAtomicReplace; ctx.TempFilePlacement = 0 }},
		{"tempdir", func(ctx *Context) {
			ctx.WritePolicy = policy.WriteAtomicReplace
			ctx.TempFilePlacement = policy.TempDir
			ctx.TempDir = Dir{}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state")
			if err := os.WriteFile(path, []byte("A"), 0o600); err != nil {
				t.Fatal(err)
			}
			var f Format[string, stringCodec]
			f.ComposePath(path)
			baseline, err := f.Observe(DefaultContext())
			if err != nil {
				t.Fatal(err)
			}
			if err := f.AcceptBaseline(baseline); err != nil {
				t.Fatal(err)
			}
			f.Set("B")
			if err := os.WriteFile(path, []byte("X"), 0o600); err != nil {
				t.Fatal(err)
			}
			ctx := DefaultContext()
			ctx.ConflictPolicy = policy.ConflictPreferMemoryState
			tc.configure(&ctx)
			result, err := f.Save(ctx)
			if result != EffectFailed || err == nil {
				t.Fatalf("%v %v", result, err)
			}
			if f.Observation() != baseline {
				t.Fatal("upfront policy validation unexpectedly performed IO and changed observation")
			}
			if f.Baseline() != baseline || f.MemoryState() != MemoryDirty {
				t.Fatal("baseline or memory changed")
			}
			if value, ok := f.Get(); !ok || value != "B" {
				t.Fatalf("cache = %q, %v", value, ok)
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != "X" {
				t.Fatalf("disk = %q, %v", data, err)
			}
		})
	}
}

func TestSaveDirectWriteIgnoresTempPlacement(t *testing.T) {
	for _, converged := range []bool{false, true} {
		t.Run(map[bool]string{false: "preserved", true: "converged"}[converged], func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state")
			if err := os.WriteFile(path, []byte("disk"), 0o600); err != nil {
				t.Fatal(err)
			}
			var f Format[string, stringCodec]
			f.ComposePath(path)
			f.Set("memory")
			if converged {
				f.Set("disk")
			}
			ctx := DefaultContext()
			ctx.WritePolicy = policy.WriteDirect
			ctx.TempFilePlacement = 0
			ctx.SaveExistingPolicy = policy.SaveExistingPreserve
			want := EffectPreservedPolicy
			if converged {
				want = EffectAlreadySatisfied
			}
			if got, err := f.Save(ctx); err != nil || got != want {
				t.Fatalf("%v %v", got, err)
			}
		})
	}
}

func TestSaveAtomicStagingFailureRetainsBaseline(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "file")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	var f Format[string, stringCodec]
	f.ComposePath(path)
	o, err := f.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(o); err != nil {
		t.Fatal(err)
	}
	f.Set("new")
	block := filepath.Join(root, "not-a-directory")
	if err := os.WriteFile(block, []byte("block"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx := DefaultContext()
	ctx.WritePolicy = policy.WriteAtomicReplace
	ctx.TempFilePlacement = policy.TempDir
	ctx.TempDir = NewDir(block)
	if result, err := f.Save(ctx); result != EffectFailed || err == nil {
		t.Fatalf("%v %v", result, err)
	}
	if f.Baseline() != o || f.Observation() != o || f.MemoryState() != MemoryDirty {
		t.Fatal("failed write changed evidence or memory")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "old" {
		t.Fatalf("%q %v", data, err)
	}
}

func TestLinkSaveFailureRetainsFreshObservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "link")
	var l Link
	l.ComposePath(path)
	baseline, err := l.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AcceptBaseline(baseline); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("old", path); err != nil {
		t.Fatal(err)
	}
	l.SetTarget("invalid\x00target")
	ctx := DefaultContext()
	ctx.ConflictPolicy = policy.ConflictPreferMemoryState
	result, err := l.Save(ctx)
	if result != EffectFailed || err == nil {
		t.Fatalf("%v %v", result, err)
	}
	if l.Observation().DiskState() != DiskPresent || l.Baseline() != baseline || l.MemoryState() != MemoryDirty || l.MustTarget() != "invalid\x00target" {
		t.Fatal("failure did not retain fresh observation, baseline, and target")
	}
}

func TestFormatWriteRetainsObservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	var f Format[string, stringCodec]
	f.ComposePath(path)
	o, err := f.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(o); err != nil {
		t.Fatal(err)
	}
	f.Set("cached")
	if err := f.Write("written", DefaultContext()); err != nil {
		t.Fatal(err)
	}
	if f.Observation() != o || f.Baseline() != o || f.MemoryState() != MemoryDirty || f.MustGet() != "cached" {
		t.Fatal("successful direct write changed retained state")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := f.Write("fails", DefaultContext()); err == nil {
		t.Fatal("expected direct write failure")
	}
	if f.Observation() != o || f.Baseline() != o || f.MemoryState() != MemoryDirty || f.MustGet() != "cached" {
		t.Fatal("failed direct write changed retained state")
	}
}

func TestSaveDirectWritePermissionFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("old"), 0o400); err != nil {
		t.Fatal(err)
	}
	if probe, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
		probe.Close()
		t.Skip("filesystem permits writing the read-only file")
	} else if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	var f Format[string, stringCodec]
	f.ComposePath(path)
	baseline, err := f.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(baseline); err != nil {
		t.Fatal(err)
	}
	f.Set("new")
	result, err := f.Save(DefaultContext())
	if result != EffectFailed || !errors.Is(err, os.ErrPermission) {
		t.Fatalf("%v %v", result, err)
	}
	if f.Baseline() != baseline || f.Observation() != baseline || f.MemoryState() != MemoryDirty {
		t.Fatal("failed direct write changed protective or memory state")
	}
}

func TestSavePostWriteObservationPermissionFailure(t *testing.T) {
	root := t.TempDir()
	probe := filepath.Join(root, "probe")
	if err := os.WriteFile(probe, []byte("x"), 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(probe); err == nil {
		t.Skip("filesystem permits reading mode-000 files")
	} else if !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
	for _, acceptMissing := range []bool{false, true} {
		t.Run(map[bool]string{false: "first-use", true: "missing-baseline"}[acceptMissing], func(t *testing.T) {
			path := filepath.Join(root, map[bool]string{false: "first", true: "missing"}[acceptMissing])
			var f Format[string, stringCodec]
			f.ComposePath(path)
			if acceptMissing {
				missing, err := f.Observe(DefaultContext())
				if err != nil {
					t.Fatal(err)
				}
				if err := f.AcceptBaseline(missing); err != nil {
					t.Fatal(err)
				}
			}
			old := f.Baseline()
			f.Set("written")
			ctx := DefaultContext()
			ctx.FileMode = 0
			result, err := f.Save(ctx)
			if result != EffectFailed || !errors.Is(err, os.ErrPermission) {
				t.Fatalf("%v %v", result, err)
			}
			if f.Baseline() != old || f.Observation().DiskState() != DiskMissing || f.MemoryState() != MemoryDirty {
				t.Fatal("failed post-write observation did not retain pre-write evidence and state")
			}
			info, err := os.Stat(path)
			if err != nil || info.Size() != int64(len("written")) {
				t.Fatalf("written effect: %v %v", info, err)
			}
		})
	}
	t.Run("absent-content", func(t *testing.T) {
		path := filepath.Join(root, "empty")
		var f Format[string, stringCodec]
		f.ComposePath(path)
		ctx := DefaultContext()
		ctx.FileMode = 0
		result, err := f.Save(ctx)
		if result != EffectFailed || !errors.Is(err, os.ErrPermission) {
			t.Fatalf("%v %v", result, err)
		}
		if f.HasContent() || f.MemoryState() != MemoryUnknown || f.HasKnownMemoryState() || f.Baseline().DiskState() != DiskUnknown || f.Observation().DiskState() != DiskMissing {
			t.Fatal("post-write failure changed absent memory or baseline")
		}
		if info, err := os.Stat(path); err != nil || info.Size() != 0 {
			t.Fatalf("written effect: %v %v", info, err)
		}
	})
}
