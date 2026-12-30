package recipe

import (
	"fmt"

	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/internal/operation"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

// GenerateContexts provides optional per-phase layout.Context overrides for Generate.
type GenerateContexts struct {
	Load     *layout.Context
	Clear    *layout.Context
	Seed     *layout.Context
	Render   *layout.Context
	Validate *layout.Context
	Ensure   *layout.Context
	Save     *layout.Context
}

// GenerateOptions configures Generate.
type GenerateOptions[L any] struct {
	// Context is the default policy context used by every constituent phase
	// unless overridden in Contexts (overrides replace the phase context whole;
	// fields are not merged). Relevant policies are validated upfront.
	Context layout.Context
	// Contexts optionally replaces Context for individual phases.
	Contexts GenerateContexts
	// ResetSeeded clears, re-seeds/re-renders, and overwrites existing
	// steward:"seeded" nodes in addition to steward:"auto-generated" nodes.
	// Untagged user-managed nodes are still never written.
	ResetSeeded bool
	// Force applies ConflictPreferMemoryState and SaveExistingOverwrite during the
	// persistence phase, overriding both baseline conflicts and unbaselined
	// existing files on disk.
	Force bool
	// DryRun executes Load, Seed, Prepare, Render, and Validate in memory
	// without performing any Ensure or Save disk writes.
	DryRun bool
	// Prepare is an optional domain hook invoked after Load and Seed (so it sees
	// authoritative inputs and seeded defaults) and before Render, Validate, and
	// persistence.
	Prepare func(*L) error
	// Validate is an optional domain validator invoked during PhaseValidate
	// before any disk writes occur.
	Validate func(*L) error
}

// Generate recomputes and persists generatable leaf nodes across target without
// scaffolding unrelated directories across the topology:
//
//   - Default: creates missing steward:"seeded" nodes (preserving existing ones
//     on disk) and recomputes + saves steward:"auto-generated" nodes under
//     SaveExistingPolicy and ConflictPolicy. With layout.DefaultContext()
//     (SaveExistingRequireBaseline + ConflictFail), existing divergent outputs on
//     a fresh struct without a baseline are rejected as unverifiable unless the
//     caller sets SaveExistingOverwrite, establishes a baseline, or sets Force.
//   - ResetSeeded: clears, re-seeds/re-renders, and overwrites saveable
//     steward:"seeded" nodes as well (and ensures missing bare seeded files).
//   - Force: overrides Save ConflictPolicy with ConflictPreferMemoryState and
//     SaveExistingPolicy with SaveExistingOverwrite.
//   - DryRun: skips all disk writes while still running Load, Seed, Prepare,
//     Render, and Validate.
//
// Untagged user-managed nodes are read as authoritative inputs and never
// written by Generate, even when Force or ResetSeeded is enabled.
func Generate[L any](target *L, opts GenerateOptions[L]) (Outcome, error) {
	if target == nil {
		return Outcome{Completion: layout.CompletionIncomplete, FailedPhase: PhaseAdmit, Report: &layout.Report{}},
			fmt.Errorf("generate (admit): target must be non-nil")
	}

	r := newRunner("generate")

	loadCtx := resolveContext(opts.Context, opts.Contexts.Load)
	clearCtx := resolveContext(opts.Context, opts.Contexts.Clear)
	seedCtx := resolveContext(opts.Context, opts.Contexts.Seed)
	renderCtx := resolveContext(opts.Context, opts.Contexts.Render)
	validateCtx := resolveContext(opts.Context, opts.Contexts.Validate)
	ensureCtx := resolveContext(opts.Context, opts.Contexts.Ensure)
	saveCtx := resolveContext(opts.Context, opts.Contexts.Save)
	if opts.Force {
		saveCtx.ConflictPolicy = policy.ConflictPreferMemoryState
		saveCtx.SaveExistingPolicy = policy.SaveExistingOverwrite
	}

	if err := r.runHook(PhaseAdmit, func() error {
		return validateGenerateContexts(loadCtx, clearCtx, seedCtx, renderCtx, validateCtx, ensureCtx, saveCtx, opts)
	}); err != nil {
		return r.outcome, err
	}

	// Load authoritative existing inputs. Auto-generated files are excluded from
	// Load so a corrupted generated file on disk can be regenerated cleanly.
	// When ResetSeeded is true, seeded nodes are also excluded from Load so
	// fresh defaults take over.
	loadFilter := generateInputFilter(opts.ResetSeeded)
	if err := r.runOp(PhaseLoad, layout.OpLoad, loadCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		return operation.LoadExistingFiltered(target, ctx, loadFilter)
	}); err != nil {
		return r.outcome, err
	}

	if opts.ResetSeeded {
		if err := r.runOp(PhaseClear, layout.OpClear, clearCtx, false, func(ctx layout.Context) (layout.Completion, error) {
			return operation.ClearFiltered(target, ctx, isSeededNode)
		}); err != nil {
			return r.outcome, err
		}
	}

	if err := r.runOp(PhaseSeed, layout.OpSeed, seedCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		return operation.SeedFiltered(target, ctx, isGeneratableNode)
	}); err != nil {
		return r.outcome, err
	}

	if opts.Prepare != nil {
		if err := r.runHook(PhasePrepare, func() error {
			return opts.Prepare(target)
		}); err != nil {
			return r.outcome, err
		}
	}

	if err := r.runOp(PhaseRender, layout.OpRender, renderCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		return operation.RenderFiltered(target, ctx, isGeneratableNode)
	}); err != nil {
		return r.outcome, err
	}

	if err := r.runOp(PhaseValidate, layout.OpValidate, validateCtx, false, func(ctx layout.Context) (layout.Completion, error) {
		comp, err := operation.ValidateFiltered(target, ctx, isGeneratableNode)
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
		return r.outcome, err
	}

	if opts.DryRun {
		return r.outcome, nil
	}

	if !opts.ResetSeeded {
		// Create-only materialization for missing seeded files (preserves existing ones).
		if err := r.runOp(PhaseEnsure, layout.OpEnsure, ensureCtx, true, func(ctx layout.Context) (layout.Completion, error) {
			return operation.EnsureFiltered(target, ctx, isSeededNode)
		}); err != nil {
			return r.outcome, err
		}
		// Recompute and save auto-generated files.
		if err := r.runOp(PhaseSave, layout.OpSave, saveCtx, true, func(ctx layout.Context) (layout.Completion, error) {
			return operation.SaveFiltered(target, ctx, isAutoGeneratedNode)
		}); err != nil {
			return r.outcome, err
		}
		return r.outcome, nil
	}

	// ResetSeeded: ensure missing bare seeded files (File/Exec) and overwrite
	// saveable seeded + auto-generated nodes via Save.
	if err := r.runOp(PhaseEnsure, layout.OpEnsure, ensureCtx, true, func(ctx layout.Context) (layout.Completion, error) {
		return operation.EnsureFiltered(target, ctx, isBareSeededFile)
	}); err != nil {
		return r.outcome, err
	}
	if err := r.runOp(PhaseSave, layout.OpSave, saveCtx, true, func(ctx layout.Context) (layout.Completion, error) {
		return operation.SaveFiltered(target, ctx, isGeneratableNode)
	}); err != nil {
		return r.outcome, err
	}
	return r.outcome, nil
}

