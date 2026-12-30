# Layout usage

Conduit layouts are plain Go structs with `conduit` role and `path` tags. `ComposeLayout` resolves declared fields
relative to a root path and binds the corresponding filesystem handles or typed files.

In code, that usually means:

- import `github.com/qlustra/conduit` for operations such as `ComposeLayout`, `Ensure`, `Load`, `Save`, and `Refresh`
- import `github.com/qlustra/conduit/layout` for `Dir`, `File`, `Link`, `FileLink`, `DirLink`, `Exec`, `Slot[T]`, `FileSlot[T]`, `LinkSlot[T]`, `TextTemplate[C]`, `Context`, and `DefaultContext()`
- import `github.com/qlustra/conduit/policy` for policy values such as `policy.LoadStaleClear` or `policy.WriteAtomicReplace`
- import `github.com/qlustra/conduit/scope` for declaration tag selectors (`Context.Scope`)
- import `github.com/qlustra/conduit/recipe` for composite procedures (`Detect`, `Scaffold`, `ScaffoldMember`, `Generate`, `Update`)
- import `github.com/qlustra/conduit/formats` for `JSONFile[T]`, `YAMLFile[T]`, `TOMLFile[T]`, and `EnvFile`

## Defining a layout

Use `path:"."` for the root and relative paths for children:

```go
type ServiceConfig struct {
	Name string `yaml:"name"`
	Port int    `yaml:"port"`
}

type Service struct {
	Root   layout.Dir                      `conduit:"dir" path:"."`
	Config formats.YAMLFile[ServiceConfig] `conduit:"format" path:"config.yaml"`
	Logs   layout.Dir                      `conduit:"dir" path:"logs"`
}

type Workspace struct {
	Root     layout.Dir             `conduit:"dir" path:"."`
	Services layout.Slot[Service]   `conduit:"dir-slot" path:"services"`
}

var ws Workspace
err := conduit.ComposeLayout("/srv/workspace", &ws)
```

`ComposeLayout` requires a non-nil pointer to a struct. Selected declaration fields must be values, not pointers.

## `ComposeLayout`

`ComposeLayout` uses Sail-backed tags: `conduit:"junction"` marks a nested declaration struct, while handler fields use
their role (for example, `conduit:"dir"` or `conduit:"file"`) and a separate `path:"..."` tag.

```go
type Config struct {
	File layout.File `conduit:"file" path:"config.yaml"`
}

type Application struct {
	Root   layout.Dir `conduit:"dir" path:"."`
	Config Config     `conduit:"junction" path:"settings"`
}

var app Application
err := conduit.ComposeLayout("/srv/app", &app)
```

Junctions add path context but do not represent filesystem handlers. Declare a handler such as `Dir` when operations on
the junction's location are needed. A `path` tag is required; an empty value or `"."` means the current path. Path
containment is checked lexically; this is not a claim about symlink resolution. Composition binds values in memory only,
does not touch the filesystem, and may leave earlier fields bound if a later field fails.

Any junction or handler field may also carry an optional `scope:"a,b"` tag (comma-separated `[A-Za-z0-9_-]+` names)
validated during `ComposeLayout`. Scope tags are non-hereditary: they mark only their direct node, while junctions and
slots participate as ancestor hops for `scope.Selector` combinators in deep operations (see [Scope API](../api/scope.md)).

Leaf handlers may also declare an optional `steward:"seeded"` or `steward:"auto-generated"` tag (orthogonal to `scope`)
and any Carrier role may carry a `marker` qualifier (such as `conduit:"dir,marker"`) for composite procedures in
[Recipe API](../api/recipe.md).

This API uses the project's Go 1.27 requirement. Its supported declaration forms are not
exhaustive. The current Sail-backed traversal supports handler tags on value fields, but does not imply support for every
carrier shape.
`ComposeLayout` also accepts a direct carrier or slot root. Slots bound this way, including declared and nested slots,
construct cold members using the `conduit`/`path` grammar; direct carrier members are bound at their member paths.
Member declarations remain contained within the original composition root. Rebinding clears the slot cache.
A standalone slot can be configured with `conduit.ComposeLayout(root, &slot)`. Low-level constructors and raw
`ComposePath` do not configure member construction: a cold `At` returns an error until the slot is composed.
Cached members inserted with `Put` remain accessible without composition.

## Node types

### `Dir`

`Dir` is a directory handle with optional last-observed evidence.

Useful methods:

- `Path()` returns the cleaned path bound during composition.
- `Base()` returns the final path element.
- `Stem()` returns the final path element without its final extension.
- `ParentPath()` returns the parent path string.
- `ParentDir()` returns the parent as a `Dir` handle.
- `RelTo(...)` and `JoinRelTo(...)` build the receiver path relative to another path-bearing node.
- `RelToPath(...)` and `JoinRelToPath(...)` do the same against a raw string base.
- `RelPathTo(...)` and `JoinRelPathTo(...)` reverse that direction and build a target path relative to the receiver.
- `DeclaredPath()` and `JoinDeclaredPath(...)` expose the node's own declared layout fragment.
- `ComposedBaseDir()`, `ComposedRelativePath()`, and `JoinComposedPath(...)` expose compose-base-relative paths when the handle belongs to a composed tree.
- `Exists(ctx)` reports whether an entry currently exists on disk under `ctx.PathSafetyPolicy`.
- `Stat(ctx)` inspects the directory entry under `ctx.PathSafetyPolicy`, rejecting symlink leaves and non-directories.
- `Chown(uid, gid, ctx)` applies `os.Chown` to the directory path.
- `Chmod(mode, ctx)` and `Chtimes(atime, mtime, ctx)` apply mode and timestamp changes.
- `Open(ctx)` opens the directory as an `*os.File`.
- `OpenRoot(ctx)` opens the directory as an `*os.Root` for rooted filesystem operations.
- `Join(...)` builds a descendant path.
- `List(ctx)`, `FileList(ctx)`, and `DirList(ctx)` return the directory's direct children under `ctx.PathSafetyPolicy`.
- `ChangeTo(ctx)` changes the process working directory to that path under `ctx.PathSafetyPolicy`.
- `Dir(name)` and `File(name)` derive child handles.
- `CopyToPath(path, opts)`, `CopyToDir(dir, opts)`, and `CopyIntoDir(parent, opts)` copy directory trees with explicit overwrite, source-symlink, destination-path-safety, and mode policy.
- `Ensure(ctx)` creates the directory tree.
- `Empty(ctx)` removes all children while preserving the directory itself. It rejects symlink roots and removes symlink children as entries.
- `DeleteIfExists(ctx)` removes the directory recursively when it exists.

### `File`

`File` is a regular file handle with optional last-observed evidence.

Useful methods:

- `Path()` and `Exists(ctx)`
- `Base()`, `Ext()`, and `Stem()` for path fragments
- `ParentPath()` and `ParentDir()` for filesystem parent lookup
- `RelTo(...)`, `JoinRelTo(...)`, `RelToPath(...)`, and `JoinRelToPath(...)` when the receiver should be made relative to a base
- `RelPathTo(...)` and `JoinRelPathTo(...)` when some target path should be made relative to the receiver
- `DeclaredPath()` and `JoinDeclaredPath(...)` for local declared layout fragments
- `ComposedBaseDir()`, `ComposedRelativePath()`, and `JoinComposedPath(...)` for compose-base-relative path fragments
- `ReadBytes(ctx)` and `ReadBytesIfExists(ctx)`
- `Stat(ctx)` inspects the regular file entry under `ctx.PathSafetyPolicy`, rejecting symlink leaves and non-regular files.
- `Chown(uid, gid, ctx)` for ownership changes
- `Chmod(mode, ctx)` and `Chtimes(atime, mtime, ctx)` for mode and timestamp changes
- `IsExecutable(ctx)` to check execute bits on regular files under `ctx.PathSafetyPolicy`
- `Truncate(size, ctx)` to resize the file in place
- `OpenRead(ctx, op)`, `OpenWrite(ctx, op)`, `OpenRewrite(ctx, op)`, `OpenReadWrite(ctx, op)`, and append/rewrite variants for lower-level `*os.File` access
- `AppendReader(src, ctx)` to stream any reader into the file in append mode
- `AppendBytes(data, ctx)`, `AppendString(content, ctx)`, `AppendFile(src, ctx)`, and `AppendFiles(ctx, srcs...)` for append and concat workflows
- `ConcatReaders(ctx, opts, srcs...)`, `ConcatBytes(ctx, opts, srcs...)`, `ConcatStrings(ctx, opts, srcs...)`, and `ConcatFiles(ctx, opts, srcs...)` for buffered all-or-nothing rewrites from multiple inputs
- `TransformReader(ctx, src, fn)`, `TransformBytes(ctx, data, fn)`, `TransformString(ctx, data, fn)`, `TransformFile(ctx, src, fn)`, and `Transform(ctx, fn)` for buffered rewrites after a transform succeeds
- `Inspect(ctx, fn)` to stream file content through caller-defined inspection logic without buffering the whole file in Conduit
- `Match(ctx, fn)` to stream file content through caller-defined boolean matching logic
- `MatchIfExists(ctx, fn)` to treat a missing file as `false` instead of an error
- `InspectTokens(ctx, opts, fn)`, `MatchTokens(ctx, opts, fn)`, and `MatchTokensIfExists(ctx, opts, fn)` for token-oriented scanning through `bufio.Scanner`
- `InspectLines(ctx, fn)`, `MatchLines(ctx, fn)`, and `MatchLinesIfExists(ctx, fn)` for the common line-oriented case
- `Hash(ctx, h)` and `HashHex(ctx, h)` to digest file content through a supplied `hash.Hash`
- `Fingerprint()` to create a stateful observer for repeated metadata and checksum scans
- `WriteBytes(data, ctx)`
- `CopyToPath(path, opts)`, `CopyToFile(dst, opts)`, and `CopyIntoDir(dir, opts)` for streamed file copies
- `Ensure(ctx)` to create the file and its parent directories
- `DeleteIfExists(ctx)`

