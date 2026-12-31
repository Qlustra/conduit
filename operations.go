package conduit

import (
	"github.com/qlustra/conduit/internal/operation"
	"github.com/qlustra/conduit/layout"
)

// Ensure seeds and materializes the existing topology without replacing existing content.
func Ensure(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Ensure(target, ctx)
}

// Save persists cached stateful intent through the existing topology without
// adopting dynamic members.
//
// Each stateful node compares disk state against its independent protective
// baseline under ctx.SaveExistingPolicy and ctx.ConflictPolicy (defaulting to
// [policy.SaveExistingRequireBaseline] and [policy.ConflictFail]) and skips
// writing when on-disk bytes already match in-memory intent.
func Save(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Save(target, ctx)
}

// AcceptBaseline observes and accepts protective evidence without writing content.
func AcceptBaseline(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.AcceptBaseline(target, ctx)
}

// Status acquires fresh observations over the existing topology without changing content or membership.
func Status(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Status(target, ctx)
}

// Load reads content through existing topology without adopting disk members.
func Load(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Load(target, ctx)
}

// Refresh populates eligible members, marks or prunes stale membership, and
// optionally loads content without writing disk or accepting Save baselines.
func Refresh(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Refresh(target, ctx)
}

// Render renders declared handlers and cached members without discovering members
// or writing disk. Failure leaves earlier successful changes in place.
func Render(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Render(target, ctx)
}

// Validate checks declared handlers and cached members, stopping at the first error.
func Validate(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Validate(target, ctx)
}

// Seed fills absent caches and invokes custom seed hooks before collection descent.
func Seed(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Seed(target, ctx)
}

// Clear removes cached content while preserving collection membership and disk knowledge.
func Clear(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Clear(target, ctx)
}

// Empty removes cached collection membership without deleting disk entries. Emptying
// a parent makes its former nested collections unreachable to this traversal.
func Empty(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Empty(target, ctx)
}

// Reset completes a Clear pass before starting Seed; failures retain partial state.
func Reset(target any, ctx layout.Context) (layout.Completion, error) {
	return operation.Reset(target, ctx)
}
