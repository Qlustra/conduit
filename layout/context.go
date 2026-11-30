package layout

import "os"

// Context carries per-operation filesystem modes, node-operation policies, write
// behavior, and optional reporting hooks.
type Context struct {
	// DirMode is used when creating directories.
	DirMode os.FileMode

	// FileMode is used when creating regular files.
	FileMode os.FileMode

	// ExecMode is used when creating Exec files. When zero, Exec falls back to
	// FileMode and adds execute bits automatically.
	ExecMode os.FileMode

	// EnsurePolicy controls which node kinds node-level Ensure may materialize.
	// The zero value behaves like EnsureAll.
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

	// Reporter is an optional sink for path-level results recorded explicitly by
	// callers. Node operations do not invoke it automatically.
	Reporter Reporter
}

// DefaultContext is the default mode and sync policy set used throughout the
// library examples.
//
// It creates directories with mode 0o755, regular files with 0o644,
// executables with 0o755, uses EnsureAll behavior, uses SyncRewrite behavior,
// rejects symlink parents during mutating path resolution, and rewrites files
// directly through WriteDirect.
var DefaultContext = Context{
	DirMode:          0o755,
	FileMode:         0o644,
	ExecMode:         0o755,
	EnsurePolicy:     EnsureAll,
	SyncPolicy:       SyncRewrite,
	PathSafetyPolicy: PathSafetyRejectSymlinkParents,
}

func (ctx Context) ensurePolicy() EnsurePolicy {
	return ctx.EnsurePolicy.normalized()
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
