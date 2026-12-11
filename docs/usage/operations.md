# Operations usage

Conduit separates layout declaration from filesystem operations. `ComposeLayout` binds
paths without touching the filesystem. Operations such as `Ensure`, `Load`,
`Discover`, `Scan`, and `Sync` act on one node.
Choose the nodes and operations explicitly.

## Ensure known nodes

Call `Ensure(ctx)` on each known node that should be materialized. For a
composed struct, this means selecting its node fields explicitly:

```go
var ws Workspace
if err := conduit.ComposeLayout("/srv/workspace", &ws); err != nil {
	return err
}

if err := ws.Root.Ensure(conduit.DefaultContext); err != nil {
	return err
}
if err := ws.Config.Ensure(conduit.DefaultContext); err != nil {
	return err
}
```

Ensure policy and modes come from `Context`. A node-level call handles only the
receiver; it does not inspect sibling fields or infer which paths make up a
topology.

Slots manage cached members. `At(name)` retrieves a cached member or composes
and caches that named member without ensuring it. Ensure the slot root and
known members explicitly:

```go
if err := ws.Services.Ensure(conduit.DefaultContext); err != nil {
	return err
}
svc, err := ws.Services.At("billing")
if err != nil {
	return err
}
if err := svc.Root.Ensure(conduit.DefaultContext); err != nil {
	return err
}
if err := svc.Config.Ensure(conduit.DefaultContext); err != nil {
	return err
}
```

`At` composes by name; it does not discover membership from disk. `Slot[T]`,
`FileSlot[T]`, and `LinkSlot[T]` expose `At`. `Slot[T]` and `FileSlot[T]` have
no `Add`. `LinkSlot[T].Add` ensures the slot root and obtains
or composes and caches its link, without creating the link itself. Set its target
and call the link node's `Sync(ctx)` to materialize the link entry.

## Other shallow operations

Stateful nodes provide local `Load(ctx)`, `Discover()`, and `Scan()` operations
where supported. `Load(ctx)` reads one node's content under policy; `Discover()` and `Scan()`
update one node's disk knowledge without replacing cached content. Local
`Render()` and `Validate(opts)` also remain node-level operations. Call each on
the known node; none walks slot membership or sibling nodes.

For existing topology use `conduit.Status(target, ctx)` to refresh observations, or `conduit.Load(target, ctx)` to
preflight and load cached members without adopting new membership. Both return completion and error independently.

Stateful nodes such as format-backed files, text templates, and links provide a
local `Sync(ctx)` operation:

```go
result, err := svc.Config.Sync(conduit.DefaultContext)
if err != nil {
	return err
}
if result == conduit.SyncSkippedPolicy {
	// this node was checked, but nothing was written
}
```

`Sync` writes only the receiver, subject to `ctx.SyncPolicy`. To sync multiple
known nodes, call `Sync` on each. Local calls do not automatically invoke a
`Context.Reporter`.

## Render and Validate through a layout

```go
completion, err := conduit.Render(&svc, conduit.DefaultContext)
if err != nil {
    return err // completion is incomplete; earlier changes remain
}
_ = completion
completion, err = conduit.Validate(&svc, conduit.DefaultContext)
```

These independent operations visit declared handlers and already-cached slot
members, including nested slots. They do not discover or populate members.
Render prefers a custom `Renderable` to `Templatable` and installs output only
after successful rendering; the framework does not write disk. Validate forwards
`PathSafetyPolicy` and `Reporter` to local validators. Only relevant Context fields
are used. Both stop at the first failure and return incomplete with an error;
successful traversal, even with no applicable subjects, returns complete.

When a reporter is supplied, the framework records one outcome per invoked
path-bearing subject. Custom validators receive the reporter and may record
additional details themselves. Other local calls do not produce traversal reports.

## In-memory cache operations

`conduit.Seed`, `Clear`, `Empty`, and `Reset` accept the same target and Context as Render and return completion and error.
Seed invokes custom `Seed(Context) error` before considering the typed `Default() T` provider. Providers run only when the
corresponding cache is absent; templates default their render context, not rendered text. Collections are seeded before
cached-member descent and may add members. Seed hooks may run repeatedly and own duplicate avoidance.

Clear removes content and link targets but preserves slot membership and disk knowledge. For text templates it removes both
render context and rendered content. Clear also invokes `ContentClearer` on collections, once per subject before descending
their cached members, including collections without a handler role. Empty removes collection membership, not disk entries;
emptying a parent means its former nested collections are not reached by that pass. Reset completes a Clear pass before
starting Seed. All are nontransactional:
failure stops traversal and leaves prior changes in place. Reset reports each invoked action under `OpReset`.

## Ensure result hook

`layout.EnsurerWithResult` is the shallow result-bearing ensure contract:

```go
type EnsurerWithResult interface {
	EnsureWithResult(ctx Context) (ResultCode, error)
}
```

