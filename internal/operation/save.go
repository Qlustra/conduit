package operation

import (
	"fmt"

	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
)

type saver interface {
	Save(layout.Context) (layout.ResultCode, error)
	Path() string
}

type baselineAcceptor interface {
	Observe(layout.Context) (layout.Observation, error)
	AcceptBaseline(layout.Observation) error
	Path() string
}

func Save(target any, ctx layout.Context) (layout.Completion, error) {
	for _, validate := range []func() error{
		ctx.ObservationPolicy.Validate, ctx.PathSafetyPolicy.Validate,
		ctx.SaveExistingPolicy.Validate, ctx.ConflictPolicy.Validate,
	} {
		if err := validate(); err != nil {
			return layout.CompletionIncomplete, fmt.Errorf("save: %w", err)
		}
	}
	engine, err := traversal.New()
	if err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("save: %w", err)
	}
	complete := layout.CompletionComplete
	var result layout.ResultCode
	var hooks traversal.Hooks
	hooks.OnHandler().Match[saver]("Save", func(v traversal.HandlerVisit[saver]) error {
		result = layout.EffectFailed
		var err error
		result, err = v.Value.Save(ctx)
		return err
	}).Outcome(func(v saver, err error) {
		if err != nil {
			result = layout.EffectFailed
		}
		switch result {
		case layout.EffectFailed, layout.EffectPreserved, layout.EffectPreservedPolicy,
			layout.EffectPreservedConflict, layout.EffectPreservedUnverifiable:
			complete = layout.CompletionIncomplete
		}
		if ctx.Reporter != nil {
			ctx.Reporter.Record(layout.Entry{Op: layout.OpSave, Path: v.Path(), Result: result, Err: err})
		}
	})
	if err := engine.Run(target, hooks); err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("save: %w", err)
	}
	return complete, nil
}

func AcceptBaseline(target any, ctx layout.Context) (layout.Completion, error) {
	if err := ctx.ObservationPolicy.Validate(); err != nil {
		return layout.CompletionIncomplete, err
	}
	if err := ctx.PathSafetyPolicy.Validate(); err != nil {
		return layout.CompletionIncomplete, err
	}
	var hooks traversal.Hooks
	hooks.OnHandler().Match[baselineAcceptor]("AcceptBaseline", func(v traversal.HandlerVisit[baselineAcceptor]) error {
		o, err := v.Value.Observe(ctx)
		if err != nil {
			return err
		}
		return v.Value.AcceptBaseline(o)
	}).Outcome(func(v baselineAcceptor, err error) {
		report(ctx, layout.OpAcceptBaseline, v, err)
	})
	return run(target, "accept baseline", hooks)
}
