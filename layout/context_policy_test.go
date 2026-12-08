package layout

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFuturePolicyContractsAndDefaults(t *testing.T) {
	c := DefaultContext
	checks := []struct {
		name                 string
		valid, zero, invalid error
	}{
		{"observation", c.ObservationPolicy.Validate(), ObservationPolicy(0).Validate(), ObservationPolicy(128).Validate()},
		{"conflict", c.ConflictPolicy.Validate(), ConflictPolicy(0).Validate(), ConflictPolicy(99).Validate()},
		{"refresh stale", c.RefreshStalePolicy.Validate(), RefreshStalePolicy(0).Validate(), RefreshStalePolicy(99).Validate()},
		{"refresh content", c.RefreshContentPolicy.Validate(), RefreshContentPolicy(0).Validate(), RefreshContentPolicy(99).Validate()},
		{"load stale", c.LoadStalePolicy.Validate(), LoadStalePolicy(0).Validate(), LoadStalePolicy(99).Validate()},
		{"load unaccounted", c.LoadUnaccountedPolicy.Validate(), LoadUnaccountedPolicy(0).Validate(), LoadUnaccountedPolicy(99).Validate()},
		{"save existing", c.SaveExistingPolicy.Validate(), SaveExistingPolicy(0).Validate(), SaveExistingPolicy(99).Validate()},
		{"ensure", c.EnsurePolicy.validate(), EnsurePolicy(0).validate(), (EnsureNone | EnsureFiles).validate()},
	}
	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			if tc.valid != nil || tc.zero == nil || tc.invalid == nil {
				t.Fatalf("default=%v zero=%v invalid=%v", tc.valid, tc.zero, tc.invalid)
			}
		})
	}
	if c.ObservationPolicy != ObserveAll || c.ConflictPolicy != ConflictFail || c.RefreshStalePolicy != RefreshStaleMark || c.RefreshContentPolicy != RefreshContentOff || c.LoadStalePolicy != LoadStaleIgnore || c.LoadUnaccountedPolicy != LoadUnaccountedIgnore || c.SaveExistingPolicy != SaveExistingOverwrite || c.TempFilePlacement != TempFileSystem {
		t.Fatal("incorrect default profile")
	}
	for name, validate := range map[string]func() error{"status": c.validateStatusPolicies, "refresh": c.validateRefreshPolicies, "load": c.validateLoadPolicies, "save": c.validateSavePolicies} {
		if err := validate(); err != nil {
			t.Fatalf("%s defaults: %v", name, err)
		}
	}
	c.ConflictPolicy = 0
	if err := c.validateRefreshPolicies(); err != nil {
		t.Fatalf("content-off refresh: %v", err)
	}
	c.RefreshContentPolicy = RefreshContentOn
	if err := c.validateRefreshPolicies(); err == nil {
		t.Fatal("content-on refresh accepted unspecified conflict policy")
	}
	if c.validateLoadPolicies() == nil || c.validateSavePolicies() == nil {
		t.Fatal("load/save accepted unspecified conflict policy")
	}
}

func TestRelevantPoliciesBeforeEffects(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "nested", "file")
	f := NewFile(path)
	for _, p := range []EnsurePolicy{0, EnsureNone | EnsureFiles, 128} {
		c := DefaultContext
		c.EnsurePolicy = p
		if err := f.Ensure(c); err == nil {
			t.Fatalf("ensure policy %d accepted", p)
		}
	}
	c := Context{EnsurePolicy: EnsureNone, WritePolicy: 99, PathSafetyPolicy: 99, TempFilePlacement: 99}
	if err := f.Ensure(c); err != nil {
		t.Fatalf("irrelevant policies: %v", err)
	}
	for _, policy := range []PathSafetyPolicy{0, 99} {
		c = DefaultContext
		c.PathSafetyPolicy = policy
		if err := f.Ensure(c); err == nil {
			t.Fatalf("path policy %d accepted", policy)
		}
	}
	for _, placement := range []TempFilePlacement{0, 99} {
		c = DefaultContext
		c.WritePolicy = WriteAtomicReplace
		c.TempFilePlacement = placement
		if err := f.WriteBytes(nil, c); err == nil {
			t.Fatalf("placement %d accepted", placement)
		}
	}
	c = DefaultContext
	c.WritePolicy = 0
	if err := f.WriteBytes(nil, c); err == nil {
		t.Fatal("zero write policy accepted")
	}
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected filesystem effect: %v", err)
	}
	c = DefaultContext
	c.TempFilePlacement = 99
	if err := f.WriteBytes(nil, c); err != nil {
		t.Fatalf("direct write rejected irrelevant temp policy: %v", err)
	}
}

func TestEnsureNoneSkipsAllKindsWithoutIO(t *testing.T) {
	base := filepath.Join(t.TempDir(), "not-created")
	c := Context{EnsurePolicy: EnsureNone, PathSafetyPolicy: 99, WritePolicy: 99, TempFilePlacement: 99}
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
	badPath := DefaultCopyOptions
	badPath.PathSafetyPolicy = 0
	badSymlinks := DefaultCopyOptions
	badSymlinks.Symlinks = CopySymlinkPolicy(99)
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
	opts := DefaultCopyOptions
	opts.Overwrite = CopyOverwriteReplace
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
