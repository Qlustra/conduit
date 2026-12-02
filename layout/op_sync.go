package layout

// Syncer is implemented by stateful values that can write eligible cached
// content back to disk.
type Syncer interface {
	Sync(ctx Context) (ResultCode, error)
}
