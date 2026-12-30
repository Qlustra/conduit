# Recipe API

This page documents the exported `github.com/qlustra/conduit/recipe` package.

Package `recipe` provides higher-level composite procedures built on top of Conduit's deep operations, scope selectors (`package scope`), stewardship declarations (`steward:"..."`), and recognition markers (`conduit:"...,marker"`).

Recipe-specific policies, domain callbacks, and optional per-phase `Context` overrides live strictly in this package's option structs; `layout.Context` remains focused on core filesystem and deep-operation policies.

## Declaration vocabulary

### Stewardship (`steward` tag)

Leaf declarations may carry an optional `steward` struct tag (orthogonal to `scope:"..."`) validated early during `conduit.ComposeLayout` and traversal:

| Declaration | `steward` value | Allowed Carriers | Behavior |
|---|---|---|---|
| *(absent)* | User-managed | All 11 Carriers | Structural dirs/slots are ensured by `Scaffold`; untagged files are read as inputs, never created as empty placeholders by `Scaffold`, and never written by `Generate`. |
| `steward:"seeded"` | Scaffold-then-hand-over | `file`, `executable`, `format`, `template`, `any-link`, `file-link`, `dir-link` | Created if missing during `Scaffold` and default `Generate`, then preserved untouched once present on disk. Overwritten only when `GenerateOptions.ResetSeeded` is explicitly set. Rejected on `dir`, `dir-slot`, `file-slot`, `link-slot`, and `junction`. |
| `steward:"auto-generated"` | Framework-managed | `format`, `template`, `any-link`, `file-link`, `dir-link` | Created if missing during `Scaffold` (preserving existing files); recomputed and saved on every `Generate` under `ConflictPolicy` (or overwritten when `Force` is set). Rejected on `dir`, slots, `junction`, and bare `file`/`executable`. |

### Recognition markers (`marker` qualifier)

Any Carrier role may carry the Sail `marker` qualifier — for example `conduit:"dir,marker"`, `conduit:"file,marker"`, `conduit:"format,marker"`, or `conduit:"any-link,marker"` — to mark physical recognition signals inspected by `Detect`. Junctions reject the `marker` qualifier.

## Composite Outcome Types

Every multi-pass recipe (`Scaffold`, `ScaffoldMember`, `Generate`, `Update`, `UpdateLink`) returns `(Outcome, error)`:

```go
type Outcome struct {
	Completion  layout.Completion // aggregate: Complete iff every phase completed cleanly
	Applied     bool              // true if a disk-mutating phase applied or may have applied effects
	FailedPhase Phase             // non-zero on failure
	Report      *layout.Report    // aggregate report across all executed phases
	Phases      []PhaseOutcome    // constituent phase outcomes in execution order
}

func (o Outcome) OK() bool
```

Each `PhaseOutcome` records `{Phase, Op, Completion, Report, Err}`. Any caller-supplied `Context.Reporter` also receives every entry in real time.

## Recipes

### `Detect`

```go
func Detect[L any](root string, opts DetectOptions) (DetectOutcome, error)
```

Checks whether `root` (or an enclosing ancestor directory under `DetectWalkUpward`) matches layout `L` by inspecting `marker`-qualified Carriers.

