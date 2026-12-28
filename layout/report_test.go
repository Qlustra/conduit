package layout

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestReportRenderTreeEmpty(t *testing.T) {
	var report Report

	if got := report.RenderTree(); got != "" {
		t.Fatalf("RenderTree() = %q, want empty string", got)
	}
}

func TestReportRenderTreeNestedSiblings(t *testing.T) {
	var report Report
	report.Record(Entry{
		Op:     OpEnsure,
		Path:   filepath.Join("workspace"),
		Result: EnsureEnsured,
	})
	report.Record(Entry{
		Op:     OpLoad,
		Path:   filepath.Join("workspace", "services"),
		Result: LoadTraversed,
	})
	report.Record(Entry{
		Op:     OpEnsure,
		Path:   filepath.Join("workspace", "services", "api"),
		Result: EnsureEnsured,
	})
	report.Record(Entry{
		Op:     OpLoad,
		Path:   filepath.Join("workspace", "services", "api", "config.json"),
		Result: EffectApplied,
	})
	report.Record(Entry{
		Op:     OpLoad,
		Path:   filepath.Join("workspace", "services", "worker", "config.json"),
		Result: LoadMissing,
	})

	want := strings.Join([]string{
		"`- workspace [ensure:ensured]",
		"   `- services [load:traversed]",
		"      |- api [ensure:ensured]",
		"      |  `- config.json [load:applied]",
		"      `- worker",
		"         `- config.json [load:missing]",
	}, "\n")

	if got := report.RenderTree(); got != want {
		t.Fatalf("RenderTree() =\n%s\nwant:\n%s", got, want)
	}
}

func TestReportRenderTreeMultipleEntriesSamePath(t *testing.T) {
	var report Report
	path := filepath.Join("workspace", "config.json")

	report.Record(Entry{
		Op:     OpLoad,
		Path:   path,
		Result: EffectApplied,
	})
	report.Record(Entry{
		Op:     OpSave,
		Path:   path,
		Result: EffectApplied,
	})

	want := strings.Join([]string{
		"`- workspace",
		"   `- config.json [load:applied] [save:applied]",
	}, "\n")

	if got := report.RenderTree(); got != want {
		t.Fatalf("RenderTree() =\n%s\nwant:\n%s", got, want)
	}
}

func TestReportRenderTreeAbsolutePaths(t *testing.T) {
	var report Report
	firstPath := filepath.Join(string(filepath.Separator), "srv", "workspace", "config.json")
	secondPath := filepath.Join(string(filepath.Separator), "var", "log", "app.log")

	report.Record(Entry{
		Op:     OpStatus,
		Path:   firstPath,
		Result: EffectApplied,
	})
	report.Record(Entry{
		Op:     OpStatus,
		Path:   secondPath,
		Result: EffectApplied,
	})

	want := strings.Join([]string{
		"`- /",
		"   |- srv",
		"   |  `- workspace",
		"   |     `- config.json [status:applied]",
		"   `- var",
		"      `- log",
		"         `- app.log [status:applied]",
	}, "\n")

	if got := report.RenderTree(); got != want {
		t.Fatalf("RenderTree() =\n%s\nwant:\n%s", got, want)
	}
}

func TestReportRenderTreeTrimsSharedAbsolutePrefix(t *testing.T) {
	var report Report
	base := filepath.Join(string(filepath.Separator), "tmp", "workspace", "project", "run")

	report.Record(Entry{
		Op:     OpSave,
		Path:   filepath.Join(base, "codebase"),
		Result: EffectPreservedPolicy,
	})
	report.Record(Entry{
		Op:     OpSave,
		Path:   filepath.Join(base, "codebase", ".gitignore"),
		Result: EffectApplied,
	})
	report.Record(Entry{
		Op:     OpSave,
		Path:   filepath.Join(base, "codebase", "source", "apps", "go"),
		Result: EffectAlreadySatisfied,
	})

	want := strings.Join([]string{
		"`- run",
		"   `- codebase [save:preserved_policy]",
		"      |- .gitignore [save:applied]",
		"      `- source",
		"         `- apps",
		"            `- go [save:already_satisfied]",
	}, "\n")

	if got := report.RenderTree(); got != want {
		t.Fatalf("RenderTree() =\n%s\nwant:\n%s", got, want)
	}
}

func TestResultCodeIsIncomplete(t *testing.T) {
	complete := []ResultCode{
		EffectApplied,
		EffectAlreadySatisfied,
		EnsureEnsured,
		EnsureSkippedPolicy,
		LoadMissing,
		LoadTraversed,
		RefreshRetained,
		RefreshMarked,
		RefreshPruned,
		RefreshAdopted,
		ValidateOK,
	}
	for _, code := range complete {
		if code.IsIncomplete() {
			t.Errorf("ResultCode(%d).IsIncomplete() = true, want false", code)
		}
	}

	incomplete := []ResultCode{
		EffectFailed,
		EnsureFailed,
		ValidateFailed,
		RefreshMemberFailure,
		EffectPreserved,
		EffectPreservedPolicy,
		EffectPreservedConflict,
		EffectPreservedUnverifiable,
		LoadPreservedMissing,
	}
	for _, code := range incomplete {
		if !code.IsIncomplete() {
			t.Errorf("ResultCode(%d).IsIncomplete() = false, want true", code)
		}
	}
}

func TestOperationValuesRemainStable(t *testing.T) {
	values := []Operation{OpEnsure, OpLoad, OpAcceptBaseline, OpValidate, OpStatus, OpRefresh, OpSave, OpSeed, OpClear, OpEmpty, OpReset, OpRender}
	want := []Operation{1, 2, 15, 6, 7, 8, 9, 10, 11, 12, 13, 14}
	for i, got := range values {
		if got != want[i] {
			t.Errorf("operation %d = %d, want %d", i, got, want[i])
		}
	}
}

func TestRefreshReportEvidenceIsValueSnapshot(t *testing.T) {
	r := &Report{}
	entry := Entry{Op: OpRefresh, HasMemberEvidence: true, MemberEvidence: MemberEvidence{State: DiskMissing}}
	r.Record(entry)
	entry.MemberEvidence.State = DiskPresent
	entries := r.Entries()
	entries[0].MemberEvidence.State = DiskPresent
	filtered := r.Filter(func(e Entry) bool { return e.HasMemberEvidence })
	filtered[0].MemberEvidence.State = DiskUnknown
	got := r.Entries()[0]
	if !got.HasMemberEvidence || got.MemberEvidence.State != DiskMissing {
		t.Fatalf("evidence changed through copied entry: %#v", got)
	}
}
