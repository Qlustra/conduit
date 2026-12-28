package operation

import (
	"fmt"
	"path/filepath"
	"reflect"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/intel"
	"github.com/qlustra/intel/capture"
	"github.com/qlustra/intel/inspect"
	"github.com/qlustra/intel/logic"
	"github.com/qlustra/sail"
)

// execution owns shared state across one or more layout-tree passes of a single
// deep operation: validated Context reporting, Completion state, and the shared
// compiled Sail Navigator.
type execution struct {
	op       layout.Operation
	name     string
	reporter layout.Reporter
	complete layout.Completion
	nav      *sail.Navigator[grammar.Layout]
}

func newExecution(op layout.Operation, name string, ctx layout.Context) (*execution, error) {
	if err := ctx.ValidateFor(op); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	nav, err := grammar.Navigator()
	if err != nil {
		return nil, fmt.Errorf("%s: compile grammar: %w", name, err)
	}
	return &execution{
		op:       op,
		name:     name,
		reporter: ctx.Reporter,
		complete: layout.CompletionComplete,
		nav:      nav,
	}, nil
}

func newWalk(op layout.Operation, name string, ctx layout.Context) (*walk, error) {
	exec, err := newExecution(op, name, ctx)
	if err != nil {
		return nil, err
	}
	return exec.Pass(), nil
}

// Pass creates a fresh traversal pass attached to this execution.
func (e *execution) Pass() *walk {
	return &walk{exec: e}
}

func (e *execution) okCode() layout.ResultCode {
	if e.op == layout.OpValidate {
		return layout.ValidateOK
	}
	return layout.EffectApplied
}

func (e *execution) failCode() layout.ResultCode {
	switch e.op {
	case layout.OpEnsure:
		return layout.EnsureFailed
	case layout.OpValidate:
		return layout.ValidateFailed
	default:
		return layout.EffectFailed
	}
}

func (e *execution) record(subject any, code layout.ResultCode, err error) {
	if err != nil {
		code = e.failCode()
	}
	if err != nil || code.IsIncomplete() {
		e.complete = layout.CompletionIncomplete
	}
	e.emit(subject, code, err)
}

func (e *execution) recordErr(subject any, err error) {
	code := e.okCode()
	if err != nil {
		code = e.failCode()
		e.complete = layout.CompletionIncomplete
	}
	e.emit(subject, code, err)
}

func (e *execution) recordPath(path string, code layout.ResultCode, err error) {
	if err != nil || code.IsIncomplete() {
		e.complete = layout.CompletionIncomplete
	}
	if e.reporter == nil {
		return
	}
	e.reporter.Record(layout.Entry{Op: e.op, Path: path, Result: code, Err: err})
}

func (e *execution) emit(subject any, code layout.ResultCode, err error) {
	if e.reporter == nil {
		return
	}
	path, ok := subject.(layout.Pather)
	if !ok {
		return
	}
	e.reporter.Record(layout.Entry{Op: e.op, Path: path.Path(), Result: code, Err: err})
}

type liveNode struct {
	value *capture.ValueInterrogator
	typ   reflect.Type
}

type encounterRoute struct {
	validate func() error
	match    func(reflect.Type) bool
	run      func(liveNode) error
}

// encounters owns ordered first-match capability handlers for one node category
// (all Carrier nodes, non-Collection leaf Handlers, or Collections).
type encounters struct {
	exec   *execution
	routes []*encounterRoute
}

func (g *encounters) dispatch(n liveNode) error {
	for _, r := range g.routes {
		if r.match(n.typ) {
			return r.run(n)
		}
	}
	return nil
}

// Apply registers a binary action that always records okCode on nil or failCode
// on error/panic.
func (g *encounters) Apply[C any](label string, fn func(C) error) {
	g.routes = append(g.routes, &encounterRoute{
		validate: validateInterface[C],
		match:    func(t reflect.Type) bool { return inspect.Satisfies[C](t).OK() },
		run: func(n liveNode) error {
			subject, entered, err := invoke[C](n, label, fn)
			if entered {
				g.exec.recordErr(subject, err)
			}
			return err
		},
	})
}

