package layout

import (
	"fmt"
	"os"

	icopy "github.com/qlustra/conduit/internal/copy"
	"github.com/qlustra/conduit/policy"
	"github.com/qlustra/conduit/scope"
)

// Context carries per-operation filesystem modes, intent policies, optional
// scope selection, and optional reporting hooks.
//
// Zero-value policy fields are rejected as unspecified by operations that
// require them. Always start from [DefaultContext] and override individual
// fields rather than constructing a bare Context{}.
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
	Scope                 scope.Selector
	Reporter              Reporter
}

// DefaultContext returns a fresh explicitly selected profile for local and deep
// operations. Returning a fresh value prevents accidental process-global
// mutation of security defaults.
func DefaultContext() Context {
	return Context{
		ObservationPolicy:     policy.ObserveAll,
		ConflictPolicy:        policy.ConflictFail,
		RefreshStalePolicy:    policy.RefreshStaleMark,
		RefreshContentPolicy:  policy.RefreshContentOff,
		LoadStalePolicy:       policy.LoadStaleIgnore,
		LoadUnaccountedPolicy: policy.LoadUnaccountedIgnore,
		SaveExistingPolicy:    policy.SaveExistingRequireBaseline,
		DirMode:               0o755,
		FileMode:              0o644,
		ExecMode:              0o755,
		EnsurePolicy:          policy.EnsureAll,
		PathSafetyPolicy:      policy.RejectSymlinkParents,
		WritePolicy:           policy.WriteDirect,
		TempFilePlacement:     policy.TempSystem,
	}
}

func (ctx Context) ensurePolicy() policy.Ensure              { return ctx.EnsurePolicy }
func (ctx Context) withEnsurePolicy(p policy.Ensure) Context { ctx.EnsurePolicy = p; return ctx }
func (ctx Context) pathSafetyPolicy() policy.PathSafety      { return ctx.PathSafetyPolicy }
func (ctx Context) writePolicy() policy.Write                { return ctx.WritePolicy }
func (ctx Context) tempFilePlacement() policy.TempPlacement  { return ctx.TempFilePlacement }

type policyValidator interface {
	Validate() error
}

func validatePolicies(policies ...policyValidator) error {
	for _, p := range policies {
		if err := p.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// ValidateFor validates ctx.Scope and only the policies on ctx relevant to op,
// permitting unspecified zero policies unrelated to op.
func (ctx Context) ValidateFor(op Operation) error {
	if err := ctx.Scope.Validate(); err != nil {
		return err
	}
	switch op {
	case OpStatus, OpAcceptBaseline:
		return validatePolicies(ctx.ObservationPolicy, ctx.PathSafetyPolicy)
	case OpValidate:
		return validatePolicies(ctx.PathSafetyPolicy)
	case OpEnsure:
		if err := ctx.EnsurePolicy.Validate(); err != nil {
			return err
		}
		if ctx.EnsurePolicy == policy.EnsureNone {
			return nil
		}
		if err := ctx.PathSafetyPolicy.Validate(); err != nil {
			return err
		}
		if ctx.EnsurePolicy&(policy.EnsureFiles|policy.EnsureExecs|policy.EnsureStateful) != 0 {
			if err := validateWritePolicies(ctx); err != nil {
				return err
			}
		}
		if ctx.EnsurePolicy&policy.EnsureStateful != 0 {
			if err := ctx.ObservationPolicy.Validate(); err != nil {
				return err
			}
		}
		return nil
	case OpSave:
		if err := validatePolicies(ctx.ObservationPolicy, ctx.PathSafetyPolicy, ctx.SaveExistingPolicy, ctx.ConflictPolicy); err != nil {
			return err
		}
		return validateWritePolicies(ctx)
	case OpLoad:
		return validatePolicies(ctx.ObservationPolicy, ctx.PathSafetyPolicy, ctx.LoadStalePolicy, ctx.LoadUnaccountedPolicy, ctx.ConflictPolicy)
	case OpRefresh:
		if ctx.RefreshContentPolicy == policy.RefreshContentOn {
			return validatePolicies(ctx.ObservationPolicy, ctx.PathSafetyPolicy, ctx.RefreshStalePolicy, ctx.RefreshContentPolicy, ctx.ConflictPolicy)
		}
		return validatePolicies(ctx.ObservationPolicy, ctx.PathSafetyPolicy, ctx.RefreshStalePolicy, ctx.RefreshContentPolicy)
	case OpRender, OpSeed, OpClear, OpEmpty, OpReset:
		return nil
	default:
		return fmt.Errorf("unknown operation %d", op)
	}
}

type ensureKindProvider interface {
	ensureKind() policy.Ensure
}

// AllowsEnsure reports whether ctx.EnsurePolicy permits materializing subject.
func (ctx Context) AllowsEnsure(subject any) bool {
	k, ok := subject.(ensureKindProvider)
	return ok && ctx.EnsurePolicy.Has(k.ensureKind())
}

// CopyOptions configures File and Dir copy operations.
type CopyOptions struct {
	Overwrite        policy.CopyOverwrite
	Symlinks         policy.CopySymlink
	PathSafetyPolicy policy.PathSafety
	PreserveMode     bool
	FileMode         os.FileMode
	DirMode          os.FileMode
}

// DefaultCopyOptions returns a fresh copy profile that preserves source modes
// and symlinks, rejects symlink parents, and fails if the destination already
// exists.
func DefaultCopyOptions() CopyOptions {
	return CopyOptions{
		Overwrite:        policy.CopyOverwriteFail,
		Symlinks:         policy.CopySymlinkPreserve,
		PathSafetyPolicy: policy.RejectSymlinkParents,
		PreserveMode:     true,
	}
}

func (opts CopyOptions) toCopyOptions() icopy.Options {
	defaults := DefaultContext()
	return icopy.Options{
		Overwrite:       opts.Overwrite,
		Symlinks:        opts.Symlinks,
		Safety:          opts.PathSafetyPolicy,
		PreserveMode:    opts.PreserveMode,
		FileMode:        opts.FileMode,
		DirMode:         opts.DirMode,
		DefaultFileMode: defaults.FileMode,
		DefaultDirMode:  defaults.DirMode,
	}
}
