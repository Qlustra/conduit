package layout

// Loadable is implemented by stateful values that can load content from disk
// into memory.
type Loadable interface {
	Load(Context) (ResultCode, error)
	HasContent() bool
	Unload()
}
