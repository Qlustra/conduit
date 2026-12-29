package operation

import (
	"fmt"
	"path/filepath"
	"reflect"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/scope"
	"github.com/qlustra/intel"
	"github.com/qlustra/intel/capture"
	"github.com/qlustra/intel/inspect"
	"github.com/qlustra/intel/logic"
	"github.com/qlustra/sail"
	"github.com/qlustra/sail/live"
)

// NodeFilter optionally restricts which Carrier nodes participate in a
// traversal pass (in addition to ctx.Scope). For direct standalone roots,
// token is nil and steward is grammar.StewardUser.
type NodeFilter func(token grammar.Carrier, steward grammar.Steward) bool

type activeVisitKey struct {
	ptr uintptr
	typ reflect.Type
}

// traversal owns one deep operation's execution over a live layout tree:
// upfront Context policy validation, scope and optional node pre-filtering,
// Reporter emission, Completion state, and the shared compiled Sail Navigator.
type traversal struct {
	op       layout.Operation
	name     string
	scope    scope.Selector
	filter   NodeFilter
	reporter layout.Reporter
	complete layout.Completion
	nav      *sail.Navigator[grammar.Layout]
	active   map[activeVisitKey]struct{}
}

func newTraversal(op layout.Operation, name string, ctx layout.Context) (*traversal, error) {
	return newFilteredTraversal(op, name, ctx, nil)
}

func newFilteredTraversal(op layout.Operation, name string, ctx layout.Context, filter NodeFilter) (*traversal, error) {
	if err := ctx.ValidateFor(op); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	nav, err := grammar.Navigator()
	if err != nil {
		return nil, fmt.Errorf("%s: compile grammar: %w", name, err)
	}
	return &traversal{
		op:       op,
		name:     name,
		scope:    ctx.Scope,
		filter:   filter,
		reporter: ctx.Reporter,
		complete: layout.CompletionComplete,
		nav:      nav,
		active:   make(map[activeVisitKey]struct{}),
	}, nil
}

func (t *traversal) matches(ancestors []scope.Tags, tags scope.Tags, token grammar.Carrier, steward grammar.Steward) bool {
	if t.filter != nil && !t.filter(token, steward) {
		return false
	}
	return t.scope.IsZero() || t.scope.Matches(ancestors, tags)
}

func appendTags(ancestors []scope.Tags, tags scope.Tags) []scope.Tags {
	next := make([]scope.Tags, len(ancestors)+1)
	copy(next, ancestors)
	next[len(ancestors)] = tags
	return next
}

func (t *traversal) okCode() layout.ResultCode {
	if t.op == layout.OpValidate {
		return layout.ValidateOK
	}
	return layout.EffectApplied
}

func (t *traversal) failCode() layout.ResultCode {
	switch t.op {
	case layout.OpEnsure:
		return layout.EnsureFailed
	case layout.OpValidate:
		return layout.ValidateFailed
	default:
		return layout.EffectFailed
	}
}

func (t *traversal) record(subject any, code layout.ResultCode, err error) {
	if err != nil {
		code = t.failCode()
	}
	if err != nil || code.IsIncomplete() {
		t.complete = layout.CompletionIncomplete
	}
	t.emit(subject, code, err)
}

func (t *traversal) recordErr(subject any, err error) {
	code := t.okCode()
	if err != nil {
		code = t.failCode()
		t.complete = layout.CompletionIncomplete
	}
	t.emit(subject, code, err)
}

func (t *traversal) recordPath(path string, code layout.ResultCode, err error) {
	if err != nil || code.IsIncomplete() {
		t.complete = layout.CompletionIncomplete
	}
	if t.reporter == nil {
		return
	}
	t.reporter.Record(layout.Entry{Op: t.op, Path: path, Result: code, Err: err})
}

func (t *traversal) emit(subject any, code layout.ResultCode, err error) {
	if t.reporter == nil {
		return
	}
	path, ok := subject.(layout.Pather)
	if !ok {
		return
	}
	t.reporter.Record(layout.Entry{Op: t.op, Path: path.Path(), Result: code, Err: err})
}

type encounterRoute struct {
	validate func() error
	match    func(reflect.Type) bool
	run      func(*traversal, *capture.ValueInterrogator) error
	rule     func(*traversal, live.Selector[grammar.Carrier]) live.Rule[[]scope.Tags]
}