// ApplyIf registers a conditional action that records okCode only when applied
// is true, or failCode on error/panic. A false/nil outcome emits no entry.
func (g *encounters) ApplyIf[C any](label string, fn func(C) (bool, error)) {
	g.routes = append(g.routes, &encounterRoute{
		validate: validateInterface[C],
		match:    func(t reflect.Type) bool { return inspect.Satisfies[C](t).OK() },
		run: func(n liveNode) error {
			applied := false
			subject, entered, err := invoke[C](n, label, func(c C) error {
				var callErr error
				applied, callErr = fn(c)
				return callErr
			})
			if entered && (applied || err != nil) {
				g.exec.recordErr(subject, err)
			}
			return err
		},
	})
}

// Record registers a capability returning its own ResultCode, folding
// ResultCode.IsIncomplete() and errors/panics into execution Completion.
func (g *encounters) Record[C any](label string, fn func(C) (layout.ResultCode, error)) {
	g.routes = append(g.routes, &encounterRoute{
		validate: validateInterface[C],
		match:    func(t reflect.Type) bool { return inspect.Satisfies[C](t).OK() },
		run: func(n liveNode) error {
			var code layout.ResultCode
			subject, entered, err := invoke[C](n, label, func(c C) error {
				var callErr error
				code, callErr = fn(c)
				return callErr
			})
			if entered {
				g.exec.record(subject, code, err)
			}
			return err
		},
	})
}

// Guard registers a handler that stays silent on success and delegates failure
// or panic reporting to onErr.
func (g *encounters) Guard[C any](label string, fn func(C) error, onErr func(C, error)) {
	g.routes = append(g.routes, &encounterRoute{
		validate: validateInterface[C],
		match:    func(t reflect.Type) bool { return inspect.Satisfies[C](t).OK() },
		run: func(n liveNode) error {
			subject, entered, err := invoke[C](n, label, fn)
			if entered && err != nil {
				g.exec.complete = layout.CompletionIncomplete
				if onErr != nil {
					onErr(subject, err)
				}
			}
			return err
		},
	})
}

type memberGate struct {
	validate func() error
	allow    func(liveNode, string) (bool, error)
}

// walk executes one fail-fast ChartOrder pass over a live layout tree by
// composing Sail's compiled Navigator with direct-root entry and cached
// Collection recursion.
type walk struct {
	exec        *execution
	nodes       *encounters
	handlers    *encounters
	collections *encounters
	member      *memberGate
}

// EncounterNode returns the encounter group for every Carrier node (leaf
// Handlers and Collection roots alike).
func (w *walk) EncounterNode() *encounters {
	if w.nodes == nil {
		w.nodes = &encounters{exec: w.exec}
	}
	return w.nodes
}

// EncounterHandler returns the encounter group for non-Collection leaf Handlers.
func (w *walk) EncounterHandler() *encounters {
	if w.handlers == nil {
		w.handlers = &encounters{exec: w.exec}
	}
	return w.handlers
}

// EncounterCollection returns the encounter group for Collections, dispatched
// before cached-member descent.
func (w *walk) EncounterCollection() *encounters {
	if w.collections == nil {
		w.collections = &encounters{exec: w.exec}
	}
	return w.collections
}

// EncounterMember registers a descent gate for cached members of matching
// Collections. Non-matching Collections descend into all cached members.
func (w *walk) EncounterMember[C any](label string, allow func(C, string) (bool, error)) {
	w.member = &memberGate{
		validate: validateInterface[C],
		allow: func(n liveNode, name string) (bool, error) {
			selected := true
			subject, entered, err := invoke[C](n, label, func(c C) error {
				var callErr error
				selected, callErr = allow(c, name)
				return callErr
			})
			if entered && err != nil {
				w.exec.complete = layout.CompletionIncomplete
				if p, ok := any(subject).(layout.Pather); ok {
					w.exec.recordPath(filepath.Join(p.Path(), name), w.exec.failCode(), err)
				}
			}
			return selected, err
		},
	}
}

// Execute runs the pass and wraps any execution error with the operation name.
func (w *walk) Execute(target any) (layout.Completion, error) {
	if err := w.ExecuteRaw(target); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("%s: %w", w.exec.name, err)
	}
	return w.exec.complete, nil
}

// ExecuteRaw validates encounter configuration and runs the pass without
// wrapping the returned error.
func (w *walk) ExecuteRaw(target any) error {
	if err := validateGroup("node", w.nodes); err != nil {
		return err
	}
	if err := validateGroup("handler", w.handlers); err != nil {
		return err
	}
	if err := validateGroup("collection", w.collections); err != nil {
		return err
	}
	if w.member != nil {
		if err := w.member.validate(); err != nil {
			return fmt.Errorf("member configuration: %w", err)
		}
	}
	return w.run(target)
}

