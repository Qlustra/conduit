package layout

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// refreshEntries obtains all direct entry kinds before any membership changes.
func refreshEntries(root string, ctx Context) (map[string]MemberEvidence, error) {
	if err := ctx.PathSafetyPolicy.Validate(); err != nil {
		return nil, err
	}
	if err := guardPathParents(root, ctx.PathSafetyPolicy); err != nil {
		return nil, err
	}
	info, err := os.Lstat(root)
	if os.IsNotExist(err) {
		return map[string]MemberEvidence{}, nil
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
	return refreshEntryKinds(root, entries)
}

// refreshEntryKinds returns no partial facts if any listed entry cannot be acquired.
func refreshEntryKinds(root string, entries []os.DirEntry) (map[string]MemberEvidence, error) {
	facts := make(map[string]MemberEvidence, len(entries))
	for _, entry := range entries {
		info, err := os.Lstat(filepath.Join(root, entry.Name()))
		if err != nil {
			return nil, err
		}
		facts[entry.Name()] = MemberEvidence{State: DiskPresent, Mode: info.Mode().Type()}
	}
	return facts, nil
}

func refreshEligible(e MemberEvidence, kind expectedNodeKind) bool {
	return e.State == DiskPresent && (kind == expectDir && e.Mode.IsDir() ||
		kind == expectFile && e.Mode.IsRegular() || kind == expectLink && e.Mode&os.ModeSymlink != 0)
}

func refreshConstruct[T any](at func(string) (*T, bool, error), name string) (item *T, inserted bool, err error) {
	defer func() {
		if p := recover(); p != nil {
			if cause, ok := p.(error); ok {
				err = fmt.Errorf("member construction panic: %w", cause)
			} else {
				err = fmt.Errorf("member construction panic: %v", p)
			}
		}
	}()
	return at(name)
}

func memberEvidence[T any](
	mu *sync.RWMutex, items *map[string]*T, evidence *map[string]MemberEvidence, name string,
) (MemberEvidence, bool) {
	mu.RLock()
	defer mu.RUnlock()
	_, ok := (*items)[name]
	return (*evidence)[name], ok
}

// refreshMembers does not hold the membership lock during composition. Concurrent
// rebinding or membership mutation, including another Refresh, during Refresh
// is not supported. Ordinary At calls retain their existing insertion behavior.
func refreshMembers[T any](
	root string, kind expectedNodeKind, ctx Context, mu *sync.RWMutex,
	items *map[string]*T, evidence *map[string]MemberEvidence, at func(string) (*T, bool, error),
) (RefreshMembersResult, error) {
	var result RefreshMembersResult
	if err := ctx.RefreshStalePolicy.Validate(); err != nil {
		return result, err
	}
	facts, err := refreshEntries(root, ctx)
	if err != nil {
		return result, fmt.Errorf("enumerate refresh collection %s: %w", root, err)
	}
	result.Enumerated = true
	mu.Lock()
	if *evidence == nil {
		*evidence = make(map[string]MemberEvidence)
	}
	keys := make([]string, 0, len(*items))
	for name := range *items {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	for _, name := range keys {
		fact, ok := facts[name]
		if !ok {
			fact = MemberEvidence{State: DiskMissing}
		}
		action := RefreshMemberRetained
		if !refreshEligible(fact, kind) {
			action = RefreshMemberMarked
			if ctx.RefreshStalePolicy == RefreshStalePrune {
				action = RefreshMemberPruned
				delete(*items, name)
				delete(*evidence, name)
			}
		}
		if action != RefreshMemberPruned {
			(*evidence)[name] = fact
		}
		result.Members = append(result.Members, RefreshMemberResult{Name: name, Evidence: fact, Action: action})
	}
	mu.Unlock()
	keys = keys[:0]
	for name, fact := range facts {
		if refreshEligible(fact, kind) {
			keys = append(keys, name)
		}
	}
	sort.Strings(keys)
	for _, name := range keys {
		mu.RLock()
		_, exists := (*items)[name]
		mu.RUnlock()
		if exists {
			continue
		}
		item, inserted, err := refreshConstruct(at, name)
		if err != nil {
			result.Members = append(result.Members, RefreshMemberResult{
				Name: name, Evidence: facts[name], Action: RefreshMemberFailed, Err: err,
			})
			return result, fmt.Errorf("refresh collection %s member %q: %w", root, name, err)
		}
		mu.Lock()
		if (*items)[name] == item {
			(*evidence)[name] = facts[name]
		}
		mu.Unlock()
		action := RefreshMemberRetained
		if inserted {
			action = RefreshMemberAdopted
		}
		result.Members = append(result.Members, RefreshMemberResult{Name: name, Evidence: facts[name], Action: action})
	}
	return result, nil
}