Use `File` when you want raw bytes and do not need codec-backed state tracking.

`policy.Open` controls whether file open helpers require an existing file or add creation flags:

- `policy.OpenExisting` adds no creation flags.
- `policy.OpenOrCreate` adds `os.O_CREATE`.
- `policy.OpenOrCreateExclusive` adds `os.O_CREATE | os.O_EXCL`.

When creation is enabled, the open helpers create parent directories with `Context.DirMode`. Existing symlink leaves are rejected, and symlink parents follow `Context.PathSafetyPolicy`.

Use `TokenOptions` when you want a different `bufio.Scanner` split function or need to raise the maximum token size for long lines or other large tokens on `File.InspectTokens` / `File.MatchTokens`.

`File.Fingerprint()` gives you a stateful scan loop without making `File` itself stateful:

```go
cfg := layout.NewFile("config.yaml")
fp := cfg.Fingerprint()

if _, err := fp.ScanMetadata(layout.DefaultContext()); err != nil {
	return err
}

// ... later ...

if _, err := fp.Scan(layout.DefaultContext()); err != nil {
	return err
}

if fp.PresenceChanged() {
	// file appeared or disappeared
}

if fp.ChangedMetadata() {
	// size or mtime changed while the file stayed present
}

if fp.ChangedContent() {
	// content checksum changed
}

if fp.Changed() {
	// any metadata or content change
}
```

Mutating `File`, `Dir`, and `Exec` operations are type-strict: they expect the on-disk leaf to match the handle kind and reject symlink leaves instead of following them. `Link` is the type that intentionally manages symlink leaves.

`Context.PathSafetyPolicy` controls whether mutating operations reject symlink parents during path resolution.
`layout.DefaultContext()` explicitly selects `policy.RejectSymlinkParents`; zero is unspecified.
Select `policy.FollowSymlinks` only when following symlink parents is intentional.

Copy helpers use `layout.CopyOptions`. `layout.DefaultCopyOptions()` preserves source modes, preserves source symlinks as symlinks, rejects symlink parents in destination paths, and fails when the destination already exists. Switch `Overwrite` to `policy.CopyOverwriteReplace` when you want replacement semantics, switch `Symlinks` to `policy.CopySymlinkFollow` or `policy.CopySymlinkReject` for source-tree behavior, and switch `PathSafetyPolicy` to `policy.FollowSymlinks` when destination symlink parents are intentional.

### `Exec`

`Exec` is a `File` with executable semantics.

Useful methods:

- `Ensure(ctx)` and `EnsureExecutable(ctx)` create the file with executable permissions.
- raw `File` helpers such as `Stat`, `Chmod`, `Chtimes`, `Open*`, `Append*`, `Concat*`, `Transform*`, `Hash`, `HashHex`, `ReadBytes`, `WriteBytes`, and `CopyTo*` are promoted from the embedded `File`.
- `Base()`, `Ext()`, and `Stem()` are inherited from `File`.
- `RelTo(...)`, `JoinRelTo(...)`, `RelToPath(...)`, `JoinRelToPath(...)`, `RelPathTo(...)`, and `JoinRelPathTo(...)` are inherited from `File`.
- `DeclaredPath()` and `JoinDeclaredPath(...)` are inherited from `File`.
- `ComposedBaseDir()`, `ComposedRelativePath()`, and `JoinComposedPath(...)` are inherited from `File`.
- `IsExecutable(ctx)` reports whether the current target is an executable regular file under `ctx.PathSafetyPolicy`.
- `Command(ctx, opts)`, `Run(ctx, opts)`, `Output(ctx, opts)`, and `CombinedOutput(ctx, opts)` run the managed file.

