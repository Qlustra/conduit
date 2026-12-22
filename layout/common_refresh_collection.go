package layout

import (
	"fmt"
	"sort"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

// unaccountedEntries never composes or changes members. Enumeration via
// internal/fsys prevents symlinks from being mistaken for target kinds.
func unaccountedEntries(root string, keys []string, kind expectedNodeKind, ctx Context) ([]string, error) {
	facts, present, err := fsys.EnumerateDir(root, ctx.PathSafetyPolicy)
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

// refreshEntries obtains all direct entry kinds via internal/fsys before any
// membership changes.
func refreshEntries(root string, ctx Context) (map[string]MemberEvidence, error) {
	modes, present, err := fsys.EnumerateDir(root, ctx.PathSafetyPolicy)
	if err != nil {
		return nil, err
	}
	if !present {
		return map[string]MemberEvidence{}, nil
	}
	facts := make(map[string]MemberEvidence, len(modes))
	for name, mode := range modes {
		facts[name] = MemberEvidence{State: DiskPresent, Mode: mode}
	}
	return facts, nil
}

func refreshEligible(e MemberEvidence, kind expectedNodeKind) bool {
	return e.State == DiskPresent && kind.Matches(e.Mode)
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

// refreshSlotMembers does not hold the membership lock during composition.
// Concurrent rebinding or membership mutation, including another Refresh,
// during Refresh is not supported. Ordinary At calls retain their existing
// insertion behavior.
func refreshSlotMembers[T any](
	root string, kind expectedNodeKind, ctx Context,
	store *carrier.MemberStore[T], evidence *map[string]MemberEvidence,
	at func(string) (*T, bool, error),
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

	carrier.StoreMutate(store, func(items *map[string]*T) {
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
				if ctx.RefreshStalePolicy == policy.RefreshStalePrune {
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
	})

	var candidates []string
	for name, fact := range facts {
		if refreshEligible(fact, kind) {
			candidates = append(candidates, name)
		}
	}
	sort.Strings(candidates)
	for _, name := range candidates {
		if _, exists := carrier.StoreGet(store, name); exists {
			continue
		}
		item, inserted, err := refreshConstruct(at, name)
		if err != nil {
			result.Members = append(result.Members, RefreshMemberResult{
				Name: name, Evidence: facts[name], Action: RefreshMemberFailed, Err: err,
			})
			return result, fmt.Errorf("refresh collection %s member %q: %w", root, name, err)
		}
		carrier.StoreMutate(store, func(items *map[string]*T) {
			if (*items)[name] == item {
				(*evidence)[name] = facts[name]
			}
		})
		action := RefreshMemberRetained
		if inserted {
			action = RefreshMemberAdopted
		}
		result.Members = append(result.Members, RefreshMemberResult{Name: name, Evidence: facts[name], Action: action})
	}
	return result, nil
}
