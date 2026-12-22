package carrier

import (
	"fmt"
	"sort"
	"sync"
)

// Collection is the compiler-sealed integration surface for visiting cached
// members of a dynamic collection Handler.
type Collection interface {
	cachedMembers(func(name string, address any) error) error
}

// WalkMembers visits each cached member of c in sorted key order without
// holding the collection's lock during callbacks.
func WalkMembers(c Collection, visit func(name string, address any) error) error {
	return c.cachedMembers(visit)
}

// MemberStore holds a thread-safe map of named *T members and implements
// Collection via an unexported method so embedding it via an unexported alias
// promotes zero methods onto public collection Handlers.
type MemberStore[T any] struct {
	mu    sync.RWMutex
	items map[string]*T
}

func (s *MemberStore[T]) cachedMembers(visit func(string, any) error) error {
	for _, key := range StoreKeys(s) {
		item, ok := StoreGet(s, key)
		if !ok {
			continue
		}
		if err := visit(key, item); err != nil {
			return fmt.Errorf("member %q: %w", key, err)
		}
	}
	return nil
}

// StoreRead executes fn under s's read lock with the current member map.
// Callers must not mutate the passed map.
func StoreRead[T any](s *MemberStore[T], fn func(items map[string]*T)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.items)
}

// StoreMutate executes fn under s's write lock with a pointer to the member map.
func StoreMutate[T any](s *MemberStore[T], fn func(items *map[string]*T)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fn(&s.items)
}

// StoreGet returns the cached member for name under s's read lock.
func StoreGet[T any](s *MemberStore[T], name string) (*T, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	item, ok := s.items[name]
	return item, ok
}

// StoreKeys returns a sorted snapshot of all cached member names.
func StoreKeys[T any](s *MemberStore[T]) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	keys := make([]string, 0, len(s.items))
	for k := range s.items {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
