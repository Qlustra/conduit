package layout

import "errors"

// Loadable is implemented by stateful values that can load content from disk
// into memory.
type Loadable interface {
	Load(Context) (ResultCode, error)
	HasContent() bool
	Unload()
}

// Load errors distinguish policy conflicts from underlying IO or codec failures.
var (
	ErrLoadStale       = errors.New("load source missing")
	ErrLoadConflict    = errors.New("load would replace divergent unsaved content")
	ErrLoadUnaccounted = errors.New("load found unaccounted member")
	// ErrLoadPreflight marks a failure before the content application pass.
	ErrLoadPreflight = errors.New("load preflight failed")
)
