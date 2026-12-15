package layout

import "errors"

// ErrEnsureNoTarget indicates that a missing link has no cached target to create.
var ErrEnsureNoTarget = errors.New("link has no cached target for ensure")

// EnsurerWithResult ensures a single node without Seed or reporting. EnsureEnsured
// means a new entry was created, EffectAlreadySatisfied means an existing entry
// was preserved, and EnsureSkippedPolicy means the kind was excluded. Executable
// Ensure also applies executable mode to existing files.
type EnsurerWithResult interface {
	EnsureWithResult(ctx Context) (ResultCode, error)
}
