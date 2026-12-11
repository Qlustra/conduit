package operation

import (
	"fmt"

	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
)

func report(ctx layout.Context, op layout.Operation, subject any, err error) {
	if ctx.Reporter == nil {
		return
	}
	path, ok := subject.(layout.Pather)
	if !ok {
		return
	}
	result := layout.EffectApplied
	if op == layout.OpValidate {
		result = layout.ValidateOK
	}
	if err != nil {
		result = layout.EffectFailed
		if op == layout.OpValidate {
			result = layout.ValidateFailed
		}
	}
	ctx.Reporter.Record(layout.Entry{Op: op, Path: path.Path(), Result: result, Err: err})
}

func run(target any, name string, hooks traversal.Hooks) (layout.Completion, error) {
	engine, err := traversal.New()
	if err == nil {
		err = engine.Run(target, hooks)
	}
	if err != nil {
		return layout.CompletionIncomplete, fmt.Errorf("%s: %w", name, err)
	}
	return layout.CompletionComplete, nil
}