- **Zero validation:** `Detect` checks physical disk presence and filesystem entry kind (`Lstat` + parent path-safety) only. It never opens files, runs codecs, or invokes `Validate` — a malformed file at a valid marker kind still matches cleanly.
- **Policies (`DetectOptions`):**
  - `Search`: `DetectExact` (default) or `DetectWalkUpward`
  - `Match`: `DetectAny` (default) or `DetectAll`
  - `Context`: supplies `PathSafetyPolicy` (required; zero is invalid — start from `layout.DefaultContext()`) and optional `Scope` filter
  - `CeilingDirs`: optional exclusive outer boundary directories for `DetectWalkUpward` (stops cleanly before inspecting any ceiling directory). Non-existent ceilings are allowed for portable deny lists; existing ceilings are validated with `fsys.Inspect(..., KindDir, safety)` so symlink leaves and non-directories are unconditionally rejected and ancestors honor `Context.PathSafetyPolicy`. On platforms where temp paths contain symlinks (e.g. macOS `/tmp` or `/var`), canonicalize them with `filepath.EvalSymlinks(os.TempDir())`. Starting `root` equal to a ceiling or passing `CeilingDirs` with `DetectExact` returns an error.
  - `DiscoverAcrossFilesystem`: when `false` (default), `DetectWalkUpward` stops cleanly before crossing a filesystem/mount boundary (`st_dev` change on Unix, matching Git); set `true` to permit crossing mounts. Setting `true` with `DetectExact` returns an error.
- **Broken boundaries:** If any marker at a candidate directory has the wrong filesystem entry kind or cannot be inspected due to an OS/path-safety error, `Detect` returns `ErrBrokenBoundary` with `BrokenBoundary: true`, `Root` set to that candidate, and diagnostic `Signals` — halting `DetectWalkUpward` rather than silently escaping to an outer directory.
- Declaring zero markers on `L` returns a configuration error rather than a vacuous match.

### `Scaffold`

```go
func Scaffold[L any](target *L, opts ScaffoldOptions[L]) (Outcome, error)
```

Brings a composed layout to its complete normative baseline in one non-destructive, idempotent procedure:

1. **Admit** *(when `Admission != AdmitExisting`)*: validates `opts.Root` against `AdmitNewRootOnly` (`ErrRootExists`) or `AdmitEmptyRootOnly` (`ErrRootNotEmpty`). Non-default admission policies require an explicit `ScaffoldOptions.Root`.
2. **Load:** loads existing disk files as authoritative inputs (failing on malformed files; treating missing files as satisfied).
3. **Seed:** fills absent defaults on `seeded` and `auto-generated` nodes.
4. **Prepare:** invokes optional `opts.Prepare(*L)` against effective values.
5. **Render:** renders `seeded` and `auto-generated` templates/renderables.
6. **Validate:** runs topology validators and optional `opts.Validate(*L)` before any disk write.
7. **Ensure:** creates missing directories/slot roots, missing `seeded` nodes, and missing `auto-generated` nodes without overwriting any existing file on disk.

`ScaffoldOptions.Context` is the default policy context for every phase; entries in `ScaffoldOptions.Contexts` replace that phase's context whole (fields are not merged).

### `ScaffoldMember`, `ScaffoldFileMember`, and `ScaffoldLinkMember`

```go
func ScaffoldMember[T any](slot *layout.Slot[T], name string, opts MemberOptions[T]) (*T, Outcome, error)
func ScaffoldFileMember[T any](slot *layout.FileSlot[T], name string, opts MemberOptions[T]) (*T, Outcome, error)
func ScaffoldLinkMember[T layout.LinkSlotItem](slot *layout.LinkSlot[T], name string, opts MemberOptions[T]) (*T, Outcome, error)
```

Admits a brand-new named member into a composed slot, runs the preparation/validation/materialization pipeline on a fresh candidate without mutating the slot cache on pre-apply failure, and inserts the bound `*T` into the slot on success.

