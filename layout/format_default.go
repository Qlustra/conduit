package layout

// Defaulter is implemented by values that can install in-memory defaults
// without consulting disk.
type Defaulter interface {
	Default() error
}
