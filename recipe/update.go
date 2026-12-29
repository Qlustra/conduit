package recipe

import (
	"fmt"
	"reflect"

	icache "github.com/qlustra/conduit/internal/cache"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

// Editable is satisfied by *layout.Format[T, C], codec wrappers in package
// formats (*formats.JSONFile[T], *formats.YAMLFile[T], *formats.TOMLFile[T],
// *formats.EnvFile), and custom user wrappers embedding them.
type Editable[T any] interface {
	Load(layout.Context) (layout.ResultCode, error)
	Save(layout.Context) (layout.ResultCode, error)
	Get() (T, bool)
	Set(T)
	Path() string
}

// LinkEditable is satisfied by *layout.Link, *layout.FileLink, *layout.DirLink,
// and custom user wrappers embedding them.
type LinkEditable interface {
	Load(layout.Context) (layout.ResultCode, error)
	Save(layout.Context) (layout.ResultCode, error)
	Target() (string, bool)
	SetTarget(string)
	Path() string
}

type baselineAware interface {
	Observation() layout.Observation
	Baseline() layout.Observation
	AcceptBaseline(layout.Observation) error
}

// UpdateContexts provides optional per-phase layout.Context overrides for Update and UpdateLink.
type UpdateContexts struct {
	Load     *layout.Context
	Validate *layout.Context
	Save     *layout.Context
}

// UpdateOptions configures Update and UpdateLink.
type UpdateOptions[T any] struct {
	// Context is the default policy context used by every constituent phase
	// unless overridden in Contexts (overrides replace the phase context whole;
	// fields are not merged). Relevant policies are validated upfront.
	Context layout.Context
	// Contexts optionally replaces Context for individual phases.
	Contexts UpdateContexts
	// Validate is an optional value validator invoked after edit succeeds and
	// before the node cache or disk is mutated.
	Validate func(T) error
}

// Update performs a safe single-node read-modify-write on one typed document
// (such as *formats.YAMLFile[T], *formats.JSONFile[T], *layout.Format[T, C], or
// a custom wrapper embedding one):
//
//  1. Load: loads the existing file (failing if missing or malformed, and
//     honoring ConflictPolicy if dirty edits exist in memory).
//  2. Edit: runs edit(&candidate) on an isolated codec-cloned copy when the
//     node exposes Codec() layout.Codec[T], so failed edits never mutate the
//     live cache.
//  3. Validate: checks codec marshaling, optional opts.Validate(candidate), and
//     any layout.Validator on node before touching disk (restoring the prior
//     cached value if node.Validate fails).
//  4. Save: persists the validated value under ConflictPolicy and
//     SaveExistingPolicy.
//
// Update acts strictly on one caller-selected node; compose Update with
// Generate explicitly when derived outputs should be refreshed afterward.
func Update[T any](node Editable[T], edit func(*T) error, opts UpdateOptions[T]) (Outcome, error) {
	if isNilEditable(node) {
		return Outcome{Completion: layout.CompletionIncomplete, FailedPhase: PhaseAdmit, Report: &layout.Report{}},
			fmt.Errorf("update (admit): node must be non-nil")
	}
	if edit == nil {
		return Outcome{Completion: layout.CompletionIncomplete, FailedPhase: PhaseAdmit, Report: &layout.Report{}},
			fmt.Errorf("update (admit): edit callback is required")
	}

	r := newRunner("update")

	loadCtx := resolveContext(opts.Context, opts.Contexts.Load)
	if opts.Contexts.Load == nil {
		// Missing files must fail Load rather than silently creating a new document.
		loadCtx.LoadStalePolicy = policy.LoadStaleFail
	}
	validateCtx := resolveContext(opts.Context, opts.Contexts.Validate)
	saveCtx := resolveContext(opts.Context, opts.Contexts.Save)

	if err := r.runHook(PhaseAdmit, func() error {
		if err := loadCtx.ValidateFor(layout.OpLoad); err != nil {
			return fmt.Errorf("load context: %w", err)
		}
		if err := validateCtx.ValidateFor(layout.OpValidate); err != nil {
			return fmt.Errorf("validate context: %w", err)
		}
		if err := saveCtx.ValidateFor(layout.OpSave); err != nil {
			return fmt.Errorf("save context: %w", err)
		}
		return nil
	}); err != nil {
		return r.outcome, err
	}

	if err := r.runOp(PhaseLoad, layout.OpLoad, loadCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		code, err := node.Load(ctx)
		if ctx.Reporter != nil {
			ctx.Reporter.Record(layout.Entry{Op: layout.OpLoad, Path: node.Path(), Result: code, Err: err})
		}
		if err != nil {
			return layout.CompletionIncomplete, err
		}
		if code.IsIncomplete() {
			return layout.CompletionIncomplete, nil
		}
		return layout.CompletionComplete, nil
	}); err != nil {
		return r.outcome, err
	}

	orig, ok := node.Get()
	if !ok {
		r.outcome.Completion = layout.CompletionIncomplete
		r.outcome.FailedPhase = PhaseLoad
		return r.outcome, fmt.Errorf("update (load): node %s has no loaded content", node.Path())
	}

	var hadBaseline bool
	var loadedObs layout.Observation
	if ba, ok := any(node).(baselineAware); ok {
		hadBaseline = ba.Baseline().DiskState() != layout.DiskUnknown
		loadedObs = ba.Observation()
	}

	type codecProvider interface {
		Codec() layout.Codec[T]
	}
	var codec layout.Codec[T]
	if cp, hasCodec := any(node).(codecProvider); hasCodec {
		codec = cp.Codec()
	}

	candidate := orig
	if err := r.runHook(PhaseEdit, func() error {
		if codec != nil {
			raw, err := codec.Marshal(orig)
			if err != nil {
				return fmt.Errorf("clone value: %w", err)
			}
			cloned, err := codec.Unmarshal(raw)
			if err != nil {
				return fmt.Errorf("clone value: %w", err)
			}
			candidate = cloned
		}
		return edit(&candidate)
	}); err != nil {
		return r.outcome, err
	}

	if err := r.runOp(PhaseValidate, layout.OpValidate, validateCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		if codec != nil {
			if _, err := codec.Marshal(candidate); err != nil {
				if ctx.Reporter != nil {
					ctx.Reporter.Record(layout.Entry{Op: layout.OpValidate, Path: node.Path(), Result: layout.ValidateFailed, Err: err})
				}
				return layout.CompletionIncomplete, fmt.Errorf("encode candidate: %w", err)
			}
		}
		if opts.Validate != nil {
			if err := opts.Validate(candidate); err != nil {
				if ctx.Reporter != nil {
					ctx.Reporter.Record(layout.Entry{Op: layout.OpValidate, Path: node.Path(), Result: layout.ValidateFailed, Err: err})
				}
				return layout.CompletionIncomplete, err
			}
		}
		if validator, hasVal := any(node).(layout.Validator); hasVal {
			memSnap, hasSnap := icache.Capture(node)
			node.Set(candidate)
			if err := validator.Validate(layout.ValidateOptions{
				Reporter:         ctx.Reporter,
				PathSafetyPolicy: ctx.PathSafetyPolicy,
			}); err != nil {
				node.Set(orig)
				if hasSnap {
					icache.Restore(node, memSnap)
				}
				if ctx.Reporter != nil {
					ctx.Reporter.Record(layout.Entry{Op: layout.OpValidate, Path: node.Path(), Result: layout.ValidateFailed, Err: err})
				}
				return layout.CompletionIncomplete, err
			}
		} else {
			node.Set(candidate)
		}
		if ctx.Reporter != nil {
			ctx.Reporter.Record(layout.Entry{Op: layout.OpValidate, Path: node.Path(), Result: layout.ValidateOK})
		}
		return layout.CompletionComplete, nil
	}); err != nil {
		return r.outcome, err
	}

	if err := r.runOp(PhaseSave, layout.OpSave, saveCtx, true, func(ctx layout.Context) (layout.Completion, error) {
		if ba, ok := any(node).(baselineAware); ok && !hadBaseline && ba.Baseline().DiskState() == layout.DiskUnknown && loadedObs.DiskState() == layout.DiskPresent {
			if err := ba.AcceptBaseline(loadedObs); err != nil {
				if ctx.Reporter != nil {
					ctx.Reporter.Record(layout.Entry{Op: layout.OpSave, Path: node.Path(), Result: layout.EffectFailed, Err: err})
				}
				return layout.CompletionIncomplete, err
			}
		}
		code, err := node.Save(ctx)
		if ctx.Reporter != nil {
			ctx.Reporter.Record(layout.Entry{Op: layout.OpSave, Path: node.Path(), Result: code, Err: err})
		}
		if err != nil {
			return layout.CompletionIncomplete, err
		}
		if code.IsIncomplete() {
			return layout.CompletionIncomplete, nil
		}
		return layout.CompletionComplete, nil
	}); err != nil {
		return r.outcome, err
	}

	return r.outcome, nil
}

