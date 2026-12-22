package layout

import (
	"os"

	"github.com/qlustra/conduit/policy"
)

// Context carries per-operation filesystem modes, intent policies, and optional
// reporting hooks.
type Context struct {
	ObservationPolicy     policy.Observation
	ConflictPolicy        policy.Conflict
	RefreshStalePolicy    policy.RefreshStale
	RefreshContentPolicy  policy.RefreshContent
	LoadStalePolicy       policy.LoadStale
	LoadUnaccountedPolicy policy.LoadUnaccounted
	SaveExistingPolicy    policy.SaveExisting
	DirMode               os.FileMode
	FileMode              os.FileMode
	ExecMode              os.FileMode
	EnsurePolicy          policy.Ensure
	PathSafetyPolicy      policy.PathSafety
	WritePolicy           policy.Write
	TempFilePlacement     policy.TempPlacement
	TempDir               Dir
	Reporter              Reporter
}

// DefaultContext is an explicitly selected profile for local and deep operations.
var DefaultContext = Context{
	ObservationPolicy:     policy.ObserveAll,
	ConflictPolicy:        policy.ConflictFail,
	RefreshStalePolicy:    policy.RefreshStaleMark,
	RefreshContentPolicy:  policy.RefreshContentOff,
	LoadStalePolicy:       policy.LoadStaleIgnore,
	LoadUnaccountedPolicy: policy.LoadUnaccountedIgnore,
	SaveExistingPolicy:    policy.SaveExistingOverwrite,
	DirMode:               0o755,
	FileMode:              0o644,
	ExecMode:              0o755,
	EnsurePolicy:          policy.EnsureAll,
	PathSafetyPolicy:      policy.RejectSymlinkParents,
	WritePolicy:           policy.WriteDirect,
	TempFilePlacement:     policy.TempSystem,
}

func (ctx Context) ensurePolicy() policy.Ensure              { return ctx.EnsurePolicy }
func (ctx Context) withEnsurePolicy(p policy.Ensure) Context { ctx.EnsurePolicy = p; return ctx }
func (ctx Context) pathSafetyPolicy() policy.PathSafety      { return ctx.PathSafetyPolicy }
func (ctx Context) writePolicy() policy.Write                { return ctx.WritePolicy }
func (ctx Context) tempFilePlacement() policy.TempPlacement  { return ctx.TempFilePlacement }

func (ctx Context) validateStatusPolicies() error {
	return ctx.ObservationPolicy.Validate()
}

func (ctx Context) validateRefreshPolicies() error {
	if err := ctx.ObservationPolicy.Validate(); err != nil {
		return err
	}
	if err := ctx.RefreshStalePolicy.Validate(); err != nil {
		return err
	}
	if err := ctx.RefreshContentPolicy.Validate(); err != nil {
		return err
	}
	if ctx.RefreshContentPolicy == policy.RefreshContentOn {
		return ctx.ConflictPolicy.Validate()
	}
	return nil
}

func (ctx Context) validateLoadPolicies() error {
	if err := ctx.ObservationPolicy.Validate(); err != nil {
		return err
	}
	if err := ctx.LoadStalePolicy.Validate(); err != nil {
		return err
	}
	if err := ctx.LoadUnaccountedPolicy.Validate(); err != nil {
		return err
	}
	return ctx.ConflictPolicy.Validate()
}

func (ctx Context) validateSavePolicies() error {
	if err := ctx.ObservationPolicy.Validate(); err != nil {
		return err
	}
	if err := ctx.SaveExistingPolicy.Validate(); err != nil {
		return err
	}
	return ctx.ConflictPolicy.Validate()
}
