package layout

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qlustra/conduit/policy"
	"github.com/qlustra/conduit/scope"
)

func TestFuturePolicyContractsAndDefaults(t *testing.T) {
	c := DefaultContext()
	checks := []struct {
		name                 string
		valid, zero, invalid error
	}{
		{"observation", c.ObservationPolicy.Validate(), policy.Observation(0).Validate(), policy.Observation(128).Validate()},
		{"conflict", c.ConflictPolicy.Validate(), policy.Conflict(0).Validate(), policy.Conflict(99).Validate()},
		{"refresh stale", c.RefreshStalePolicy.Validate(), policy.RefreshStale(0).Validate(), policy.RefreshStale(99).Validate()},
		{"refresh content", c.RefreshContentPolicy.Validate(), policy.RefreshContent(0).Validate(), policy.RefreshContent(99).Validate()},
		{"load stale", c.LoadStalePolicy.Validate(), policy.LoadStale(0).Validate(), policy.LoadStale(99).Validate()},
		{"load unaccounted", c.LoadUnaccountedPolicy.Validate(), policy.LoadUnaccounted(0).Validate(), policy.LoadUnaccounted(99).Validate()},
		{"save existing", c.SaveExistingPolicy.Validate(), policy.SaveExisting(0).Validate(), policy.SaveExisting(99).Validate()},
		{"ensure", c.EnsurePolicy.Validate(), policy.Ensure(0).Validate(), (policy.EnsureNone | policy.EnsureFiles).Validate()},
	}
	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			if tc.valid != nil || tc.zero == nil || tc.invalid == nil {
				t.Fatalf("default=%v zero=%v invalid=%v", tc.valid, tc.zero, tc.invalid)
			}
		})
	}
	if c.ObservationPolicy != policy.ObserveAll || c.ConflictPolicy != policy.ConflictFail || c.RefreshStalePolicy != policy.RefreshStaleMark || c.RefreshContentPolicy != policy.RefreshContentOff || c.LoadStalePolicy != policy.LoadStaleIgnore || c.LoadUnaccountedPolicy != policy.LoadUnaccountedIgnore || c.SaveExistingPolicy != policy.SaveExistingRequireBaseline || c.TempFilePlacement != policy.TempSystem {
		t.Fatal("incorrect default profile")
	}
	for _, op := range []Operation{OpStatus, OpAcceptBaseline, OpValidate, OpEnsure, OpRefresh, OpLoad, OpSave, OpRender, OpSeed, OpClear, OpEmpty, OpReset} {
		if err := c.ValidateFor(op); err != nil {
			t.Fatalf("%s defaults: %v", op, err)
		}
	}
	if err := c.ValidateFor(Operation(255)); err == nil {
		t.Fatal("ValidateFor accepted unknown operation")
	}
	c.ConflictPolicy = 0
	if err := c.ValidateFor(OpRefresh); err != nil {
		t.Fatalf("content-off refresh: %v", err)
	}
	c.RefreshContentPolicy = policy.RefreshContentOn
	if err := c.ValidateFor(OpRefresh); err == nil {
		t.Fatal("content-on refresh accepted unspecified conflict policy")
	}
	if c.ValidateFor(OpLoad) == nil || c.ValidateFor(OpSave) == nil {
		t.Fatal("load/save accepted unspecified conflict policy")
	}
	c = DefaultContext()
	c.PathSafetyPolicy = 0
	for _, op := range []Operation{OpStatus, OpAcceptBaseline, OpValidate, OpEnsure, OpRefresh, OpLoad, OpSave} {
		if err := c.ValidateFor(op); err == nil {
			t.Errorf("ValidateFor(%s) accepted zero PathSafetyPolicy", op)
		}
	}
	c = DefaultContext()
	c.Scope = scope.Has("build").Descendant(scope.Has("log"))
	for _, op := range []Operation{OpStatus, OpAcceptBaseline, OpValidate, OpEnsure, OpRefresh, OpLoad, OpSave, OpRender, OpSeed, OpClear, OpEmpty, OpReset} {
		if err := c.ValidateFor(op); err != nil {
			t.Errorf("ValidateFor(%s) rejected valid Scope: %v", op, err)
		}
	}
	c.Scope = scope.Has("invalid name")
	for _, op := range []Operation{OpStatus, OpAcceptBaseline, OpValidate, OpEnsure, OpRefresh, OpLoad, OpSave, OpRender, OpSeed, OpClear, OpEmpty, OpReset} {
		if err := c.ValidateFor(op); err == nil {
			t.Errorf("ValidateFor(%s) accepted invalid Scope", op)
		}
	}
}

