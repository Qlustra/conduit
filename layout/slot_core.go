package layout

import (
	"errors"
	"fmt"
	"iter"
	"os"
	"sort"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/composition/binding"
	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

type slotSpec interface {
	kind() expectedNodeKind
	itemLabel() string
	childPath(root Dir, name string) string
	deleteChild(root Dir, name string, ctx Context) error
}

type dirSlotSpec struct{}

func (dirSlotSpec) kind() expectedNodeKind                 { return expectDir }
func (dirSlotSpec) itemLabel() string                      { return "slot item" }
func (dirSlotSpec) childPath(root Dir, name string) string { return root.Dir(name).Path() }
func (dirSlotSpec) deleteChild(root Dir, name string, ctx Context) error {
	return root.Dir(name).DeleteIfExists(ctx)
}

type fileSlotSpec struct{}

func (fileSlotSpec) kind() expectedNodeKind                 { return expectFile }
func (fileSlotSpec) itemLabel() string                      { return "file slot item" }
func (fileSlotSpec) childPath(root Dir, name string) string { return root.File(name).Path() }
func (fileSlotSpec) deleteChild(root Dir, name string, ctx Context) error {
	return root.File(name).DeleteIfExists(ctx)
}

type linkSlotSpec struct{}

func (linkSlotSpec) kind() expectedNodeKind                 { return expectLink }
func (linkSlotSpec) itemLabel() string                      { return "link slot item" }
func (linkSlotSpec) childPath(root Dir, name string) string { return root.File(name).Path() }
func (linkSlotSpec) deleteChild(root Dir, name string, ctx Context) error {
	link := NewLink(root.File(name).Path())
	return link.Delete(ctx)
}

// slotCore owns the shared root, anchor, thread-safe membership cache, and
// membership-evidence lifecycle for Slot, FileSlot, and LinkSlot.
type slotCore[T any, S slotSpec] struct {
	compositionAnchor
	memberStore[T]
	root    Dir
	members map[string]MemberEvidence
}

func newSlotCore[T any, S slotSpec](root Dir) slotCore[T, S] {
	return slotCore[T, S]{
		compositionAnchor: root.compositionAnchor,
		root:              root,
	}
}

func (*slotCore[T, S]) ensureKind() policy.Ensure { return policy.EnsureDirs }

// Observe publishes fresh evidence on the slot's actual directory root.
func (s *slotCore[T, S]) Observe(ctx Context) (Observation, error) { return s.root.Observe(ctx) }

// Observation returns the slot root's last published evidence.
func (s *slotCore[T, S]) Observation() Observation { return s.root.Observation() }

// Path returns the slot root directory path.
func (s *slotCore[T, S]) Path() string { return s.root.Path() }

func (s *slotCore[T, S]) ComposedBaseDir() (Dir, bool) { return s.Root().ComposedBaseDir() }

func (s *slotCore[T, S]) DeclaredPath() (string, bool) { return s.Root().DeclaredPath() }

func (s *slotCore[T, S]) JoinDeclaredPath(parts ...string) (string, bool) {
	return s.Root().JoinDeclaredPath(parts...)
}

func (s *slotCore[T, S]) ComposedRelativePath() (string, bool) {
	return s.Root().ComposedRelativePath()
}

func (s *slotCore[T, S]) JoinComposedPath(parts ...string) (string, bool) {
	return s.Root().JoinComposedPath(parts...)
}

// Exists reports whether the slot root currently exists on disk under
// ctx.PathSafetyPolicy.
func (s *slotCore[T, S]) Exists(ctx Context) (bool, error) { return s.root.Exists(ctx) }

// Root returns the slot root directory handle carrying its bound composition anchor.
func (s *slotCore[T, S]) Root() Dir {
	root := s.root
	root.compositionAnchor = s.compositionAnchor
	return root
}

// Len returns the number of cached items.
func (s *slotCore[T, S]) Len() int {
	var n int
	carrier.StoreRead(&s.memberStore, func(items map[string]*T) { n = len(items) })
	return n
}

// IsEmpty reports whether the collection has no cached members.
func (s *slotCore[T, S]) IsEmpty() bool { return s.Len() == 0 }

// Has reports whether a matching direct child entry currently exists on disk
// under ctx.PathSafetyPolicy. Leaf symlinks are never followed for directory
// or file slots.
func (s *slotCore[T, S]) Has(name string, ctx Context) (bool, error) {
	if err := ctx.PathSafetyPolicy.Validate(); err != nil {
		return false, err
	}
	var spec S
	if err := validateSlotItemName(spec.itemLabel(), name); err != nil {
		return false, err
	}
	if s.Path() == "" {
		return false, fmt.Errorf("slot root path must not be empty")
	}
	child := spec.childPath(s.Root(), name)
	if err := fsys.GuardParents(child, ctx.PathSafetyPolicy); err != nil {
		return false, err
	}
	info, err := os.Lstat(child)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	return spec.kind().Matches(info.Mode()), nil
}

// Get returns the cached item for name without composing a missing one.
func (s *slotCore[T, S]) Get(name string) (*T, bool) {
	return carrier.StoreGet(&s.memberStore, name)
}

// Put inserts or replaces a cached item without touching disk. It rejects
// invalid member names and nil items.
func (s *slotCore[T, S]) Put(name string, item *T) error {
	var spec S
	if err := validateSlotItemName(spec.itemLabel(), name); err != nil {
		return err
	}
	if item == nil {
		return fmt.Errorf("%s %q is nil", spec.itemLabel(), name)
	}
	carrier.StoreMutate(&s.memberStore, func(items *map[string]*T) {
		if *items == nil {
			*items = make(map[string]*T)
		}
		(*items)[name] = item
		delete(s.members, name)
	})
	return nil
}

// Remove evicts a cached item without touching disk.
func (s *slotCore[T, S]) Remove(name string) {
	carrier.StoreMutate(&s.memberStore, func(items *map[string]*T) {
		delete(*items, name)
		delete(s.members, name)
	})
}

// Delete removes the child entry from disk and evicts the cached item.
func (s *slotCore[T, S]) Delete(name string, ctx Context) error {
	var spec S
	if err := validateSlotItemName(spec.itemLabel(), name); err != nil {
		return err
	}
	if err := spec.deleteChild(s.Root(), name, ctx); err != nil {
		return err
	}
	s.Remove(name)
	return nil
}

// Empty drops all cached items without touching disk.
func (s *slotCore[T, S]) Empty() {
	carrier.StoreMutate(&s.memberStore, func(items *map[string]*T) {
		*items = make(map[string]*T)
		s.members = nil
	})
}

// Keys returns the cached item names in sorted order.
func (s *slotCore[T, S]) Keys() []string {
	return carrier.StoreKeys(&s.memberStore)
}

// All iterates cached entries in sorted key order without discovering from disk.
func (s *slotCore[T, S]) All() iter.Seq2[string, *T] {
	return func(yield func(string, *T) bool) {
		for _, pair := range s.snapshot() {
			if !yield(pair.name, pair.item) {
				return
			}
		}
	}
}

type slotPair[T any] struct {
	name string
	item *T
}

func (s *slotCore[T, S]) snapshot() []slotPair[T] {
	var pairs []slotPair[T]
	carrier.StoreRead(&s.memberStore, func(items map[string]*T) {
		pairs = make([]slotPair[T], 0, len(items))
		for name, item := range items {
			pairs = append(pairs, slotPair[T]{name: name, item: item})
		}
	})
	sort.Slice(pairs, func(i, j int) bool {
		return pairs[i].name < pairs[j].name
	})
	return pairs
}

// At returns the cached item for name, composing and caching it on demand when
// needed. At does not ensure the item exists on disk.
func (s *slotCore[T, S]) At(name string) (*T, error) {
	item, _, err := s.at(name)
	return item, err
}

func (s *slotCore[T, S]) at(name string) (*T, bool, error) {
	var spec S
	if err := validateSlotItemName(spec.itemLabel(), name); err != nil {
		return nil, false, err
	}
	if item, ok := s.Get(name); ok {
		return item, false, nil
	}

	root := s.Root()
	item, err := composeSlotMember[T](binding.Composer(s.compositionAnchor), spec.childPath(root, name), root)
	if err != nil {
		return nil, false, err
	}

	var result *T
	var inserted bool
	carrier.StoreMutate(&s.memberStore, func(items *map[string]*T) {
		if *items == nil {
			*items = make(map[string]*T)
		}
		if existing, ok := (*items)[name]; ok {
			result = existing
			return
		}
		(*items)[name] = item
		result = item
		inserted = true
	})
	return result, inserted, nil
}

// MustAt returns At(name) or panics on composition error.
func (s *slotCore[T, S]) MustAt(name string) *T {
	v, err := s.At(name)
	if err != nil {
		panic(err)
	}
	return v
}

// Require returns the named item only if a matching entry already exists on
// disk under ctx.PathSafetyPolicy.
func (s *slotCore[T, S]) Require(name string, ctx Context) (*T, error) {
	if err := ctx.PathSafetyPolicy.Validate(); err != nil {
		return nil, err
	}
	var spec S
	if err := validateSlotItemName(spec.itemLabel(), name); err != nil {
		return nil, err
	}
	if s.Path() == "" {
		return nil, fmt.Errorf("slot root path must not be empty")
	}
	entry, err := fsys.Inspect(spec.childPath(s.Root(), name), spec.kind(), ctx.PathSafetyPolicy)
	if err != nil {
		return nil, fmt.Errorf("%s %q not found under %s: %w", spec.itemLabel(), name, s.Path(), err)
	}
	if !entry.Present {
		return nil, fmt.Errorf("%s %q not found under %s: %w", spec.itemLabel(), name, s.Path(), os.ErrNotExist)
	}
	return s.At(name)
}

// ComposePath binds the slot root and clears cached members and evidence.
func (s *slotCore[T, S]) ComposePath(path string) {
	s.compositionAnchor = compositionAnchor{}
	s.root = NewDir(path)
	s.Empty()
}

// Ensure creates the slot root directory.
func (s *slotCore[T, S]) Ensure(ctx Context) error {
	return s.root.Ensure(ctx)
}

// EnsureWithResult ensures the actual slot root without visiting members.
func (s *slotCore[T, S]) EnsureWithResult(ctx Context) (ResultCode, error) {
	return s.root.EnsureWithResult(ctx)
}

// MemberEvidence returns last established membership evidence for a cached key.
// The boolean reports membership; DiskUnknown means no evidence was published.
func (s *slotCore[T, S]) MemberEvidence(name string) (MemberEvidence, bool) {
	var ev MemberEvidence
	var ok bool
	carrier.StoreRead(&s.memberStore, func(items map[string]*T) {
		_, ok = items[name]
		ev = s.members[name]
	})
	return ev, ok
}

// MemberEligible reports whether cached member name was last observed on disk
// with a filesystem kind matching this slot.
func (s *slotCore[T, S]) MemberEligible(name string) bool {
	var spec S
	e, ok := s.MemberEvidence(name)
	return ok && refreshEligible(e, spec.kind())
}

// Unaccounted enumerates eligible direct-child disk entries absent from the
// cached membership view without adopting or mutating members.
func (s *slotCore[T, S]) Unaccounted(ctx Context) ([]string, error) {
	var spec S
	return unaccountedEntries(s.Path(), s.Keys(), spec.kind(), ctx)
}

// RefreshMembers reconciles cached membership against direct children on disk
// without descending into members.
func (s *slotCore[T, S]) RefreshMembers(ctx Context) (RefreshMembersResult, error) {
	var spec S
	return refreshSlotMembers(s.Path(), spec.kind(), ctx, &s.memberStore, &s.members, s.at)
}

func composeSlotMember[T any](composer binding.MemberComposer, path string, root Dir) (*T, error) {
	if composer == nil {
		return nil, fmt.Errorf("slot is not configured for member construction; bind it with conduit.ComposeLayout")
	}
	base := root.Path()
	if composed, ok := root.ComposedBaseDir(); ok {
		base = composed.Path()
	}
	item := new(T)
	if err := composer(path, base, item); err != nil {
		return nil, err
	}
	return item, nil
}

func validateSlotItemName(kind string, name string) error {
	return fsys.ValidateChildName(kind, name)
}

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
