// Package traversal provides Sail-backed cached topology traversal.
package traversal

import (
	"fmt"
	"reflect"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/intel"
	"github.com/qlustra/intel/capture"
	"github.com/qlustra/intel/inspect"
	"github.com/qlustra/intel/logic"
	"github.com/qlustra/sail"
)

// Engine owns immutable navigation machinery; each Run owns its own state.
type Engine struct {
	nav *sail.Navigator[grammar.Layout]
}

// New returns an Engine backed by the shared compiled Layout navigator.
func New() (*Engine, error) {
	nav, err := grammar.Navigator()
	if err != nil {
		return nil, fmt.Errorf("compile grammar: %w", err)
	}
	return &Engine{nav: nav}, nil
}

// Run executes hooks against target using the shared compiled Layout navigator.
func Run(target any, hooks Hooks) error {
	e, err := New()
	if err != nil {
		return err
	}
	return e.Run(target, hooks)
}

// HandlerVisit carries a terminal subject and, for declared fields, Sail evidence.
// Leaf, collection, and uniform Carrier hooks share this evidence. Direct subject
// roots and cached members that are themselves terminal subjects have no
// declaration: Token is nil and Encounter is zero. Value remains the actual live
// subject.
type HandlerVisit[C any] struct {
	Encounter sail.Encounter
	Token     grammar.Carrier
	Value     C
}

// JunctionVisit carries a visited junction and its Sail evidence.
type JunctionVisit[C any] struct {
	Encounter sail.Encounter
	Token     *grammar.Junction
	Value     C
}

type live struct {
	value *capture.ValueInterrogator
	typ   reflect.Type
}

type route struct {
	validate  func() error
	match     func(reflect.Type) bool
	encounter func(sail.Encounter, grammar.Carrier, live) error
}

// Lane owns ordered first-match capability routes for one dispatch category
// (all Carriers, non-Collection leaf Carriers, or Collections).
type Lane struct {
	routes []*route
}

func (l *Lane) dispatch(at sail.Encounter, token grammar.Carrier, v live) error {
	for _, r := range l.routes {
		if r.match(v.typ) {
			return r.encounter(at, token, v)
		}
	}
	return nil
}

// Match observes a checked invocation returning only error.
type Match[C any] struct {
	outcome func(C, error)
}

// Outcome observes the checked invocation only when its callback was entered,
// including when the callback panics and Intel recovers the panic into err.
func (m *Match[C]) Outcome(outcome func(C, error)) { m.outcome = outcome }

// ResultMatch observes a checked invocation returning a structured outcome R
// alongside error.
type ResultMatch[C any, R any] struct {
	outcome func(C, R, error)
}

// Outcome observes the checked invocation only when its callback was entered.
// If the callback panics, Intel recovers the panic into err and Outcome still
// receives the entered subject, the zero value of R, and err.
func (m *ResultMatch[C, R]) Outcome(outcome func(C, R, error)) { m.outcome = outcome }

// Match appends a typed alternative returning only error. The method label is
// diagnostic only.
func (l *Lane) Match[C any](method string, callback func(HandlerVisit[C]) error) *Match[C] {
	m := &Match[C]{}
	l.routes = append(l.routes, &route{
		validate: validate[C],
		match:    func(t reflect.Type) bool { return inspect.Satisfies[C](t).OK() },
		encounter: func(at sail.Encounter, token grammar.Carrier, v live) error {
			var subject C
			entered := false
			err := invoke(v, method, func(c C) error {
				subject, entered = c, true
				return callback(HandlerVisit[C]{Encounter: at, Token: token, Value: c})
			})
			if entered && m.outcome != nil {
				m.outcome(subject, err)
			}
			return err
		},
	})
	return m
}