`RunOptions` supports (start from `layout.DefaultRunOptions()` for safe `PathSafetyPolicy`):

- `Args` for argv
- `Dir` for the working directory
- `Env` for extra environment variables
- `Stdin`, `Stdout`, and `Stderr` for stream wiring
- `Interpreter` for running the file through something like `[]string{"sh"}` or `[]string{"python3"}`
- `PathSafetyPolicy` for symlink-parent safety during pre-execution inspection (zero is rejected)

If `Context.ExecMode` is unset, Conduit falls back to `FileMode` and derives execute bits from its read bits automatically. `Ensure` uses that mode when creating missing files, leaves already-executable files untouched, and for existing non-executable files preserves existing read/write permissions while adding execute bits only for principals that already have read access and are permitted by the target executable mode (falling back to owner execute).

### `Link`, `FileLink`, and `DirLink`

`Link` models a symlink node at its own path. `FileLink` and `DirLink` embed `Link` and add typed access to the resolved target path.

Useful methods on `Link`:

- `Path()` returns the link path itself.
- `Base()`, `Ext()`, and `Stem()` expose path fragments for the link path.
- `RelTo(...)`, `JoinRelTo(...)`, `RelToPath(...)`, `JoinRelToPath(...)`, `RelPathTo(...)`, and `JoinRelPathTo(...)` work like the other node types.
- `DeclaredPath()` and `JoinDeclaredPath(...)` expose the node's own declared layout fragment.
- `ComposedBaseDir()`, `ComposedRelativePath()`, and `JoinComposedPath(...)` expose compose-base-relative path fragments.
- `Exists(ctx)` reports whether a symlink exists at the path under `ctx.PathSafetyPolicy`. It does not require the target to resolve.
- `Stat(ctx)` inspects the symlink entry itself under `ctx.PathSafetyPolicy`, including dangling links.
- `Readlink(ctx)` reads the raw symlink target under `ctx.PathSafetyPolicy`.
- `Target()`, `MustTarget()`, `SetTarget(...)`, `SetDefaultTarget(...)`, `HasTarget()`, and `ClearTarget()` manage the in-memory target string.
- `ResolvedTargetPath()` resolves relative targets from the link's parent directory.
- `TargetExists(ctx)` and `IsDangling(ctx)` inspect the current in-memory target under `ctx.PathSafetyPolicy`.
- `Load(ctx)`, `Observe(ctx)`, `Save(ctx)`, `Delete(ctx)`, `Unload()`, `DiskState()`, and `MemoryState()` follow the same state model used by typed files.

Useful methods on the typed wrappers:

- `FileLink.TargetFile(policy)` and `DirLink.TargetDir(policy)` validate and return a target handle or an error.
  Their `MustTargetFile(policy)` and `MustTargetDir(policy)` counterparts panic on error.
- `Link.AsFileLink(policy)` and `Link.AsDirLink(policy)` convert a `Link` to the corresponding typed link after validation.

Notable behavior:

- Local `Ensure(ctx)` and `EnsureWithResult(ctx)` create a missing link from its cached target without invoking Seed;
  an absent target returns `ErrEnsureNoTarget`. They preserve an existing link and never create its referent.
  A dangling target is valid. `Save` can also create or update the link entry under its policies.
- `Load(ctx)` succeeds for dangling symlinks and loads the raw target string from `os.Readlink`.
- `Observe(ctx)` and `Load(ctx)` fail when the path exists but is not a symlink.
- `Save(ctx)` manages only the symlink entry at the declared path. It never creates or validates the target payload.
- `FileLink` and `DirLink` describe how you intend to use the target handle; they do not change the fact that the node at `Path()` is a symlink.
- Conversions validate the link and any cached target; target access validates the cached target and errors if none is
  cached. Missing filesystem entries are allowed. Path-safety policy does not protect against concurrent filesystem changes.

### Typed files

`formats.JSONFile[T]`, `formats.YAMLFile[T]`, `formats.TOMLFile[T]`, and `formats.EnvFile` are codec-backed files that embed `layout.Format[T, C]`.

