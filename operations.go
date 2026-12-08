package conduit

import (
	"github.com/qlustra/conduit/internal/operation"
	"github.com/qlustra/conduit/layout"
)

// Render renders declared handlers and cached members without discovering members
// or writing disk. Failure leaves earlier successful changes in place.
func Render(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Render(target, ctx)
}

// Validate checks declared handlers and cached members, stopping at the first error.
func Validate(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Validate(target, ctx)
}
