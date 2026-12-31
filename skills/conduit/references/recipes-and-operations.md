# Recipes, Deep Operations, and Scopes

Reference for choosing and configuring Conduit workflows.

## 1. Composite Procedures (`package recipe`)

All multi-pass recipes return `(recipe.Outcome, error)` where `Outcome` holds `Completion`, `Applied`, `FailedPhase`, aggregate `Report`, and per-phase `Phases []PhaseOutcome`. Check `err == nil && out.OK()`.

Every recipe option struct accepts a base `Context layout.Context` plus optional per-phase overrides (`Contexts`) that replace that phase's context whole (fields are not merged).

### `recipe.Detect[L](root string, opts DetectOptions) (DetectOutcome, error)`
- Inspects `conduit:"...,marker"` fields strictly for physical presence and entry kind (`Lstat` + `PathSafetyPolicy`). **Zero file opens, zero decoding, zero `Validator` calls.**
- Requires explicit `opts.Context.PathSafetyPolicy` (start from `layout.DefaultContext()`).
- `Search`: `DetectExact` (default) or `DetectWalkUpward`.
- `Match`: `DetectAny` (default) or `DetectAll`.
- `CeilingDirs`: exclusive outer stop directories for `DetectWalkUpward` (non-existent allowed; existing validated as real non-symlink dirs; error if combined with `DetectExact` or if `root == ceiling`).
- `DiscoverAcrossFilesystem`: defaults to `false` (stops before Unix `st_dev` mount boundaries, matching Git; error if `true` with `DetectExact`).
- Wrong-kind or inaccessible marker returns `recipe.ErrBrokenBoundary` (`out.BrokenBoundary == true`, `out.Root` = broken candidate), halting upward walk. Declaring zero markers on `L` returns a config error.

### `recipe.Scaffold[L](target *L, opts ScaffoldOptions[L]) (Outcome, error)`
Non-destructive, idempotent baseline setup in 7 phases:
1. **Admit** (`Admission`: `AdmitExisting` default, `AdmitNewRootOnly` -> `ErrRootExists`, `AdmitEmptyRootOnly` -> `ErrRootNotEmpty`; non-default requires explicit `opts.Root`).
2. **Load** existing files as authoritative inputs (missing files are satisfied; malformed files fail).
3. **Seed** absent defaults on `seeded` and `auto-generated` nodes.
4. **Prepare** optional `opts.Prepare(*L)`.
5. **Render** `seeded` and `auto-generated` templates/renderables.
6. **Validate** topology validators + optional `opts.Validate(*L)` before any disk write.
7. **Ensure** missing dirs, slot roots, `seeded`, and `auto-generated` nodes without overwriting existing files. Untagged user-managed files are never created.

### `recipe.ScaffoldMember` / `ScaffoldFileMember` / `ScaffoldLinkMember`
```go
member, out, err := recipe.ScaffoldMember(&ws.Services, name, recipe.MemberOptions[Service]{
	Parent:   recipe.ParentRequireExisting, // or recipe.ParentEnsureMissing
	Scaffold: recipe.ScaffoldOptions[Service]{Context: ctx, Prepare: ...},
})
```
- Composes and validates a fresh candidate before touching disk or mutating slot cache (zero ghost members on failure).
- Rejects collisions in cache or on disk with `recipe.ErrMemberExists`; missing slot root fails with `recipe.ErrParentMissing` under `ParentRequireExisting`.

### `recipe.Generate[L](target *L, opts GenerateOptions[L]) (Outcome, error)`
Recomputes and persists generatable leaf nodes without scaffolding unrelated directories:
- **Default**: loads untagged + existing `seeded` inputs (skips decoding existing `auto-generated` so corrupted outputs regenerate cleanly) -> `Seed` -> `Prepare` -> `Render` -> `Validate` -> `Ensure` missing `seeded` -> `Save` `auto-generated`.
- `ResetSeeded: true`: clears, re-seeds/re-renders, and overwrites saveable `seeded` nodes too (untagged user files are still never written).
- `Force: true`: sets `ConflictPreferMemoryState` + `SaveExistingOverwrite` on Save (use in fresh CLI invocations overwriting unbaselined `auto-generated` files).
- `DryRun: true`: runs Load -> Seed -> Prepare -> Render -> Validate in memory without disk writes.
- Composes with `Context.Scope` (use `Contexts.Load` if inputs sit outside the generated scope).

