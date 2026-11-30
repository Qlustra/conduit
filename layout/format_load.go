package layout

// Loadable is implemented by stateful values that can load content from disk
// into memory.
type Loadable interface {
	Load() (bool, error)
	HasContent() bool
	Unload()
}

// DeepLoader is implemented by values that handle LoadDeep traversal
// themselves.
type DeepLoader interface {
	LoadDeep(ctx Context) (ResultCode, error)
}