func TestValidateForOpEnsureAndOpSaveBitmasks(t *testing.T) {
	t.Run("ensure none ignores unrelated policies", func(t *testing.T) {
		ctx := Context{
			EnsurePolicy:      policy.EnsureNone,
			PathSafetyPolicy:  0,
			WritePolicy:       0,
			TempFilePlacement: 0,
			ObservationPolicy: 0,
		}
		if err := ctx.ValidateFor(OpEnsure); err != nil {
			t.Fatalf("EnsureNone rejected unrelated zero policies: %v", err)
		}
	})

	t.Run("ensure dirs requires path safety only", func(t *testing.T) {
		ctx := Context{
			EnsurePolicy:      policy.EnsureDirs,
			PathSafetyPolicy:  policy.RejectSymlinkParents,
			WritePolicy:       0,
			TempFilePlacement: 0,
			ObservationPolicy: 0,
		}
		if err := ctx.ValidateFor(OpEnsure); err != nil {
			t.Fatalf("EnsureDirs rejected unrelated zero write/observation policies: %v", err)
		}
		ctx.PathSafetyPolicy = 0
		if err := ctx.ValidateFor(OpEnsure); err == nil {
			t.Fatal("EnsureDirs accepted zero PathSafetyPolicy")
		}
	})

	for _, tc := range []struct {
		name string
		mask policy.Ensure
	}{
		{"files", policy.EnsureFiles},
		{"execs", policy.EnsureExecs},
		{"scaffold", policy.EnsureScaffold},
	} {
		t.Run("ensure "+tc.name+" requires write policies but not observation", func(t *testing.T) {
			ctx := Context{
				EnsurePolicy:      tc.mask,
				PathSafetyPolicy:  policy.RejectSymlinkParents,
				WritePolicy:       policy.WriteDirect,
				TempFilePlacement: 0,
				ObservationPolicy: 0,
			}
			if err := ctx.ValidateFor(OpEnsure); err != nil {
				t.Fatalf("ValidateFor(%s) failed with direct write and zero observation: %v", tc.name, err)
			}
			badWrite := ctx
			badWrite.WritePolicy = 0
			if err := badWrite.ValidateFor(OpEnsure); err == nil {
				t.Fatalf("ValidateFor(%s) accepted zero WritePolicy", tc.name)
			}
			badAtomic := ctx
			badAtomic.WritePolicy = policy.WriteAtomicReplace
			badAtomic.TempFilePlacement = 0
			if err := badAtomic.ValidateFor(OpEnsure); err == nil {
				t.Fatalf("ValidateFor(%s) accepted atomic write with zero TempFilePlacement", tc.name)
			}
			badTempDir := ctx
			badTempDir.WritePolicy = policy.WriteAtomicReplace
			badTempDir.TempFilePlacement = policy.TempDir
			if err := badTempDir.ValidateFor(OpEnsure); err == nil {
				t.Fatalf("ValidateFor(%s) accepted TempDir placement with empty TempDir", tc.name)
			}
		})
	}

	t.Run("ensure stateful requires path safety, write, and observation", func(t *testing.T) {
		ctx := Context{
			EnsurePolicy:      policy.EnsureStateful,
			PathSafetyPolicy:  policy.RejectSymlinkParents,
			WritePolicy:       policy.WriteDirect,
			ObservationPolicy: policy.ObserveAll,
		}
		if err := ctx.ValidateFor(OpEnsure); err != nil {
			t.Fatalf("EnsureStateful valid context failed: %v", err)
		}
		noObs := ctx
		noObs.ObservationPolicy = 0
		if err := noObs.ValidateFor(OpEnsure); err == nil {
			t.Fatal("EnsureStateful accepted zero ObservationPolicy")
		}
		noWrite := ctx
		noWrite.WritePolicy = 0
		if err := noWrite.ValidateFor(OpEnsure); err == nil {
			t.Fatal("EnsureStateful accepted zero WritePolicy")
		}
	})

	t.Run("save validates write and atomic staging upfront", func(t *testing.T) {
		ctx := DefaultContext()
		ctx.WritePolicy = 0
		if err := ctx.ValidateFor(OpSave); err == nil {
			t.Fatal("OpSave accepted zero WritePolicy")
		}
		ctx = DefaultContext()
		ctx.WritePolicy = policy.WriteDirect
		ctx.TempFilePlacement = 0
		if err := ctx.ValidateFor(OpSave); err != nil {
			t.Fatalf("OpSave direct write rejected zero TempFilePlacement: %v", err)
		}
		ctx = DefaultContext()
		ctx.WritePolicy = policy.WriteAtomicReplace
		ctx.TempFilePlacement = 0
		if err := ctx.ValidateFor(OpSave); err == nil {
			t.Fatal("OpSave atomic write accepted zero TempFilePlacement")
		}
		ctx = DefaultContext()
		ctx.WritePolicy = policy.WriteAtomicReplace
		ctx.TempFilePlacement = policy.TempDir
		ctx.TempDir = Dir{}
		if err := ctx.ValidateFor(OpSave); err == nil {
			t.Fatal("OpSave TempDir placement accepted empty TempDir")
		}
		ctx.TempDir = NewDir(t.TempDir())
		if err := ctx.ValidateFor(OpSave); err != nil {
			t.Fatalf("OpSave valid atomic TempDir rejected: %v", err)
		}
	})
}

