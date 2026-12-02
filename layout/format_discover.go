package layout

// Discoverable is implemented by values that can observe disk state without
// loading content into memory.
type Discoverable interface {
	Discover() (DiskState, error)
}
