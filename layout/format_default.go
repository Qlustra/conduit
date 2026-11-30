package layout

// Defaulter is implemented by values that can install in-memory defaults
// without consulting disk.
type Defaulter interface {
	Default() error
}

// DeepDefaulter is implemented by values that handle DefaultDeep traversal
// themselves.
type DeepDefaulter interface {
	DefaultDeep() error
}
