package layout

import "fmt"

// cachedMembers snapshots keys and visits members without holding a slot lock.
// Membership mutation during callbacks is unsupported.
func cachedMembers[T any](keys []string, get func(string) (*T, bool), visit func(string, any) error) error {
	for _, key := range keys {
		item, ok := get(key)
		if !ok {
			continue
		}
		if err := visit(key, item); err != nil {
			return fmt.Errorf("member %q: %w", key, err)
		}
	}
	return nil
}

// ConduitCachedMembers is internal traversal integration, not a deep operation.
func (s *Slot[T]) ConduitCachedMembers(visit func(string, any) error) error {
	return cachedMembers(s.Keys(), s.Get, visit)
}

// ConduitCachedMembers is internal traversal integration, not a deep operation.
func (s *FileSlot[T]) ConduitCachedMembers(visit func(string, any) error) error {
	return cachedMembers(s.Keys(), s.Get, visit)
}

// ConduitCachedMembers is internal traversal integration, not a deep operation.
func (s *LinkSlot[T]) ConduitCachedMembers(visit func(string, any) error) error {
	return cachedMembers(s.Keys(), s.Get, visit)
}
