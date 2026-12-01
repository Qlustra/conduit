package composition

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/qlustra/conduit/internal/composition/binding"
	"github.com/qlustra/conduit/internal/grammar"
)

// Compose traverses the declared layout and binds every supported live handler
// to its validated path. Junctions contribute path context but have no receiver.
func Compose(root string, target any) error {
	root = filepath.Clean(root)
	return Walk(root, target, func(v Visit) error {
		var declared string
		switch token := v.Token.(type) {
		case *grammar.Junction:
			if !token.Path.Present() {
				return fmt.Errorf("path feature is required")
			}
			declared = token.Path.Get()
		case grammar.Handler:
			feature := token.PathFeature()
			if !feature.Present() {
				return fmt.Errorf("path feature is required")
			}
			declared = feature.Get()
		default:
			return fmt.Errorf("unsupported composition declaration %T", v.Token)
		}
		if filepath.IsAbs(declared) {
			return fmt.Errorf("path %q must be relative", declared)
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
		binding.Bind(receiver, binding.Binding{Path: v.Path, Base: v.Prefix.Root, DeclaredPath: declared})
		return nil
	})
}

func withinRoot(path, root string) bool {
	rel, err := filepath.Rel(root, filepath.Clean(path))
	return err == nil && rel != ".." && !filepath.IsAbs(rel) && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
