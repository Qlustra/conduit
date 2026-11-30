package layout

// DiskState records what a stateful node currently knows about the
// corresponding filesystem entry.
type DiskState uint8

const (
	// DiskUnknown means disk state has not been observed, or known state was
	// discarded during composition.
	DiskUnknown DiskState = iota

	// DiskMissing means the entry was checked and was absent on disk.
	DiskMissing

	// DiskPresent means the entry was checked and was present on disk.
	DiskPresent
)

// MemoryState records what a stateful node currently knows about its in-memory
// value.
type MemoryState uint8

const (
	// MemoryUnknown means no meaningful in-memory content is currently loaded.
	MemoryUnknown MemoryState = iota

	// MemoryLoaded means in-memory content reflects what was loaded from disk.
	MemoryLoaded

	// MemorySynced means in-memory content was written to disk by Conduit.
	MemorySynced

	// MemoryDirty means in-memory content was set or changed after load or sync.
	MemoryDirty
)

// Scannable is implemented by values that can refresh disk-state metadata
// without changing their cached in-memory content.
type Scannable interface {
	Scan() (DiskState, error)
}

// DeepScanner is implemented by values that handle ScanDeep traversal
// themselves.
type DeepScanner interface {
	ScanDeep(ctx Context) (ResultCode, error)
}
