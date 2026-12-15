// Package traversal provides experimental Sail-backed cached traversal.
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

func New() (*Engine, error) {
	nav, err := sail.Compile[grammar.Layout]()
	if err != nil {
		return nil, fmt.Errorf("compile grammar: %w", err)
	}
	return &Engine{nav: nav}, nil
}

// HandlerVisit carries a terminal subject and, for declared fields, Sail evidence.
// Handler and collection hooks share this evidence. Direct subject roots and
// cached members that are themselves terminal subjects have no declaration:
// Token is nil and Encounter is zero. Value remains the actual live subject.
type HandlerVisit[C any] struct {
	Encounter sail.Encounter
	Token     grammar.Handler
	Value     C
}
type JunctionVisit[C any] struct {
	Encounter sail.Encounter
	Token     *grammar.Junction
	Value     C
}
type live struct {
	value *capture.ValueInterrogator
	typ   reflect.Type
}
type handlerHook struct {
	validate  func() error
	match     func(reflect.Type) bool
	encounter func(sail.Encounter, grammar.Handler, live) error
}

// HandlerHook owns ordered alternatives for terminal handlers.
type HandlerHook struct{ routes []*handlerHook }

// HandlerMatch holds the typed outcome for one alternative.
type HandlerMatch[C any] struct{ outcome func(C, error) }

// Outcome observes the checked invocation only when its callback was entered.
func (m *HandlerMatch[C]) Outcome(outcome func(C, error)) { m.outcome = outcome }

type junctionHook struct {
	validate  func() error
	encounter func(sail.Encounter, *grammar.Junction, live) error
}

type memberHook struct {
	validate     func() error
	selectMember func(live, string) (bool, error)
}

// OnHandler returns the handler hook, creating it on first access.
func (h *Hooks) OnHandler() *HandlerHook {
	if h.handler == nil {
		h.handler = &HandlerHook{}
	}
	return h.handler
}

// Match appends a typed alternative. The label is diagnostic only.
func (h *HandlerHook) Match[C any](method string, callback func(HandlerVisit[C]) error) *HandlerMatch[C] {
	m := &HandlerMatch[C]{}
	h.routes = append(h.routes, &handlerHook{validate: validate[C], match: func(t reflect.Type) bool { return inspect.Satisfies[C](t).OK() }, encounter: func(at sail.Encounter, token grammar.Handler, v live) error {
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
	}})
	return m
}

// OnJunction registers a typed junction callback.
func (h *Hooks) OnJunction[C any](method string, callback func(JunctionVisit[C]) error) {
	h.junction = &junctionHook{validate: validate[C], encounter: func(at sail.Encounter, token *grammar.Junction, v live) error {
		return invoke(v, method, func(c C) error { return callback(JunctionVisit[C]{Encounter: at, Token: token, Value: c}) })
	}}
}

// OnCollection registers a typed callback before cached-member descent.
func (h *Hooks) OnCollection[C any](method string, callback func(HandlerVisit[C]) error) *HandlerMatch[C] {
	m := &HandlerMatch[C]{}
	h.collection = &handlerHook{validate: validate[C], encounter: func(at sail.Encounter, token grammar.Handler, v live) error {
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
	}}
	return m
}

// MemberMatch observes selection failures after checked invocation.
type MemberMatch[C any] struct{ outcome func(C, string, error) }

// Outcome observes an entered selector after checked invocation.
func (m *MemberMatch[C]) Outcome(outcome func(C, string, error)) { m.outcome = outcome }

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

// Hooks holds handler alternatives and one route each for junctions and collections.
type Hooks struct {
	handler    *HandlerHook
	junction   *junctionHook
	collection *handlerHook
	member     *memberHook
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

func (e *Engine) Run(target any, hooks Hooks) error {
	if hooks.handler != nil {
		for _, route := range hooks.handler.routes {
			if err := route.validate(); err != nil {
				return fmt.Errorf("handler configuration: %w", err)
			}
		}
	}
	if hooks.junction != nil {
		if err := hooks.junction.validate(); err != nil {
			return fmt.Errorf("junction configuration: %w", err)
		}
	}
	if hooks.collection != nil {
		if err := hooks.collection.validate(); err != nil {
			return fmt.Errorf("collection configuration: %w", err)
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
	if isHandler(v.Type()) || inspect.Satisfies[carrier.Collection](v.Type()).OK() {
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
		sail.Select[grammar.Handler]().Encounter(func(at sail.Encounter, p struct{}, token grammar.Handler) struct{} {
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
func (e *Engine) handle(at sail.Encounter, token grammar.Handler, v live, hooks Hooks) error {
	if isHandler(v.typ) && hooks.handler != nil {
		for _, route := range hooks.handler.routes {
			if route.match(v.typ) {
				if err := route.encounter(at, token, v); err != nil {
					return err
				}
				break
			}
		}
	}
	if !inspect.Satisfies[carrier.Collection](v.typ).OK() {
		return nil
	}
	if hooks.collection != nil {
		if err := hooks.collection.encounter(at, token, v); err != nil {
			return fmt.Errorf("populate source: %w", err)
		}
	}
	return invoke(v, "ConduitCachedMembers", func(c carrier.Collection) error {
		return c.ConduitCachedMembers(func(name string, member any) error {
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

// isHandler recognizes terminal carrier roles, including slot roles. Collection
// access is checked independently; role witness methods are not invoked.
func isHandler(t reflect.Type) bool {
	return inspect.Satisfies[carrier.Directory](t).OK() || inspect.Satisfies[carrier.File](t).OK() ||
		inspect.Satisfies[carrier.AnyLink](t).OK() || inspect.Satisfies[carrier.DirSlot](t).OK() ||
		inspect.Satisfies[carrier.FileSlot](t).OK() || inspect.Satisfies[carrier.LinkSlot](t).OK()
}