They behave like regular layout nodes, but also keep typed content in memory:

```go
type App struct {
	Config formats.JSONFile[map[string]any] `conduit:"format" path:"config.json"`
}
```

See [Formats usage](formats.md) for the full content API.

### `Slot[T]`

`Slot[T]` models repeated child structures under one directory:

```go
type Service struct {
	Config formats.YAMLFile[ServiceConfig] `conduit:"format" path:"config.yaml"`
}

type Workspace struct {
	Services layout.Slot[Service] `conduit:"dir-slot" path:"services"`
}
```

Each key becomes a child root under the slot path. The type argument `T` is the
member type; the slot stores and exposes each member as `*T`. For example, use
`Slot[Service]` (not `Slot[*Service]`) to store `*Service` members.

```text
services/
  api/
    config.yaml
  worker/
    config.yaml
```

Useful methods:

- `At(name)` composes and caches an item lazily.
- `MustAt(name)` is the panicking version of `At`.
- `Delete(name)` removes the child tree from disk when it exists and evicts the cached item.
- `Get(name)` reads the cache without composing and returns the stored `*T`.
- `DeclaredPath()` and `JoinDeclaredPath(...)` expose the slot field's own declared layout fragment.
- `ComposedBaseDir()`, `ComposedRelativePath()`, and `JoinComposedPath(...)` expose the slot root relative to the tree's compose base.
- `Entries()` returns a sorted snapshot of cached `{Name, Item}` pairs.
- `All()` iterates cached items in sorted key order with `for name, item := range slot.All()`.
- `Put(name, item)` inserts or replaces the cached member pointer and returns an error for a nil pointer; a rejected
  insertion leaves existing membership unchanged. `Remove(name)`, `Empty()`, `IsEmpty()`, `Len()`, and `Keys()` manage the cache.
  `Remove(name)` is cache-only.
- `Has(name, ctx)` and `Require(name, ctx)` inspect direct child directory membership under `ctx.PathSafetyPolicy`; `Require` fails unless the child directory already exists on disk.
- `Root()` returns the slot root as a `Dir`.

`Entries()` and `All()` are cache-based only; they neither discover from disk nor compose missing items. A present `Get`
and a successful `At` or `Require` return non-nil pointers, and enumeration returns the original non-nil pointers.
`Entries()` snapshots membership and pointers, not member state. The slot's mutex protects membership, not arbitrary
mutation of member objects. Members may themselves contain slots, accessed through their shared member pointers.

All three slot kinds expose `MemberEvidence(name)` for the last complete collection refresh enumeration associated with a
cached member. Its boolean indicates membership; `DiskUnknown` means no evidence has been established for that member.
`DiskMissing` means the member entry was absent, while `DiskPresent` and `Mode` retain the actual entry kind, including an
ineligible kind. This is last-established evidence, not a live check or an observation of descendant handlers. Replacing
or removing a member and rebinding the slot discard its evidence. Collection-level `RefreshMembers`, `Unaccounted`, and
`MemberEligible` reconcile membership for one slot; use root `conduit.Refresh` for deep population and observation.

Slot item names must identify one direct child only. Empty names, absolute paths, `.` / `..`, and names containing path separators are rejected.

The composed-path helpers return `ok == false` until a node has been attached through `ComposeLayout`. When they are available, the compose base is the same root that anchored the whole composed tree, not the nearest nested struct or slot item.

The declared-path helpers are different: they return the node's own declared path fragment only. They do not reconstruct ancestor fragments. For example, a field declared as `path:"build"` reports `build`, not `bin/build`, even when it lives inside a nested junction rooted at `path:"bin"`.

The ordinary relative helpers are different again: they ignore composition metadata and declared layout metadata entirely. They just perform `filepath.Rel` and optional joining against another path-bearing node or a raw base path.

### `FileSlot[T]`

`FileSlot[T]` models repeated direct-child files under one directory:

```go
type Workspace struct {
	Configs layout.FileSlot[formats.YAMLFile[ServiceConfig]] `conduit:"file-slot" path:"configs"`
}
```

Each key becomes a file path directly under the slot path. `T` is the member
type; the slot stores and exposes each member as `*T` (for example,
`FileSlot[formats.YAMLFile[ServiceConfig]]`).

```text
configs/
  api.yaml
  worker.yaml
```

Useful methods include `At` lookup and cache management, but no `Add`:

