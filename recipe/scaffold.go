package recipe

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/composition"
	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/internal/operation"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
	"github.com/qlustra/sail"
	"github.com/qlustra/sail/live"
)

var (
	// ErrRootExists is returned when AdmitNewRootOnly encounters an existing root.
	ErrRootExists = errors.New("scaffold root already exists")
	// ErrRootNotEmpty is returned when AdmitEmptyRootOnly encounters a non-empty or non-directory root.
	ErrRootNotEmpty = errors.New("scaffold root is not empty")
	// ErrMemberExists is returned by ScaffoldMember when a member already exists in cache or on disk.
	ErrMemberExists = errors.New("collection member already exists")
	// ErrParentMissing is returned by ScaffoldMember when ParentRequireExisting sees a missing slot root.
	ErrParentMissing = errors.New("collection parent directory is missing")
)

// AdmissionPolicy controls whether Scaffold accepts an already-existing root.
type AdmissionPolicy uint8

const (
	// AdmitExisting completes missing baseline structure and files in an absent
	// or already-existing root (default).
	AdmitExisting AdmissionPolicy = iota
	// AdmitNewRootOnly fails with ErrRootExists if the root path already exists.
	AdmitNewRootOnly
	// AdmitEmptyRootOnly accepts an absent root or an existing empty directory,
	// failing with ErrRootNotEmpty otherwise.
	AdmitEmptyRootOnly
)

// ParentPolicy controls how ScaffoldMember handles a missing slot root directory.
type ParentPolicy uint8

const (
	// ParentRequireExisting fails with ErrParentMissing if the slot root does not exist (default).
	ParentRequireExisting ParentPolicy = iota
	// ParentEnsureMissing creates the slot root directory before materializing the member.
	ParentEnsureMissing
)

// ScaffoldContexts provides optional per-phase layout.Context overrides for Scaffold.
type ScaffoldContexts struct {
	Load     *layout.Context
	Seed     *layout.Context
	Render   *layout.Context
	Validate *layout.Context
	Ensure   *layout.Context
}

// ScaffoldOptions configures Scaffold.
type ScaffoldOptions[L any] struct {
	// Context is the base policy context for all constituent phases (for example
	// layout.DefaultContext). Relevant policies are validated upfront.
	Context layout.Context
	// Contexts optionally overrides Context for individual phases.
	Contexts ScaffoldContexts
	// Admission controls whether an existing or non-empty root is accepted.
	Admission AdmissionPolicy
	// Root optionally supplies the filesystem root directory used for Admission
	// checks when target has no composed base directory metadata.
	Root string
	// Prepare is an optional domain hook invoked after Load and Seed (so it sees
	// effective values) and before Render, Validate, and Ensure.
	Prepare func(*L) error
	// Validate is an optional domain validator invoked during PhaseValidate
	// before any disk-mutating Ensure phase runs.
	Validate func(*L) error
}

// MemberOptions configures ScaffoldMember, ScaffoldFileMember, and ScaffoldLinkMember.
type MemberOptions[T any] struct {
	Parent   ParentPolicy
	Scaffold ScaffoldOptions[T]
}

// Scaffold brings a composed layout target to its complete normative baseline
// in one non-destructive, idempotent procedure:
//
//  1. Admit (when Admission != AdmitExisting): checks root existence/emptiness.
//  2. Load: reads existing disk files as authoritative inputs (failing on
//     malformed files; treating absent files as satisfied).
//  3. Seed: fills absent defaults on seeded and auto-generated nodes.
//  4. Prepare: runs optional caller hook against effective values.
//  5. Render: renders seeded and auto-generated templates/renderables.
//  6. Validate: runs topology validators and optional caller Validate hook
//     before touching disk.
//  7. Ensure: creates missing directories/slot roots, missing seeded nodes, and
//     missing auto-generated nodes without overwriting any existing file.
//     Untagged user-managed files are never created as empty placeholders.
func Scaffold[L any](target *L, opts ScaffoldOptions[L]) (Outcome, error) {
	if target == nil {
		return Outcome{Completion: layout.CompletionIncomplete, FailedPhase: PhaseAdmit, Report: &layout.Report{}},
			fmt.Errorf("scaffold (admit): target must be non-nil")
	}
	r := newRunner("scaffold")
	if err := runScaffold(r, target, opts, true); err != nil {
		return r.outcome, err
	}
	return r.outcome, nil
}