func newEncounterRoute[C any](run func(*traversal, *capture.ValueInterrogator) error) *encounterRoute {
	return &encounterRoute{
		validate: validateInterface[C],
		match:    func(typ reflect.Type) bool { return inspect.Satisfies[C](typ).OK() },
		run:      run,
		rule: func(t *traversal, base live.Selector[grammar.Carrier]) live.Rule[[]scope.Tags] {
			return base.Field[C]().Encounter(func(at live.Encounter, ancestors []scope.Tags, token grammar.Carrier, _ C) ([]scope.Tags, error) {
				if !t.scope.IsZero() || t.filter != nil {
					tags, err := grammar.ParseScope(token.ScopeFeature())
					if err != nil {
						return ancestors, fmt.Errorf("field path %q: %w", token.PathFeature().Get(), err)
					}
					steward, err := grammar.ParseSteward(token)
					if err != nil {
						return ancestors, fmt.Errorf("field path %q: %w", token.PathFeature().Get(), err)
					}
					if !t.matches(ancestors, tags, token, steward) {
						return ancestors, nil
					}
				}
				if err := run(t, at.Field()); err != nil {
					return ancestors, fmt.Errorf("field path %q: %w", token.PathFeature().Get(), err)
				}
				return ancestors, nil
			})
		},
	}
}

// encounters holds ordered first-match capability handlers for one node
// category (all Carrier nodes, non-Collection leaf Handlers, or Collections).
type encounters struct {
	routes []*encounterRoute
}

func (g *encounters) dispatchDirect(t *traversal, field *capture.ValueInterrogator, typ reflect.Type) error {
	for _, r := range g.routes {
		if r.match(typ) {
			return r.run(t, field)
		}
	}
	return nil
}

func (g *encounters) liveRule(t *traversal, base live.Selector[grammar.Carrier]) (live.Rule[[]scope.Tags], bool) {
	if g == nil || len(g.routes) == 0 {
		return live.Rule[[]scope.Tags]{}, false
	}
	if len(g.routes) == 1 {
		return g.routes[0].rule(t, base), true
	}
	rules := make([]live.Rule[[]scope.Tags], len(g.routes))
	for i, r := range g.routes {
		rules[i] = r.rule(t, base)
	}
	return live.First(rules...), true
}

// Apply registers a binary action that always records okCode on nil or failCode
// on error/panic.
func (g *encounters) Apply[C any](label string, fn func(C) error) {
	g.routes = append(g.routes, newEncounterRoute[C](func(t *traversal, field *capture.ValueInterrogator) error {
		subject, entered, err := invokeField[C](field, label, fn)
		if entered {
			t.recordErr(subject, err)
		}
		return err
	}))
}

// ApplyIf registers a conditional action that records okCode only when applied
// is true, or failCode on error/panic. A false/nil outcome emits no entry.
func (g *encounters) ApplyIf[C any](label string, fn func(C) (bool, error)) {
	g.routes = append(g.routes, newEncounterRoute[C](func(t *traversal, field *capture.ValueInterrogator) error {
		applied := false
		subject, entered, err := invokeField[C](field, label, func(c C) error {
			var callErr error
			applied, callErr = fn(c)
			return callErr
		})
		if entered && (applied || err != nil) {
			t.recordErr(subject, err)
		}
		return err
	}))
}

// Record registers a capability returning its own ResultCode, folding
// ResultCode.IsIncomplete() and errors/panics into traversal Completion.
func (g *encounters) Record[C any](label string, fn func(C) (layout.ResultCode, error)) {
	g.routes = append(g.routes, newEncounterRoute[C](func(t *traversal, field *capture.ValueInterrogator) error {
		var code layout.ResultCode
		subject, entered, err := invokeField[C](field, label, func(c C) error {
			var callErr error
			code, callErr = fn(c)
			return callErr
		})
		if entered {
			t.record(subject, code, err)
		}
		return err
	}))
}

// Guard registers a handler that stays silent on success and delegates failure
// or panic reporting to onErr.
func (g *encounters) Guard[C any](label string, fn func(C) error, onErr func(C, error)) {
	g.routes = append(g.routes, newEncounterRoute[C](func(t *traversal, field *capture.ValueInterrogator) error {
		subject, entered, err := invokeField[C](field, label, fn)
		if entered && err != nil {
			t.complete = layout.CompletionIncomplete
			if onErr != nil {
				onErr(subject, err)
			}
		}
		return err
	}))
}

