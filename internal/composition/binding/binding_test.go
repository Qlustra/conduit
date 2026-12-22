package binding_test

import (
	"testing"

	"github.com/qlustra/conduit/internal/composition/binding"
)

type receiver struct {
	binding.Anchor
	path    string
	hadBase bool
}

func (r *receiver) ComposePath(path string) {
	_, r.hadBase = binding.Base(r.Anchor)
	r.Anchor = binding.Anchor{}
	r.path = path
}

func TestBindAppliesPathBeforeAnchorMetadata(t *testing.T) {
	r := &receiver{Anchor: binding.WithBase("old-base")}
	binding.Bind(r, binding.Binding{Path: "path", Base: "base", DeclaredPath: "declared"})
	if !r.hadBase {
		t.Fatal("ComposePath did not run before anchor reset")
	}
	if r.path != "path" {
		t.Fatalf("path = %q, want path", r.path)
	}
	if base, ok := binding.Base(r.Anchor); !ok || base != "base" {
		t.Fatalf("Base = (%q, %v), want (base, true)", base, ok)
	}
	if declared, ok := binding.Declared(r.Anchor); !ok || declared != "declared" {
		t.Fatalf("Declared = (%q, %v), want (declared, true)", declared, ok)
	}
}

func TestBindRootOmitsDeclaredPath(t *testing.T) {
	r := new(receiver)
	binding.Bind(r, binding.Binding{Path: "root", Base: "root", DeclaredPath: "ignored", Root: true})
	if base, ok := binding.Base(r.Anchor); !ok || base != "root" {
		t.Fatalf("Base = (%q, %v), want (root, true)", base, ok)
	}
	if declared, ok := binding.Declared(r.Anchor); ok || declared != "" {
		t.Fatalf("Declared = (%q, %v), want (\"\", false)", declared, ok)
	}
}
