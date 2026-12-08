// Package composition traverses declaration models and correlates them with live layouts.
package composition

import (
	"fmt"
	"path/filepath"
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
	// Prefix is the context inherited by this declaration, before its path is added.
	Prefix Prefix
	// Path is the accumulated lexical path; it has not been validated or bound.
	Path string
}

// Prefix is the inherited lexical composition context for an occurrence.
type Prefix struct {
	Root string // original composition root
	Base string // current accumulated path
}

type locationProvider interface {
	ChartLocation() (*sail.ChartLocation, logic.Check)
}

// Walk surveys declarations in depth-first Chart order. Sail surveys a model of
// the root type; each visit resolves that model position against target. A nil
// visitor omits callbacks but still resolves fields. Paths are accumulated
// lexically; this does not validate composition path safety. No layout operations run.
// After a visitor or resolution error, Survey continues but further resolution
// and visitor calls are suppressed.
func Walk(root string, target any, visit func(Visit) error) error {
	return walk(root, root, target, visit)
}

func walk(root, base string, target any, visit func(Visit) error) error {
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
	emit := func(at sail.Encounter, prefix Prefix, path string, token locationProvider) {
		if walkErr != nil {
			return
		}
		location, check := token.ChartLocation()
		if !check.OK() {
			walkErr = fmt.Errorf("composition: locate declaration: %s", check.Why())
			return
		}
		field, check := location.Resolve(target)
		if !check.OK() {
			walkErr = fmt.Errorf("composition: resolve declaration: %s", check.Why())
			return
		}
		address, check := field.Address()
		if !check.OK() {
			walkErr = fmt.Errorf("composition: address declaration: %s", check.Why())
			return
		}
		if visit != nil {
			if err := visit(Visit{Encounter: at, Token: token, Location: location, Address: address, Prefix: prefix, Path: path}); err != nil {
				walkErr = fmt.Errorf("composition: visit declaration: %w", err)
			}
		}
	}
	root = filepath.Clean(root)
	err = nav.Survey(model, sail.ChartOrder, Prefix{Root: root, Base: filepath.Clean(base)},
		sail.Select[*grammar.Junction]().Encounter(func(at sail.Encounter, prefix Prefix, token *grammar.Junction) Prefix {
			next := prefix
			next.Base = filepath.Join(prefix.Base, token.Path.Get())
			emit(at, prefix, next.Base, token)
			return next
		}),
		sail.Select[grammar.Handler]().Encounter(func(at sail.Encounter, prefix Prefix, token grammar.Handler) Prefix {
			emit(at, prefix, filepath.Join(prefix.Base, token.PathFeature().Get()), token)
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