- `At(name)` composes and caches an item lazily at `slotRoot/<name>`.
- `Delete(name)` removes the child file from disk when it exists and evicts the cached item.
- `Has(name, ctx)` and `Require(name, ctx)` inspect direct child file membership under `ctx.PathSafetyPolicy`; `Require` fails unless the child path already exists on disk as a regular file.
- `Load(ctx)` and `Observe(ctx)` on an item operate on that item only; those local item calls do not enumerate filesystem
  children recursively.

As with `Slot[T]`, `Entries()`, `All()`, `Len()`, and `Keys()` are cache-based only. `Put(name, item)` stores the supplied
`*T` and returns an error for nil; a rejected insertion leaves existing membership unchanged. The non-nil shared pointer,
snapshot, and membership-lock guarantees described for `Slot[T]` apply here too.

File slot item names follow the same direct-child restriction as `Slot[T]`.

### `LinkSlot[T]`

`LinkSlot[T]` models repeated direct-child symlink entries under one directory:

```go
type Workspace struct {
	Context layout.LinkSlot[layout.Link] `conduit:"link-slot" path:"context"`
}
```

Each key becomes one symlink path directly under the slot path. `T` is the
member type; the slot stores and exposes each member as `*T` (for example,
`LinkSlot[layout.Link]` stores `*layout.Link`).

```text
context/
  README
  assets
```

Useful methods mirror `FileSlot[T]`, but with symlink-entry semantics:

- `At(name)` composes and caches a link item lazily at `slotRoot/<name>`.
- `Delete(name, ctx)` removes the child symlink from disk when it exists and evicts the cached item.
- `Has(name, ctx)` and `Require(name, ctx)` inspect direct child symlink membership under `ctx.PathSafetyPolicy`; `Require` fails unless a symlink already exists at the child path.
- `Load(ctx)` and `Observe(ctx)` on an item operate on that item only; those local item calls do not enumerate filesystem
  children recursively.

`LinkSlot[T]` is restricted to the built-in link family:

- `layout.Link`
- `layout.FileLink`
- `layout.DirLink`

Use `LinkSlot[layout.Link]` when targets may vary between files and directories.

Link slot item names follow the same direct-child restriction as `Slot[T]`.
`Put(name, item)` stores the supplied `*T` and returns an error for nil; a rejected insertion leaves existing membership
unchanged. The non-nil shared pointer, snapshot, and membership-lock guarantees described for `Slot[T]` apply here too.

## Composition rules

`ComposeLayout` binds:

- exported fields
- fields tagged with a `conduit` role and `path`

The path is resolved relative to the containing junction. `path:"."` means "bind this field to the current root".

Paths must remain inside the original `ComposeLayout` root. Absolute fragments are rejected, and relative fragments that would resolve outside the compose root fail composition.

Root `conduit.Render` and `conduit.Validate` traverse declared handlers and cached
slot members. Node operations, such as `Ensure`, `Format.Save`, and `Link.Save`, remain local.
Obtain members with `At` before invoking them explicitly, or use deep `conduit.Save` for cached topology.

Nested structs work naturally:

```go
type Tooling struct {
	Scripts struct {
		Build layout.Exec `conduit:"executable" path:"build"`
		Test  layout.Exec `conduit:"executable" path:"test"`
	} `conduit:"junction" path:"bin"`
}
```

After `ComposeLayout("/workspace", &tooling)`, the executables resolve to:

- `/workspace/bin/build`
- `/workspace/bin/test`

## Common layout patterns

Static structure:

```go
type Repo struct {
	Root   layout.Dir                 `conduit:"dir" path:"."`
	Config formats.TOMLFile[Settings] `conduit:"format" path:"settings.toml"`
	Hooks  layout.Dir                 `conduit:"dir" path:"hooks"`
}
```

Static structure plus dynamic children:

```go
type Project struct {
	Config formats.YAMLFile[ProjectConfig] `conduit:"format" path:"project.yaml"`
}

type Monorepo struct {
	Root     layout.Dir             `conduit:"dir" path:"."`
	Projects layout.Slot[Project]   `conduit:"dir-slot" path:"projects"`
}
```

Managed tools next to data:

```go
type Environment struct {
	Root   layout.Dir                  `conduit:"dir" path:"."`
	Env    formats.YAMLFile[EnvConfig] `conduit:"format" path:"env.yaml"`
	Deploy layout.Exec                 `conduit:"executable" path:"bin/deploy"`
}
```
