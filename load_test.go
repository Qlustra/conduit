package conduit_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

func TestLoadConflictPoliciesAndEvidence(t *testing.T) {
	for _, tc := range []struct {
		name     string
		conflict policy.Conflict
		want     layout.Completion
		hasErr   bool
		value    string
	}{
		{"fail", policy.ConflictFail, layout.CompletionIncomplete, true, "memory"},
		{"memory", policy.ConflictPreferMemoryState, layout.CompletionIncomplete, false, "memory"},
		{"disk", policy.ConflictPreferDiskState, layout.CompletionComplete, false, "disk"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "f.json")
			if err := os.WriteFile(path, []byte(`"disk"`), 0600); err != nil {
				t.Fatal(err)
			}
			var f formats.JSONFile[string]
			f.ComposePath(path)
			baseline, err := f.Observe(layout.DefaultContext())
			if err != nil {
				t.Fatal(err)
			}
			if err := f.AcceptBaseline(baseline); err != nil {
				t.Fatal(err)
			}
			f.Set("memory")
			ctx := layout.DefaultContext()
			ctx.ConflictPolicy = tc.conflict
			r := &layout.Report{}
			ctx.Reporter = r
			got, err := conduit.Load(&f, ctx)
			if got != tc.want || errors.Is(err, layout.ErrLoadConflict) != tc.hasErr {
				t.Fatalf("%v, %v", got, err)
			}
			if f.MustGet() != tc.value || f.Baseline() != baseline {
				t.Fatal("content or baseline changed unexpectedly")
			}
			if r.Len() != 1 {
				t.Fatalf("report: %#v", r.Entries())
			}
		})
	}
}

func TestLoadDirtyEqualAndStalePolicies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.json")
	var f formats.JSONFile[string]
	f.ComposePath(path)
	f.Set("same")
	// JSONFile's encoder includes a newline; compare the exact encoded intent.
	if err := os.WriteFile(path, []byte("\"same\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := conduit.Load(&f, layout.DefaultContext()); err != nil || got != layout.CompletionComplete {
		t.Fatalf("equal %v %v", got, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	for _, stale := range []policy.LoadStale{policy.LoadStaleIgnore, policy.LoadStaleClear, policy.LoadStaleFail} {
		f.Set("dirty")
		ctx := layout.DefaultContext()
		ctx.LoadStalePolicy = stale
		ctx.ConflictPolicy = policy.ConflictPreferMemoryState
		got, err := conduit.Load(&f, ctx)
		switch stale {
		case policy.LoadStaleIgnore:
			if err != nil || got != layout.CompletionIncomplete || f.MustGet() != "dirty" {
				t.Fatalf("ignore %v %v", got, err)
			}
		case policy.LoadStaleClear:
			if err != nil || got != layout.CompletionComplete || f.HasContent() {
				t.Fatalf("clear %v %v", got, err)
			}
		case policy.LoadStaleFail:
			if !errors.Is(err, layout.ErrLoadStale) || got != layout.CompletionIncomplete || f.MustGet() != "dirty" {
				t.Fatalf("fail %v %v", got, err)
			}
		}
	}
}

func TestLoadWholeViewPreflightAndNoAdoption(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "file.json")
	if err := os.WriteFile(path, []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "slot"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "slot", "extra"), []byte("2"), 0600); err != nil {
		t.Fatal(err)
	}
	var view struct {
		File formats.JSONFile[int]                  `conduit:"format" path:"file.json"`
		Slot layout.FileSlot[formats.JSONFile[int]] `conduit:"file-slot" path:"slot"`
	}
	if err := conduit.ComposeLayout(root, &view); err != nil {
		t.Fatal(err)
	}
	ctx := layout.DefaultContext()
	ctx.LoadUnaccountedPolicy = policy.LoadUnaccountedFail
	report := &layout.Report{}
	ctx.Reporter = report
	if _, err := conduit.Load(&view, ctx); !errors.Is(err, layout.ErrLoadUnaccounted) || !errors.Is(err, layout.ErrLoadPreflight) {
		t.Fatalf("preflight: %v", err)
	}
	if report.Len() != 1 || !errors.Is(report.Entries()[0].Err, layout.ErrLoadPreflight) ||
		!errors.Is(report.Entries()[0].Err, layout.ErrLoadUnaccounted) {
		t.Fatalf("preflight report: %#v", report.Entries())
	}
	if view.File.HasContent() || view.Slot.Len() != 0 {
		t.Fatal("preflight installed content or adopted member")
	}
	ctx.LoadUnaccountedPolicy = policy.LoadUnaccountedIgnore
	if result, err := conduit.Load(&view, ctx); err != nil || result != layout.CompletionComplete {
		t.Fatalf("load: %v %v", result, err)
	}
	if view.File.MustGet() != 1 || view.Slot.Len() != 0 {
		t.Fatal("bad installation or adoption")
	}
}

