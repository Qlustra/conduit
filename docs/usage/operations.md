# Operations usage

Conduit separates layout declaration from filesystem operations. You compose a layout once, then explicitly choose how state moves between disk and memory.

## Compose

`Compose(root, target)` binds a layout to a real filesystem root:

```go
var ws Workspace
err := conduit.Compose("/srv/workspace", &ws)
```

Composition does not touch the filesystem. It only assigns paths to the declared nodes.

## Ensure

`EnsureDeep(target, ctx)` materializes the declared structure on disk:

```go
_, err := conduit.EnsureDeep(&ws, conduit.DefaultContext)
```

What it does:

- creates directories declared by `Dir`
- creates files declared by `File`
- creates executable files declared by `Exec`
- creates backing files for syncable stateful nodes when `ctx.EnsurePolicy` includes them
- ensures already cached slot items

What it does not do:

- load stateful content into memory
- discover new slot entries from disk
- delete anything

For slot types such as `Slot[T]`, `FileSlot[T]`, and `LinkSlot[T]`, only cached items are ensured. Use `slot.Add(name, ctx)` when you want to create a new dynamic child explicitly.

`ctx.EnsurePolicy` lets you narrow the pass. For example:

- `conduit.EnsureAll` preserves the historical behavior
- `conduit.EnsureScaffold` materializes raw `Dir`, `File`, and `Exec` nodes but skips syncable stateful wrappers
- `conduit.EnsureDirs | conduit.EnsureSyncables` creates directories and syncable backing files, but skips raw standalone files

## Sync

Stateful nodes such as format-backed files, text templates, and links provide a
local `Sync(ctx)` operation:

```go
_, err := svc.Config.Sync(conduit.DefaultContext)
```

What it does:

- writes sync-eligible in-memory state for format-backed files, text templates, and links
- writes only the node on which `Sync` is called
- allows callers to choose rewrite behavior per sync pass

What it does not do:

- materialize standalone raw `Dir` or `File` fields
- invent uncached slot entries
- delete files or directories that are missing from memory
- merge disk content with memory content

For a stateful node, `Sync` returns a skipped result when no syncable value is
cached or when the current memory state is excluded by `ctx.SyncPolicy`. To sync
multiple nodes, call `Sync` on each relevant node; a local call does not visit
other nodes or produce a traversal report.

## Shallow node operations

Stateful nodes provide local `Load()`, `Discover()`, and `Scan()` operations
where supported. `Load()` reads one node's content and updates its memory state;
`Discover()` and `Scan()` update one node's disk knowledge without replacing its
cached content. Likewise, `Default()`, `Render()`, and `Validate(opts)` remain
node-level operations.

Conduit provides no package-level `LoadDeep`, `DiscoverDeep`, or `ScanDeep`
walkers, and slot types do not provide recursive load, discover, or scan methods.
`DeepSyncer`, `DeepDefaulter`, `DeepRenderer`, `DeepValidator`, `DeepDiscoverer`,
`DeepLoader`, and `DeepScanner` interfaces remain contracts for custom implementations, but
Conduit does not dispatch them. Slot cache, lookup, add, and delete operations
are distinct from those deep methods. Directory `Slot.Add` calls `EnsureDeep`
only for a newly composed item; `FileSlot.Add` calls it for either a cached or
new item; `LinkSlot.Add` does not call it. No replacement recursive traversal or
higher-level recipe engine is provided.

Both `EnsureDeep` and a stateful node's local `Sync` return `(ResultCode, error)`.

- `ResultCode` summarizes the ensured root or the locally synced node.
- `error` from `EnsureDeep` preserves its existing fail-fast traversal behavior;
  local `Sync` reports that node's error.
- Only `EnsureDeep` collects per-path details when `Context.Reporter` is set.

Inspect the result from a local sync when you need it:

```go
result, err := svc.Config.Sync(conduit.DefaultContext)
if err != nil {
	return err
}
if result == conduit.SyncSkippedPolicy {
	// this node was checked, but nothing was written
}
```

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
	Reporter:         &conduit.Report{},
}
```

- `DirMode` controls created directories.
- `FileMode` controls regular files.
- `ExecMode` controls `Exec` files.
- `EnsurePolicy` controls which node kinds `Ensure` and `EnsureDeep` may materialize.
- `SyncPolicy` controls which stateful memory states a node's `Sync` may write, with optional extra disk-state filters.
- `PathSafetyPolicy` controls whether mutating operations reject symlink parents during path resolution.
- `WritePolicy` controls direct rewrites vs atomic replacement in `File.WriteBytes`.
- `TempFilePlacement` and `TempDir` control where atomic writes stage their temporary file.
- `Reporter` optionally collects per-path operation results during deep traversal.

Available ensure policy bits:

- `conduit.EnsureDirs`
- `conduit.EnsureFiles`
- `conduit.EnsureExecs`
- `conduit.EnsureSyncables`

Available ensure policy presets:

- `conduit.EnsureAll`
- `conduit.EnsureScaffold`
- `conduit.EnsureNone`

Available sync policies:

- `conduit.SyncRewrite`: write loaded, dirty, and already-synced stateful content
- `conduit.SyncIfDirty`: write only dirty stateful content
- `conduit.SyncIfUnsynced`: write loaded and dirty stateful content, but skip already-synced content
- `conduit.SyncIfMissing`: write only when the file was last observed missing

Available sync filter bits:

- memory-state filters: `conduit.SyncOnLoaded`, `conduit.SyncOnSynced`, `conduit.SyncOnDirty`
- disk-state filters: `conduit.SyncOnDiskUnknown`, `conduit.SyncOnDiskMissing`, `conduit.SyncOnDiskPresent`

Available path safety policies:

- `conduit.PathSafetyRejectSymlinkParents`
- `conduit.PathSafetyFollowSymlinks`

Available write policies:

- `conduit.WriteDirect`
- `conduit.WriteAtomicReplace`

Available atomic-write temp placements:

- `conduit.TempFileSystem`
- `conduit.TempFileDir`
- `conduit.TempFileAdjacent`

Behavior notes:

- if no memory-state bits are set, sync defaults to `conduit.SyncRewrite`
- if no disk-state bits are set, sync does not restrict by disk state
- combine memory and disk bits with `|` when you need both gates

`conduit.DefaultContext` is:

```go
conduit.Context{
	DirMode:          0o755,
	FileMode:         0o644,
	ExecMode:         0o755,
	EnsurePolicy:     conduit.EnsureAll,
	SyncPolicy:       conduit.SyncRewrite,
	PathSafetyPolicy: conduit.PathSafetyRejectSymlinkParents,
}
```

`WritePolicy` defaults to `conduit.WriteDirect`, and `TempFilePlacement` defaults to `conduit.TempFileSystem` when you enable atomic replacement.

Collect a report during a deep Ensure operation:

```go
var report conduit.Report

ctx := conduit.DefaultContext
ctx.Reporter = &report

_, _ = conduit.EnsureDeep(&ws, ctx)

if report.HasErrors() {
	// inspect report.Entries()
}
```

`ValidateOptions` retains its reporting hook, but built-in local validators do not
automatically record results through it. There is no package-level recursive
validation traversal to collect those results.

## Typical workflows

Bootstrap a new workspace:

```go
var ws Workspace
_ = conduit.Compose("/srv/workspace", &ws)
_, _ = conduit.EnsureDeep(&ws, conduit.DefaultContext)

svc, _ := ws.Services.Add("billing", conduit.DefaultContext)
svc.Config.Set(ServiceConfig{Name: "billing", Port: 8080})
_, _ = svc.Config.Sync(conduit.DefaultContext)
```

Sync only dirty stateful content during a pass:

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

The core rule is simple: Conduit never decides direction for you. You choose
whether to ensure the declared layout or sync each relevant stateful node. Use
shallow node `Load`, `Discover`, or `Scan` methods when needed, and choose how
aggressive sync should be for stateful content by calling `Sync` on each
relevant node. Node-level defaulting, rendering, and validation are invoked
explicitly by their owners. Conduit
supplies no recursive recipe engine for combining these operations.