// MatchResult appends a typed alternative returning a structured outcome R
// alongside error. The method label is diagnostic only.
func (l *Lane) MatchResult[C any, R any](method string, callback func(HandlerVisit[C]) (R, error)) *ResultMatch[C, R] {
	m := &ResultMatch[C, R]{}
	l.routes = append(l.routes, &route{
		validate: validate[C],
		match:    func(t reflect.Type) bool { return inspect.Satisfies[C](t).OK() },
		encounter: func(at sail.Encounter, token grammar.Carrier, v live) error {
			var subject C
			var result R
			entered := false
			err := invoke(v, method, func(c C) error {
				subject, entered = c, true
				var callErr error
				result, callErr = callback(HandlerVisit[C]{Encounter: at, Token: token, Value: c})
				return callErr
			})
			if entered && m.outcome != nil {
				m.outcome(subject, result, err)
			}
			return err
		},
	})
	return m
}

type junctionHook struct {
	validate  func() error
	encounter func(sail.Encounter, *grammar.Junction, live) error
}

type memberHook struct {
	validate     func() error
	selectMember func(live, string) (bool, error)
}

// MemberMatch observes selection failures after checked invocation.
type MemberMatch[C any] struct{ outcome func(C, string, error) }

// Outcome observes an entered selector after checked invocation.
func (m *MemberMatch[C]) Outcome(outcome func(C, string, error)) { m.outcome = outcome }

// Hooks configures explicit dispatch lanes for one traversal Run:
//   - OnAny dispatches all Carrier subjects (both leaves and Collections)
//   - OnLeaf dispatches non-Collection Carrier subjects only
//   - OnCollection dispatches Collection subjects before cached-member descent
//   - OnMember selects which cached members of matching Collections descend
//   - OnJunction visits declared Junctions
type Hooks struct {
	any        *Lane
	leaf       *Lane
	collection *Lane
	junction   *junctionHook
	member     *memberHook
}

// OnAny returns the uniform Carrier lane, creating it on first access.
func (h *Hooks) OnAny() *Lane {
	if h.any == nil {
		h.any = &Lane{}
	}
	return h.any
}

// OnLeaf returns the non-Collection Carrier lane, creating it on first access.
func (h *Hooks) OnLeaf() *Lane {
	if h.leaf == nil {
		h.leaf = &Lane{}
	}
	return h.leaf
}

// OnCollection returns the Collection lane (dispatched before member descent),
// creating it on first access.
func (h *Hooks) OnCollection() *Lane {
	if h.collection == nil {
		h.collection = &Lane{}
	}
	return h.collection
}

// OnJunction registers a typed junction callback.
func (h *Hooks) OnJunction[C any](method string, callback func(JunctionVisit[C]) error) {
	h.junction = &junctionHook{validate: validate[C], encounter: func(at sail.Encounter, token *grammar.Junction, v live) error {
		return invoke(v, method, func(c C) error { return callback(JunctionVisit[C]{Encounter: at, Token: token, Value: c}) })
	}}
}

// OnMember selects cached member descent for matching collections in this run.
// Nonmatching collections retain normal cached traversal.
func (h *Hooks) OnMember[C any](method string, callback func(C, string) (bool, error)) *MemberMatch[C] {
	m := &MemberMatch[C]{}
	h.member = &memberHook{validate: validate[C], selectMember: func(v live, name string) (bool, error) {
		selected := true
		var subject C
		entered := false
		err := invoke(v, method, func(c C) error {
			subject, entered = c, true
			var err error
			selected, err = callback(c, name)
			return err
		})
		if entered && m.outcome != nil {
			m.outcome(subject, name, err)
		}
		return selected, err
	}}
	return m
}

func validate[C any]() error {
	t := intel.CaptureType[C]()
	if !t.IsInterfaceKind().OK() {
		return fmt.Errorf("routing subject %v must be an interface", t)
	}
	return nil
}

func validateLane(name string, l *Lane) error {
	if l == nil {
		return nil
	}
	for _, r := range l.routes {
		if err := r.validate(); err != nil {
			return fmt.Errorf("%s configuration: %w", name, err)
		}
	}
	return nil
}

func invoke[C any](v live, method string, callback func(C) error) error {
	if !inspect.Satisfies[C](v.typ).OK() {
		return nil
	}
	s, check := v.value.AsStruct()
	if !check.OK() {
		return fmt.Errorf("access %s: %s", method, check.Why())
	}
	err, check := s.Invoke[C, error](method, func(c C) (error, logic.Check) { return callback(c), logic.Ok() })
	if !check.OK() {
		return fmt.Errorf("invoke %s: %s", method, check.Why())
	}
	return err
}

