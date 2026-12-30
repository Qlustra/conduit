# Policy API

This page documents the exported `github.com/qlustra/conduit/policy` package.

All policies are pure value contracts with zero dependencies on handlers, topology, or traversal. Zero values are unspecified and rejected across every policy type; `layout.DefaultContext()`, `layout.DefaultCopyOptions()`, and `layout.DefaultRunOptions()` supply explicitly selected defaults.

## Filesystem & Write Policies

### `PathSafety`

```go
type PathSafety uint8
```

Controls how filesystem operations treat symlinks encountered while resolving parent path segments.

- `RejectSymlinkParents`: reject existing symlink parents during path resolution
- `FollowSymlinks`: preserve path-following behavior through symlink parents
- `Validate() error`: rejects unspecified and unknown selections

### `Write`

```go
type Write uint8
```

Controls how file and symlink writes replace destination entries.

- `WriteDirect`: write or replace the destination path directly
- `WriteAtomicReplace`: stage a temporary file or symlink, then atomically replace the destination when the filesystem supports it
- `Validate() error`: rejects unspecified and unknown selections

### `TempPlacement`

```go
type TempPlacement uint8
```

Controls where atomic writes stage their temporary file.

- `TempSystem`: create temporary files in the system temp directory (avoids watcher noise near destination paths; fails with corrective actions rather than silently falling back when cross-device atomic rename is unsupported)
- `TempDir`: create temporary files in `layout.Context.TempDir`
- `TempAdjacent`: create temporary files next to the destination file
- `Validate() error`: rejects unspecified and unknown selections

### `Open`

```go
type Open uint8
```

Controls creation flags added by `layout.File` open helpers.

- `OpenExisting`: add no creation flags
- `OpenOrCreate`: add `os.O_CREATE`
- `OpenOrCreateExclusive`: add `os.O_CREATE | os.O_EXCL`
- `Validate() error`: rejects unspecified and unknown selections
- `Flags() (int, error)`: converts the selection to `os.OpenFile` creation flags

### `CopyOverwrite`

```go
type CopyOverwrite uint8
```

Controls what copy operations do when the destination exists.

- `CopyOverwriteFail`: return an error when the destination already exists
- `CopyOverwriteReplace`: remove the existing destination before copying
- `Validate() error`: rejects unspecified and unknown selections

### `CopySymlink`

```go
type CopySymlink uint8
```

Controls how copy operations handle symlinks encountered in the source tree.

- `CopySymlinkPreserve`: recreate symlinks using the raw source target string
- `CopySymlinkFollow`: copy the payload reached through the symlink
- `CopySymlinkReject`: fail when a symlink is encountered
- `Validate() error`: rejects unspecified and unknown selections

## Operation Policies

### `Ensure`

```go
type Ensure uint8
```

Bitmask controlling which handler kinds `Ensure` may materialize. Zero is unspecified; use `EnsureNone` for an explicit no-op pass.

- Bits: `EnsureDirs`, `EnsureFiles`, `EnsureExecs`, `EnsureStateful`
- Presets: `EnsureAll`, `EnsureScaffold`, `EnsureNone`
- Methods: `Allow(bits Ensure) Ensure`, `Deny(bits Ensure) Ensure`, `Has(bits Ensure) bool`, `Validate() error`

### `Observation`

```go
type Observation uint8
```

Bitmask selecting evidence criteria for observation acquisition and baseline comparison. Zero and unknown bits are invalid.

- Bits: `ObserveChecksum`, `ObserveSize`, `ObserveModTime`, `ObservePermissions`
- Preset: `ObserveAll`
- Method: `Validate() error`

### `Conflict`

```go
type Conflict uint8
```

Selects how `Load`, `Refresh`, and `Save` resolve divergent disk/memory state.

- `ConflictFail`
- `ConflictPreferDiskState`
- `ConflictPreferMemoryState`
- Method: `Validate() error`

### `LoadStale`

```go
type LoadStale uint8
```

Selects how `Load` treats stale (missing on disk) sources.

- `LoadStaleFail`
- `LoadStaleIgnore`
- `LoadStaleClear`
- Method: `Validate() error`

### `LoadUnaccounted`

```go
type LoadUnaccounted uint8
```

Selects how deep `Load` treats unaccounted disk members under cached collections.

- `LoadUnaccountedIgnore`
- `LoadUnaccountedFail`
- Method: `Validate() error`

### `SaveExisting`

```go
type SaveExisting uint8
```

Selects how `Save` treats existing entries on disk.

- `SaveExistingPreserve`: never overwrite an existing entry
- `SaveExistingRequireBaseline`: overwrite an existing entry only when an accepted baseline aligns (unbaselined existing entries route through `ConflictPolicy` as `Unverifiable`)
- `SaveExistingOverwrite`: allow overwriting an existing entry even without an established baseline (`ConflictPolicy` still guards against drift when a baseline is present)
- Method: `Validate() error`

### `RefreshStale`

```go
type RefreshStale uint8
```

Selects how `Refresh` treats stale cached dynamic members.

- `RefreshStaleMark`
- `RefreshStalePrune`
- Method: `Validate() error`

### `RefreshContent`

```go
type RefreshContent uint8
```

Selects whether `Refresh` loads content after reconciling membership.

- `RefreshContentOff`
- `RefreshContentOn`
- Method: `Validate() error`