- **Member naming rules:** `name` must identify a single direct child — empty strings, `.`, `..`, absolute paths, and names containing `/` or `\` are rejected.
- **Collision protection:** fails with `ErrMemberExists` if `name` is already cached in the slot or already exists on disk.
- **Parent policy (`MemberOptions.Parent`):** `ParentRequireExisting` (default, fails with `ErrParentMissing` when the slot root is absent) or `ParentEnsureMissing` (creates the slot root directory during `Ensure` after candidate validation succeeds).

### `Generate`

```go
func Generate[L any](target *L, opts GenerateOptions[L]) (Outcome, error)
```

Recomputes and persists generatable leaf nodes without scaffolding unrelated directories across the topology:

- **Default:** loads authoritative inputs (untagged + existing `seeded`; skips decoding existing `auto-generated` files so corrupted generated outputs can be cleanly regenerated), seeds missing defaults, runs optional `Prepare`, renders, validates, ensures missing `seeded` nodes (preserving existing ones), and saves `auto-generated` nodes under `ConflictPolicy`.
- **`ResetSeeded: true`:** clears, re-seeds/re-renders, and overwrites existing saveable `seeded` nodes in addition to `auto-generated` nodes (and ensures missing bare seeded files). Untagged user-managed files are still never written.
- **`Force: true`:** overrides the Save phase with `policy.ConflictPreferMemoryState` and `policy.SaveExistingOverwrite` (overriding both baseline conflicts and unbaselined existing outputs).
- **Fresh structs without a baseline:** with `layout.DefaultContext()` (`SaveExistingRequireBaseline` + `ConflictFail`), existing divergent `auto-generated` files on disk are rejected as unverifiable unless the caller establishes a baseline, sets `policy.SaveExistingOverwrite`, or passes `Force: true`.
- **`DryRun: true`:** runs `Load`, `Seed`, `Prepare`, `Render`, and `Validate` in memory without performing any `Ensure` or `Save` disk writes.

`Generate` composes orthogonally with `Context.Scope` (use `GenerateContexts.Load` if inputs live outside the generated scope).

### `Update` and `UpdateLink`

```go
type Editable[T any] interface {
	Load(layout.Context) (layout.ResultCode, error)
	Save(layout.Context) (layout.ResultCode, error)
	Get() (T, bool)
	Set(T)
	Path() string
}

type LinkEditable interface {
	Load(layout.Context) (layout.ResultCode, error)
	Save(layout.Context) (layout.ResultCode, error)
	Target() (string, bool)
	SetTarget(string)
	Path() string
}

func Update[T any](node Editable[T], edit func(*T) error, opts UpdateOptions[T]) (Outcome, error)
func UpdateLink(node LinkEditable, edit func(*string) error, opts UpdateOptions[string]) (Outcome, error)
```

Performs a safe **single-node** read-modify-write on one caller-selected typed file (`*formats.JSONFile[T]`, `*formats.YAMLFile[T]`, `*formats.TOMLFile[T]`, `*formats.EnvFile`, `*layout.Format[T, C]`, or a custom wrapper) or symlink (`*layout.Link`, `*layout.FileLink`, `*layout.DirLink`, or a custom wrapper):

1. **Load:** loads the existing entry (`policy.LoadStaleFail` by default so missing files fail rather than inventing new ones; honors `ConflictPolicy`).
2. **Edit:** calls `edit(&candidate)` on an isolated codec-cloned copy when `node` exposes `Codec() layout.Codec[T]`, so failed edits never corrupt the live cache.
3. **Validate:** checks codec marshaling, optional `opts.Validate(candidate)`, and any `layout.Validator` on `node` (including typed `FileLink`/`DirLink` target validation) before writing to disk (restoring the prior cached value and `MemoryState` if `node.Validate` fails).
4. **Save:** establishes the loaded observation as a protective baseline right before saving when the node had no prior baseline (without rebasing any existing baseline), then persists the validated value under `ConflictPolicy` and `SaveExistingPolicy`.

`Update` operates strictly on one node; compose `Update` followed by `Generate` explicitly when auto-generated dependents should refresh afterward.

## Sentinel Errors

- `ErrBrokenBoundary`: returned by `Detect` on wrong-kind or inaccessible markers
- `ErrRootExists`: returned by `Scaffold` under `AdmitNewRootOnly`
- `ErrRootNotEmpty`: returned by `Scaffold` under `AdmitEmptyRootOnly`
- `ErrMemberExists`: returned by `Scaffold*Member` on cache or disk collisions
- `ErrParentMissing`: returned by `Scaffold*Member` under `ParentRequireExisting`
