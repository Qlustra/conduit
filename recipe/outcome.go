package recipe

import (
	"fmt"

	"github.com/qlustra/conduit/layout"
)

// Phase identifies one constituent step inside a composite recipe.
type Phase uint8

const (
	PhaseNone Phase = iota
	PhaseAdmit
	PhaseLoad
	PhaseClear
	PhaseSeed
	PhasePrepare
	PhaseRender
	PhaseValidate
	PhaseEnsure
	PhaseEdit
	PhaseSave
	PhaseDetect
)

// String returns the lowercase name of p.
func (p Phase) String() string {
	switch p {
	case PhaseNone:
		return "none"
	case PhaseAdmit:
		return "admit"
	case PhaseLoad:
		return "load"
	case PhaseClear:
		return "clear"
	case PhaseSeed:
		return "seed"
	case PhasePrepare:
		return "prepare"
	case PhaseRender:
		return "render"
	case PhaseValidate:
		return "validate"
	case PhaseEnsure:
		return "ensure"
	case PhaseEdit:
		return "edit"
	case PhaseSave:
		return "save"
	case PhaseDetect:
		return "detect"
	default:
		return fmt.Sprintf("phase(%d)", uint8(p))
	}
}

// PhaseOutcome captures the result of one constituent phase inside a recipe.
type PhaseOutcome struct {
	Phase      Phase
	Op         layout.Operation
	Completion layout.Completion
	Report     *layout.Report
	Err        error
}

// Outcome is the composite result returned by multi-pass recipes. It exposes
// top-level aggregate status (OK, Completion, Applied, FailedPhase, Report)
// alongside the ordered constituent PhaseOutcome entries.
type Outcome struct {
	Completion  layout.Completion
	Applied     bool
	FailedPhase Phase
	Report      *layout.Report
	Phases      []PhaseOutcome
}

// OK reports whether every executed phase completed cleanly with no error and
// overall CompletionComplete.
func (o Outcome) OK() bool {
	return o.FailedPhase == PhaseNone && o.Completion == layout.CompletionComplete
}

// teeReporter fans each Entry out to the per-phase report, the aggregate
// recipe report, and any caller-supplied Reporter.
type teeReporter struct {
	phase     *layout.Report
	aggregate *layout.Report
	caller    layout.Reporter
}

func (r teeReporter) Record(e layout.Entry) {
	if r.phase != nil {
		r.phase.Record(e)
	}
	if r.aggregate != nil {
		r.aggregate.Record(e)
	}
	if r.caller != nil {
		r.caller.Record(e)
	}
}

type recipeRunner struct {
	name    string
	outcome Outcome
}

func newRunner(name string) *recipeRunner {
	return &recipeRunner{
		name: name,
		outcome: Outcome{
			Completion: layout.CompletionComplete,
			Report:     &layout.Report{},
		},
	}
}

func (r *recipeRunner) runOp(phase Phase, op layout.Operation, ctx layout.Context, mutating bool, fn func(layout.Context) (layout.Completion, error)) error {
	phaseReport := &layout.Report{}
	runCtx := ctx
	runCtx.Reporter = teeReporter{
		phase:     phaseReport,
		aggregate: r.outcome.Report,
		caller:    ctx.Reporter,
	}

	comp, err := fn(runCtx)
	if err != nil {
		comp = layout.CompletionIncomplete
	}
	if comp != layout.CompletionComplete {
		r.outcome.Completion = layout.CompletionIncomplete
	}
	if mutating && phaseMutated(phaseReport, err) {
		r.outcome.Applied = true
	}

	var wrapped error
	if err != nil {
		r.outcome.FailedPhase = phase
		wrapped = fmt.Errorf("%s (%s): %w", r.name, phase, err)
	}

	r.outcome.Phases = append(r.outcome.Phases, PhaseOutcome{
		Phase:      phase,
		Op:         op,
		Completion: comp,
		Report:     phaseReport,
		Err:        wrapped,
	})
	return wrapped
}

func (r *recipeRunner) runHook(phase Phase, fn func() error) error {
	if fn == nil {
		return nil
	}
	err := fn()
	comp := layout.CompletionComplete
	var wrapped error
	if err != nil {
		comp = layout.CompletionIncomplete
		r.outcome.Completion = layout.CompletionIncomplete
		r.outcome.FailedPhase = phase
		wrapped = fmt.Errorf("%s (%s): %w", r.name, phase, err)
	}
	r.outcome.Phases = append(r.outcome.Phases, PhaseOutcome{
		Phase:      phase,
		Completion: comp,
		Err:        wrapped,
	})
	return wrapped
}

func phaseMutated(report *layout.Report, err error) bool {
	if err != nil {
		return true
	}
	for _, entry := range report.Entries() {
		if entry.Result == layout.EffectApplied || entry.Result == layout.EnsureEnsured || entry.IsError() {
			return true
		}
	}
	return false
}

func resolveContext(base layout.Context, override *layout.Context) layout.Context {
	if override != nil {
		return *override
	}
	return base
}
