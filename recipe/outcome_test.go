package recipe

import (
	"errors"
	"strings"
	"testing"

	"github.com/qlustra/conduit/layout"
)

func TestOutcomeAggregateAndTeeReporter(t *testing.T) {
	callerReport := &layout.Report{}
	ctx := layout.Context{Reporter: callerReport}

	r := newRunner("demo")
	err := r.runOp(PhaseLoad, layout.OpLoad, ctx, false, func(c layout.Context) (layout.Completion, error) {
		c.Reporter.Record(layout.Entry{Op: layout.OpLoad, Path: "a.yaml", Result: layout.EffectApplied})
		return layout.CompletionComplete, nil
	})
	if err != nil {
		t.Fatalf("load err: %v", err)
	}
	err = r.runHook(PhasePrepare, func() error { return nil })
	if err != nil {
		t.Fatalf("prepare err: %v", err)
	}
	err = r.runOp(PhaseEnsure, layout.OpEnsure, ctx, true, func(c layout.Context) (layout.Completion, error) {
		c.Reporter.Record(layout.Entry{Op: layout.OpEnsure, Path: "b.yaml", Result: layout.EnsureEnsured})
		return layout.CompletionComplete, nil
	})
	if err != nil {
		t.Fatalf("ensure err: %v", err)
	}

	out := r.outcome
	if !out.OK() || out.Completion != layout.CompletionComplete || !out.Applied || out.FailedPhase != PhaseNone {
		t.Fatalf("unexpected success outcome: %+v", out)
	}
	if len(out.Phases) != 3 || out.Report.Len() != 2 || callerReport.Len() != 2 {
		t.Fatalf("phases=%d agg=%d caller=%d", len(out.Phases), out.Report.Len(), callerReport.Len())
	}
	if out.Phases[0].Report.Len() != 1 || out.Phases[2].Report.Len() != 1 {
		t.Fatalf("per-phase reports not isolated: %d, %d", out.Phases[0].Report.Len(), out.Phases[2].Report.Len())
	}

	// Incomplete phase sets aggregate CompletionIncomplete and OK() == false without error.
	r2 := newRunner("demo")
	_ = r2.runOp(PhaseSave, layout.OpSave, layout.Context{}, true, func(c layout.Context) (layout.Completion, error) {
		c.Reporter.Record(layout.Entry{Op: layout.OpSave, Path: "c.yaml", Result: layout.EffectPreservedConflict})
		return layout.CompletionIncomplete, nil
	})
	if r2.outcome.OK() || r2.outcome.Completion != layout.CompletionIncomplete || r2.outcome.Applied || r2.outcome.FailedPhase != PhaseNone {
		t.Fatalf("unexpected incomplete outcome: %+v", r2.outcome)
	}

	// Failing phase wraps error with recipe + phase name and records FailedPhase.
	sentinel := errors.New("boom")
	r3 := newRunner("demo")
	err = r3.runHook(PhaseValidate, func() error { return sentinel })
	if !errors.Is(err, sentinel) || !strings.Contains(err.Error(), "demo (validate)") {
		t.Fatalf("wrapped err = %v", err)
	}
	if r3.outcome.OK() || r3.outcome.FailedPhase != PhaseValidate || r3.outcome.Completion != layout.CompletionIncomplete {
		t.Fatalf("unexpected failed outcome: %+v", r3.outcome)
	}
}
