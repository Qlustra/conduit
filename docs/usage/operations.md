# Operations usage

Conduit separates layout declaration from filesystem operations. `ComposeLayout` binds
paths without touching the filesystem. Local `Ensure`, `Load`, `Observe`, and `Save` act on one node.
Choose the nodes and operations explicitly.

## Ensure a topology

`conduit.Ensure(target, ctx)` projects declared handlers and cached collection members onto disk. For each collection,
it ensures the root, calls its optional Seed even when the root already exists or its directory kind is excluded,
then descends cached members, including members Seed added. For an eligible missing leaf it invokes the outer subject's
custom Seed, or its typed default adapter, before local materialization. Existing content-bearing entries are preserved;
no deep Default or Render pass is performed. Seed hooks own their side effects and repeated-call behavior.

`EnsureNone` validates the ensure policy and returns complete without navigating or doing IO. Other kind exclusions are
reported as skips and do not make completion incomplete. Existing entries, including create-race collisions, report
`EffectAlreadySatisfied` and complete successfully without claiming that cached intent was persisted. A successful new
content-bearing initialization accepts fresh baseline evidence and marks memory synced, even for an absent Format cache;
it does not install a typed zero. Failures stop traversal without rolling back earlier effects. Filesystem observations
are separate acquisitions, not a snapshot, and exclusive creation does not protect against hostile parent-path changes.

## Ensure known nodes locally

Call `Ensure(ctx)` on each known node that should be materialized. For a
composed struct, this means selecting its node fields explicitly:

```go
var ws Workspace
if err := conduit.ComposeLayout("/srv/workspace", &ws); err != nil {
	return err
}

if err := ws.Root.Ensure(layout.DefaultContext()); err != nil {
	return err
}
if err := ws.Config.Ensure(layout.DefaultContext()); err != nil {
	return err
}
```

Ensure policy and modes come from `Context`. A node-level call handles only the
receiver; it does not inspect sibling fields or infer which paths make up a
topology.

Local Ensure does not call Seed. A missing Format writes its cached value, or empty bytes when its cache is absent;
successful initialization observes and accepts the baseline and marks memory synced without inventing cached content.
An existing file or link is preserved without accepting a baseline or marking memory synced. A missing link requires a
cached target, which may be dangling. File creation uses the selected write and temporary-file policies without replacing
an existing entry. Executable Ensure also applies executable mode to an existing file.

`EnsureWithResult` distinguishes a newly created entry (`EnsureEnsured`), an existing entry (`EffectAlreadySatisfied`),
and a kind excluded by policy (`EnsureSkippedPolicy`); failures return `EnsureFailed`. Local hooks do not report.

Slots manage cached members. `At(name)` retrieves a cached member or composes
and caches that named member without ensuring it. Ensure the slot root and
known members explicitly:

```go
if err := ws.Services.Ensure(layout.DefaultContext()); err != nil {
	return err
}
svc, err := ws.Services.At("billing")
if err != nil {
	return err
}
if err := svc.Root.Ensure(layout.DefaultContext()); err != nil {
	return err
}
if err := svc.Config.Ensure(layout.DefaultContext()); err != nil {
	return err
}
```

`At` composes by name; it does not discover membership from disk. All three
slot kinds (`Slot[T]`, `FileSlot[T]`, and `LinkSlot[T]`) expose `At` and share
the same explicit pattern: ensure the slot root, obtain or compose the member
with `At`, configure it (for example, set a link target), and call `Ensure` or
`Save` explicitly.

## Other shallow operations

Stateful nodes provide local `Load(ctx)` and `Observe(ctx)` operations where supported.
`Load(ctx)` reads one node's content under policy; `Observe(ctx)` updates disk evidence without replacing cached content. Local
`Render()` and `Validate(opts)` also remain node-level operations. Call each on
the known node; none walks slot membership or sibling nodes.

For existing topology use `conduit.Status(target, ctx)` to refresh observations, or `conduit.Load(target, ctx)` to
preflight and load cached members without adopting new membership. Both return completion and error independently.

Use `conduit.Refresh(target, ctx)` to populate eligible slot entries as well. The explicit `DefaultContext()` marks stale
members and leaves content untouched. Set `RefreshStalePolicy` to prune to remove stale membership without deleting disk,
or set `RefreshContentPolicy` to load usable content under `ConflictPolicy`. A marked stale member is retained but its
subtree is not observed during that Refresh. Load's stale and unaccounted policies do not control Refresh. Refresh can
leave earlier changes in place on error; observations and content reads are independent acquisitions.

Stateful nodes such as format-backed files, text templates, and links provide a
local `Save(ctx)` operation:

```go
result, err := svc.Config.Save(layout.DefaultContext())
if err != nil {
	return err
}
if result == layout.EffectPreservedPolicy {
	// this node was checked, but nothing was written
}
```

Local `Save` affects only the receiver and does not automatically invoke a `Context.Reporter`.
`conduit.Save` traverses existing topology; `conduit.AcceptBaseline` deliberately accepts fresh evidence without writing.
Observations and payload reads are independent and are not an atomic snapshot.

## Render and Validate through a layout

```go
completion, err := conduit.Render(&svc, layout.DefaultContext())
if err != nil {
	return err // completion is incomplete; earlier changes remain
}
_ = completion
completion, err = conduit.Validate(&svc, layout.DefaultContext())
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

## Scope pre-filtering

Deep operations can target a sparse slice of a topology by setting `ctx.Scope` with selectors from `github.com/qlustra/conduit/scope`:

```go
ctx := layout.DefaultContext()
ctx.Scope = scope.Or(
	scope.Has("build").Descendant(scope.Has("log")),
	scope.Has("validation"),
	scope.Has("manifest"),
)

