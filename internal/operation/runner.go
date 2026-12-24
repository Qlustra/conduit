package operation

import (
	"fmt"

	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
)

// runTracker accumulates per-operation completion state and Reporter entries
// using ResultCode.IsIncomplete() as the single completion classifier.
type runTracker struct {
	op       layout.Operation
	reporter layout.Reporter
	complete layout.Completion
}

func newRunTracker(op layout.Operation, ctx layout.Context) *runTracker {
	return &runTracker{
		op:       op,
		reporter: ctx.Reporter,
		complete: layout.CompletionComplete,
	}
}

func (t *runTracker) okCode() layout.ResultCode {
	if t.op == layout.OpValidate {
		return layout.ValidateOK
	}
	return layout.EffectApplied
}

func (t *runTracker) failCode() layout.ResultCode {
	switch t.op {
	case layout.OpEnsure:
		return layout.EnsureFailed
	case layout.OpValidate:
		return layout.ValidateFailed
	default:
		return layout.EffectFailed
	}
}

// record records a structured ResultCode outcome. A zero ResultCode with nil
// error represents a silent no-op and emits no Reporter entry.
func (t *runTracker) record(subject any, code layout.ResultCode, err error) {
	if err != nil {
		code = t.failCode()
	}
	if err != nil || code.IsIncomplete() {
		t.complete = layout.CompletionIncomplete
	}
	if code == 0 && err == nil {
		return
	}
	t.emit(subject, code, err)
}

// recordErr records a binary ok/error outcome using the operation's default
// success and failure ResultCodes.
func (t *runTracker) recordErr(subject any, err error) {
	code := t.okCode()
	if err != nil {
		code = t.failCode()
		t.complete = layout.CompletionIncomplete
	}
	t.emit(subject, code, err)
}

// recordPath records an outcome against an explicit path string.
func (t *runTracker) recordPath(path string, code layout.ResultCode, err error) {
	if err != nil || code.IsIncomplete() {
		t.complete = layout.CompletionIncomplete
	}
	if t.reporter == nil {
		return
	}
	t.reporter.Record(layout.Entry{Op: t.op, Path: path, Result: code, Err: err})
}

func (t *runTracker) emit(subject any, code layout.ResultCode, err error) {
	if t.reporter == nil {
		return
	}
	path, ok := subject.(layout.Pather)
	if !ok {
		return
	}
	t.reporter.Record(layout.Entry{Op: t.op, Path: path.Path(), Result: code, Err: err})
}

func recordOutcome[C any](t *runTracker) func(C, layout.ResultCode, error) {
	return func(subject C, code layout.ResultCode, err error) {
		t.record(subject, code, err)
	}
}

func recordErrOutcome[C any](t *runTracker) func(C, error) {
	return func(subject C, err error) {
		t.recordErr(subject, err)
	}
}

func runTracked(
	target any,
	op layout.Operation,
	name string,
	ctx layout.Context,
	build func(*runTracker) traversal.Hooks,
) (layout.Completion, error) {
	if err := ctx.ValidateFor(op); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("%s: %w", name, err)
	}
	t := newRunTracker(op, ctx)
	if err := traversal.Run(target, build(t)); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("%s: %w", name, err)
	}
	return t.complete, nil
}