func (w *walk) run(target any) error {
	v := reflect.ValueOf(target)
	if !v.IsValid() || v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("target must be a non-nil pointer to a struct")
	}
	if carrier.IsCarrierType(v.Type()) || inspect.Satisfies[carrier.Collection](v.Type()).OK() {
		value, check := intel.CaptureValue(target)
		if !check.OK() {
			return fmt.Errorf("capture member: %s", check.Why())
		}
		return w.handle(liveNode{value: value, typ: v.Type()})
	}
	model, err := w.exec.nav.Populate(reflect.Zero(v.Type().Elem()).Interface())
	if err != nil {
		return fmt.Errorf("populate grammar: %w", err)
	}
	var first error
	err = w.exec.nav.Survey(model, sail.ChartOrder, struct{}{},
		sail.Select[grammar.Carrier]().Encounter(func(_ sail.Encounter, p struct{}, token grammar.Carrier) struct{} {
			if first == nil {
				var n liveNode
				n, first = resolveNode(target, token)
				if first == nil {
					first = w.handle(n)
				}
				if first != nil {
					first = fmt.Errorf("field path %q: %w", token.PathFeature().Get(), first)
				}
			}
			return p
		}),
	)
	if first != nil {
		return first
	}
	if err != nil {
		return fmt.Errorf("survey grammar: %w", err)
	}
	return nil
}

func (w *walk) handle(n liveNode) error {
	isCarrier := carrier.IsCarrierType(n.typ)
	isCollection := inspect.Satisfies[carrier.Collection](n.typ).OK()

	if isCarrier && w.nodes != nil {
		if err := w.nodes.dispatch(n); err != nil {
			return err
		}
	}
	if isCarrier && !isCollection && w.handlers != nil {
		if err := w.handlers.dispatch(n); err != nil {
			return err
		}
	}
	if !isCollection {
		return nil
	}
	if w.collections != nil {
		if err := w.collections.dispatch(n); err != nil {
			return err
		}
	}
	_, _, err := invoke[carrier.Collection](n, "WalkMembers", func(c carrier.Collection) error {
		return carrier.WalkMembers(c, func(name string, member any) error {
			if w.member != nil {
				selected, err := w.member.allow(n, name)
				if err != nil {
					return err
				}
				if !selected {
					return nil
				}
			}
			return w.run(member)
		})
	})
	return err
}

func validateInterface[C any]() error {
	t := intel.CaptureType[C]()
	if !t.IsInterfaceKind().OK() {
		return fmt.Errorf("routing subject %v must be an interface", t)
	}
	return nil
}

func validateGroup(name string, g *encounters) error {
	if g == nil {
		return nil
	}
	for _, r := range g.routes {
		if err := r.validate(); err != nil {
			return fmt.Errorf("%s configuration: %w", name, err)
		}
	}
	return nil
}

func invoke[C any](n liveNode, label string, fn func(C) error) (subject C, entered bool, err error) {
	if !inspect.Satisfies[C](n.typ).OK() {
		return subject, false, nil
	}
	s, check := n.value.AsStruct()
	if !check.OK() {
		return subject, false, fmt.Errorf("access %s: %s", label, check.Why())
	}
	err, check = s.Invoke[C, error](label, func(c C) (error, logic.Check) {
		subject, entered = c, true
		return fn(c), logic.Ok()
	})
	if !check.OK() {
		return subject, entered, fmt.Errorf("invoke %s: %s", label, check.Why())
	}
	return subject, entered, err
}

func resolveNode(target any, token grammar.Carrier) (liveNode, error) {
	location, check := token.ChartLocation()
	if !check.OK() {
		return liveNode{}, fmt.Errorf("locate declaration: %s", check.Why())
	}
	field, check := location.Resolve(target)
	if !check.OK() {
		return liveNode{}, fmt.Errorf("resolve declaration: %s", check.Why())
	}
	address, check := field.Address()
	if !check.OK() {
		return liveNode{}, fmt.Errorf("address declaration: %s", check.Why())
	}
	return liveNode{value: field, typ: reflect.TypeOf(address)}, nil
}
