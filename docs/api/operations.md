# Operations API

This page documents the exported `github.com/qlustra/conduit` package-level operations and configuration types.

## Variables

### `DefaultContext`

Type:

```go
var DefaultContext conduit.Context
```

Default value:

```go
conduit.Context{
	ObservationPolicy: conduit.ObserveAll,
	ConflictPolicy: conduit.ConflictFail,
	RefreshStalePolicy: conduit.RefreshStaleMark,
	RefreshContentPolicy: conduit.RefreshContentOff,
	LoadStalePolicy: conduit.LoadStaleIgnore,
	LoadUnaccountedPolicy: conduit.LoadUnaccountedIgnore,
	SaveExistingPolicy: conduit.SaveExistingOverwrite,
	DirMode:          0o755,
	FileMode:         0o644,
	ExecMode:         0o755,
	EnsurePolicy:     conduit.EnsureAll,
	PathSafetyPolicy: conduit.PathSafetyRejectSymlinkParents,
	WritePolicy:      conduit.WriteDirect,
	TempFilePlacement: conduit.TempFileSystem,
}
```

Notable behavior:

- used as the default permission set in most examples
- `ExecMode` is applied by `Exec` operations
- `PathSafetyPolicy` defaults to rejecting symlink parents during mutating path resolution
- `WritePolicy` defaults to direct rewrites
- atomic writes stage temporary files in the system temp directory by default

Status, Refresh, Load, Save and AcceptBaseline use observation and path safety policies.
Relevant policy fields must be explicitly selected; irrelevant fields are ignored.

`CompletionComplete` and `CompletionIncomplete` describe effect completeness separately from an execution error.
Report entries describe individual effects, including `EffectApplied`, `EffectAlreadySatisfied`, `EffectPreserved`, and
`EffectFailed`; `EffectPreservedConflict` and `EffectPreservedPolicy` identify preservation reasons.
A preserved effect may be successful but incomplete; a non-nil entry error indicates failure.
The framework orchestration layer owns recording built-in outcomes once; local hooks do not report automatically.

`Ensure(target, ctx) (Completion, error)` seeds eligible missing leaves and materializes the existing topology without
replacing existing entries. It ensures each collection root, seeds the collection even when its root already exists or
the directory kind is excluded, and then descends cached members. `EnsureNone` performs no navigation or IO. Existing
entries and kind exclusions complete successfully; an existing content-bearing entry or create collision does not accept a
baseline or mark memory synced. A new content-bearing entry does so only after successful post-observation. Ensure does not
implicitly Default or Render, and a failure can leave earlier effects or a partial direct-write destination.

`Status(target, ctx)` refreshes observations over existing topology without changing content, membership, or baselines.
`Refresh(target, ctx)` observes and populates eligible slot entries before descending, including newly discovered nested
slots. Mark retains stale membership and payload; prune removes dynamic membership, even when dirty, without deleting disk.
Marked missing or wrong-kind member subtrees are not descended by Refresh: their descendants' observations remain unchanged.
Fixed declarations outside those subtrees are observed even when missing. A complete enumeration is required to mark or
prune; an unreadable root or partial enumeration is an error, not evidence of absence. A known missing root makes its cached
members stale. Membership reports identify retained, marked, pruned, adopted and failed keys and include their entry evidence.
With content enabled, usable sources are loaded under the shared conflict policy; retained missing payload is not cleared.
Load stale and unaccounted policies are irrelevant to Refresh. Memory-preserved conflicts are incomplete without an error.
Refresh does not accept Save baselines. Its acquisitions are independent, and failures retain earlier progress.
`Load(target, ctx)` preflights existing topology and eligible unaccounted slot entries before installing content.
It never adopts members or accepts baselines. Ignored unaccounted entries are outside the requested effect and do not make
completion incomplete; ignored stale load targets and conflict-preserved content do. Preflight is not a filesystem snapshot;
application failures can leave partial progress. Dirty typed content is compared by encoded bytes, so semantically equal
values with different encodings can conflict. `errors.Is` recognizes `layout.ErrLoadStale`, `layout.ErrLoadUnaccounted`,
and `layout.ErrLoadConflict`.