func TestContextAllowsEnsure(t *testing.T) {
	file := NewFile("f")
	dir := NewDir("d")
	exec := NewExec("e")
	var format testMapFile
	link := NewLink("l")
	var slot Slot[int]
	var fileSlot FileSlot[int]
	var linkSlot LinkSlot[Link]

	for _, tc := range []struct {
		name    string
		p       policy.Ensure
		allowed []any
		denied  []any
	}{
		{
			name:    "files only",
			p:       policy.EnsureFiles,
			allowed: []any{file, &file},
			denied:  []any{dir, &dir, exec, &exec, format, &format, link, &link, &slot, &fileSlot, &linkSlot, struct{}{}},
		},
		{
			name:    "dirs only",
			p:       policy.EnsureDirs,
			allowed: []any{dir, &dir, &slot, &fileSlot, &linkSlot},
			denied:  []any{file, &file, exec, &exec, &format, &link},
		},
		{
			name:    "execs only",
			p:       policy.EnsureExecs,
			allowed: []any{exec, &exec},
			denied:  []any{file, &file, dir, &format, &link},
		},
		{
			name:    "stateful only",
			p:       policy.EnsureStateful,
			allowed: []any{format, &format, link, &link},
			denied:  []any{file, &file, dir, exec, &slot},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := DefaultContext()
			ctx.EnsurePolicy = tc.p
			for _, subject := range tc.allowed {
				if !ctx.AllowsEnsure(subject) {
					t.Errorf("AllowsEnsure(%T) = false, want true", subject)
				}
			}
			for _, subject := range tc.denied {
				if ctx.AllowsEnsure(subject) {
					t.Errorf("AllowsEnsure(%T) = true, want false", subject)
				}
			}
		})
	}
}

func TestRelevantPoliciesBeforeEffects(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "nested", "file")
	f := NewFile(path)
	for _, p := range []policy.Ensure{0, policy.EnsureNone | policy.EnsureFiles, 128} {
		c := DefaultContext()
		c.EnsurePolicy = p
		if err := f.Ensure(c); err == nil {
			t.Fatalf("ensure policy %d accepted", p)
		}
	}
	c := Context{EnsurePolicy: policy.EnsureNone, WritePolicy: 99, PathSafetyPolicy: 99, TempFilePlacement: 99}
	if err := f.Ensure(c); err != nil {
		t.Fatalf("irrelevant policies: %v", err)
	}
	for _, safety := range []policy.PathSafety{0, 99} {
		c = DefaultContext()
		c.PathSafetyPolicy = safety
		if err := f.Ensure(c); err == nil {
			t.Fatalf("path policy %d accepted", safety)
		}
	}
	for _, placement := range []policy.TempPlacement{0, 99} {
		c = DefaultContext()
		c.WritePolicy = policy.WriteAtomicReplace
		c.TempFilePlacement = placement
		if err := f.WriteBytes(nil, c); err == nil {
			t.Fatalf("placement %d accepted", placement)
		}
	}
	c = DefaultContext()
	c.WritePolicy = 0
	if err := f.WriteBytes(nil, c); err == nil {
		t.Fatal("zero write policy accepted")
	}
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected filesystem effect: %v", err)
	}
	c = DefaultContext()
	c.TempFilePlacement = 99
	if err := f.WriteBytes(nil, c); err != nil {
		t.Fatalf("direct write rejected irrelevant temp policy: %v", err)
	}
}

func TestEnsureNoneSkipsAllKindsWithoutIO(t *testing.T) {
	base := filepath.Join(t.TempDir(), "not-created")
	c := Context{EnsurePolicy: policy.EnsureNone, PathSafetyPolicy: 99, WritePolicy: 99, TempFilePlacement: 99}
	format := testMapFile{}
	format.ComposePath(filepath.Join(base, "format"))
	operations := []struct {
		name string
		run  func() error
	}{
		{"dir", func() error { return NewDir(filepath.Join(base, "dir")).Ensure(c) }},
		{"file", func() error { return NewFile(filepath.Join(base, "file")).Ensure(c) }},
		{"exec", func() error {
			result, err := NewExec(filepath.Join(base, "exec")).EnsureWithResult(c)
			if err == nil && result != EnsureSkippedPolicy {
				t.Errorf("exec result %v", result)
			}
			return err
		}},
		{"format", func() error {
			result, err := format.EnsureWithResult(c)
			if err == nil && result != EnsureSkippedPolicy {
				t.Errorf("format result %v", result)
			}
			return err
		}},
	}
	for _, op := range operations {
		t.Run(op.name, func(t *testing.T) {
			if err := op.run(); err != nil {
				t.Fatal(err)
			}
		})
	}
	if _, err := os.Stat(base); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected filesystem effect: %v", err)
	}
}

