package binding_test

import (
	"testing"

	"github.com/qlustra/conduit/internal/composition/binding"
)

type receiver struct{ events []string }

func (r *receiver) ComposePath(string)                  { r.events = append(r.events, "path") }
func (r *receiver) ConduitBindMetadata(binding.Binding) { r.events = append(r.events, "metadata") }

func TestBindAppliesPathBeforeMetadata(t *testing.T) {
	r := new(receiver)
	binding.Bind(r, binding.Binding{Path: "path", Base: "base", DeclaredPath: "declared"})
	if len(r.events) != 2 || r.events[0] != "path" || r.events[1] != "metadata" {
		t.Fatalf("events = %v, want [path metadata]", r.events)
	}
}