Local Load observes before reading content, but these are independent acquisitions: published evidence need not describe
the payload subsequently read, even when both succeed. `MemoryLoaded` records successful read origin, not alignment.
A successful observation remains published if the later read, conflict check, or decode fails; baselines are unchanged.
Disappearance after a present observation is a read error, not a stale-policy outcome.
Local Load returns `LoadPreservedMissing` when stale-ignore retains a missing source's content. Deep Load reports that as
policy preservation and incomplete; Refresh treats this specific missing-presence outcome as fulfilled. Other preserved
policy outcomes remain incomplete even if an observation happens to be missing.

Preflight errors in reports and the returned error match `layout.ErrLoadPreflight` and their underlying cause via
`errors.Is`. Application-pass errors do not carry that marker. Raw files, directories, and slot roots are re-observed
in the application pass; a missing root under stale-clear reports `LoadMissing`, not an installed content effect.

## Types

### `Context`

```go
type Context struct {
	ObservationPolicy conduit.ObservationPolicy
	ConflictPolicy conduit.ConflictPolicy
	RefreshStalePolicy conduit.RefreshStalePolicy
	RefreshContentPolicy conduit.RefreshContentPolicy
	LoadStalePolicy conduit.LoadStalePolicy
	LoadUnaccountedPolicy conduit.LoadUnaccountedPolicy
	SaveExistingPolicy conduit.SaveExistingPolicy
	DirMode          os.FileMode
	FileMode         os.FileMode
	ExecMode         os.FileMode
	EnsurePolicy     conduit.EnsurePolicy
	PathSafetyPolicy conduit.PathSafetyPolicy
	WritePolicy       conduit.WritePolicy
	TempFilePlacement conduit.TempFilePlacement
	TempDir           conduit.Dir
	Reporter         conduit.Reporter
}
```

Fields:

- `DirMode`: mode used when creating directories
- `FileMode`: mode used when creating regular files
- `ExecMode`: mode used when creating or ensuring `Exec` files
- `EnsurePolicy`: selects which node kinds node-level `Ensure` may materialize
- `SaveExistingPolicy`: selects whether existing destinations may be overwritten
- `PathSafetyPolicy`: controls whether mutating typed filesystem operations reject symlink parents during path resolution
- `WritePolicy`: selects direct rewrites or per-file atomic replacement for `File.WriteBytes`
- `TempFilePlacement`: selects where atomic writes create their temporary file
- `TempDir`: custom staging directory used when `TempFilePlacement` is `TempFileDir`
- `Reporter`: optional sink for caller-recorded path-level results; local operations do not invoke it automatically

Notable behavior:

- when `ExecMode` is zero, `Exec` falls back to `FileMode` and adds execute bits automatically
- a zero or invalid relevant `EnsurePolicy` is rejected
- zero or invalid relevant path safety, write, and atomic temp placement policies are rejected
- direct writes ignore temp placement; denied Ensure kinds ignore path and write policies
- local operations do not infer topology or produce traversal reports

### `EnsurePolicy`

```go
type EnsurePolicy uint8
```

Description:

- bitmask policy that filters which node kinds node-level `Ensure` may materialize

Constants:

- `EnsureDirs`: include raw directories
- `EnsureFiles`: include raw files
- `EnsureExecs`: include executable files
- `EnsureStateful`: include stateful wrappers such as typed files
- `EnsureAll`: historical ensure behavior
- `EnsureScaffold`: raw `Dir`, `File`, and `Exec` scaffolding only
- `EnsureNone`: explicit no-op ensure policy

Methods:

- `Allow(bits EnsurePolicy) EnsurePolicy`: enables public ensure-policy bits
- `Deny(bits EnsurePolicy) EnsurePolicy`: disables public ensure-policy bits
- `Has(bits EnsurePolicy) bool`: reports whether all requested public bits are enabled

### `PathSafetyPolicy`

```go
type PathSafetyPolicy uint8
```

Description:

- policy that controls how mutating typed filesystem operations treat symlinks encountered while resolving destination paths

Constants:

- `PathSafetyRejectSymlinkParents`: reject existing symlink parents during mutating path resolution
- `PathSafetyFollowSymlinks`: preserve path-following behavior for mutating operations

