package composition

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/composition/binding"
	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/internal/grammar"
)

// Compose traverses the declared layout and binds every supported live handler
// to its validated path. Junctions contribute path context but have no receiver.
func Compose(root string, target any) error {
	return compose(root, root, target)
}

// ComposeAt binds target at path while enforcing lexical containment within root.
// Used by collection member scaffolding to compose a candidate without mutating
// the slot cache before validation succeeds.
func ComposeAt(path, root string, target any) error {
	return compose(path, root, target)
}

func compose(path, root string, target any) error {
	if strings.TrimSpace(root) == "" {
		return fmt.Errorf("composition: root path must not be empty")
	}
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("composition: path must not be empty")
	}
	root, path = filepath.Clean(root), filepath.Clean(path)
	v := reflect.ValueOf(target)
	if !v.IsValid() || v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return fmt.Errorf("composition: target must be a non-nil pointer to a struct")
	}
	if !withinRoot(path, root) {
		return fmt.Errorf("path %q resolves outside composition root %q", path, root)
	}
	if carrier.IsCarrier(target) {
		receiver, ok := target.(binding.Receiver)
		if !ok {
			return fmt.Errorf("root %T does not implement binding.Receiver", target)
		}
		binding.Bind(receiver, binding.Binding{Path: path, Base: root, Root: true, MemberComposer: compose})
		return nil
	}
	return walk(root, path, target, func(v Visit) error {
		var declared string
		switch token := v.Token.(type) {
		case *grammar.Junction:
			if !token.Path.Present() {
				return fmt.Errorf("path feature is required")
			}
			if _, err := grammar.ParseScope(token.Scope); err != nil {
				return err
			}
			if err := grammar.ValidateJunctionSteward(token); err != nil {
				return err
			}
			declared = token.Path.Get()
		case grammar.Carrier:
			feature := token.PathFeature()
			if !feature.Present() {
				return fmt.Errorf("path feature is required")
			}
			if _, err := grammar.ParseScope(token.ScopeFeature()); err != nil {
				return err
			}
			if _, err := grammar.ParseSteward(token); err != nil {
				return err
			}
			declared = feature.Get()
		default:
			return fmt.Errorf("unsupported composition declaration %T", v.Token)
		}
		if err := fsys.ValidateDeclaredRelativePath(declared); err != nil {
			return err
		}
		if !withinRoot(v.Path, v.Prefix.Root) {
			return fmt.Errorf("path %q resolves outside composition root %q", declared, v.Prefix.Root)
		}
		if _, junction := v.Token.(*grammar.Junction); junction {
			return nil
		}
		receiver, ok := v.Address.(binding.Receiver)
		if !ok {
			return fmt.Errorf("declaration %T does not implement binding.Receiver", v.Address)
		}
		binding.Bind(receiver, binding.Binding{Path: v.Path, Base: v.Prefix.Root, DeclaredPath: declared, MemberComposer: compose})
		return nil
	})
}

func withinRoot(path, root string) bool {
	rel, err := filepath.Rel(root, filepath.Clean(path))
	return err == nil && rel != ".." && !filepath.IsAbs(rel) && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