func runScaffold[L any](r *recipeRunner, target *L, opts ScaffoldOptions[L], runLoad bool) error {
	loadCtx := resolveContext(opts.Context, opts.Contexts.Load)
	seedCtx := resolveContext(opts.Context, opts.Contexts.Seed)
	renderCtx := resolveContext(opts.Context, opts.Contexts.Render)
	validateCtx := resolveContext(opts.Context, opts.Contexts.Validate)
	ensureCtx := resolveContext(opts.Context, opts.Contexts.Ensure)

	if err := r.runHook(PhaseAdmit, func() error {
		if opts.Admission != AdmitExisting && opts.Admission != AdmitNewRootOnly && opts.Admission != AdmitEmptyRootOnly {
			return fmt.Errorf("invalid admission policy %d", opts.Admission)
		}
		if err := validateScaffoldContexts(loadCtx, seedCtx, renderCtx, validateCtx, ensureCtx); err != nil {
			return err
		}
		if opts.Admission != AdmitExisting {
			rootDir, err := resolveRootDir(target, opts.Root)
			if err != nil {
				return err
			}
			if err := checkRootAdmission(rootDir, opts.Admission, ensureCtx.PathSafetyPolicy); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}

	if runLoad {
		if err := r.runOp(PhaseLoad, layout.OpLoad, loadCtx, false, func(ctx layout.Context) (layout.Completion, error) {
			return operation.LoadExistingFiltered(target, ctx, nil)
		}); err != nil {
			return err
		}
	}

	if err := r.runOp(PhaseSeed, layout.OpSeed, seedCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		return operation.SeedFiltered(target, ctx, scaffoldManagedLeaf)
	}); err != nil {
		return err
	}

	if opts.Prepare != nil {
		if err := r.runHook(PhasePrepare, func() error {
			return opts.Prepare(target)
		}); err != nil {
			return err
		}
	}

	if err := r.runOp(PhaseRender, layout.OpRender, renderCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		return operation.RenderFiltered(target, ctx, scaffoldManagedLeaf)
	}); err != nil {
		return err
	}

	if err := r.runOp(PhaseValidate, layout.OpValidate, validateCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		comp, err := operation.ValidateFiltered(target, ctx, nil)
		if err != nil {
			return comp, err
		}
		if opts.Validate != nil {
			if err := opts.Validate(target); err != nil {
				return layout.CompletionIncomplete, err
			}
		}
		return comp, nil
	}); err != nil {
		return err
	}

	if err := r.runOp(PhaseEnsure, layout.OpEnsure, ensureCtx, true, func(ctx layout.Context) (layout.Completion, error) {
		return operation.EnsureFiltered(target, ctx, scaffoldEnsureTarget)
	}); err != nil {
		return err
	}
	return nil
}

// ScaffoldMember admits a brand-new named directory member into slot, runs the
// Scaffold pipeline on a fresh candidate without polluting the slot cache on
// failure, materializes it on disk, and inserts the bound *T into slot.
func ScaffoldMember[T any](slot *layout.Slot[T], name string, opts MemberOptions[T]) (*T, Outcome, error) {
	if slot == nil {
		return nil, Outcome{Completion: layout.CompletionIncomplete, FailedPhase: PhaseAdmit, Report: &layout.Report{}},
			fmt.Errorf("scaffold member (admit): slot must be non-nil")
	}
	return scaffoldMemberCore(
		slot,
		slot.Path(),
		func() bool { _, ok := slot.Get(name); return ok },
		func(item *T) error { return slot.Put(name, item) },
		func(ctx layout.Context) (layout.ResultCode, error) { return slot.EnsureWithResult(ctx) },
		true,
		name,
		opts,
	)
}