### `WritePolicy`

```go
type WritePolicy uint8
```

Description:

- controls how `File.WriteBytes` and typed file `Save` replace destination file content

Constants:

- `WriteDirect`: rewrite the destination path directly
- `WriteAtomicReplace`: write to a temporary file, then atomically replace the destination when the filesystem can guarantee an atomic rename

### `TempFilePlacement`

```go
type TempFilePlacement uint8
```

Description:

- controls where atomic writes stage their temporary file

Constants:

- `TempFileSystem`: create temporary files in the system temp directory
- `TempFileDir`: create temporary files in `Context.TempDir`
- `TempFileAdjacent`: create temporary files next to the destination file

`TempFileSystem` avoids watcher noise near destination paths. If the staged temp
file cannot be atomically renamed over the destination, the operation fails with
corrective actions instead of falling back to adjacent temp files.

### `OpenPolicy`

```go
type OpenPolicy uint8
```

Description:

- root-package alias for `layout.OpenPolicy`, used by `layout.File` open helpers

Constants:

- `OpenExisting`: add no creation flags
- `OpenOrCreate`: add `os.O_CREATE`
- `OpenOrCreateExclusive`: add `os.O_CREATE | os.O_EXCL`

### `ValidateOptions`

```go
type ValidateOptions struct {
	Reporter conduit.Reporter
	PathSafetyPolicy conduit.PathSafetyPolicy
}
```

Fields:

- `Reporter`: optional sink for per-path validation results
- `PathSafetyPolicy`: controls whether built-in typed filesystem nodes reject symlink parents during validation

Notable behavior:

- built-in typed filesystem validation requires an explicit path safety policy
- validation reporting is separate from `Context` because validation does not need file modes
- `PathSafetyRejectSymlinkParents` selects rejection; zero is unspecified

### `Reporter`

```go
type Reporter interface {
	Record(conduit.Entry)
}
```

Description:

- optional sink used by `Context.Reporter` and `ValidateOptions.Reporter` for
  path-level reporting
- built-in `conduit.Report` implements this interface

### `Report`

```go
type Report struct { ... }
```

Description:

- in-memory collector for path-level operation entries explicitly recorded by callers

Notable methods:

- `Record(Entry)`
- `Entries() []Entry`
- `Len() int`
- `HasErrors() bool`
- `Filter(func(Entry) bool) []Entry`
- `Sort(func(Entry, Entry) bool)`
- `SortByPath()`
- `RenderTree() string`

### `Entry`

```go
type Entry struct {
	Op     conduit.Operation
	Path   string
	Result conduit.ResultCode
	Err    error
	HasMemberEvidence bool
	MemberEvidence    layout.MemberEvidence
}
```

Description:

- one reported path-level outcome for a deep operation

Methods:

- `IsError() bool`: reports whether the entry carries an error
- `IsSkipped() bool`: reports whether the result represents a visited-but-not-applied outcome
- `IsSuccess() bool`: reports whether the entry completed without error
- `ResultName() string`: returns a stable lowercase result name relative to `Op`

Notable behavior:

- `Result` is interpreted relative to `Op`
- `Err` is populated on failures
- Refresh membership entries set `HasMemberEvidence` and carry the acquired entry facts by value in `MemberEvidence`.
  The value distinguishes a missing entry from an entry of a different actual kind; it is not a live filesystem query.

### `Operation`

```go
type Operation uint8
```

Constants:

- `OpEnsure`, `OpStatus`, `OpRefresh`, `OpLoad`, `OpSave`, `OpAcceptBaseline`
- `OpSeed`, `OpClear`, `OpEmpty`, `OpReset`, `OpRender`, `OpValidate`

Methods:

- `String() string`: returns the lowercase operation name used in reports

### `ResultCode`

```go
type ResultCode uint8
```

Description:

- operation-specific outcome code returned by deep operations and recorded in reports
- interpret values relative to the operation that produced them

Constants:

- General effects: `EffectApplied`, `EffectAlreadySatisfied`, `EffectPreserved`, `EffectFailed`,
  `EffectPreservedConflict`, `EffectPreservedPolicy`, `EffectPreservedUnverifiable`.