`Exec` and `Format` implement it. The returned result describes that node's
ensure outcome; the hook does not invoke `Context.Reporter`.

## Context

Every filesystem operation accepts a `Context`:

```go
ctx := conduit.Context{
	DirMode:          0o755,
	FileMode:         0o644,
	ExecMode:         0o755,
	EnsurePolicy:     conduit.EnsureAll,
	SyncPolicy:       conduit.SyncRewrite,
	PathSafetyPolicy: conduit.PathSafetyRejectSymlinkParents,
	WritePolicy:      conduit.WriteDirect,
	TempFilePlacement: conduit.TempFileSystem,
	Reporter:         &conduit.Report{},
}
```

- `DirMode` controls created directories.
- `FileMode` controls regular files.
- `ExecMode` controls `Exec` files.
- `EnsurePolicy` controls which node kinds node-level `Ensure` may materialize.
- `SyncPolicy` controls which stateful memory states a node's `Sync` may write, with optional extra disk-state filters.
- `PathSafetyPolicy` controls whether mutating operations reject symlink parents during path resolution.
- `WritePolicy` controls direct rewrites vs atomic replacement in `File.WriteBytes`.
- `TempFilePlacement` and `TempDir` control where atomic writes stage their temporary file.
- `Reporter` optionally receives path-level outcomes explicitly recorded by callers; local operations do not record
  outcomes automatically.

Zero policy values are unspecified for Ensure, path safety, writing, and atomic staging. An operation validates the
policies relevant to its effect; for example, direct writing ignores staging placement. A denied Ensure kind does not
require write or path policies. Use `DefaultContext` for the explicitly selected default profile. Local Sync's existing
policy is not the future guarded deep Save contract.

Available ensure policy bits: `EnsureDirs`, `EnsureFiles`, `EnsureExecs`, and `EnsureSyncables`.

Available ensure policy presets: `EnsureAll`, `EnsureScaffold`, and `EnsureNone`.

Available sync policies:

- `SyncRewrite`: write loaded, dirty, and already-synced stateful content
- `SyncIfDirty`: write only dirty stateful content
- `SyncIfUnsynced`: write loaded and dirty stateful content, but skip already-synced content
- `SyncIfMissing`: write only when the file was last observed missing

Sync filters combine memory-state bits (`SyncOnLoaded`, `SyncOnSynced`, `SyncOnDirty`) and disk-state bits
(`SyncOnDiskUnknown`, `SyncOnDiskMissing`, `SyncOnDiskPresent`). If no memory-state bits are set, sync defaults to
`SyncRewrite`; if no disk-state bits are set, sync does not restrict by disk state.

Available path safety policies: `PathSafetyRejectSymlinkParents` and `PathSafetyFollowSymlinks`.

Available write policies: `WriteDirect` and `WriteAtomicReplace`.

Available atomic-write temp placements: `TempFileSystem`, `TempFileDir`, and `TempFileAdjacent`.

`conduit.DefaultContext` uses `EnsureAll`, `SyncRewrite`, and `PathSafetyRejectSymlinkParents`, with modes `0o755`,
`0o644`, and `0o755` for directories, files, and executables respectively. `WritePolicy` defaults to `WriteDirect`,
and `TempFilePlacement` defaults to `TempFileSystem` when atomic replacement is enabled.

`ValidateOptions` retains a reporting hook, but built-in local validators do not
automatically record results through it. There is no automatic topology
discovery or traversal/reporting machinery.

## Typical workflow

Compose the layout, ensure the nodes required by the use case, obtain a dynamic member with
`At`, and invoke node operations explicitly:

```go
var ws Workspace
if err := conduit.ComposeLayout("/srv/workspace", &ws); err != nil {
	return err
}
if err := ws.Root.Ensure(conduit.DefaultContext); err != nil {
	return err
}
if err := ws.Services.Ensure(conduit.DefaultContext); err != nil {
	return err
}
svc, err := ws.Services.At("billing")
if err != nil {
	return err
}
if err := svc.Root.Ensure(conduit.DefaultContext); err != nil {
	return err
}
svc.Config.Set(ServiceConfig{Name: "billing", Port: 8080})
_, err = svc.Config.Sync(conduit.DefaultContext)
return err
```

Sync only dirty stateful content:

```go
ctx := conduit.DefaultContext
ctx.SyncPolicy = conduit.SyncIfDirty
_, _ = svc.Config.Sync(ctx)
```

Write only when the file was observed missing:

```go
ctx := conduit.DefaultContext
ctx.SyncPolicy = conduit.SyncIfDirty | conduit.SyncOnDiskMissing
_, _ = svc.Config.Sync(ctx)
```

The core rule is simple: Conduit never decides direction for you. Choose whether to ensure known nodes or sync each
relevant stateful node. Node-level defaulting, rendering, and validation are invoked explicitly by their owners. Conduit
supplies no recursive recipe engine for combining these operations.