// ScaffoldFileMember admits a brand-new named file member into slot, runs the
// Scaffold pipeline on a fresh candidate without polluting the slot cache on
// failure, materializes it on disk, and inserts the bound *T into slot.
func ScaffoldFileMember[T any](slot *layout.FileSlot[T], name string, opts MemberOptions[T]) (*T, Outcome, error) {
	if slot == nil {
		return nil, Outcome{Completion: layout.CompletionIncomplete, FailedPhase: PhaseAdmit, Report: &layout.Report{}},
			fmt.Errorf("scaffold member (admit): slot must be non-nil")
	}
	return scaffoldMemberCore(
		slot,
		slot.Path(),
		func() bool { _, ok := slot.Get(name); return ok },
		func(item *T) error { return slot.Put(name, item) },
		func(ctx layout.Context) (layout.ResultCode, error) { return slot.EnsureWithResult(ctx) },
		false,
		name,
		opts,
	)
}

// ScaffoldLinkMember admits a brand-new named link member into slot, runs the
// Scaffold pipeline on a fresh candidate without polluting the slot cache on
// failure, materializes it on disk, and inserts the bound *T into slot.
func ScaffoldLinkMember[T layout.LinkSlotItem](slot *layout.LinkSlot[T], name string, opts MemberOptions[T]) (*T, Outcome, error) {
	if slot == nil {
		return nil, Outcome{Completion: layout.CompletionIncomplete, FailedPhase: PhaseAdmit, Report: &layout.Report{}},
			fmt.Errorf("scaffold member (admit): slot must be non-nil")
	}
	return scaffoldMemberCore(
		slot,
		slot.Path(),
		func() bool { _, ok := slot.Get(name); return ok },
		func(item *T) error { return slot.Put(name, item) },
		func(ctx layout.Context) (layout.ResultCode, error) { return slot.EnsureWithResult(ctx) },
		false,
		name,
		opts,
	)
}

