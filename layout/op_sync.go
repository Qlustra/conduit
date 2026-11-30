package layout

// Syncer is implemented by stateful values that can write eligible cached
// content back to disk.
type Syncer interface {
	Sync(ctx Context) (ResultCode, error)
}

// DeepSyncer is implemented by values that handle SyncDeep traversal
// themselves.
type DeepSyncer interface {
	SyncDeep(ctx Context) (ResultCode, error)
}