type panicLoad struct{ layout.File }

func (*panicLoad) Load(layout.Context) (layout.ResultCode, error) { panic("load boom") }

type errorLoad struct{ layout.File }

func (*errorLoad) Load(layout.Context) (layout.ResultCode, error) {
	return layout.EffectFailed, opFailure
}

func TestLoadRetainsErrorIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	f := &errorLoad{}
	f.ComposePath(path)
	ctx := layout.DefaultContext()
	report := &layout.Report{}
	ctx.Reporter = report
	result, err := conduit.Load(f, ctx)
	if result != layout.CompletionIncomplete || !errors.Is(err, opFailure) || errors.Is(err, layout.ErrLoadPreflight) ||
		report.Len() != 1 || !errors.Is(report.Entries()[0].Err, opFailure) ||
		errors.Is(report.Entries()[0].Err, layout.ErrLoadPreflight) {
		t.Fatalf("%v, %v, %#v", result, err, report.Entries())
	}
}

func TestLoadPanicReporting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	f := &panicLoad{}
	f.ComposePath(path)
	ctx := layout.DefaultContext()
	r := &layout.Report{}
	ctx.Reporter = r
	got, err := conduit.Load(f, ctx)
	if got != layout.CompletionIncomplete || err == nil || !strings.Contains(err.Error(), "load boom") || r.Len() != 1 || r.Entries()[0].Result != layout.EffectFailed {
		t.Fatalf("%v %v %#v", got, err, r.Entries())
	}
}

type removeAfterLoad struct {
	formats.JSONFile[int]
	remove string
}

func (f *removeAfterLoad) Load(ctx layout.Context) (layout.ResultCode, error) {
	result, err := f.JSONFile.Load(ctx)
	if err != nil {
		return result, err
	}
	return result, os.Remove(f.remove)
}

