// Package composition traverses declaration models and correlates them with live layouts.
package composition

import (
	"fmt"
	"path/filepath"
	"reflect"

	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/sail"
	"github.com/qlustra/sail/live"
)

// Visit exposes Sail's live encounter and declaration alongside the address of its live field.
// Token is a pointer to a grammar Junction or terminal declaration, including its features.
type Visit struct {
	Encounter live.Encounter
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

// Walk explores declarations in depth-first Chart order alongside target. A nil
// visitor omits callbacks while still resolving fields. Paths are accumulated
// lexically; this does not validate composition path safety. No layout
// operations run. Exploration stops immediately on the first error.
func Walk(root string, target any, visit func(Visit) error) error {
	return walk(root, root, target, visit)
}

func walk(root, base string, target any, visit func(Visit) error) error {
	v := reflect.ValueOf(target)
	if !v.IsValid() || v.Kind() != reflect.Pointer || v.IsNil() || v.Type().Elem().Kind() != reflect.Struct {
		return fmt.Errorf("composition: target must be a non-nil pointer to a struct")
	}
	nav, err := grammar.Navigator()
	if err != nil {
		return fmt.Errorf("composition: compile grammar: %w", err)
	}
	model, err := nav.Populate(reflect.Zero(v.Type().Elem()).Interface())
	if err != nil {
		return fmt.Errorf("composition: populate grammar: %w", err)
	}
	emit := func(at live.Encounter, prefix Prefix, path string, token any) error {
		address, check := at.Field().Address()
		if !check.OK() {
			return fmt.Errorf("composition: address declaration: %s", check.Why())
		}
		if visit != nil {
			if err := visit(Visit{
				Encounter: at,
				Token:     token,
				Location:  at.Location(),
				Address:   address,
				Prefix:    prefix,
				Path:      path,
			}); err != nil {
				return fmt.Errorf("composition: visit declaration: %w", err)
			}
		}
		return nil
	}
	root = filepath.Clean(root)
	return nav.Explore(model, target, sail.ChartOrder, Prefix{Root: root, Base: filepath.Clean(base)},
		live.Select[*grammar.Junction]().Encounter(func(at live.Encounter, prefix Prefix, token *grammar.Junction) (Prefix, error) {
			next := prefix
			next.Base = filepath.Join(prefix.Base, token.Path.Get())
			if err := emit(at, prefix, next.Base, token); err != nil {
				return prefix, err
			}
			return next, nil
		}),
		live.Select[grammar.Carrier]().Encounter(func(at live.Encounter, prefix Prefix, token grammar.Carrier) (Prefix, error) {
			if err := emit(at, prefix, filepath.Join(prefix.Base, token.PathFeature().Get()), token); err != nil {
				return prefix, err
			}
			return prefix, nil
		}),
	)
}
