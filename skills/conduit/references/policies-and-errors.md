# Policies, Defaults, Errors, and Security Boundaries

Reference for `package policy`, `layout.Context` validation, sentinel errors, and trust boundaries.

## 1. Fresh Default Profiles

All 14 policy types in `package policy` reject zero (`0`). Always start from these functions (they return fresh value copies):

### `layout.DefaultContext()`
| Field | Default Value | Notes |
|---|---|---|
| `ObservationPolicy` | `policy.ObserveAll` | Bitmask: `ObserveChecksum \| ObserveSize \| ObserveModTime \| ObservePermissions` |
| `ConflictPolicy` | `policy.ConflictFail` | Others: `ConflictPreferDiskState`, `ConflictPreferMemoryState` |
| `RefreshStalePolicy` | `policy.RefreshStaleMark` | Other: `RefreshStalePrune` (evicts cache only, never deletes disk) |
| `RefreshContentPolicy` | `policy.RefreshContentOff` | Other: `RefreshContentOn` |
| `LoadStalePolicy` | `policy.LoadStaleIgnore` | Others: `LoadStaleFail`, `LoadStaleClear` (**required for `LoadOrInit`**) |
| `LoadUnaccountedPolicy` | `policy.LoadUnaccountedIgnore` | Other: `LoadUnaccountedFail` |
| `SaveExistingPolicy` | `policy.SaveExistingRequireBaseline` | Others: `SaveExistingPreserve`, `SaveExistingOverwrite` |
| `EnsurePolicy` | `policy.EnsureAll` | Bitmask: `EnsureDirs`, `EnsureFiles`, `EnsureExecs`, `EnsureStateful`; presets `EnsureAll`, `EnsureScaffold`, `EnsureNone` |
| `PathSafetyPolicy` | `policy.RejectSymlinkParents` | Other: `FollowSymlinks` |
| `WritePolicy` | `policy.WriteDirect` | Other: `WriteAtomicReplace` (private `0700` staging dir; applies to files and `Link.Save`) |
| `TempFilePlacement` | `policy.TempSystem` | Others: `TempDir` (uses `ctx.TempDir`), `TempAdjacent` |
| `DirMode` / `FileMode` / `ExecMode` | `0o755` / `0o644` / `0o755` | Creation modes; existing files/dirs are not re-chmodded (`Exec.Ensure` adds bounded execute bits only) |

### `layout.DefaultCopyOptions()`
- `Overwrite`: `policy.CopyOverwriteFail` (other: `CopyOverwriteReplace`)
- `Symlinks`: `policy.CopySymlinkPreserve` (others: `CopySymlinkFollow`, `CopySymlinkReject`)
- `PathSafetyPolicy`: `policy.RejectSymlinkParents`
- `PreserveMode`: `true`

### `layout.DefaultRunOptions()`
- `PathSafetyPolicy`: `policy.RejectSymlinkParents` (required; zero rejected)

### `policy.Open` (for `File.Open*` helpers)
- `OpenExisting`, `OpenOrCreate`, `OpenOrCreateExclusive` (zero rejected).

## 2. `Context.ValidateFor(op)` Matrix

Relevant policies and `ctx.Scope` are validated upfront before any disk I/O (unrelated zero policies are ignored):

| Operation | Validated Policies |
|---|---|
| `OpStatus`, `OpAcceptBaseline` | `ObservationPolicy`, `PathSafetyPolicy` |
| `OpValidate` | `PathSafetyPolicy` |
| `OpEnsure` | `EnsurePolicy` (if `EnsureNone`, returns immediately); non-none checks `PathSafetyPolicy`; `EnsureFiles\|EnsureExecs\|EnsureStateful` checks `WritePolicy` + atomic staging; `EnsureStateful` checks `ObservationPolicy` |
| `OpSave` | `ObservationPolicy`, `PathSafetyPolicy`, `SaveExistingPolicy`, `ConflictPolicy`, `WritePolicy` + atomic staging |
| `OpLoad` | `ObservationPolicy`, `PathSafetyPolicy`, `LoadStalePolicy`, `LoadUnaccountedPolicy`, `ConflictPolicy` |
| `OpRefresh` | `ObservationPolicy`, `PathSafetyPolicy`, `RefreshStalePolicy`, `RefreshContentPolicy` (+ `ConflictPolicy` if `RefreshContentOn`; ignores `Load*` policies) |
| `OpRender`, `OpSeed`, `OpClear`, `OpEmpty`, `OpReset` | `Scope` only |

## 3. Key Sentinel Errors (`errors.Is`)

### `package layout`
- `ErrEnsureNoTarget` — missing `Link` has no cached target during `Ensure`.
- `ErrLoadPreflight` — wraps `ErrLoadStale` or `ErrLoadUnaccounted` when deep `Load` fails before mutating caches.
- `ErrLoadStale` — missing source under `LoadStaleFail`.
- `ErrLoadConflict` — dirty cached content diverges from disk under `ConflictFail`.
- `ErrLoadUnaccounted` — unaccounted disk member under `LoadUnaccountedFail`.
- `ErrSaveConflict` — disk diverged from protective `Baseline` under `ConflictFail`.
- `ErrSaveUnverifiable` — baseline lacks required evidence (including `DiskUnknown` under `SaveExistingRequireBaseline`) under `ConflictFail`.
- `ErrSaveNoTarget` — `Link.Save` called without a cached target.

### `package recipe`
- `ErrBrokenBoundary` — `Detect` encountered a wrong-kind or unreadable marker (halts `DetectWalkUpward`).
- `ErrRootExists` — `Scaffold` under `AdmitNewRootOnly`.
- `ErrRootNotEmpty` — `Scaffold` under `AdmitEmptyRootOnly`.
- `ErrMemberExists` — `Scaffold*Member` collision in slot cache or on disk.
- `ErrParentMissing` — `Scaffold*Member` missing slot root under `ParentRequireExisting`.

## 4. Security & Caller Trust Boundaries

What Conduit guarantees automatically:
- Rejects symlink leaves and special files (FIFOs, sockets, devices) on `File`, `Dir`, `Exec`, and copy operations (`Lstat` + open + `os.SameFile` on reads).
- Rejects symlink parents under `policy.RejectSymlinkParents` across every `layout` filesystem method.
- Rejects empty paths (`""` never becomes `"."`).
- Normalizes relative `Exec` paths without separators or starting with `-` using `./`.
- Uses private `0700` staging directories under `WriteAtomicReplace` and refuses silent `EXDEV` fallback.

What callers remain responsible for:
- **No cross-file transactions / no hostile-local-attacker `openat2` TOCTOU immunity**: atomicity is per-file/per-symlink; `Observation`/`Baseline` are value snapshots, not OS locks.
- **`TextTemplate[C]`**: treat template strings as trusted developer-authored assets (Go `text/template` can call exported methods on `C` and performs no output escaping).
- **`Link` targets**: dangling and external targets are valid by design; validate resolved target containment if link targets come from untrusted input.
- **`EnvFile` permissions & `Exec` env**: set `ctx.FileMode = 0o600` for secret `.env` files; avoid passing untrusted `.env` files via `EnvKeepFile` into `Exec` `RunOptions.Env` (prefer `EnvBaselineOnly` or key allowlists).