type memberGate struct {
	validate func() error
	allow    func(*traversal, *capture.ValueInterrogator, string) (bool, error)
}

// pass is a pure, passive specification of encounter handlers for one
// ChartOrder traversal pass. It holds no traversal state and is executed by
// traversal.Run or traversal.RunRaw.
type pass struct {
	nodes       *encounters
	handlers    *encounters
	collections *encounters
	member      *memberGate
}

// EncounterNode returns the encounter group for every Carrier node (leaf
// Handlers and Collection roots alike).
func (p *pass) EncounterNode() *encounters {
	if p.nodes == nil {
		p.nodes = &encounters{}
	}
	return p.nodes
}

// EncounterHandler returns the encounter group for non-Collection leaf Handlers.
func (p *pass) EncounterHandler() *encounters {
	if p.handlers == nil {
		p.handlers = &encounters{}
	}
	return p.handlers
}

// EncounterCollection returns the encounter group for Collections, dispatched
// before cached-member descent.
func (p *pass) EncounterCollection() *encounters {
	if p.collections == nil {
		p.collections = &encounters{}
	}
	return p.collections
}

// EncounterMember registers a descent gate for cached members of matching
// Collections. Non-matching Collections descend into all cached members.
func (p *pass) EncounterMember[C any](label string, allow func(C, string) (bool, error)) {
	p.member = &memberGate{
		validate: validateInterface[C],
		allow: func(t *traversal, field *capture.ValueInterrogator, name string) (bool, error) {
			addr, check := field.Address()
			if !check.OK() {
				return false, fmt.Errorf("access %s: %s", label, check.Why())
			}
			if _, ok := addr.(C); !ok {
				return true, nil
			}
			selected := true
			subject, entered, err := invokeField[C](field, label, func(c C) error {
				var callErr error
				selected, callErr = allow(c, name)
				return callErr
			})
			if entered && err != nil {
				t.complete = layout.CompletionIncomplete
				if pather, ok := any(subject).(layout.Pather); ok {
					t.recordPath(filepath.Join(pather.Path(), name), t.failCode(), err)
				}
			}
			return selected, err
		},
	}
}

// Run executes p against target and wraps any execution error with the
// operation name.
func (t *traversal) Run(target any, p pass) (layout.Completion, error) {
	if err := t.RunRaw(target, p); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("%s: %w", t.name, err)
	}
	return t.complete, nil
}

// RunRaw validates encounter configuration on p and explores target fail-fast
// in ChartOrder without wrapping the returned error.
func (t *traversal) RunRaw(target any, p pass) error {
	if err := validateGroup("node", p.nodes); err != nil {
		return err
	}
	if err := validateGroup("handler", p.handlers); err != nil {
		return err
	}
	if err := validateGroup("collection", p.collections); err != nil {
		return err
	}
	if p.member != nil {
		if err := p.member.validate(); err != nil {
			return fmt.Errorf("member configuration: %w", err)
		}
	}
	carrierSpot := live.Select[grammar.Carrier]()
	rules := []live.Rule[[]scope.Tags]{
		live.Select[*grammar.Junction]().Encounter(func(_ live.Encounter, ancestors []scope.Tags, token *grammar.Junction) ([]scope.Tags, error) {
			tags, err := grammar.ParseScope(token.Scope)
			if err != nil {
				return ancestors, fmt.Errorf("field path %q: %w", token.Path.Get(), err)
			}
			if err := grammar.ValidateJunctionSteward(token); err != nil {
				return ancestors, fmt.Errorf("field path %q: %w", token.Path.Get(), err)
			}
			return appendTags(ancestors, tags), nil
		}),
		carrierSpot.Encounter(func(_ live.Encounter, ancestors []scope.Tags, token grammar.Carrier) ([]scope.Tags, error) {
			if _, err := grammar.ParseScope(token.ScopeFeature()); err != nil {
				return ancestors, fmt.Errorf("field path %q: %w", token.PathFeature().Get(), err)
			}
			if _, err := grammar.ParseSteward(token); err != nil {
				return ancestors, fmt.Errorf("field path %q: %w", token.PathFeature().Get(), err)
			}
			return ancestors, nil
		}),
	}
	if r, ok := p.nodes.liveRule(t, carrierSpot); ok {
		rules = append(rules, r)
	}
	if r, ok := p.handlers.liveRule(t, carrierSpot.Where(live.Not(live.FieldIs[carrier.Collection]()))); ok {
		rules = append(rules, r)
	}
	if r, ok := p.collections.liveRule(t, carrierSpot.Where(live.FieldIs[carrier.Collection]())); ok {
		rules = append(rules, r)
	}
	rules = append(rules, carrierSpot.Field[carrier.Collection]().Encounter(func(at live.Encounter, ancestors []scope.Tags, token grammar.Carrier, _ carrier.Collection) ([]scope.Tags, error) {
		tags, err := grammar.ParseScope(token.ScopeFeature())
		if err != nil {
			return ancestors, fmt.Errorf("field path %q: %w", token.PathFeature().Get(), err)
		}
		steward, err := grammar.ParseSteward(token)
		if err != nil {
			return ancestors, fmt.Errorf("field path %q: %w", token.PathFeature().Get(), err)
		}
		selected := t.matches(ancestors, tags, token, steward)
		if err := t.descendMembers(at.Field(), p, rules, selected, appendTags(ancestors, tags)); err != nil {
			return ancestors, fmt.Errorf("field path %q: %w", token.PathFeature().Get(), err)
		}
		return ancestors, nil
	}))
	return t.walk(target, p, rules, nil)
}

