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
// objects. A present Get and a successful At, MustAt, Add, or Require return a
// non-nil member.
type LinkSlot[T LinkSlotItem] struct {
	carrier.LinkSlotRole
	root     Dir
	composer binding.MemberComposer
	mu       sync.RWMutex
	items    map[string]*T
	members  map[string]MemberEvidence
}

// NewLinkSlot returns a link slot rooted at root. Configure it through
// conduit.ComposeLayout before constructing cold members with At.
func NewLinkSlot[T LinkSlotItem](root Dir) LinkSlot[T] {
	return LinkSlot[T]{root: root}
}

// Observe publishes fresh evidence on the slot's actual directory root.
func (s *LinkSlot[T]) Observe(ctx Context) (Observation, error) { return s.root.Observe(ctx) }

// Observation returns the slot root's last published evidence.
func (s *LinkSlot[T]) Observation() Observation { return s.root.Observation() }

// Path returns the slot root directory path.
func (s *LinkSlot[T]) Path() string {
	return s.root.Path()
}

func (s *LinkSlot[T]) ComposedBaseDir() (Dir, bool) {
	return s.root.ComposedBaseDir()
}

func (s *LinkSlot[T]) DeclaredPath() (string, bool) {
	return s.root.DeclaredPath()
}

func (s *LinkSlot[T]) JoinDeclaredPath(parts ...string) (string, bool) {
	return s.root.JoinDeclaredPath(parts...)
}

func (s *LinkSlot[T]) ComposedRelativePath() (string, bool) {
	return s.root.ComposedRelativePath()
}

func (s *LinkSlot[T]) JoinComposedPath(parts ...string) (string, bool) {
	return s.root.JoinComposedPath(parts...)
}

// Exists reports whether the slot root currently exists on disk.
func (s *LinkSlot[T]) Exists() bool {
	return s.root.Exists()
}

// Root returns the slot root directory handle.
func (s *LinkSlot[T]) Root() Dir {
	return s.root
}

// Len returns the number of cached items.
func (s *LinkSlot[T]) Len() int {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return len(s.items)
}

// Has reports whether a symlink entry with name currently exists on disk.
func (s *LinkSlot[T]) Has(name string) bool {
	if err := validateSlotItemName("link slot item", name); err != nil {
		return false
	}
	ok, err := isSymlinkPath(s.root.File(name).Path())
	return err == nil && ok
}

// Get returns the cached item for name without composing a missing one.
func (s *LinkSlot[T]) Get(name string) (*T, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	item, ok := s.items[name]
	return item, ok
}

// Put inserts or replaces a cached item without touching disk. It rejects nil.
func (s *LinkSlot[T]) Put(name string, item *T) error {
	if item == nil {
		return fmt.Errorf("link slot item %q is nil", name)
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
func (s *LinkSlot[T]) Remove(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.items, name)
	delete(s.members, name)
}

// Delete removes the child symlink from disk and evicts the cached item.
func (s *LinkSlot[T]) Delete(name string, ctx Context) error {
	if err := validateSlotItemName("link slot item", name); err != nil {
		return err
	}
	link := NewLink(s.root.File(name).Path())
	if err := link.Delete(ctx); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.items, name)
	delete(s.members, name)
	return nil
}

// Empty drops all cached items without touching disk.
func (s *LinkSlot[T]) Empty() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.items = make(map[string]*T)
	s.members = nil
}

// IsEmpty reports whether the collection has no cached members.
func (s *LinkSlot[T]) IsEmpty() bool { return s.Len() == 0 }

// Entries returns a sorted snapshot of cached entries.
//
// Entries snapshots membership and pointers, not the members' mutable state.
// It is cache-based only; it does not discover from disk.
func (s *LinkSlot[T]) Entries() []LinkSlotEntry[T] {
	s.mu.RLock()
	entries := make([]LinkSlotEntry[T], 0, len(s.items))
	for name, item := range s.items {
		entries = append(entries, LinkSlotEntry[T]{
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
func (s *LinkSlot[T]) All() iter.Seq2[string, *T] {
	return func(yield func(string, *T) bool) {
		for _, entry := range s.Entries() {
			if !yield(entry.Name, entry.Item) {
				return
			}
		}
	}
}

// Keys returns the cached item names in sorted order.
func (s *LinkSlot[T]) Keys() []string {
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
// At does not ensure the symlink exists on disk.
func (s *LinkSlot[T]) At(name string) (*T, error) {
	item, _, err := s.at(name)
	return item, err
}

func (s *LinkSlot[T]) at(name string) (*T, bool, error) {
	if err := validateSlotItemName("link slot item", name); err != nil {
		return nil, false, err
	}
	s.mu.RLock()
	if item, ok := s.items[name]; ok {
		s.mu.RUnlock()
		return item, false, nil
	}
	s.mu.RUnlock()

	item, err := composeSlotMember[T](s.composer, s.root.File(name).Path(), s.root)
	if err != nil {
		return nil, false, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.items == nil {
		s.items = make(map[string]*T)
	}

	if existing, ok := s.items[name]; ok {
		return existing, false, nil
	}

	s.items[name] = item
	return item, true, nil
}

// MustAt returns At(name) or panics on composition error.
func (s *LinkSlot[T]) MustAt(name string) *T {
	v, err := s.At(name)
	if err != nil {
		panic(err)
	}
	return v
}

// Add ensures the slot root exists on disk, composes the item, and caches it.
//
// It does not materialize the link entry; local Ensure or Save can do so.
func (s *LinkSlot[T]) Add(name string, ctx Context) (*T, error) {
	if err := validateSlotItemName("link slot item", name); err != nil {
		return nil, err
	}
	if err := s.root.Ensure(ctx); err != nil {
		return nil, err
	}

	s.mu.RLock()
	if existing, ok := s.items[name]; ok {
		s.mu.RUnlock()
		return existing, nil
	}
	s.mu.RUnlock()

	return s.At(name)
}

// Require returns the named item only if its symlink entry already exists on
// disk.
func (s *LinkSlot[T]) Require(name string) (*T, error) {
	if err := validateSlotItemName("link slot item", name); err != nil {
		return nil, err
	}
	childPath := s.root.File(name).Path()
	ok, err := isSymlinkPath(childPath)
	if err != nil {
		return nil, fmt.Errorf("link slot item %q not found under %s: %w", name, s.Path(), err)
	}
	if !ok {
		return nil, fmt.Errorf("link slot item %q not found under %s: path is not a symlink", name, s.Path())
	}

	return s.At(name)
}

// ComposePath binds the slot root and clears the cache.
func (s *LinkSlot[T]) ComposePath(path string) {
	s.root = NewDir(path)
	s.composer = nil
	s.items = make(map[string]*T)
	s.members = nil
}

// ConduitBindMetadata forwards composition metadata to the slot's named root.
func (s *LinkSlot[T]) ConduitBindMetadata(b binding.Binding) {
	s.root.node.ConduitBindMetadata(b)
	s.composer = b.MemberComposer
}

// Ensure creates the slot root directory.
func (s *LinkSlot[T]) Ensure(ctx Context) error {
	return s.root.Ensure(ctx)
}

// EnsureWithResult ensures the actual slot root without visiting members.
func (s *LinkSlot[T]) EnsureWithResult(ctx Context) (ResultCode, error) {
	return s.root.EnsureWithResult(ctx)
}

func isSymlinkPath(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return info.Mode()&os.ModeSymlink != 0, nil
}
