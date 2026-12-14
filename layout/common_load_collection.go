package layout

import (
	"fmt"
	"os"
	"path/filepath"
)

// unaccountedEntries never composes or changes members. Lstat prevents a
// symlink from being mistaken for the kind of its target.
func unaccountedEntries(root string, keys []string, kind expectedNodeKind, ctx Context) ([]string, error) {
	if err := guardPathParents(root, ctx.PathSafetyPolicy); err != nil {
		return nil, err
	}
	info, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("unexpected entry kind at %s", root)
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(keys))
	for _, key := range keys {
		known[key] = true
	}
	var names []string
	for _, entry := range entries {
		if known[entry.Name()] {
			continue
		}
		info, err := os.Lstat(filepath.Join(root, entry.Name()))
		if err != nil {
			return nil, err
		}
		mode := info.Mode()
		if kind == expectDir && mode.IsDir() || kind == expectFile && mode.IsRegular() || kind == expectLink && mode&os.ModeSymlink != 0 {
			names = append(names, entry.Name())
		}
	}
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
