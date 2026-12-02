package layout

// Loadable is implemented by stateful values that can load content from disk
// into memory.
type Loadable interface {
	Load() (bool, error)
	HasContent() bool
	Unload()
}