func TestCopyRejectsUnspecifiedPathPolicy(t *testing.T) {
	base := t.TempDir()
	src := NewFile(filepath.Join(base, "src"))
	if err := os.WriteFile(src.Path(), []byte("source"), 0o600); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(base, "dst")
	if err := src.CopyToPath(dst, CopyOptions{}); err == nil {
		t.Fatal("copy accepted unspecified path policy")
	}
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected destination: %v", err)
	}
}

func TestCopyAndAppendValidateBeforeSourceIO(t *testing.T) {
	base := t.TempDir()
	missing := filepath.Join(base, "missing-source")
	destination := filepath.Join(base, "destination")
	badPath := DefaultCopyOptions()
	badPath.PathSafetyPolicy = 0
	badSymlinks := DefaultCopyOptions()
	badSymlinks.Symlinks = policy.CopySymlink(99)
	for _, tc := range []struct {
		name string
		run  func() error
		want string
	}{
		{"file path", func() error { return NewFile(missing).CopyToPath(destination, badPath) }, "PathSafetyPolicy"},
		{"dir path", func() error { return NewDir(missing).CopyToPath(destination, badPath) }, "PathSafetyPolicy"},
		{"file symlinks", func() error { return NewFile(missing).CopyToPath(destination, badSymlinks) }, "symlink policy"},
		{"dir symlinks", func() error { return NewDir(missing).CopyToPath(destination, badSymlinks) }, "symlink policy"},
		{"append", func() error { return NewFile(destination).AppendFile(NewFile(missing), Context{}) }, "PathSafetyPolicy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want policy error containing %q", err, tc.want)
			}
		})
	}
}

func TestCopyInvalidSymlinkPolicyDoesNotMutateDestination(t *testing.T) {
	base := t.TempDir()
	src, dst := filepath.Join(base, "src"), filepath.Join(base, "dst")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "file"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("file", filepath.Join(src, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(dst, "keep")
	if err := os.WriteFile(keep, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	opts := DefaultCopyOptions()
	opts.Overwrite = policy.CopyOverwriteReplace
	opts.Symlinks = 99
	if err := NewDir(src).CopyToPath(dst, opts); err == nil {
		t.Fatal("invalid symlink policy accepted")
	}
	if b, err := os.ReadFile(keep); err != nil || string(b) != "old" {
		t.Fatalf("destination changed: %q, %v", b, err)
	}
}

func TestCompletionReportVocabulary(t *testing.T) {
	var report Report
	report.Record(Entry{Op: OpSave, Path: "saved", Result: EffectApplied})
	report.Record(Entry{Op: OpSave, Path: "kept", Result: EffectPreservedConflict})
	entries := report.Entries()
	if CompletionComplete == CompletionIncomplete || report.HasErrors() || len(entries) != 2 || !entries[1].IsSuccess() || !entries[1].IsSkipped() || entries[1].ResultName() != "preserved_conflict" {
		t.Fatalf("unexpected report: %#v", entries)
	}
	report.Record(Entry{Op: OpSave, Path: "failed", Result: EffectFailed, Err: errors.New("write failed")})
	if !report.HasErrors() {
		t.Fatal("execution failure not reported")
	}
}

func TestDefaultPresetFunctionsReturnFreshValues(t *testing.T) {
	ctx := DefaultContext()
	ctx.PathSafetyPolicy = policy.FollowSymlinks
	ctx.FileMode = 0o600
	if fresh := DefaultContext(); fresh.PathSafetyPolicy != policy.RejectSymlinkParents || fresh.FileMode != 0o644 {
		t.Fatalf("DefaultContext() mutated globally: %+v", fresh)
	}

	copyOpts := DefaultCopyOptions()
	copyOpts.PathSafetyPolicy = policy.FollowSymlinks
	copyOpts.Overwrite = policy.CopyOverwriteReplace
	if fresh := DefaultCopyOptions(); fresh.PathSafetyPolicy != policy.RejectSymlinkParents || fresh.Overwrite != policy.CopyOverwriteFail {
		t.Fatalf("DefaultCopyOptions() mutated globally: %+v", fresh)
	}

	runOpts := DefaultRunOptions()
	runOpts.PathSafetyPolicy = policy.FollowSymlinks
	if fresh := DefaultRunOptions(); fresh.PathSafetyPolicy != policy.RejectSymlinkParents {
		t.Fatalf("DefaultRunOptions() mutated globally: %+v", fresh)
	}
}