- Ensure: `EnsureEnsured`, `EnsureSkippedPolicy`, `EnsureFailed`; existing entries use `EffectAlreadySatisfied`.
- Load: `LoadLoaded`, `LoadMissing`, `LoadTraversed`, `LoadNotApplicable`, `LoadFailed`, `LoadPreservedMissing`.
  The last is a local Load result; deep Load records stale-ignore as `EffectPreservedPolicy`.
- Refresh membership: `RefreshRetained`, `RefreshMarked`, `RefreshPruned`, `RefreshAdopted`, `RefreshMemberFailure`.
- Validate: `ValidateOK`, `ValidateTraversed`, `ValidateNotApplicable`, `ValidateFailed`.
- Save and other effect-oriented operations use the general effect results.

## Functions

### `Render` and `Validate`

```go
func Render(target any, ctx layout.Context) (layout.Completion, error)
func Validate(target any, ctx layout.Context) (layout.Completion, error)
```

Both visit declared handlers and cached slot members, without discovering or
constructing members. The target is a non-nil pointer to a layout struct or
direct carrier. Both stop on failure and return `CompletionIncomplete` with an
error; successful traversal returns `CompletionComplete`, even without applicable
handlers. Earlier effects are not rolled back.

Render prefers `Renderable` to `Templatable` and calls the selected setter only
after a successful render. It uses only `ctx.Reporter`; its own traversal does not
write disk. Validate forwards `ctx.PathSafetyPolicy` and `ctx.Reporter` to each
local validator; built-in path validators reject invalid or unspecified policy.
Other Context policies are ignored. The framework records one success or failure
for each invoked path-bearing subject when a reporter is supplied. Validators may
also explicitly record their own details via the forwarded reporter.

### `Seed`, `Clear`, `Empty`, and `Reset`

```go
func Seed(target any, ctx layout.Context) (layout.Completion, error)
func Clear(target any, ctx layout.Context) (layout.Completion, error)
func Empty(target any, ctx layout.Context) (layout.Completion, error)
func Reset(target any, ctx layout.Context) (layout.Completion, error)
```

These are in-memory traversals over declarations and cached members. Seed allows collection hooks to add members before
descent. Clear removes cached content without removing membership; Empty removes membership without deleting disk entries.
Emptying a parent makes its former nested members unreachable in that pass. Reset runs all of Clear before Seed.
Failures stop the operation without rolling back earlier effects. Template Clear removes both rendered text and context.

### `ComposeLayout`

```go
func ComposeLayout(root string, target any) error
```

Description:

- binds a direct carrier or layout struct to a filesystem root and configures slots for member construction

Arguments:

- `root`: base path for the layout
- `target`: non-nil pointer to a struct

Notable behavior:

- does not touch the filesystem
- returns an error if `target` is nil, not a pointer, or does not point to a struct
- declared handlers use `conduit` role and `path` tags; nested declaration structs use the `junction` role
- selected declaration fields are values; tagged pointer fields are not allocated
- paths must stay within the original compose root; absolute fragments and escaping paths return an error
- binding is sequential; an error can leave earlier fields bound

### `Save` and `AcceptBaseline`

Both root operations accept a target and Context and return completion and error independently. Save persists cached
intent through existing topology. AcceptBaseline observes and accepts protective evidence without writing or syncing
memory. They do not populate membership. Local Format and Link Save return a result and error without reporting.
Save checks actual content for convergence before applying existing-destination and baseline conflict policies.
Observations and payload reads are independent, not an atomic snapshot. Preserved effects are incomplete but not errors;
failed operations may have partial effects. A missing Format cache means empty bytes; a Link requires a cached target.
Save compares an established baseline with fresh observation under the selected criteria; insufficient historical coverage
is a conflict, not first use. Status and Load do not accept that baseline. A failed write or post-write observation leaves
the previous baseline intact, even if the disk effect occurred. The selected file-write policy does not stage link writes.
Relevant write and staging policies are checked before mutation, after observation and fulfillment assessment; an invalid
policy can therefore leave fresh current evidence while retaining the baseline and cache. Irrelevant write policies are ignored.

Shallow node operations remain available. Conduit provides no recursive recipe engine for higher-level workflows.
