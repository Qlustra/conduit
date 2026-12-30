# Operations API

This page documents the exported `github.com/qlustra/conduit` package.

The root `conduit` package exports only topology composition (`ComposeLayout`) and the 12 deep operations. Configuration (`layout.Context`, `layout.DefaultContext()`), observation, and reporting types (`layout.Report`, `layout.Reporter`, `layout.Entry`, `layout.Operation`, `layout.ResultCode`, `layout.Completion`) live in [Layout API](layout.md); policy value types live in [Policy API](policy.md); scope selectors live in [Scope API](scope.md); higher-level composite procedures live in [Recipe API](recipe.md).

## Shared Deep-Operation Contract

Every deep operation accepts `(target any, ctx layout.Context)` and returns `(layout.Completion, error)`:

- `target` must be a non-nil pointer to a composed layout struct or a direct carrier/collection root.
- Relevant policies and `ctx.Scope` are validated upfront via `ctx.ValidateFor(op)`; unspecified zero values on irrelevant policies are ignored.
- When `ctx.Scope` is non-zero, traversal pre-filters nodes against their declared `scope` tags and enclosing `Junction`/`Slot` ancestor trail before invoking operation hooks; unselected nodes are wholesale ignored (no hooks, no `Reporter` entries, no effect on `Completion`), while traversal still descends through unselected junctions and collections to reach selected descendants.
- `layout.CompletionComplete` and `layout.CompletionIncomplete` report effect completeness separately from execution errors (`ResultCode.IsIncomplete()` governs policy/conflict preservation).
- Deep operations are sequential, fail-fast, and non-transactional: on the first execution error traversal stops while earlier completed effects remain in place.
- When `ctx.Reporter` is non-nil, the framework records one `layout.Entry` per attempted/performed subject action; local handler hooks do not report automatically.

## Functions

### `ComposeLayout`

```go
func ComposeLayout(root string, target any) error
```

Binds a direct carrier or layout struct to a filesystem root and configures slots for member construction.

- Does not touch the filesystem.
- Returns an error if `target` is nil, not a pointer, or does not point to a struct.
- Declared handlers use `conduit` role and `path` tags; nested declaration structs use `conduit:"junction"`. Optional `scope:"..."` tags, `steward:"..."` tags, and `marker` role qualifiers (`conduit:"dir,marker"`) are validated early during composition.
- Selected declaration fields must be values, not pointers.
- Paths must stay within the original compose root; absolute fragments and escaping paths return an error.
- Binding is sequential; an error can leave earlier fields bound.

### `Ensure`

```go
func Ensure(target any, ctx layout.Context) (layout.Completion, error)
```

Seeds eligible missing leaves and materializes the existing topology without replacing existing entries.

- Validates `ctx.EnsurePolicy`; `policy.EnsureNone` returns `(layout.CompletionComplete, nil)` without navigating or performing IO.
- At each collection, ensures its root, invokes its optional `Seed` hook even when the root already exists or `policy.EnsureDirs` is excluded, then descends into cached members.
- At each leaf handler, checks eligibility via `ctx.AllowsEnsure(node)`, observes and seeds eligible missing leaves before local materialization, and delegates to `EnsureWithResult(ctx)`.
- Existing entries and kind exclusions complete successfully (`layout.EffectAlreadySatisfied` / `layout.EnsureSkippedPolicy`); preserving an existing entry or create-race collision does not accept a baseline or mark memory synced. A new content-bearing entry does so only after successful `DiskPresent` post-observation.

### `Status`

```go
func Status(target any, ctx layout.Context) (layout.Completion, error)
```

Refreshes observations over the existing cached topology without changing content, membership, or baselines. Validates `ObservationPolicy` and `PathSafetyPolicy`.

### `Refresh`

```go
func Refresh(target any, ctx layout.Context) (layout.Completion, error)
```

Reconciles dynamic collection membership and refreshes observations, optionally loading content when `ctx.RefreshContentPolicy == policy.RefreshContentOn`.