type locationProvider interface {
	ChartLocation() (*sail.ChartLocation, logic.Check)
}

func resolve(target any, token locationProvider) (live, error) {
	location, check := token.ChartLocation()
	if !check.OK() {
		return live{}, fmt.Errorf("locate declaration: %s", check.Why())
	}
	field, check := location.Resolve(target)
	if !check.OK() {
		return live{}, fmt.Errorf("resolve declaration: %s", check.Why())
	}
	address, check := field.Address()
	if !check.OK() {
		return live{}, fmt.Errorf("address declaration: %s", check.Why())
	}
	return live{field, reflect.TypeOf(address)}, nil
}

// Run validates hook configuration and traverses target fail-fast in ChartOrder.
func (e *Engine) Run(target any, hooks Hooks) error {
	if err := validateLane("any", hooks.any); err != nil {
		return err
	}
	if err := validateLane("leaf", hooks.leaf); err != nil {
		return err
	}
	if err := validateLane("collection", hooks.collection); err != nil {
		return err
	}
	if hooks.junction != nil {
		if err := hooks.junction.validate(); err != nil {
			return fmt.Errorf("junction configuration: %w", err)
		}
	}
	if hooks.member != nil {
		if err := hooks.member.validate(); err != nil {
			return fmt.Errorf("member configuration: %w", err)
		}
	}
	return e.run(target, hooks)
}

func (e *Engine) run(target any, hooks Hooks) error {
	v := reflect.ValueOf(target)
	if !v.IsValid() || v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("target must be a non-nil pointer to a struct")
	}
	if carrier.IsCarrierType(v.Type()) || inspect.Satisfies[carrier.Collection](v.Type()).OK() {
		value, check := intel.CaptureValue(target)
		if !check.OK() {
			return fmt.Errorf("capture member: %s", check.Why())
		}
		return e.handle(sail.Encounter{}, nil, live{value, v.Type()}, hooks)
	}
	model, err := e.nav.Populate(reflect.Zero(v.Type().Elem()).Interface())
	if err != nil {
		return fmt.Errorf("populate grammar: %w", err)
	}
	var first error
	err = e.nav.Survey(model, sail.ChartOrder, struct{}{},
		sail.Select[*grammar.Junction]().Encounter(func(at sail.Encounter, p struct{}, token *grammar.Junction) struct{} {
			if first == nil && hooks.junction != nil {
				var l live
				l, first = resolve(target, token)
				if first == nil {
					first = hooks.junction.encounter(at, token, l)
				}
				if first != nil {
					first = fmt.Errorf("junction path %q: %w", token.Path.Get(), first)
				}
			}
			return p
		}),
		sail.Select[grammar.Carrier]().Encounter(func(at sail.Encounter, p struct{}, token grammar.Carrier) struct{} {
			if first == nil {
				var l live
				l, first = resolve(target, token)
				if first == nil {
					first = e.handle(at, token, l, hooks)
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

func (e *Engine) handle(at sail.Encounter, token grammar.Carrier, v live, hooks Hooks) error {
	isCarrier := carrier.IsCarrierType(v.typ)
	isCollection := inspect.Satisfies[carrier.Collection](v.typ).OK()

	if isCarrier && hooks.any != nil {
		if err := hooks.any.dispatch(at, token, v); err != nil {
			return err
		}
	}
	if isCarrier && !isCollection && hooks.leaf != nil {
		if err := hooks.leaf.dispatch(at, token, v); err != nil {
			return err
		}
	}
	if !isCollection {
		return nil
	}
	if hooks.collection != nil {
		if err := hooks.collection.dispatch(at, token, v); err != nil {
			return err
		}
	}
	return invoke(v, "WalkMembers", func(c carrier.Collection) error {
		return carrier.WalkMembers(c, func(name string, member any) error {
			if hooks.member != nil {
				selected, err := hooks.member.selectMember(v, name)
				if err != nil {
					return err
				}
				if !selected {
					return nil
				}
			}
			return e.run(member, hooks)
		})
	})
}
