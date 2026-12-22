package layout

// SlotEntry is one cached key-item pair returned by Slot.Entries.
type SlotEntry[T any] struct {
	Name string
	Item *T
}

// Slot models repeated child layouts under one directory.
//
// Each key maps to one child root below the slot path. Slot caches composed
// items in memory as shared, non-nil *T members; callers manage membership
// explicitly. The slot protects membership, not mutation of member objects.
// A present Get and a successful At, MustAt, or Require return a non-nil member.
type Slot[T any] struct {
	dirSlotRole
	slotCore[T, dirSlotSpec]
}

// NewSlot returns a slot rooted at root. Configure it through conduit.ComposeLayout
// before constructing cold members with At; Put and cached access remain available.
func NewSlot[T any](root Dir) Slot[T] {
	return Slot[T]{slotCore: newSlotCore[T, dirSlotSpec](root)}
}

// Entries returns a sorted snapshot of cached entries.
//
// Entries snapshots membership and pointers, not the members' mutable state.
// It is cache-based only; it does not discover from disk.
func (s *Slot[T]) Entries() []SlotEntry[T] {
	pairs := s.snapshot()
	entries := make([]SlotEntry[T], len(pairs))
	for i, pair := range pairs {
		entries[i] = SlotEntry[T]{Name: pair.name, Item: pair.item}
	}
	return entries
}