- Validates `ObservationPolicy`, `PathSafetyPolicy`, `RefreshStalePolicy`, `RefreshContentPolicy`, and (only when `RefreshContentOn`) `ConflictPolicy`. `LoadStalePolicy` and `LoadUnaccountedPolicy` are irrelevant to `Refresh`.
- Observes and reconciles each collection before descending, including newly adopted nested slots.
- A complete directory enumeration is required before modifying cached membership or `MemberEvidence`; an unreadable or wrong-kind root errors without mutating membership. A confirmed missing root makes its cached members stale.
- `policy.RefreshStaleMark` retains stale membership and payload while skipping descent into marked stale subtrees; `policy.RefreshStalePrune` removes dynamic membership without deleting disk entries.
- Membership report entries set `HasMemberEvidence: true` and carry the acquired `MemberEvidence` alongside `RefreshRetained`, `RefreshMarked`, `RefreshPruned`, `RefreshAdopted`, or `RefreshMemberFailure`.
- With `policy.RefreshContentOn`, eligible present sources load under `ConflictPolicy`; missing fixed declarations stay intact and complete (`layout.EffectAlreadySatisfied`). Refresh never accepts Save baselines.

### `Load`

```go
func Load(target any, ctx layout.Context) (layout.Completion, error)
```

Preflights existing topology and eligible unaccounted collection entries before loading content into cached handlers.

- Validates `ObservationPolicy`, `PathSafetyPolicy`, `LoadStalePolicy`, `LoadUnaccountedPolicy`, and `ConflictPolicy`.
- Never adopts members, modifies disk, or accepts Save baselines.
- Preflight errors wrap `layout.ErrLoadPreflight` alongside `layout.ErrLoadStale` or `layout.ErrLoadUnaccounted` (inspectable with `errors.Is`). Application-pass errors do not carry `ErrLoadPreflight`.
- Ignored unaccounted entries keep completion complete; ignored stale load targets (`layout.EffectPreservedPolicy`) and conflict-preserved content (`layout.EffectPreservedConflict`) succeed with `layout.CompletionIncomplete`.
- Dirty typed content is compared by encoded bytes; `errors.Is` recognizes `layout.ErrLoadConflict`.
- Local `Load` returns `layout.LoadPreservedMissing` when stale-ignore preserves a missing source; deep `Load` records that as `layout.EffectPreservedPolicy` (`CompletionIncomplete`). Non-loader observers report `layout.LoadTraversed` or `layout.LoadMissing` / `layout.EffectPreservedPolicy`.

### `Save` and `AcceptBaseline`

```go
func Save(target any, ctx layout.Context) (layout.Completion, error)
func AcceptBaseline(target any, ctx layout.Context) (layout.Completion, error)
```

- `Save` validates `ObservationPolicy`, `PathSafetyPolicy`, `SaveExistingPolicy`, and `ConflictPolicy`, then persists cached stateful intent through the existing topology without adopting membership.
- `Save` checks actual content for convergence before applying existing-destination and baseline conflict policies. A missing `Format` cache intends empty bytes; a `Link` requires a cached target. A failed write or post-write observation retains the previous baseline and does not mark memory synced.
- `AcceptBaseline` validates `ObservationPolicy` and `PathSafetyPolicy`, observes each stateful node, and accepts the fresh observation as its protective baseline without writing or syncing memory.

### `Render` and `Validate`

```go
func Render(target any, ctx layout.Context) (layout.Completion, error)
func Validate(target any, ctx layout.Context) (layout.Completion, error)
```

- Both traverse declared handlers and already-cached slot members without discovering members.
- `Render` prefers `layout.Renderable` over `layout.Templatable`, installs rendered text only after a successful render, and does not write disk.
- `Validate` validates `ctx.PathSafetyPolicy` upfront before visiting any handler, then forwards `PathSafetyPolicy` and `Reporter` to each `layout.Validator`.

### `Seed`, `Clear`, `Empty`, and `Reset`

```go
func Seed(target any, ctx layout.Context) (layout.Completion, error)
func Clear(target any, ctx layout.Context) (layout.Completion, error)
func Empty(target any, ctx layout.Context) (layout.Completion, error)
func Reset(target any, ctx layout.Context) (layout.Completion, error)
```

In-memory traversals over declarations and cached members:

- `Seed` invokes custom `layout.Seeder` before the typed `Default() T` fallback on empty caches, seeding collections before descending into cached members.
- `Clear` clears cached content (`layout.ContentClearer`) on handlers and collections without changing membership or disk evidence (clearing both render context and rendered content on `TextTemplate`).
- `Empty` clears cached membership on collections without touching disk; emptying a parent makes its former nested members unreachable in that pass.
- `Reset` runs a complete `Clear` pass followed by a `Seed` pass, reporting all actions under `layout.OpReset`.