func TestLoadPreflightAndLaterDisappearance(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	if err := os.WriteFile(first, []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	var view struct {
		First  removeAfterLoad       `conduit:"format" path:"first"`
		Second formats.JSONFile[int] `conduit:"format" path:"second"`
	}
	if err := conduit.ComposeLayout(root, &view); err != nil {
		t.Fatal(err)
	}
	view.First.remove = second
	ctx := layout.DefaultContext()
	ctx.LoadStalePolicy = policy.LoadStaleFail
	report := &layout.Report{}
	ctx.Reporter = report
	if _, err := conduit.Load(&view, ctx); !errors.Is(err, layout.ErrLoadStale) ||
		!errors.Is(err, layout.ErrLoadPreflight) || view.First.HasContent() {
		t.Fatalf("preflight: %v", err)
	}
	if report.Len() != 1 || !errors.Is(report.Entries()[0].Err, layout.ErrLoadPreflight) ||
		!errors.Is(report.Entries()[0].Err, layout.ErrLoadStale) {
		t.Fatalf("preflight report: %#v", report.Entries())
	}
	if err := os.WriteFile(second, []byte("2"), 0600); err != nil {
		t.Fatal(err)
	}
	if result, err := conduit.Load(&view, ctx); !errors.Is(err, layout.ErrLoadStale) ||
		errors.Is(err, layout.ErrLoadPreflight) || result != layout.CompletionIncomplete {
		t.Fatalf("apply: %v %v", result, err)
	}
	if !view.First.HasContent() || view.Second.HasContent() {
		t.Fatal("expected partial application")
	}
}

func TestLoadReobservesNonContentSubjectsAfterPreflight(t *testing.T) {
	for _, kind := range []string{"file", "dir", "slot"} {
		for _, stale := range []policy.LoadStale{
			policy.LoadStaleFail, policy.LoadStaleIgnore, policy.LoadStaleClear,
		} {
			t.Run(fmt.Sprintf("%s/%d", kind, stale), func(t *testing.T) {
				root := t.TempDir()
				for _, name := range []string{"file", "first"} {
					if err := os.WriteFile(filepath.Join(root, name), []byte("1"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				for _, name := range []string{"dir", "slot"} {
					if err := os.Mkdir(filepath.Join(root, name), 0700); err != nil {
						t.Fatal(err)
					}
				}
				var view struct {
					First removeAfterLoad                        `conduit:"format" path:"first"`
					File  layout.File                            `conduit:"file" path:"file"`
					Dir   layout.Dir                             `conduit:"dir" path:"dir"`
					Slot  layout.FileSlot[formats.JSONFile[int]] `conduit:"file-slot" path:"slot"`
				}
				if err := conduit.ComposeLayout(root, &view); err != nil {
					t.Fatal(err)
				}
				baseline, err := view.First.Observe(layout.DefaultContext())
				if err != nil {
					t.Fatal(err)
				}
				if err := view.First.AcceptBaseline(baseline); err != nil {
					t.Fatal(err)
				}
				view.First.remove = filepath.Join(root, kind)
				ctx := layout.DefaultContext()
				ctx.LoadStalePolicy = stale
				report := &layout.Report{}
				ctx.Reporter = report
				completion, err := conduit.Load(&view, ctx)
				if stale == policy.LoadStaleFail {
					if !errors.Is(err, layout.ErrLoadStale) || errors.Is(err, layout.ErrLoadPreflight) || completion != layout.CompletionIncomplete {
						t.Fatalf("fail: %v %v", completion, err)
					}
				} else if err != nil || (completion == layout.CompletionIncomplete) != (stale == policy.LoadStaleIgnore) {
					t.Fatalf("result: %v %v", completion, err)
				}
				var state layout.DiskState
				switch kind {
				case "file":
					state = view.File.Observation().DiskState()
				case "dir":
					state = view.Dir.Observation().DiskState()
				case "slot":
					state = view.Slot.Observation().DiskState()
				}
				if state != layout.DiskMissing || view.Slot.Len() != 0 || view.First.Baseline() != baseline {
					t.Fatal("observation, membership or baseline incorrect")
				}
				var entry *layout.Entry
				for _, e := range report.Entries() {
					if e.Path == view.First.remove {
						copy := e
						entry = &copy
					}
				}
				if entry == nil {
					t.Fatal("missing subject report")
				}
				switch stale {
				case policy.LoadStaleFail:
					if entry.Result != layout.EffectFailed || !errors.Is(entry.Err, layout.ErrLoadStale) || errors.Is(entry.Err, layout.ErrLoadPreflight) {
						t.Fatalf("%+v", entry)
					}
				case policy.LoadStaleIgnore:
					if entry.Result != layout.EffectPreservedPolicy {
						t.Fatalf("%+v", entry)
					}
				case policy.LoadStaleClear:
					if entry.Result != layout.LoadMissing {
						t.Fatalf("%+v", entry)
					}
				}
			})
		}
	}
}

func TestLoadAndStatusValidateBeforeCallbacks(t *testing.T) {
	f := &panicLoad{}
	f.ComposePath(filepath.Join(t.TempDir(), "not-created"))
	ctx := layout.DefaultContext()
	ctx.PathSafetyPolicy = 0
	if _, err := conduit.Status(f, ctx); err == nil || f.Observation().DiskState() != layout.DiskUnknown {
		t.Fatalf("status: %v", err)
	}
	if _, err := conduit.Load(f, ctx); err == nil || f.Observation().DiskState() != layout.DiskUnknown {
		t.Fatalf("load: %v", err)
	}
	ctx = layout.DefaultContext()
	ctx.SaveExistingPolicy = 0
	if _, err := conduit.Status(f, ctx); err != nil {
		t.Fatalf("irrelevant policy: %v", err)
	}
}

func TestLoadNestedCachedCollectionPreflight(t *testing.T) {
	root := t.TempDir()
	childPath := filepath.Join(root, "member")
	slotPath := filepath.Join(childPath, "nested")
	if err := os.MkdirAll(slotPath, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(slotPath, "unaccounted"), []byte("1"), 0600); err != nil {
		t.Fatal(err)
	}
	var child struct {
		Nested layout.FileSlot[formats.JSONFile[int]] `conduit:"file-slot" path:"nested"`
	}
	if err := conduit.ComposeLayout(childPath, &child); err != nil {
		t.Fatal(err)
	}
	slot := layout.NewSlot[struct {
		Nested layout.FileSlot[formats.JSONFile[int]] `conduit:"file-slot" path:"nested"`
	}](layout.NewDir(root))
	if err := slot.Put("member", &child); err != nil {
		t.Fatal(err)
	}
	ctx := layout.DefaultContext()
	ctx.LoadUnaccountedPolicy = policy.LoadUnaccountedFail
	if _, err := conduit.Load(&slot, ctx); !errors.Is(err, layout.ErrLoadUnaccounted) {
		t.Fatalf("nested preflight: %v", err)
	}
	if slot.Len() != 1 || child.Nested.Len() != 0 {
		t.Fatal("membership changed")
	}
}
