// Package composition traverses declaration models and correlates them with live layouts.
package composition

import (
	"fmt"
	"reflect"

	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/intel/logic"
	"github.com/qlustra/sail"
)

// Visit exposes Sail's declaration and position alongside the address of its live field.
// Token is a pointer to a grammar Junction or terminal declaration, including its features.
type Visit struct {
	Encounter sail.Encounter
	Token     any
	Location  *sail.ChartLocation
	Address   any
}

type occurrence interface {
	ChartLocation() (*sail.ChartLocation, logic.Check)
}

// Walk surveys declarations in depth-first Chart order. Sail surveys a model of
// the root type; each visit resolves that model position against target. A nil
// visitor omits callbacks but still resolves fields. No paths are interpreted
// and no layout operations run.
// After a visitor or resolution error, Survey continues but further resolution
// and visitor calls are suppressed.
func Walk(target any, visit func(Visit) error) error {
	v := reflect.ValueOf(target)
	if !v.IsValid() || v.Kind() != reflect.Pointer || v.IsNil() || v.Type().Elem().Kind() != reflect.Struct {
		return fmt.Errorf("composition: target must be a non-nil pointer to a struct")
	}
	nav, err := sail.Compile[grammar.Layout]()
	if err != nil {
		return fmt.Errorf("composition: compile grammar: %w", err)
	}
	model, err := nav.Populate(reflect.Zero(v.Type().Elem()).Interface())
	if err != nil {
		return fmt.Errorf("composition: populate grammar: %w", err)
	}
	var walkErr error
	err = nav.Survey(model, sail.ChartOrder, struct{}{},
		sail.Select[occurrence]().Encounter(func(at sail.Encounter, prefix struct{}, token occurrence) struct{} {
			if walkErr != nil {
				return prefix
			}
			location, check := token.ChartLocation()
			if !check.OK() {
				walkErr = fmt.Errorf("composition: locate declaration: %s", check.Why())
				return prefix
			}
			field, check := location.Resolve(target)
			if !check.OK() {
				walkErr = fmt.Errorf("composition: resolve declaration: %s", check.Why())
				return prefix
			}
			address, check := field.Address()
			if !check.OK() {
				walkErr = fmt.Errorf("composition: address declaration: %s", check.Why())
				return prefix
			}
			if visit != nil {
				if err := visit(Visit{Encounter: at, Token: token, Location: location, Address: address}); err != nil {
					walkErr = fmt.Errorf("composition: visit declaration: %w", err)
				}
			}
			return prefix
		}),
	)
	if walkErr != nil {
		return walkErr
	}
	if err != nil {
		return fmt.Errorf("composition: survey grammar: %w", err)
	}
	return nil
}