func validateGenerateContexts[L any](loadCtx, clearCtx, seedCtx, renderCtx, validateCtx, ensureCtx, saveCtx layout.Context, opts GenerateOptions[L]) error {
	checkLoad := loadCtx
	checkLoad.LoadStalePolicy = policy.LoadStaleIgnore
	checkLoad.LoadUnaccountedPolicy = policy.LoadUnaccountedIgnore
	if err := checkLoad.ValidateFor(layout.OpLoad); err != nil {
		return fmt.Errorf("load context: %w", err)
	}
	if opts.ResetSeeded {
		if err := clearCtx.ValidateFor(layout.OpClear); err != nil {
			return fmt.Errorf("clear context: %w", err)
		}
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
	if !opts.DryRun {
		if err := ensureCtx.ValidateFor(layout.OpEnsure); err != nil {
			return fmt.Errorf("ensure context: %w", err)
		}
		if err := saveCtx.ValidateFor(layout.OpSave); err != nil {
			return fmt.Errorf("save context: %w", err)
		}
	}
	return nil
}

func generateInputFilter(resetSeeded bool) operation.NodeFilter {
	return func(token grammar.Carrier, steward grammar.Steward) bool {
		if token == nil {
			return true
		}
		if steward == grammar.StewardAutoGenerated {
			return false
		}
		if resetSeeded && steward == grammar.StewardSeeded {
			return false
		}
		return true
	}
}

func isSeededNode(token grammar.Carrier, steward grammar.Steward) bool {
	if token == nil {
		return false
	}
	return steward == grammar.StewardSeeded
}

func isBareSeededFile(token grammar.Carrier, steward grammar.Steward) bool {
	if token == nil || steward != grammar.StewardSeeded {
		return false
	}
	switch token.(type) {
	case *grammar.File, grammar.File, *grammar.Exec, grammar.Exec:
		return true
	default:
		return false
	}
}

func isAutoGeneratedNode(token grammar.Carrier, steward grammar.Steward) bool {
	if token == nil {
		return false
	}
	return steward == grammar.StewardAutoGenerated
}

func isGeneratableNode(token grammar.Carrier, steward grammar.Steward) bool {
	if token == nil {
		return false
	}
	return steward == grammar.StewardSeeded || steward == grammar.StewardAutoGenerated
}