// UpdateLink performs a safe single-node read-modify-write on one symlink node
// (*layout.Link, *layout.FileLink, *layout.DirLink, or a custom wrapper):
// Load (failing if missing) -> edit(&target) -> Validate -> Save.
func UpdateLink(node LinkEditable, edit func(*string) error, opts UpdateOptions[string]) (Outcome, error) {
	if isNilInterface(node) {
		return Outcome{Completion: layout.CompletionIncomplete, FailedPhase: PhaseAdmit, Report: &layout.Report{}},
			fmt.Errorf("update link (admit): node must be non-nil")
	}
	if edit == nil {
		return Outcome{Completion: layout.CompletionIncomplete, FailedPhase: PhaseAdmit, Report: &layout.Report{}},
			fmt.Errorf("update link (admit): edit callback is required")
	}

	r := newRunner("update link")

	loadCtx := resolveContext(opts.Context, opts.Contexts.Load)
	if opts.Contexts.Load == nil {
		loadCtx.LoadStalePolicy = policy.LoadStaleFail
	}
	validateCtx := resolveContext(opts.Context, opts.Contexts.Validate)
	saveCtx := resolveContext(opts.Context, opts.Contexts.Save)

	if err := r.runHook(PhaseAdmit, func() error {
		if err := loadCtx.ValidateFor(layout.OpLoad); err != nil {
			return fmt.Errorf("load context: %w", err)
		}
		if err := validateCtx.ValidateFor(layout.OpValidate); err != nil {
			return fmt.Errorf("validate context: %w", err)
		}
		if err := saveCtx.ValidateFor(layout.OpSave); err != nil {
			return fmt.Errorf("save context: %w", err)
		}
		return nil
	}); err != nil {
		return r.outcome, err
	}

	if err := r.runOp(PhaseLoad, layout.OpLoad, loadCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		code, err := node.Load(ctx)
		if ctx.Reporter != nil {
			ctx.Reporter.Record(layout.Entry{Op: layout.OpLoad, Path: node.Path(), Result: code, Err: err})
		}
		if err != nil {
			return layout.CompletionIncomplete, err
		}
		if code.IsIncomplete() {
			return layout.CompletionIncomplete, nil
		}
		return layout.CompletionComplete, nil
	}); err != nil {
		return r.outcome, err
	}

	orig, ok := node.Target()
	if !ok {
		r.outcome.Completion = layout.CompletionIncomplete
		r.outcome.FailedPhase = PhaseLoad
		return r.outcome, fmt.Errorf("update link (load): link %s has no loaded target", node.Path())
	}

	var hadBaseline bool
	var loadedObs layout.Observation
	if ba, ok := any(node).(baselineAware); ok {
		hadBaseline = ba.Baseline().DiskState() != layout.DiskUnknown
		loadedObs = ba.Observation()
	}

	candidate := orig
	if err := r.runHook(PhaseEdit, func() error {
		return edit(&candidate)
	}); err != nil {
		return r.outcome, err
	}

	if err := r.runOp(PhaseValidate, layout.OpValidate, validateCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		if opts.Validate != nil {
			if err := opts.Validate(candidate); err != nil {
				if ctx.Reporter != nil {
					ctx.Reporter.Record(layout.Entry{Op: layout.OpValidate, Path: node.Path(), Result: layout.ValidateFailed, Err: err})
				}
				return layout.CompletionIncomplete, err
			}
		}
		if validator, hasVal := any(node).(layout.Validator); hasVal {
			memSnap, hasSnap := icache.Capture(node)
			node.SetTarget(candidate)
			if err := validator.Validate(layout.ValidateOptions{
				Reporter:         ctx.Reporter,
				PathSafetyPolicy: ctx.PathSafetyPolicy,
			}); err != nil {
				node.SetTarget(orig)
				if hasSnap {
					icache.Restore(node, memSnap)
				}
				if ctx.Reporter != nil {
					ctx.Reporter.Record(layout.Entry{Op: layout.OpValidate, Path: node.Path(), Result: layout.ValidateFailed, Err: err})
				}
				return layout.CompletionIncomplete, err
			}
		} else {
			node.SetTarget(candidate)
		}
		if ctx.Reporter != nil {
			ctx.Reporter.Record(layout.Entry{Op: layout.OpValidate, Path: node.Path(), Result: layout.ValidateOK})
		}
		return layout.CompletionComplete, nil
	}); err != nil {
		return r.outcome, err
	}

	if err := r.runOp(PhaseSave, layout.OpSave, saveCtx, true, func(ctx layout.Context) (layout.Completion, error) {
		if ba, ok := any(node).(baselineAware); ok && !hadBaseline && ba.Baseline().DiskState() == layout.DiskUnknown && loadedObs.DiskState() == layout.DiskPresent {
			if err := ba.AcceptBaseline(loadedObs); err != nil {
				if ctx.Reporter != nil {
					ctx.Reporter.Record(layout.Entry{Op: layout.OpSave, Path: node.Path(), Result: layout.EffectFailed, Err: err})
				}
				return layout.CompletionIncomplete, err
			}
		}
		code, err := node.Save(ctx)
		if ctx.Reporter != nil {
			ctx.Reporter.Record(layout.Entry{Op: layout.OpSave, Path: node.Path(), Result: code, Err: err})
		}
		if err != nil {
			return layout.CompletionIncomplete, err
		}
		if code.IsIncomplete() {
			return layout.CompletionIncomplete, nil
		}
		return layout.CompletionComplete, nil
	}); err != nil {
		return r.outcome, err
	}

	return r.outcome, nil
}

func isNilEditable[T any](node Editable[T]) bool {
	return isNilInterface(node)
}

func isNilInterface(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	return rv.Kind() == reflect.Pointer && rv.IsNil()
}
