package layout

// FileSlotEntry is one cached key-item pair returned by FileSlot.Entries.
type FileSlotEntry[T any] struct {
	Name string
	Item *T
}

// FileSlot models repeated direct-child files under one directory.
//
// Each key maps directly to a file path below the slot root. FileSlot caches
// composed items in memory as shared, non-nil *T members; callers manage
// membership explicitly. The slot protects membership, not mutation of member
// objects. A present Get and a successful At, MustAt, or Require return a
// non-nil member.
type FileSlot[T any] struct {
	fileSlotRole
	slotCore[T, fileSlotSpec]
}

// NewFileSlot returns a file slot rooted at root. Configure it through
// conduit.ComposeLayout before constructing cold members with At.
func NewFileSlot[T any](root Dir) FileSlot[T] {
	return FileSlot[T]{slotCore: newSlotCore[T, fileSlotSpec](root)}
}

// Entries returns a sorted snapshot of cached entries.
//
// Entries snapshots membership and pointers, not the members' mutable state.
// It is cache-based only; it does not discover from disk.
func (s *FileSlot[T]) Entries() []FileSlotEntry[T] {
	pairs := s.snapshot()
	entries := make([]FileSlotEntry[T], len(pairs))
	for i, pair := range pairs {
		entries[i] = FileSlotEntry[T]{Name: pair.name, Item: pair.item}
	}
	return entries
}