### `recipe.Update[T]` and `recipe.UpdateLink`
```go
out, err := recipe.Update(&ws.Config, func(cfg *AppConfig) error {
	cfg.Port = 9000
	return nil
}, recipe.UpdateOptions[AppConfig]{
	Context:  ctx,
	Validate: func(cfg AppConfig) error { ... },
})
```
- Safe single-node RMW: `Load` (forces `LoadStaleFail` by default unless `Contexts.Load` overrides it) -> `edit(&candidate)` on a codec-cloned copy -> `Validate` (marshal + `opts.Validate` + `node.Validate`, restoring exact prior cache/`MemoryState` on failure) -> `Save`.
- If the node entered with `Baseline == DiskUnknown`, `Update` establishes `PhaseLoad`'s observation as the protective `Baseline` right before `PhaseSave` (guarding against concurrent edits without rebasing existing baselines).
- Compose `recipe.Update` + `recipe.Generate` explicitly when derived files depend on the edited node.

## 2. Deep Operations (`package conduit`)

All 12 deep operations take `(target any, ctx layout.Context)` and return `(layout.Completion, error)`. They are sequential, fail-fast, non-transactional, and respect `ctx.Scope` and `ctx.Reporter`:

| Operation | Touches Disk? | Adopts Slot Members? | Advances Save Baseline? | Purpose |
|---|---|---|---|---|
| `Ensure` | Create-only | No | Newly created stateful only (after `DiskPresent` post-observe) | Seed missing leaves & materialize missing entries without replacing existing ones |
| `Status` | Read metadata/hash | No | Never | Refresh `Observation` on existing cached topology |
| `Refresh` | Read dir + optional content | **Yes** (`RefreshStaleMark`/`Prune`) | Never | Reconcile dynamic slot membership; optionally load content (`RefreshContentOn`) |
| `Load` | Read | No | Never | Preflight stale/unaccounted entries, then load content into cached handlers |
| `Save` | Write | No | Yes (on convergence or post-write `DiskPresent`) | Persist cached stateful intent guarded by `SaveExistingPolicy` + `ConflictPolicy` |
| `AcceptBaseline` | Read metadata/hash | No | **Yes** (without writing/syncing) | Establish current disk observation as protective baseline |
| `Validate` | Read metadata/stat | No | Never | Run `layout.Validator` across topology under `ctx.PathSafetyPolicy` |
| `Render` | No | No | Never | Render `Renderable` / `Templatable` into in-memory caches |
| `Seed` | No | No | Never | Run `Seeder` / `DefaultProvider[T]` on empty caches |
| `Clear` | No | No | Never | Drop cached content (and template context) while keeping membership & baselines |
| `Empty` | No | Removes cached members | Never | Clear slot membership in memory without deleting disk entries |
| `Reset` | No | No | Never | Complete `Clear` pass followed by complete `Seed` pass |

## 3. Scope Selector Algebra (`package scope`)

Attach `scope:"tag1,tag2"` to declarations (non-hereditary), then set `ctx.Scope`:

- Zero `scope.Selector{}`: unfiltered (matches everything).
- `scope.Has("a", "b")`: node has **all** listed tags.
- `scope.Any()`: wildcard (`*`), e.g. `scope.Has("out").Child(scope.Any())`.
- `scope.Or(s1, s2...)`, `scope.And(s1, s2...)`, `scope.Not(s)`: boolean combinators (require non-zero valid children).
- `parent.Descendant(target)`: matches `target` when any enclosing `Junction`/`Slot` ancestor matches `parent`.
- `parent.Child(target)`: matches `target` when the immediate enclosing `Junction`/`Slot` parent matches `parent`.
- Unselected nodes are wholesale skipped (no hooks, no `Reporter` entries, no `Completion` impact), while traversal still descends through unselected `Junction`s and `Slot`s to reach selected descendants.
