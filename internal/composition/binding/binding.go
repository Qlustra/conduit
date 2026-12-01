// Package binding defines the internal contract for binding composition metadata.
package binding

// Binding describes the path and declaration metadata for a composed value.
type Binding struct {
	Path         string
	Base         string
	DeclaredPath string
}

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