func (t *traversal) walk(target any, p pass, rules []live.Rule[[]scope.Tags], ancestors []scope.Tags) error {
	v := reflect.ValueOf(target)
	if !v.IsValid() || v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("target must be a non-nil pointer to a struct")
	}
	if v.Elem().Type().Size() > 0 {
		if t.active == nil {
			t.active = make(map[activeVisitKey]struct{})
		}
		key := activeVisitKey{ptr: v.Pointer(), typ: v.Type()}
		if _, seen := t.active[key]; seen {
			return fmt.Errorf("cycle detected in layout traversal (%T)", target)
		}
		t.active[key] = struct{}{}
		defer delete(t.active, key)
	}
	if carrier.IsCarrierType(v.Type()) || inspect.Satisfies[carrier.Collection](v.Type()).OK() {
		field, check := intel.CaptureValue(target)
		if !check.OK() {
			return fmt.Errorf("capture member: %s", check.Why())
		}
		return t.handleDirect(field, v.Type(), p, rules, ancestors)
	}
	model, err := grammar.Populate(v.Type().Elem())
	if err != nil {
		return fmt.Errorf("populate grammar: %w", err)
	}
	return t.nav.Explore(model, target, sail.ChartOrder, ancestors, rules...)
}

func (t *traversal) handleDirect(field *capture.ValueInterrogator, typ reflect.Type, p pass, rules []live.Rule[[]scope.Tags], ancestors []scope.Tags) error {
	selected := t.matches(ancestors, scope.Tags{}, nil, grammar.StewardUser)
	isCarrier := carrier.IsCarrierType(typ)
	isCollection := inspect.Satisfies[carrier.Collection](typ).OK()

	if selected {
		if isCarrier && p.nodes != nil {
			if err := p.nodes.dispatchDirect(t, field, typ); err != nil {
				return err
			}
		}
		if isCarrier && !isCollection && p.handlers != nil {
			if err := p.handlers.dispatchDirect(t, field, typ); err != nil {
				return err
			}
		}
	}
	if !isCollection {
		return nil
	}
	if selected && p.collections != nil {
		if err := p.collections.dispatchDirect(t, field, typ); err != nil {
			return err
		}
	}
	return t.descendMembers(field, p, rules, selected, appendTags(ancestors, scope.Tags{}))
}

func (t *traversal) descendMembers(field *capture.ValueInterrogator, p pass, rules []live.Rule[[]scope.Tags], parentSelected bool, childAncestors []scope.Tags) error {
	_, _, err := invokeField[carrier.Collection](field, "WalkMembers", func(c carrier.Collection) error {
		return carrier.WalkMembers(c, func(name string, member any) error {
			if parentSelected && p.member != nil {
				selected, err := p.member.allow(t, field, name)
				if err != nil {
					return err
				}
				if !selected {
					return nil
				}
			}
			return t.walk(member, p, rules, childAncestors)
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

func invokeField[C any](field *capture.ValueInterrogator, label string, fn func(C) error) (subject C, entered bool, err error) {
	s, check := field.AsStruct()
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
