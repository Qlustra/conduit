package layout

import (
	"fmt"
	"iter"
	"os"
	"sort"
	"sync"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/composition/binding"
)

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
	carrier.DirSlotRole
	root     Dir
	composer binding.MemberComposer
	mu       sync.RWMutex
	items    map[string]*T
	members  map[string]MemberEvidence
}

// NewSlot returns a slot rooted at root. Configure it through conduit.ComposeLayout
// before constructing cold members with At; Put and cached access remain available.
func NewSlot[T any](root Dir) Slot[T] {
	return Slot[T]{root: root}
}

// Observe publishes fresh evidence on the slot's actual directory root.
func (s *Slot[T]) Observe(ctx Context) (Observation, error) { return s.root.Observe(ctx) }

// Observation returns the slot root's last published evidence.
func (s *Slot[T]) Observation() Observation { return s.root.Observation() }

// Path returns the slot root directory path.
func (s *Slot[T]) Path() string {
	return s.root.Path()
}

func (s *Slot[T]) ComposedBaseDir() (Dir, bool) {
	return s.root.ComposedBaseDir()
}

func (s *Slot[T]) DeclaredPath() (string, bool) {
	return s.root.DeclaredPath()
}

func (s *Slot[T]) JoinDeclaredPath(parts ...string) (string, bool) {
	return s.root.JoinDeclaredPath(parts...)
}

func (s *Slot[T]) ComposedRelativePath() (string, bool) {
	return s.root.ComposedRelativePath()
}

func (s *Slot[T]) JoinComposedPath(parts ...string) (string, bool) {
	return s.root.JoinComposedPath(parts...)
}

// Exists reports whether the slot root currently exists on disk.
func (s *Slot[T]) Exists() bool {
	return s.root.Exists()
}

// Root returns the slot root directory handle.
func (s *Slot[T]) Root() Dir {
	return s.root
}

// Len returns the number of cached items.
func (s *Slot[T]) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.items)
}

// Has reports whether a child directory with name currently exists on disk.
func (s *Slot[T]) Has(name string) bool {
	if err := validateSlotItemName("slot item", name); err != nil {
		return false
	}
	_, err := os.Stat(s.root.Dir(name).Path())
	return err == nil
}

// Get returns the cached item for name without composing a missing one.
func (s *Slot[T]) Get(name string) (*T, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	item, ok := s.items[name]
	return item, ok
}

// Put inserts or replaces a cached item without touching disk. It rejects nil.
func (s *Slot[T]) Put(name string, item *T) error {
	if item == nil {
		return fmt.Errorf("slot item %q is nil", name)
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.items == nil {
		s.items = make(map[string]*T)
	}
	s.items[name] = item
	delete(s.members, name)
	return nil
}

// Remove evicts a cached item without touching disk.
func (s *Slot[T]) Remove(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.items, name)
	delete(s.members, name)
}

// Delete removes the child directory tree from disk and evicts the cached
// item.
func (s *Slot[T]) Delete(name string, ctx Context) error {
	if err := validateSlotItemName("slot item", name); err != nil {
		return err
	}
	if err := s.root.Dir(name).DeleteIfExists(ctx); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.items, name)
	delete(s.members, name)
	return nil
}

// Empty drops all cached items without touching disk.
func (s *Slot[T]) Empty() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.items = make(map[string]*T)
	s.members = nil
}

// IsEmpty reports whether the collection has no cached members.
func (s *Slot[T]) IsEmpty() bool { return s.Len() == 0 }

// Entries returns a sorted snapshot of cached entries.
//
// Entries snapshots membership and pointers, not the members' mutable state.
// It is cache-based only; it does not discover from disk.
func (s *Slot[T]) Entries() []SlotEntry[T] {
	s.mu.RLock()
	entries := make([]SlotEntry[T], 0, len(s.items))
	for name, item := range s.items {
		entries = append(entries, SlotEntry[T]{
			Name: name,
			Item: item,
		})
	}
	s.mu.RUnlock()

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})

	return entries
}

// All iterates cached entries in sorted key order.
//
// All is cache-based only; it does not discover from disk.
func (s *Slot[T]) All() iter.Seq2[string, *T] {
	return func(yield func(string, *T) bool) {
		for _, entry := range s.Entries() {
			if !yield(entry.Name, entry.Item) {
				return
			}
		}
	}
}

// Keys returns the cached item names in sorted order.
func (s *Slot[T]) Keys() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	keys := make([]string, 0, len(s.items))
	for k := range s.items {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// At returns the cached item for name, composing and caching it on demand when
// needed.
//
// At does not ensure the item exists on disk.
func (s *Slot[T]) At(name string) (*T, error) {
	item, _, err := s.at(name)
	return item, err
}

func (s *Slot[T]) at(name string) (*T, bool, error) {
	if err := validateSlotItemName("slot item", name); err != nil {
		return nil, false, err
	}
	s.mu.RLock()
	// Fast path under RLock. On a miss, compose outside the mutex and
	// re-check under Lock so concurrent callers converge on one cached item.
	if item, ok := s.items[name]; ok {
		s.mu.RUnlock()
		return item, false, nil
	}
	s.mu.RUnlock()

	// Compose outside the lock, then check again under the write lock.
	child := s.root.Dir(name)
	item, err := composeSlotMember[T](s.composer, child.Path(), s.root)
	if err != nil {
		return nil, false, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.items == nil {
		s.items = make(map[string]*T)
	}

	// Another goroutine may have populated s.items[name] while we were composing.
	if existing, ok := s.items[name]; ok {
		return existing, false, nil
	}

	s.items[name] = item
	return item, true, nil
}

// MustAt returns At(name) or panics on composition error.
func (s *Slot[T]) MustAt(name string) *T {
	v, err := s.At(name)
	if err != nil {
		panic(err)
	}
	return v
}

// Require returns the named item only if its child directory already exists on
// disk.
func (s *Slot[T]) Require(name string) (*T, error) {
	if err := validateSlotItemName("slot item", name); err != nil {
		return nil, err
	}
	child := s.root.Dir(name)
	if _, err := os.Stat(child.Path()); err != nil {
		return nil, fmt.Errorf("slot item %q not found under %s: %w", name, s.Path(), err)
	}

	return s.At(name)
}

// Compose

// ComposePath binds the slot root and clears the cache.
func (s *Slot[T]) ComposePath(path string) {
	s.root = NewDir(path)
	s.composer = nil
	s.items = make(map[string]*T)
	s.members = nil
}

// ConduitBindMetadata forwards composition metadata to the slot's named root.
func (s *Slot[T]) ConduitBindMetadata(b binding.Binding) {
	s.root.node.ConduitBindMetadata(b)
	s.composer = b.MemberComposer
}

// Ensure

// Ensure creates the slot root directory.
func (s *Slot[T]) Ensure(ctx Context) error {
	return s.root.Ensure(ctx)
}

// EnsureWithResult ensures the actual slot root without visiting members.
func (s *Slot[T]) EnsureWithResult(ctx Context) (ResultCode, error) {
	return s.root.EnsureWithResult(ctx)
}
