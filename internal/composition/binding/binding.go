// Package binding defines the internal contract for binding composition metadata.
package binding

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

// Receiver accepts composition paths and associated metadata.
type Receiver interface {
	ComposePath(string)
	ConduitBindMetadata(Binding)
}

// Bind applies the path before its associated metadata.
func Bind(r Receiver, b Binding) {
	r.ComposePath(b.Path)
	r.ConduitBindMetadata(b)
}