func scaffoldMemberCore[T any](
	slot any,
	slotPath string,
	hasCached func() bool,
	putMember func(*T) error,
	ensureParent func(layout.Context) (layout.ResultCode, error),
	ensureMemberDir bool,
	name string,
	opts MemberOptions[T],
) (*T, Outcome, error) {
	r := newRunner("scaffold member")

	loadCtx := resolveContext(opts.Scaffold.Context, opts.Scaffold.Contexts.Load)
	seedCtx := resolveContext(opts.Scaffold.Context, opts.Scaffold.Contexts.Seed)
	renderCtx := resolveContext(opts.Scaffold.Context, opts.Scaffold.Contexts.Render)
	validateCtx := resolveContext(opts.Scaffold.Context, opts.Scaffold.Contexts.Validate)
	ensureCtx := resolveContext(opts.Scaffold.Context, opts.Scaffold.Contexts.Ensure)

	var memberPath string
	var parentMissing bool
	var candidate *T

	if err := r.runHook(PhaseAdmit, func() error {
		if opts.Parent != ParentRequireExisting && opts.Parent != ParentEnsureMissing {
			return fmt.Errorf("invalid parent policy %d", opts.Parent)
		}
		if err := validateScaffoldContexts(loadCtx, seedCtx, renderCtx, validateCtx, ensureCtx); err != nil {
			return err
		}
		if err := validateMemberName(name); err != nil {
			return err
		}
		if strings.TrimSpace(slotPath) == "" {
			return fmt.Errorf("slot has no bound path; compose it with ComposeLayout first")
		}
		baseRoot, ok := composedBase(slot)
		if !ok {
			baseRoot = slotPath
		}
		if hasCached() {
			return fmt.Errorf("%q: %w", name, ErrMemberExists)
		}
		parentEntry, err := fsys.Inspect(slotPath, fsys.KindDir, ensureCtx.PathSafetyPolicy)
		if err != nil {
			return fmt.Errorf("inspect parent %s: %w", slotPath, err)
		}
		if !parentEntry.Present {
			if opts.Parent == ParentRequireExisting {
				return fmt.Errorf("%s: %w", slotPath, ErrParentMissing)
			}
			parentMissing = true
		}
		memberPath = filepath.Join(slotPath, name)
		if _, err := os.Lstat(memberPath); err == nil {
			return fmt.Errorf("%s: %w", memberPath, ErrMemberExists)
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		candidate = new(T)
		if err := composition.ComposeAt(memberPath, baseRoot, candidate); err != nil {
			return fmt.Errorf("compose member %q: %w", name, err)
		}
		return nil
	}); err != nil {
		return nil, r.outcome, err
	}

	// Prepare, render, and validate candidate completely BEFORE any disk write
	// or slot cache mutation.
	if err := r.runOp(PhaseSeed, layout.OpSeed, seedCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		return operation.SeedFiltered(candidate, ctx, scaffoldManagedLeaf)
	}); err != nil {
		return nil, r.outcome, err
	}

	if opts.Scaffold.Prepare != nil {
		if err := r.runHook(PhasePrepare, func() error {
			return opts.Scaffold.Prepare(candidate)
		}); err != nil {
			return nil, r.outcome, err
		}
	}

	if err := r.runOp(PhaseRender, layout.OpRender, renderCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		return operation.RenderFiltered(candidate, ctx, scaffoldManagedLeaf)
	}); err != nil {
		return nil, r.outcome, err
	}

	if err := r.runOp(PhaseValidate, layout.OpValidate, validateCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		comp, err := operation.ValidateFiltered(candidate, ctx, nil)
		if err != nil {
			return comp, err
		}
		if opts.Scaffold.Validate != nil {
			if err := opts.Scaffold.Validate(candidate); err != nil {
				return layout.CompletionIncomplete, err
			}
		}
		return comp, nil
	}); err != nil {
		return nil, r.outcome, err
	}

	if err := r.runOp(PhaseEnsure, layout.OpEnsure, ensureCtx, true, func(ctx layout.Context) (layout.Completion, error) {
		if parentMissing {
			code, err := ensureParent(ctx)
			if err != nil {
				if ctx.Reporter != nil {
					ctx.Reporter.Record(layout.Entry{Op: layout.OpEnsure, Path: slotPath, Result: layout.EnsureFailed, Err: err})
				}
				return layout.CompletionIncomplete, err
			}
			if ctx.Reporter != nil {
				ctx.Reporter.Record(layout.Entry{Op: layout.OpEnsure, Path: slotPath, Result: code})
			}
		}
		if ensureMemberDir && ctx.EnsurePolicy&policy.EnsureDirs != 0 {
			dir := layout.NewDir(memberPath)
			if err := dir.Ensure(ctx); err != nil {
				return layout.CompletionIncomplete, err
			}
		}
		return operation.EnsureFiltered(candidate, ctx, scaffoldEnsureTarget)
	}); err != nil {
		return nil, r.outcome, err
	}

	if err := putMember(candidate); err != nil {
		r.outcome.Completion = layout.CompletionIncomplete
		r.outcome.FailedPhase = PhaseEnsure
		return nil, r.outcome, fmt.Errorf("scaffold member (cache): %w", err)
	}
	return candidate, r.outcome, nil
}

func validateScaffoldContexts(loadCtx, seedCtx, renderCtx, validateCtx, ensureCtx layout.Context) error {
	checkLoad := loadCtx
	checkLoad.LoadStalePolicy = policy.LoadStaleIgnore
	checkLoad.LoadUnaccountedPolicy = policy.LoadUnaccountedIgnore
	if err := checkLoad.ValidateFor(layout.OpLoad); err != nil {
		return fmt.Errorf("load context: %w", err)
	}
	if err := seedCtx.ValidateFor(layout.OpSeed); err != nil {
		return fmt.Errorf("seed context: %w", err)
	}
	if err := renderCtx.ValidateFor(layout.OpRender); err != nil {
		return fmt.Errorf("render context: %w", err)
	}
	if err := validateCtx.ValidateFor(layout.OpValidate); err != nil {
		return fmt.Errorf("validate context: %w", err)
	}
	if err := ensureCtx.ValidateFor(layout.OpEnsure); err != nil {
		return fmt.Errorf("ensure context: %w", err)
	}
	return nil
}

