package layout

import "os"

// Context carries per-operation filesystem modes, node-operation policies, write
// behavior, and optional reporting hooks.
type Context struct {
	// ObservationPolicy controls local Observe and deep Status and Load.
	// Load uses its stale, unaccounted and conflict policies; Refresh and deep Save remain future operations.
	ObservationPolicy     ObservationPolicy
	ConflictPolicy        ConflictPolicy
	RefreshStalePolicy    RefreshStalePolicy
	RefreshContentPolicy  RefreshContentPolicy
	LoadStalePolicy       LoadStalePolicy
	LoadUnaccountedPolicy LoadUnaccountedPolicy
	SaveExistingPolicy    SaveExistingPolicy
	// DirMode is used when creating directories.
	DirMode os.FileMode

	// FileMode is used when creating regular files.
	FileMode os.FileMode

	// ExecMode is used when creating Exec files. When zero, Exec falls back to
	// FileMode and adds execute bits automatically.
	ExecMode os.FileMode

	// EnsurePolicy controls which node kinds node-level Ensure may materialize.
	// Zero is unspecified.
	EnsurePolicy EnsurePolicy

	// SyncPolicy controls which cached values Sync may write.
	SyncPolicy SyncPolicy

	// PathSafetyPolicy controls whether mutating filesystem operations reject
	// symlink parents during path resolution.
	PathSafetyPolicy PathSafetyPolicy

	// WritePolicy controls how File.WriteBytes replaces destination content.
	WritePolicy WritePolicy

	// TempFilePlacement controls where atomic writes create their temporary file.
	TempFilePlacement TempFilePlacement

	// TempDir is used by atomic writes when TempFilePlacement is TempFileDir.
	TempDir Dir

	// Reporter is an optional sink for path-level results. Deep Render and Validate
	// record their outcomes; node operations do not invoke it automatically.
	Reporter Reporter
}

// DefaultContext is an explicitly selected profile for current local operations
// and the policies of deep Status and Load and future operations.
//
// It creates directories with mode 0o755, regular files with 0o644,
// executables with 0o755, uses EnsureAll behavior, uses SyncRewrite behavior,
// rejects symlink parents during mutating path resolution, and rewrites files
// directly through WriteDirect. Atomic writes use system temporary storage.
var DefaultContext = Context{
	ObservationPolicy:     ObserveAll,
	ConflictPolicy:        ConflictFail,
	RefreshStalePolicy:    RefreshStaleMark,
	RefreshContentPolicy:  RefreshContentOff,
	LoadStalePolicy:       LoadStaleIgnore,
	LoadUnaccountedPolicy: LoadUnaccountedIgnore,
	SaveExistingPolicy:    SaveExistingOverwrite,
	DirMode:               0o755,
	FileMode:              0o644,
	ExecMode:              0o755,
	EnsurePolicy:          EnsureAll,
	SyncPolicy:            SyncRewrite,
	PathSafetyPolicy:      PathSafetyRejectSymlinkParents,
	WritePolicy:           WriteDirect,
	TempFilePlacement:     TempFileSystem,
}

func (ctx Context) ensurePolicy() EnsurePolicy {
	return ctx.EnsurePolicy
}

func (ctx Context) withEnsurePolicy(policy EnsurePolicy) Context {
	ctx.EnsurePolicy = policy
	return ctx
}

func (ctx Context) syncPolicy() SyncPolicy {
	return ctx.SyncPolicy
}

func (ctx Context) pathSafetyPolicy() PathSafetyPolicy {
	return ctx.PathSafetyPolicy
}

func (ctx Context) writePolicy() WritePolicy {
	return ctx.WritePolicy
}

func (ctx Context) tempFilePlacement() TempFilePlacement {
	return ctx.TempFilePlacement
}

// These helpers validate the operation-level policy contracts only. Actual
// filesystem policy relevance depends on the selected subject and effect.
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
	if ctx.RefreshContentPolicy == RefreshContentOn {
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