completion, err := conduit.Load(&workspace, ctx)
```

- The zero `scope.Selector` is unfiltered and visits every node.
- Scope tags (`scope:"a,b"`) are non-hereditary; use `.Descendant(...)` or `.Child(...)` to match through enclosing `Junction` or `Slot` ancestors.
- Unselected nodes are wholesale ignored (no hooks run, no `Reporter` entries are recorded, and `Completion` stays unaffected), while traversal continues through unselected junctions and collections to reach selected descendants.
- Malformed selectors fail upfront during `ctx.ValidateFor(op)` before any node is visited. See [Scope API](../api/scope.md) for the full combinator algebra.

## Context

Every filesystem operation accepts a `layout.Context`:

```go
ctx := layout.Context{
	DirMode:            0o755,
	FileMode:           0o644,
	ExecMode:           0o755,
	EnsurePolicy:       policy.EnsureAll,
	ObservationPolicy:  policy.ObserveAll,
	SaveExistingPolicy: policy.SaveExistingRequireBaseline,
	ConflictPolicy:     policy.ConflictFail,
	PathSafetyPolicy:   policy.RejectSymlinkParents,
	WritePolicy:        policy.WriteDirect,
	TempFilePlacement:  policy.TempSystem,
	Reporter:           &layout.Report{},
}
```

- `DirMode` controls created directories.
- `FileMode` controls regular files.
- `ExecMode` controls `Exec` files.
- `EnsurePolicy` controls which node kinds `Ensure` may materialize.
- `SaveExistingPolicy` controls whether existing destinations may be overwritten.
- `ObservationPolicy` and `ConflictPolicy` govern the retained-baseline guard.
- `PathSafetyPolicy` controls whether mutating operations reject symlink parents during path resolution.
- `WritePolicy` controls direct rewrites vs atomic replacement in `File.WriteBytes`, `Format.Save`, `Link.Save`, and file-creating `Ensure`.
- `TempFilePlacement` and `TempDir` control where atomic writes stage their temporary file or symlink.
- `Scope` optionally pre-filters which nodes a deep operation visits (zero value is unfiltered).
- `Reporter` optionally receives path-level outcomes explicitly recorded by deep operations or callers; local operations do not record
  outcomes automatically.

Zero policy values are unspecified for Ensure, path safety, writing, and atomic staging. An operation validates the
policies relevant to its effect via `ctx.ValidateFor(op)`; for example, direct writing ignores staging placement. A denied Ensure kind does not
require write or path policies. Use `layout.DefaultContext()` for the explicitly selected default profile.

Available ensure policy bits (`policy.Ensure`): `policy.EnsureDirs`, `policy.EnsureFiles`, `policy.EnsureExecs`, and `policy.EnsureStateful`.

Available ensure policy presets: `policy.EnsureAll`, `policy.EnsureScaffold`, and `policy.EnsureNone`.

Save checks actual content for convergence before applying preserve and conflict policies. Preserving an effect yields
incomplete completion without necessarily returning an error. It does not provide create-only initialization.

Available path safety policies (`policy.PathSafety`): `policy.RejectSymlinkParents` and `policy.FollowSymlinks`.

Available write policies (`policy.Write`): `policy.WriteDirect` and `policy.WriteAtomicReplace`.

Available atomic-write temp placements (`policy.TempPlacement`): `policy.TempSystem`, `policy.TempDir`, and `policy.TempAdjacent`.

`layout.DefaultContext()` uses `policy.EnsureAll` and `policy.RejectSymlinkParents`, with modes `0o755`,
`0o644`, and `0o755` for directories, files, and executables respectively. `WritePolicy` defaults to `policy.WriteDirect`,
and `TempFilePlacement` defaults to `policy.TempSystem` when atomic replacement is enabled.

`ValidateOptions` retains a reporting hook, but built-in local validators do not automatically record results through it.
Root deep operations explicitly traverse and report; `Refresh` also populates eligible dynamic members.
There is no implicit background observation or automatic higher-level recipe.

## Typical workflow

Compose the layout, ensure the nodes required by the use case, obtain a dynamic member with
`At`, and invoke node operations explicitly:

```go
var ws Workspace
if err := conduit.ComposeLayout("/srv/workspace", &ws); err != nil {
	return err
}
if err := ws.Root.Ensure(layout.DefaultContext()); err != nil {
	return err
}
if err := ws.Services.Ensure(layout.DefaultContext()); err != nil {
	return err
}
svc, err := ws.Services.At("billing")
if err != nil {
	return err
}
if err := svc.Root.Ensure(layout.DefaultContext()); err != nil {
	return err
}
svc.Config.Set(ServiceConfig{Name: "billing", Port: 8080})
_, err = svc.Config.Save(layout.DefaultContext())
return err
```

The core rule is simple: Conduit never decides direction for you. Choose whether to ensure known nodes or save each
relevant stateful node. Node-level defaulting, rendering, and validation are invoked explicitly by their owners. For
higher-level multi-pass procedures (`Detect`, `Scaffold`, `ScaffoldMember`, `Generate`, `Update`) built on top of these
operations, see [Recipe API](../api/recipe.md).