func scaffoldManagedLeaf(token grammar.Carrier, steward grammar.Steward) bool {
	if token == nil {
		// Direct standalone carrier root (e.g. FileSlot/LinkSlot member).
		return true
	}
	return steward == grammar.StewardSeeded || steward == grammar.StewardAutoGenerated
}

func scaffoldEnsureTarget(token grammar.Carrier, steward grammar.Steward) bool {
	if token == nil {
		// Direct standalone carrier root (e.g. FileSlot/LinkSlot member).
		return true
	}
	if token.EntryKind() == grammar.EntryDir {
		return true
	}
	return steward == grammar.StewardSeeded || steward == grammar.StewardAutoGenerated
}

func checkRootAdmission(rootDir string, admission AdmissionPolicy, safety policy.PathSafety) error {
	if err := fsys.GuardParents(rootDir, safety); err != nil {
		return err
	}
	info, err := os.Lstat(rootDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	switch admission {
	case AdmitNewRootOnly:
		return fmt.Errorf("%s: %w", rootDir, ErrRootExists)
	case AdmitEmptyRootOnly:
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("%s is not an empty directory: %w", rootDir, ErrRootNotEmpty)
		}
		entries, err := os.ReadDir(rootDir)
		if err != nil {
			return err
		}
		if len(entries) != 0 {
			return fmt.Errorf("%s contains %d entries: %w", rootDir, len(entries), ErrRootNotEmpty)
		}
		return nil
	default:
		return nil
	}
}

func composedBase(v any) (string, bool) {
	type baseProvider interface {
		ComposedBaseDir() (layout.Dir, bool)
	}
	if p, ok := v.(baseProvider); ok {
		if dir, has := p.ComposedBaseDir(); has && dir.Path() != "" {
			return dir.Path(), true
		}
	}
	return "", false
}

func resolveRootDir(target any, explicit string) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		return filepath.Clean(explicit), nil
	}
	if base, ok := composedBase(target); ok {
		return base, nil
	}
	v := reflect.ValueOf(target)
	if !v.IsValid() || v.Kind() != reflect.Pointer || v.IsNil() || v.Elem().Kind() != reflect.Struct {
		return "", fmt.Errorf("cannot determine root directory for %T", target)
	}
	if carrier.IsCarrier(target) {
		return "", fmt.Errorf("root directory unknown; pass ScaffoldOptions.Root or compose with ComposeLayout")
	}
	nav, err := grammar.Navigator()
	if err != nil {
		return "", err
	}
	model, err := grammar.Populate(v.Type().Elem())
	if err != nil {
		return "", err
	}
	var found string
	_ = nav.Explore(model, target, sail.ChartOrder, struct{}{},
		live.Select[grammar.Carrier]().Encounter(func(at live.Encounter, s struct{}, _ grammar.Carrier) (struct{}, error) {
			if found != "" {
				return s, nil
			}
			addr, check := at.Field().Address()
			if check.OK() {
				if base, ok := composedBase(addr); ok {
					found = base
				}
			}
			return s, nil
		}),
	)
	if found == "" {
		return "", fmt.Errorf("root directory unknown; pass ScaffoldOptions.Root or compose with ComposeLayout")
	}
	return found, nil
}

func validateMemberName(name string) error {
	if name == "" || name == "." || name == ".." {
		return fmt.Errorf("invalid member name %q", name)
	}
	if filepath.IsAbs(name) || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("member name %q must be a single direct child", name)
	}
	return nil
}
