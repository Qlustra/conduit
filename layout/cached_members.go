package layout

import (
	"fmt"
	"reflect"
	"sync"
)

// cachedMembers snapshots keys and visits without holding a slot lock. Value
// members are written back even on failure, preserving partial local changes.
// Concurrent replacement or membership mutation is not transactional.
// Replacing or removing the visited entry is unsupported; value writeback may
// overwrite or restore it.
// Non-pointer values containing identifiable sync mutexes are rejected before
// access; this narrow guard is not a general guarantee of copy safety.
func cachedMembers[T any](keys []string, get func(string) (T, bool), put func(string, T), visit func(string, any) error) error {
	t := reflect.TypeFor[T]()
	if len(keys) != 0 && t.Kind() != reflect.Pointer && containsMutex(t, make(map[reflect.Type]bool)) {
		return fmt.Errorf("cached value member %v contains a mutex; use a pointer member", t)
	}
	for _, key := range keys {
		item, ok := get(key)
		if !ok {
			continue
		}
		var target any = &item
		if t.Kind() == reflect.Pointer {
			target = any(item)
		}
		err := visit(key, target)
		if t.Kind() != reflect.Pointer {
			put(key, item)
		}
		if err != nil {
			return fmt.Errorf("member %q: %w", key, err)
		}
	}
	return nil
}

func containsMutex(t reflect.Type, seen map[reflect.Type]bool) bool {
	if t == reflect.TypeFor[sync.Mutex]() || t == reflect.TypeFor[sync.RWMutex]() {
		return true
	}
	if seen[t] {
		return false
	}
	seen[t] = true
	switch t.Kind() {
	case reflect.Array:
		return containsMutex(t.Elem(), seen)
	case reflect.Struct:
		for i := 0; i < t.NumField(); i++ {
			if containsMutex(t.Field(i).Type, seen) {
				return true
			}
		}
	}
	return false
}

// ConduitCachedMembers is internal traversal integration, not a deep operation.
func (s *Slot[T]) ConduitCachedMembers(visit func(string, any) error) error {
	return cachedMembers(s.Keys(), s.Get, s.Put, visit)
}

// ConduitCachedMembers is internal traversal integration, not a deep operation.
func (s *FileSlot[T]) ConduitCachedMembers(visit func(string, any) error) error {
	return cachedMembers(s.Keys(), s.Get, s.Put, visit)
}

// ConduitCachedMembers is internal traversal integration, not a deep operation.
func (s *LinkSlot[T]) ConduitCachedMembers(visit func(string, any) error) error {
	return cachedMembers(s.Keys(), s.Get, s.Put, visit)
}
