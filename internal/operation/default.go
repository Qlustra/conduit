// Package operation implements deep operations behind the public facade.
package operation

import (
	"fmt"

	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
)

// Default applies local defaults to declared carriers and cached members only.
// It performs no discovery or IO itself and retains partial updates on failure.
func Default(target any) error {
	engine, err := traversal.New()
	if err != nil {
		return fmt.Errorf("default: %w", err)
	}
	var hooks traversal.Hooks
	hooks.OnHandler().Match[layout.Defaulter]("Default", func(v traversal.HandlerVisit[layout.Defaulter]) error {
		return v.Value.Default()
	})
	if err := engine.Run(target, hooks); err != nil {
		return fmt.Errorf("default: %w", err)
	}
	return nil
}
