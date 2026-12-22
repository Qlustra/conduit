// Package binding defines the internal contract for anchoring live Handlers
// into a composed Topology.
package binding

import "path/filepath"

// Binding describes the path and declaration metadata for a composed value.
type Binding struct {
	Path         string
	Base         string
	DeclaredPath string
	// Root has no declaration-site path, unlike a field in a layout.
	Root           bool
	MemberComposer MemberComposer
}

// MemberComposer binds a freshly allocated member at path within the original base.
type MemberComposer func(path, base string, target any) error

// Anchor holds composition metadata anchored onto a live Handler.
//
// Anchor intentionally has no exported methods so embedding it via an
// unexported type alias promotes zero methods onto public Handlers.
type Anchor struct {
	base        string
	hasBase     bool
	declared    string
	hasDeclared bool
	composer    MemberComposer
}

func (a *Anchor) anchor(b Binding) {
	a.base = filepath.Clean(b.Base)
	a.hasBase = true
	if !b.Root {
		a.declared = b.DeclaredPath
		a.hasDeclared = true
	}
	a.composer = b.MemberComposer
}

// WithBase returns an Anchor carrying only a composition base directory.
func WithBase(base string) Anchor {
	return Anchor{
		base:    filepath.Clean(base),
		hasBase: true,
	}
}

// Base returns the composition base directory recorded on a, if any.
func Base(a Anchor) (string, bool) { return a.base, a.hasBase }

// Declared returns the declaration-site path fragment recorded on a, if any.
func Declared(a Anchor) (string, bool) { return a.declared, a.hasDeclared }

// Composer returns the member composer recorded on a, if any.
func Composer(a Anchor) MemberComposer { return a.composer }

// Receiver accepts composition paths and associated anchor metadata.
type Receiver interface {
	ComposePath(string)
	anchor(Binding)
}

// Bind applies the path before its associated anchor metadata.
func Bind(r Receiver, b Binding) {
	r.ComposePath(b.Path)
	r.anchor(b)
}
