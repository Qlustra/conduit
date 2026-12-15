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

// MemoryState records the state of a stateful node's in-memory intent.
// It does not by itself establish whether a cached value is present.
type MemoryState uint8

const (
	// MemoryUnknown means no meaningful in-memory content is currently loaded.
	MemoryUnknown MemoryState = iota

	// MemoryLoaded means in-memory content originated in a successful disk read;
	// it does not prove alignment with a separate observation or current disk state.
	MemoryLoaded

	// MemorySynced means Save fulfilled the intent, either by applying a write
	// and observing afterward or by verifying it was already satisfied. It does
	// not require a cached value or prove equality with current disk state.
	MemorySynced

	// MemoryDirty means in-memory content was set or changed after load or sync.
	MemoryDirty
)
