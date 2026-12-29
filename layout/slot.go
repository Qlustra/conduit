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

// LinkSlotItem is the built-in link node family supported by LinkSlot.
type LinkSlotItem interface {
	Link | FileLink | DirLink
}

// LinkSlotEntry is one cached key-item pair returned by LinkSlot.Entries.
type LinkSlotEntry[T LinkSlotItem] struct {
	Name string
	Item *T
}

// LinkSlot models repeated direct-child symlink entries under one directory.
//
// Each key maps directly to a symlink path below the slot root. LinkSlot caches
// composed items in memory as shared, non-nil *T members; callers manage
// membership explicitly. The slot protects membership, not mutation of member
// objects. A present Get and a successful At, MustAt, or Require return a
// non-nil member.
type LinkSlot[T LinkSlotItem] struct {
	linkSlotRole
	slotCore[T, linkSlotSpec]
}

// NewLinkSlot returns a link slot rooted at root. Configure it through
// conduit.ComposeLayout before constructing cold members with At.
func NewLinkSlot[T LinkSlotItem](root Dir) LinkSlot[T] {
	return LinkSlot[T]{slotCore: newSlotCore[T, linkSlotSpec](root)}
}

// Entries returns a sorted snapshot of cached entries.
//
// Entries snapshots membership and pointers, not the members' mutable state.
// It is cache-based only; it does not discover from disk.
func (s *LinkSlot[T]) Entries() []LinkSlotEntry[T] {
	pairs := s.snapshot()
	entries := make([]LinkSlotEntry[T], len(pairs))
	for i, pair := range pairs {
		entries[i] = LinkSlotEntry[T]{Name: pair.name, Item: pair.item}
	}
	return entries
}
