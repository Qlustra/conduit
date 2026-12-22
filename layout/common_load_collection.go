package layout

import (
	"sort"

	"github.com/qlustra/conduit/internal/fsys"
)

// unaccountedEntries never composes or changes members. Enumeration via
// internal/fsys prevents symlinks from being mistaken for target kinds.
func unaccountedEntries(root string, keys []string, kind expectedNodeKind, ctx Context) ([]string, error) {
	facts, present, err := fsys.EnumerateDir(root, ctx.PathSafetyPolicy.toFSYS())
	if err != nil || !present {
		return nil, err
	}
	known := make(map[string]bool, len(keys))
	for _, key := range keys {
		known[key] = true
	}
	var names []string
	for name, mode := range facts {
		if known[name] {
			continue
		}
		if kind.Matches(mode) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// ConduitUnaccounted enumerates eligible disk members absent from the cached view.
func (s *Slot[T]) ConduitUnaccounted(ctx Context) ([]string, error) {
	return unaccountedEntries(s.Path(), s.Keys(), expectDir, ctx)
}

// ConduitUnaccounted enumerates eligible disk members absent from the cached view.
func (s *FileSlot[T]) ConduitUnaccounted(ctx Context) ([]string, error) {
	return unaccountedEntries(s.Path(), s.Keys(), expectFile, ctx)
}

// ConduitUnaccounted enumerates eligible disk members absent from the cached view.
func (s *LinkSlot[T]) ConduitUnaccounted(ctx Context) ([]string, error) {
	return unaccountedEntries(s.Path(), s.Keys(), expectLink, ctx)
}
