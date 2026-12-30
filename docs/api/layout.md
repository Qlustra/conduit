# Layout API

This page documents the exported `github.com/qlustra/conduit/layout` package.

## Local observation

File, Dir, Link and the three slot types provide `Observe(Context)` and `Observation()` for fresh acquisition and the
last published value snapshot respectively. Slot observation belongs to the actual directory root; `Root()` returns a copy.
Facts in a snapshot can require separate filesystem calls and need not describe one atomic state.
Snapshots are last-known evidence, not filesystem locks: other handles, processes, and legacy value-receiver IO can change
disk without updating them. Observations are last-established evidence, not live truth; failed acquisition retains earlier
evidence. Save publishes successful pre-decision and post-write observations, but a failed effect or post-write acquisition
does not erase earlier evidence or advance the baseline. Its result reports the outcome separately. Direct Format.Write
does not acquire evidence and retains the record on success or failure. Rebinding discards evidence, and copies, including
narrowed link views, remain independent.

`Observation` exposes presence, coverage, size, modification time, permission bits and checksum as value facts.
Consult coverage before using a fact. `CompareObservations` evaluates selected criteria as `Aligned`, `Diverged`, or
`Unverifiable`; directory checksum is not applicable, and directory size is metadata, not membership evidence. Link checksums
and sizes describe raw target bytes, while timestamps and permissions come from the link entry, not its referent.
Observation checks the requested kind and configured parent path policy; concurrent filesystem changes remain possible.
Format and Link expose `Baseline` and `AcceptBaseline` independently of current observations and memory state.
These are local bookkeeping capabilities; the separate deep Status and guarded Save operations traverse a topology.

## Types

### `Dir`

```go
type Dir struct{}
```

Description:

- directory handle with optional last-observed evidence

Methods:

- `Path() string`: returns the bound path
- `Base() string`: returns the final path element
- `Stem() string`: returns the final path element without its final extension
- `ParentPath() string`: returns `filepath.Dir(Path())`
- `ParentDir() Dir`: returns the parent directory handle
- `RelTo(base Pather) (string, error)`: returns the path relative to another node with a `Path()`
- `JoinRelTo(base Pather, parts ...string) (string, error)`: joins path parts onto the relative path from another node
- `RelToPath(base string) (string, error)`: returns the receiver path relative to a raw base path
- `JoinRelToPath(base string, parts ...string) (string, error)`: joins path parts onto the receiver path relative to a raw base path
- `RelPathTo(target string) (string, error)`: returns a target path relative to the receiver path
- `JoinRelPathTo(target string, parts ...string) (string, error)`: joins path parts onto a target path relative to the receiver path
- `DeclaredPath() (string, bool)`: returns the node's own declared layout fragment
- `JoinDeclaredPath(parts ...string) (string, bool)`: joins path parts onto the declared layout fragment
- `ComposedBaseDir() (Dir, bool)`: returns the compose base directory when the handle belongs to a composed tree
- `ComposedRelativePath() (string, bool)`: returns the path relative to the compose base directory
- `JoinComposedPath(parts ...string) (string, bool)`: joins path parts onto the composed-relative path
- `ComposePath(path string)`: binds the handle to a concrete path and resets composition metadata
- `Exists(ctx Context) (bool, error)`: reports whether an entry currently exists at the path under `ctx.PathSafetyPolicy`
- `Stat(ctx Context) (os.FileInfo, error)`: inspects the directory entry under `ctx.PathSafetyPolicy` (rejects symlink leaves and non-directories)
- `Chown(uid, gid int, ctx Context) error`: applies `os.Chown` to the directory path
- `Chmod(mode os.FileMode, ctx Context) error`: applies `os.Chmod` to the directory path
- `Chtimes(atime, mtime time.Time, ctx Context) error`: applies `os.Chtimes` to the directory path
- `Open(ctx Context) (*os.File, error)`: opens the directory path
- `OpenRoot(ctx Context) (*os.Root, error)`: opens the directory as an `os.Root`
- `Join(parts ...string) string`: joins descendant path segments onto the directory path
- `List(ctx Context) ([]os.DirEntry, error)`: returns the directory's direct children using `os.ReadDir` under `ctx.PathSafetyPolicy`
- `FileList(ctx Context) ([]File, error)`: returns the directory's direct regular files under `ctx.PathSafetyPolicy`
- `DirList(ctx Context) ([]Dir, error)`: returns the directory's direct subdirectories under `ctx.PathSafetyPolicy`
- `ChangeTo(ctx Context) error`: changes the process working directory to this path under `ctx.PathSafetyPolicy`
- `Dir(name string) Dir`: returns a child directory handle
- `File(name string) File`: returns a child file handle
- `CopyToPath(path string, opts CopyOptions) error`: copies the directory tree onto an exact destination path
- `CopyToDir(dst Dir, opts CopyOptions) error`: same exact-path directory copy using `dst.Path()`
- `CopyIntoDir(parent Dir, opts CopyOptions) error`: copies the directory tree under `parent` using the source basename
- `Validate(opts ValidateOptions) error`: validates that the path is either missing or a directory and that validation policy accepts the path shape
- `Empty(ctx Context) error`: removes all children while preserving the directory itself
- `DeleteIfExists(ctx Context) error`: removes the directory tree when it exists
- `Ensure(ctx Context) error`: creates the directory tree using `ctx.DirMode`

Notable behavior:

- `DeleteIfExists` uses recursive removal
- `Empty` rejects symlink roots and removes symlink children as entries without following them
- mutating `Dir` operations reject symlink leaves; `Link` is the type that manages symlink entries intentionally
- mutating `Dir` operations also reject symlink parents by default; set `Context.PathSafetyPolicy` to `policy.FollowSymlinks` to opt in to path-following behavior
- `Exists` only checks current filesystem state; it does not validate that the path is a directory
- `List` returns entries sorted by filename, matching `os.ReadDir`
- `ParentDir` preserves compose-base metadata when the receiver belongs to a composed tree
- `RelToPath` and `RelPathTo` differ only by direction: `RelToPath` makes the receiver relative to a base, while `RelPathTo` makes a target relative to the receiver
- the declared-path helpers return `ok == false` when the handle has no declaration-site binding
- for a root field declared with `path:"."`, `DeclaredPath()` returns `.`
- the composed-path helpers return `ok == false` when the handle was not attached through `ComposeLayout`
- for the compose base directory itself, `ComposedRelativePath()` returns `.`

### `File`

```go
type File struct{}
```

Description:

- regular file handle with optional last-observed evidence

Methods:

- `Path() string`: returns the bound path
- `Base() string`: returns the final path element
- `Ext() string`: returns the final extension including the leading dot
- `Stem() string`: returns the final path element without its final extension
- `ParentPath() string`: returns `filepath.Dir(Path())`
- `ParentDir() Dir`: returns the parent directory handle
- `RelTo(base Pather) (string, error)`: returns the path relative to another node with a `Path()`
- `JoinRelTo(base Pather, parts ...string) (string, error)`: joins path parts onto the relative path from another node
- `RelToPath(base string) (string, error)`: returns the receiver path relative to a raw base path
- `JoinRelToPath(base string, parts ...string) (string, error)`: joins path parts onto the receiver path relative to a raw base path
- `RelPathTo(target string) (string, error)`: returns a target path relative to the receiver path
- `JoinRelPathTo(target string, parts ...string) (string, error)`: joins path parts onto a target path relative to the receiver path
- `DeclaredPath() (string, bool)`: returns the node's own declared layout fragment
- `JoinDeclaredPath(parts ...string) (string, bool)`: joins path parts onto the declared layout fragment
- `ComposedBaseDir() (Dir, bool)`: returns the compose base directory when the handle belongs to a composed tree
- `ComposedRelativePath() (string, bool)`: returns the path relative to the compose base directory
- `JoinComposedPath(parts ...string) (string, bool)`: joins path parts onto the composed-relative path
- `ComposePath(path string)`: binds the handle to a concrete path and resets composition metadata
- `Exists(ctx Context) (bool, error)`: reports whether an entry currently exists at the path under `ctx.PathSafetyPolicy`
- `Stat(ctx Context) (os.FileInfo, error)`: inspects the regular file entry under `ctx.PathSafetyPolicy` (rejects symlink leaves and non-regular files)
- `Chown(uid, gid int, ctx Context) error`: applies `os.Chown` to the file path
- `Chmod(mode os.FileMode, ctx Context) error`: applies `os.Chmod` to the file path
- `Chtimes(atime, mtime time.Time, ctx Context) error`: applies `os.Chtimes` to the file path
- `IsExecutable(ctx Context) (bool, error)`: reports whether the current target is an executable regular file under `ctx.PathSafetyPolicy`
- `Truncate(size int64, ctx Context) error`: resizes the file using `os.Truncate`
- `OpenRead(ctx Context, op policy.Open) (*os.File, error)`: opens the file read-only
- `OpenWrite(ctx Context, op policy.Open) (*os.File, error)`: opens the file write-only without truncating or appending
- `OpenRewrite(ctx Context, op policy.Open) (*os.File, error)`: opens the file write-only and truncates it
- `OpenReadWrite(ctx Context, op policy.Open) (*os.File, error)`: opens the file for reading and writing without truncating or appending
- `OpenReadRewrite(ctx Context, op policy.Open) (*os.File, error)`: opens the file for reading and writing and truncates it
- `OpenAppend(ctx Context, op policy.Open) (*os.File, error)`: opens the file write-only in append mode
- `OpenReadAppend(ctx Context, op policy.Open) (*os.File, error)`: opens the file read-write in append mode
- `OpenRewriteAppend(ctx Context, op policy.Open) (*os.File, error)`: opens the file write-only, truncates it, and appends writes
- `OpenReadRewriteAppend(ctx Context, op policy.Open) (*os.File, error)`: opens the file read-write, truncates it, and appends writes
- `OpenFile(ctx Context, flag int, perm os.FileMode) (*os.File, error)`: opens the file with explicit `os.OpenFile` flags and mode
- `AppendReader(src io.Reader, ctx Context) error`: creates parent directories if needed and appends bytes read from a reader
- `AppendBytes(data []byte, ctx Context) error`: creates parent directories if needed and appends raw bytes
- `AppendString(content string, ctx Context) error`: creates parent directories if needed and appends string content
- `AppendFile(src File, ctx Context) error`: creates parent directories if needed and appends another file's payload
- `AppendFiles(ctx Context, srcs ...File) error`: appends multiple file payloads in order
- `ConcatReaders(ctx Context, opts ConcatOptions, srcs ...io.Reader) error`: concatenates readers in memory, then rewrites the file
- `ConcatBytes(ctx Context, opts ConcatOptions, srcs ...[]byte) error`: concatenates byte slices in memory, then rewrites the file
- `ConcatStrings(ctx Context, opts ConcatOptions, srcs ...string) error`: concatenates strings in memory, then rewrites the file
- `ConcatFiles(ctx Context, opts ConcatOptions, srcs ...File) error`: reads source files, concatenates them in memory, then rewrites the file
- `Inspect(ctx Context, inspect InspectFunc) error`: opens the file read-only and passes streamed content to caller-defined inspection logic
- `Match(ctx Context, match MatchFunc) (bool, error)`: opens the file read-only and passes streamed content to caller-defined boolean matching logic
- `MatchIfExists(ctx Context, match MatchFunc) (bool, error)`: matches when the file exists and returns `false, nil` when it is missing
- `InspectTokens(ctx Context, opts TokenOptions, inspect InspectTokenFunc) error`: opens the file read-only, tokenizes content, and passes tokens to caller-defined inspection logic
- `MatchTokens(ctx Context, opts TokenOptions, match MatchTokenFunc) (bool, error)`: opens the file read-only, tokenizes content, and passes tokens to caller-defined matching logic
- `MatchTokensIfExists(ctx Context, opts TokenOptions, match MatchTokenFunc) (bool, error)`: matches tokenized content when the file exists and returns `false, nil` when it is missing
- `InspectLines(ctx Context, inspect InspectTokenFunc) error`: opens the file read-only and passes lines to caller-defined inspection logic
- `MatchLines(ctx Context, match MatchTokenFunc) (bool, error)`: opens the file read-only and passes lines to caller-defined matching logic
- `MatchLinesIfExists(ctx Context, match MatchTokenFunc) (bool, error)`: matches line-oriented content when the file exists and returns `false, nil` when it is missing
- `TransformReader(ctx Context, src io.Reader, transform TransformFunc) error`: transforms a reader in memory, then rewrites the file
- `TransformBytes(ctx Context, data []byte, transform TransformFunc) error`: transforms bytes in memory, then rewrites the file
- `TransformString(ctx Context, data string, transform TransformFunc) error`: transforms a string in memory, then rewrites the file
- `TransformFile(ctx Context, src File, transform TransformFunc) error`: reads a source file, transforms it in memory, then rewrites the file
- `Transform(ctx Context, transform TransformFunc) error`: transforms the file's current content in memory, then rewrites the same file
- `Hash(ctx Context, h hash.Hash) ([]byte, error)`: hashes the file content through `h` and returns digest bytes
- `HashHex(ctx Context, h hash.Hash) (string, error)`: hashes the file content through `h` and returns lowercase hex
- `Fingerprint() FileFingerprint`: returns a stateful metadata and checksum observer for repeated change-detection scans
- `WriteBytes(data []byte, ctx Context) error`: creates parent directories and writes raw bytes
- `ReadBytes(ctx Context) ([]byte, error)`: reads the regular file contents under `ctx.PathSafetyPolicy`
- `ReadBytesIfExists(ctx Context) ([]byte, bool, error)`: reads the regular file if present under `ctx.PathSafetyPolicy` and returns `ok == false` for missing files
- `CopyToPath(path string, opts CopyOptions) error`: copies the file payload to an exact destination path
- `CopyToFile(dst File, opts CopyOptions) error`: same exact-path file copy using `dst.Path()`
- `CopyIntoDir(dir Dir, opts CopyOptions) error`: copies the file under `dir` using the source basename
- `Validate(opts ValidateOptions) error`: validates that the path is either missing or a regular file and that validation policy accepts the path shape
- `DeleteIfExists(ctx Context) error`: removes the file when it exists
- `Ensure(ctx Context) error`: creates the parent directories and creates the file if missing

Notable behavior:

- `Ensure` uses `os.O_CREATE` and does not truncate existing file contents
- `AppendReader`, `AppendFile`, and `AppendFiles` stream through `io.Copy`; they do not read the whole source into memory first
- `AppendFiles` appends sources in argument order and may leave already-appended content in place if a later source fails
- append helpers create parent directories and the destination file when missing
- `Inspect` streams file content through the callback and does not buffer the whole file in Conduit
- `Match` streams file content through the callback and returns the callback's boolean result without buffering the whole file in Conduit
- `MatchIfExists` preserves `Match` behavior for present files but treats `os.ErrNotExist` as `false, nil`
- token helpers use `bufio.Scanner`; use `TokenOptions` to override split behavior and maximum token size
- line helpers are thin presets over token helpers using `bufio.ScanLines`
- `Open*` helpers create parent directories only when the selected `policy.Open` adds `os.O_CREATE`
- concurrent append calls rely on OS append mode for destination offset management, but no whole-call atomicity is guaranteed
- `Concat*` and `Transform*` helpers buffer complete output before rewriting the destination, so failed reads or transforms leave the destination untouched
- `WriteBytes` rewrites file contents directly by default; set `Context.WritePolicy` to `policy.WriteAtomicReplace` for per-file atomic replacement
- atomic replacement stages temporary files in the system temp directory by default and fails rather than creating adjacent watcher noise when an atomic rename cannot be guaranteed
- set `Context.TempFilePlacement` to `policy.TempAdjacent` to opt into adjacent temp files, or `policy.TempDir` plus `Context.TempDir` to use a specific staging directory
- mutating `File` operations reject symlink leaves; `Link` is the type that manages symlink entries intentionally
- mutating `File` operations reject symlink parents by default; set `Context.PathSafetyPolicy` to `policy.FollowSymlinks` to opt in to path-following behavior
- `IsExecutable` returns false for missing paths and non-regular filesystem entries
- `CopyTo*` uses streamed I/O through `io.Copy`; it does not read the whole file into memory first
- `Exists` only checks that some filesystem entry exists at the path
- the declared-path helpers return `ok == false` when the handle has no declaration-site binding
- the composed-path helpers return `ok == false` when the handle was not attached through `ComposeLayout`
- `ParentDir` preserves compose-base metadata when the receiver belongs to a composed tree
- `RelToPath` and `RelPathTo` differ only by direction: `RelToPath` makes the receiver relative to a base, while `RelPathTo` makes a target relative to the receiver
- dotfiles such as `.env` report an empty extension and keep the full basename as the stem

### `CopyOptions`

```go
type CopyOptions struct{}
```

Description:

- policy object for `File` and `Dir` copy helpers

Fields:

- `Overwrite policy.CopyOverwrite`: controls whether an existing destination is rejected or replaced
- `Symlinks policy.CopySymlink`: controls whether symlinks are preserved, followed, or rejected
- `PathSafetyPolicy policy.PathSafety`: controls whether destination path resolution rejects symlink parents
- `PreserveMode bool`: when true, copies use source permission bits for new files and directories
- `FileMode os.FileMode`: fallback file mode when `PreserveMode` is false
- `DirMode os.FileMode`: fallback directory mode when `PreserveMode` is false

Notable behavior:

- `DefaultCopyOptions()` preserves source symlinks, preserves source modes, rejects symlink parents in destination paths, and fails when the destination already exists
- select `DefaultCopyOptions()` explicitly for the default profile; a zero path safety policy is invalid
- when `PreserveMode` is false and a mode field is zero, copy falls back to `DefaultContext().FileMode` or `DefaultContext().DirMode`
- see [Policy API](policy.md) for `policy.CopyOverwrite`, `policy.CopySymlink`, `policy.PathSafety`, and `policy.Open`

### `ConcatOptions`

```go
type ConcatOptions struct {
    Header         []byte
    Footer         []byte
    Separator      []byte
    FinalSeparator bool
    EntryPrefix    []byte
    EntrySuffix    []byte
}
```

Description:

- configuration for `File.Concat*` helpers

Fields:

- `Header`: bytes written once before any entries
- `Footer`: bytes written once after all entries and any final separator
- `Separator`: bytes written between entries
- `FinalSeparator`: also writes `Separator` after the final entry when at least one entry exists
- `EntryPrefix`: bytes written before each entry payload
- `EntrySuffix`: bytes written after each entry payload

Notable behavior:

- `File.Concat*` helpers write only after all inputs have been read and concatenated successfully

### `TransformFunc`

```go
type TransformFunc func(dst io.Writer, src io.Reader) error
```

Description:

- streaming callback used by `File.Transform*` helpers

Notable behavior:

- `File.Transform*` helpers rewrite the destination only after the transform succeeds

### `FileFingerprint`

```go
type FileFingerprint struct{}
```

Description:

- stateful observer for a `File` that tracks current and previous successful metadata and content observations for cheap change detection

Methods:

- `File() File`: returns the bound file handle
- `ScanMetadata(ctx Context) (DiskState, error)`: refreshes size and modification-time observation state under `ctx.PathSafetyPolicy`
- `ScanContent(ctx Context) (DiskState, error)`: refreshes SHA-256 checksum observation state and also refreshes metadata under `ctx.PathSafetyPolicy`; acquisition is not atomic
- `Scan(ctx Context) (DiskState, error)`: refreshes both metadata and content observations under `ctx.PathSafetyPolicy`
- `DiskState() DiskState`: returns the last successfully observed disk state
- `PreviousDiskState() DiskState`: returns the prior successfully observed disk state
- `HasKnownDiskState() bool`: reports whether a successful observation has been recorded
- `HasPreviousKnownDiskState() bool`: reports whether a prior successful observation has been recorded
- `WasObservedOnDisk() bool`: reports whether the last successful observation found the file present
- `WasPreviouslyObservedOnDisk() bool`: reports whether the prior successful observation found the file present
- `Size() int64`: returns the last observed size
- `PreviousSize() int64`: returns the prior observed size
- `ModTime() time.Time`: returns the last observed modification time
- `PreviousModTime() time.Time`: returns the prior observed modification time
- `Checksum() string`: returns the last observed SHA-256 checksum as lowercase hex
- `PreviousChecksum() string`: returns the prior observed SHA-256 checksum as lowercase hex
- `ChangedMetadata() bool`: reports whether size or modification time changed while the file stayed present in both metadata observations
- `ChangedContent() bool`: reports whether content presence or checksum changed between content observations
- `PresenceChanged() bool`: reports whether the file changed between present and missing
- `Changed() bool`: reports whether either metadata or content differs from the prior successful observation

Notable behavior:

- a new `FileFingerprint` starts with `DiskUnknown` and no previous observation
- the first successful metadata or content scan records current state but does not count as a change on its own
- missing files are recorded as `DiskMissing` without returning an error
- `ChangedMetadata` and `PresenceChanged` compare the last two successful metadata observations
- `ChangedContent` compares the last two successful content observations
- non-missing `os.Stat`, open, hash, and close errors leave current and previous observations unchanged

### `Exec`

```go
type Exec struct{}
```

Description:

- executable file handle with process-launch helpers

Methods:

- `Path() string`
- `Base() string`
- `Ext() string`
- `Stem() string`
- `ParentPath() string`
- `ParentDir() Dir`
- `RelTo(base Pather) (string, error)`
- `JoinRelTo(base Pather, parts ...string) (string, error)`
- `RelToPath(base string) (string, error)`
- `JoinRelToPath(base string, parts ...string) (string, error)`
- `RelPathTo(target string) (string, error)`
- `JoinRelPathTo(target string, parts ...string) (string, error)`
- `DeclaredPath() (string, bool)`
- `JoinDeclaredPath(parts ...string) (string, bool)`
- `ComposedBaseDir() (Dir, bool)`
- `ComposedRelativePath() (string, bool)`
- `JoinComposedPath(parts ...string) (string, bool)`
- `ComposePath(path string)`
- `Exists(ctx Context) (bool, error)`
- promoted raw `File` helpers such as `Stat`, `Chmod`, `Chtimes`, `Open*`, `Append*`, `Concat*`, `Inspect`, `Match`, `MatchIfExists`, `InspectTokens`, `MatchTokens`, `MatchTokensIfExists`, `InspectLines`, `MatchLines`, `MatchLinesIfExists`, `Transform*`, `Hash`, `HashHex`, `ReadBytes`, `WriteBytes`, and `CopyTo*`
- `Chown(uid, gid int, ctx Context) error`
- `Truncate(size int64, ctx Context) error`
- `AppendReader(src io.Reader, ctx Context) error`
- `AppendBytes(data []byte, ctx Context) error`
- `AppendString(content string, ctx Context) error`
- `AppendFile(src File, ctx Context) error`
- `AppendFiles(ctx Context, srcs ...File) error`
- `Inspect(ctx Context, inspect InspectFunc) error`
- `Match(ctx Context, match MatchFunc) (bool, error)`
- `MatchIfExists(ctx Context, match MatchFunc) (bool, error)`
- `InspectTokens(ctx Context, opts TokenOptions, inspect InspectTokenFunc) error`
- `MatchTokens(ctx Context, opts TokenOptions, match MatchTokenFunc) (bool, error)`
- `MatchTokensIfExists(ctx Context, opts TokenOptions, match MatchTokenFunc) (bool, error)`
- `InspectLines(ctx Context, inspect InspectTokenFunc) error`
- `MatchLines(ctx Context, match MatchTokenFunc) (bool, error)`
- `MatchLinesIfExists(ctx Context, match MatchTokenFunc) (bool, error)`
- `ReadBytes(ctx Context) ([]byte, error)`
- `ReadBytesIfExists(ctx Context) ([]byte, bool, error)`
- `WriteBytes(data []byte, ctx Context) error`
- `DeleteIfExists(ctx Context) error`
- `CopyToPath(path string, opts CopyOptions) error`
- `CopyToFile(dst File, opts CopyOptions) error`
- `CopyIntoDir(dir Dir, opts CopyOptions) error`
- `Validate(opts ValidateOptions) error`: validates executable file shape and validation-path policy
- `Ensure(ctx Context) error`: creates the file and ensures executable permissions
- `EnsureExecutable(ctx Context) error`: same executable materialization behavior as `Ensure`
- `IsExecutable(ctx Context) (bool, error)`: reports whether the current target is an executable regular file under `ctx.PathSafetyPolicy`
- `Command(ctx context.Context, opts RunOptions) *exec.Cmd`: builds an `exec.Cmd`
- `Run(ctx context.Context, opts RunOptions) error`: runs the executable
- `Output(ctx context.Context, opts RunOptions) ([]byte, error)`: runs and captures stdout
- `CombinedOutput(ctx context.Context, opts RunOptions) ([]byte, error)`: runs and captures combined stdout and stderr
- `EnsureWithResult(ctx Context) (ResultCode, error)`: ensures the executable node and returns its outcome without reporting

Notable behavior:

- `Ensure` and `EnsureExecutable` create missing files with `Context.ExecMode` (or `FileMode` with execute bits derived from its read bits when `ExecMode` is zero); existing already-executable files keep their permissions, and existing non-executable files keep their read/write permissions while gaining execute bits only for principals that already have read access and are permitted by the target executable mode (falling back to owner execute)
- mutating `Exec` operations reject symlink leaves and reject symlink parents by default; set `Context.PathSafetyPolicy` to `policy.FollowSymlinks` to opt in to path-following behavior
- `Command` returns an `*exec.Cmd` even when configuration is invalid; the error is stored on `cmd.Err`
- `Run` fails when `ctx` is nil
- `Output` and `CombinedOutput` reject explicit `Stdout` or `Stderr` writers in `RunOptions`
- `Interpreter` runs the managed file as an argument to the interpreter command instead of executing it directly

### `Link`

```go
type Link struct{}
```

Description:

- symlink handle with cached target state and lifecycle helpers

Methods:

- `Path() string`: returns the bound link path
- `Base() string`: returns the final path element
- `Ext() string`: returns the final extension including the leading dot
- `Stem() string`: returns the final path element without its final extension
- `RelTo(base Pather) (string, error)`: returns the path relative to another node with a `Path()`
- `JoinRelTo(base Pather, parts ...string) (string, error)`: joins path parts onto the relative path from another node
- `RelToPath(base string) (string, error)`: returns the path relative to a raw base path
- `JoinRelToPath(base string, parts ...string) (string, error)`: joins path parts onto the relative path from a raw base path
- `RelPathTo(target string) (string, error)`: returns a target path relative to the link path
- `JoinRelPathTo(target string, parts ...string) (string, error)`: joins path parts onto a target path relative to the link path
- `DeclaredPath() (string, bool)`: returns the node's own declared layout fragment
- `JoinDeclaredPath(parts ...string) (string, bool)`: joins path parts onto the declared layout fragment
- `ComposedBaseDir() (Dir, bool)`: returns the compose base directory when the handle belongs to a composed tree
- `ComposedRelativePath() (string, bool)`: returns the path relative to the compose base directory
- `JoinComposedPath(parts ...string) (string, bool)`: joins path parts onto the composed-relative path
- `ComposePath(path string)`: binds the link to a concrete path and resets cached target and state
- `Exists(ctx Context) (bool, error)`: reports whether a symlink exists at the path under `ctx.PathSafetyPolicy`
- `Stat(ctx Context) (os.FileInfo, error)`: inspects the symlink entry itself under `ctx.PathSafetyPolicy`, including dangling links
- `Readlink(ctx Context) (string, error)`: reads the raw symlink target under `ctx.PathSafetyPolicy`
- `Target() (string, bool)`: returns the cached raw symlink target string
- `MustTarget() string`: returns the cached target string or panics when it is absent
- `SetTarget(target string)`: stores a raw symlink target string in memory and marks it dirty
- `SetDefaultTarget(target string) bool`: sets the target only when it is currently absent
- `HasTarget() bool`: reports whether a target string is currently cached
- `HasContent() bool`: reports whether a target is cached
- `ClearTarget()`: drops the cached target string
- `ResolvedTargetPath() (string, bool)`: resolves the cached target against the link's parent directory when it is relative
- `TargetExists(ctx Context) (bool, error)`: reports whether the resolved target currently exists under `ctx.PathSafetyPolicy`
- `IsDangling(ctx Context) (bool, error)`: reports whether the cached target is currently missing under `ctx.PathSafetyPolicy`
- `Delete(ctx Context) error`: removes the symlink when it exists
- `Validate(opts ValidateOptions) error`: validates that the path is either missing or a symlink and that validation policy accepts the path shape
- `Ensure(ctx Context) error` and `EnsureWithResult(ctx Context) (ResultCode, error)`: create a missing link from its cached target without invoking Seed
- `AsFileLink(p policy.PathSafety) (FileLink, error)` and `AsDirLink(p policy.PathSafety) (DirLink, error)`: validate and narrow without loading
- `Load(ctx Context) (ResultCode, error)`: reads the raw symlink target under the selected policies
- `Unload()`: drops the cached target string without touching disk
- `Save(ctx Context) (ResultCode, error)`: creates or rewrites the symlink from the cached target when allowed
- `DiskState() DiskState`: returns the cached disk state
- `MemoryState() MemoryState`: returns the cached memory state
- `HasKnownDiskState() bool`: reports whether disk state has been observed
- `WasObservedOnDisk() bool`: reports whether the last disk observation found a symlink
- `HasKnownMemoryState() bool`: reports whether memory state is not unknown; use `HasContent` to test target presence
- `IsDirty() bool`: reports whether the cached target has been modified in memory since load or sync

Notable behavior:

- `Exists` uses `os.Lstat`, so dangling symlinks still count as existing
- `Load` succeeds for dangling symlinks because `os.Readlink` returns the raw target string
- `Observe` and `Load` fail when the path exists but is not a symlink
- `Save` manages only the symlink entry at `Path()` and its parent directory
- `Save` honors `Context.WritePolicy` and, under `policy.WriteAtomicReplace`, stages a temporary symlink according to `Context.TempFilePlacement` and `Context.TempDir` before replacing `Path()` atomically via rename
- Local Ensure preserves an existing link. A missing link requires a cached target or returns `ErrEnsureNoTarget`;
  a dangling target is valid, and Ensure never creates the referent. The result-bearing hook does not invoke Seed or report.

### `FileLink`

```go
type FileLink struct{}
```

Description:

- symlink wrapper that exposes the resolved target as a `File` handle

Methods:

- all promoted `Link` methods
- `Validate(opts ValidateOptions) error`: validates the link entry plus resolved target file type when a target is cached
- `TargetFile(p policy.PathSafety) (File, error)`: validates and resolves the cached target to a `File` handle
- `MustTargetFile(p policy.PathSafety) File`: panicking version of `TargetFile`

### `DirLink`

```go
type DirLink struct{}
```

Description:

- symlink wrapper that exposes the resolved target as a `Dir` handle

Methods:

- all promoted `Link` methods
- `Validate(opts ValidateOptions) error`: validates the link entry plus resolved target directory type when a target is cached
- `TargetDir(p policy.PathSafety) (Dir, error)`: validates and resolves the cached target to a `Dir` handle
- `MustTargetDir(p policy.PathSafety) Dir`: panicking version of `TargetDir`
Typed link conversions validate the link and any cached target. Target access validates the cached target and fails if
none is cached; missing filesystem entries are allowed. Validation follows the configured path-safety policy; it is not a guarantee against filesystem
changes after validation.

### `RunOptions`

```go
type RunOptions struct {
	Dir              string
	Args             []string
	Env              []string
	Stdin            io.Reader
	Stdout           io.Writer
	Stderr           io.Writer
	Interpreter      []string
	PathSafetyPolicy policy.PathSafety
}

func DefaultRunOptions() RunOptions // PathSafetyPolicy: policy.RejectSymlinkParents
```

Fields:

- `Dir`: working directory for the spawned process
- `Args`: arguments passed to the executable or interpreter invocation
- `Env`: additional environment variables appended to the current process environment
- `Stdin`: reader connected to process stdin
- `Stdout`: writer connected to process stdout
- `Stderr`: writer connected to process stderr
- `Interpreter`: command prefix used to invoke the file through another program
- `PathSafetyPolicy`: controls symlink-parent rejection during pre-execution inspection (zero is unspecified and rejected; use `DefaultRunOptions()`)

Notable behavior:

- when `Interpreter` is set, the spawned argv is `Interpreter + file path + Args`
- an empty first interpreter element is invalid
- `Env` is appended to `os.Environ()`, not used as a complete replacement

### `Pather`

```go
type Pather interface {
	Path() string
}
```

Description:

- minimal path-bearing contract used by relative path helpers

Notable behavior:

- implemented naturally by `Dir`, `File`, `Exec`, `Slot[T]`, `FileSlot[T]`, typed files, and text-template wrappers that expose `Path()`
- used by `RelTo(...)` and `JoinRelTo(...)` without requiring method overloading

### `DefaultProvider` and `Seeder`

```go
type DefaultProvider[T any] interface { Default() T }
type Seeder interface { Seed(Context) error }
type ContentClearer interface { ClearContents() }
```

Description:

- A typed provider supplies the default for an absent format value, link target, or template context.
- A custom Seeder takes precedence and owns its own fill-only behavior; it may be invoked repeatedly.
- ContentClearer removes cached content, not slot membership. Template content clearing removes context and rendered text.

### `Renderable`

```go
type Renderable interface {
	Render() (string, error)
	SetRendered(string)
}
```

Description:

- opt-in contract for text-template wrappers that can derive raw text into memory

Notable behavior:

- `Render()` computes text but does not write to disk by itself
- `SetRendered(string)` stores rendered text into the target's in-memory file state
- callers can pass the result of `Render()` into `SetRendered(string)` to store it
- concrete implementations decide how to handle missing or incomplete render context

### `Templatable`

```go
type Templatable interface {
	Template() string
	RenderTemplate(string) (string, error)
	SetRendered(string)
}
```

Description:

- opt-in contract for the built-in `text/template` render path

Notable behavior:

- `Template()` returns the source template text
- `RenderTemplate(string)` executes template text against the current cached render context
- `SetRendered(string)` stores rendered text into the target's in-memory file state
- callers can use this contract independently of whether the node also implements `Renderable`

### `Slot[T]`

```go
type Slot[T any] struct{}
```

### `SlotEntry[T]`

```go
type SlotEntry[T any] struct {
	Name string
	Item *T
}
```

Description:

- keyed container for repeated child layouts rooted under one directory

Methods:

- `Path() string`: returns the slot root path
- `DeclaredPath() (string, bool)`: returns the slot field's declared layout fragment
- `JoinDeclaredPath(parts ...string) (string, bool)`: joins path parts onto the slot's declared layout fragment
- `ComposedBaseDir() (Dir, bool)`: returns the compose base directory when the slot belongs to a composed tree
- `ComposedRelativePath() (string, bool)`: returns the slot root path relative to the compose base directory
- `JoinComposedPath(parts ...string) (string, bool)`: joins path parts onto the slot's composed-relative path
- `ComposePath(path string)`: binds the slot root and clears the cache
- `Exists(ctx Context) (bool, error)`: reports whether the slot root exists on disk
- `Root() Dir`: returns the slot root as a `Dir`
- `Len() int`: returns the number of cached items
- `Has(name string, ctx Context) (bool, error)`: reports whether a named child directory exists on disk under `ctx.PathSafetyPolicy`
- `Get(name string) (*T, bool)`: returns a cached item only
- `Put(name string, item *T) error`: inserts or replaces a cached item; returns an error for nil without changing existing membership
- `Remove(name string)`: removes a cached item
- `Delete(name string, ctx Context) error`: removes the child tree from disk if present and evicts the cached item
- `Empty()`: clears membership without touching disk; `IsEmpty()` tests membership
- `Entries() []SlotEntry[T]`: returns a sorted snapshot of cached entries
- `All() iter.Seq2[string, *T]`: iterates cached entries in sorted key order
- `Keys() []string`: returns sorted cached keys
- `At(name string) (*T, error)`: returns a cached item or composes and caches one lazily
- `MustAt(name string) *T`: panicking form of `At`
- `Require(name string, ctx Context) (*T, error)`: returns an item only when the child root already exists on disk under `ctx.PathSafetyPolicy`
- `Ensure(ctx Context) error`: ensures the slot root directory

Notable behavior:

- `At` composes items relative to `slotRoot/<name>` and caches them
- `Delete` removes both the on-disk child tree and the cached entry
- `Len`, `Entries`, `All`, and `Keys` are cache-based; they do not list the filesystem directly
- A present `Get` and a successful `At` or `Require` return non-nil pointers; enumeration returns the original
  non-nil pointers.
- `Entries` snapshots membership and pointers, not member state. The mutex protects membership, not arbitrary member mutation.
- Members can themselves contain slots, accessed through their shared pointers.
- the declared-path helpers delegate to the slot root and expose the slot field's own declared fragment
- the composed-path helpers delegate to the slot root and return `ok == false` until the slot has been attached through `ComposeLayout`
- slot operations do not traverse cached items; use `At` and invoke node operations explicitly

### `FileSlot[T]`

```go
type FileSlot[T any] struct{}
```

### `FileSlotEntry[T]`

```go
type FileSlotEntry[T any] struct {
	Name string
	Item *T
}
```

Description:

- keyed container for repeated direct-child files rooted under one directory

Methods:

- `Path() string`: returns the slot root path
- `DeclaredPath() (string, bool)`: returns the slot field's declared layout fragment
- `JoinDeclaredPath(parts ...string) (string, bool)`: joins path parts onto the slot's declared layout fragment
- `ComposedBaseDir() (Dir, bool)`: returns the compose base directory when the slot belongs to a composed tree
- `ComposedRelativePath() (string, bool)`: returns the slot root path relative to the compose base directory
- `JoinComposedPath(parts ...string) (string, bool)`: joins path parts onto the slot's composed-relative path
- `ComposePath(path string)`: binds the slot root and clears the cache
- `Exists(ctx Context) (bool, error)`: reports whether the slot root exists on disk
- `Root() Dir`: returns the slot root as a `Dir`
- `Len() int`: returns the number of cached items
- `Has(name string, ctx Context) (bool, error)`: reports whether a named child file exists on disk under `ctx.PathSafetyPolicy`
- `Get(name string) (*T, bool)`: returns a cached item only
- `Put(name string, item *T) error`: inserts or replaces a cached item; returns an error for nil without changing existing membership
- `Remove(name string)`: removes a cached item
- `Delete(name string, ctx Context) error`: removes the child file from disk if present and evicts the cached item
- `Empty()`: clears membership without touching disk; `IsEmpty()` tests membership
- `Entries() []FileSlotEntry[T]`: returns a sorted snapshot of cached entries
- `All() iter.Seq2[string, *T]`: iterates cached entries in sorted key order
- `Keys() []string`: returns sorted cached keys
- `At(name string) (*T, error)`: returns a cached item or composes and caches one lazily
- `MustAt(name string) *T`: panicking form of `At`
- `Require(name string, ctx Context) (*T, error)`: returns an item only when the child file already exists on disk under `ctx.PathSafetyPolicy`
- `Ensure(ctx Context) error`: ensures the slot root directory

Notable behavior:

- `At` composes items relative to `slotRoot/<name>` and caches them
- there is no `Add`; use `At` to obtain/cache an item and call its node operations explicitly
- `At` composes and caches without ensuring; call `Ensure` on the slot root and item as needed
- `Delete` removes both the on-disk child file and the cached entry
- item names must identify a single direct child; empty, absolute, dot, dot-dot, and separator-containing names are rejected
- `Has` and `Require` treat only regular files as valid child entries; symlinks are rejected
- `Len`, `Entries`, `All`, and `Keys` are cache-based; they do not list the filesystem directly
- A present `Get` and a successful `At` or `Require` return non-nil pointers; enumeration returns the original
  non-nil pointers.
- `Entries` snapshots membership and pointers, not member state. The mutex protects membership, not arbitrary member mutation.
- the declared-path helpers delegate to the slot root and expose the slot field's own declared fragment
- the composed-path helpers delegate to the slot root and return `ok == false` until the slot has been attached through `ComposeLayout`
- slot operations do not traverse cached items; use `At` and invoke node operations explicitly

### `LinkSlot[T]`

```go
type LinkSlot[T layout.LinkSlotItem] struct{}
```

### `LinkSlotEntry[T]`

```go
type LinkSlotEntry[T layout.LinkSlotItem] struct {
	Name string
	Item *T
}
```

Description:

- keyed container for repeated direct-child symlink entries rooted under one directory

Methods:

- `Path() string`: returns the slot root path
- `DeclaredPath() (string, bool)`: returns the slot field's declared layout fragment
- `JoinDeclaredPath(parts ...string) (string, bool)`: joins path parts onto the slot's declared layout fragment
- `ComposedBaseDir() (Dir, bool)`: returns the compose base directory when the slot belongs to a composed tree
- `ComposedRelativePath() (string, bool)`: returns the slot root path relative to the compose base directory
- `JoinComposedPath(parts ...string) (string, bool)`: joins path parts onto the slot's composed-relative path
- `ComposePath(path string)`: binds the slot root and clears the cache
- `Exists(ctx Context) (bool, error)`: reports whether the slot root exists on disk
- `Root() Dir`: returns the slot root as a `Dir`
- `Len() int`: returns the number of cached items
- `Has(name string, ctx Context) (bool, error)`: reports whether a named child symlink exists on disk under `ctx.PathSafetyPolicy`
- `Get(name string) (*T, bool)`: returns a cached item only
- `Put(name string, item *T) error`: inserts or replaces a cached item; returns an error for nil without changing existing membership
- `Remove(name string)`: removes a cached item
- `Delete(name string, ctx Context) error`: removes the child symlink from disk if present and evicts the cached item
- `Empty()`: clears membership without touching disk; `IsEmpty()` tests membership
- `Entries() []LinkSlotEntry[T]`: returns a sorted snapshot of cached entries
- `All() iter.Seq2[string, *T]`: iterates cached entries in sorted key order
- `Keys() []string`: returns sorted cached keys
- `At(name string) (*T, error)`: returns a cached item or composes and caches one lazily
- `MustAt(name string) *T`: panicking form of `At`
- `Require(name string, ctx Context) (*T, error)`: returns an item only when the child symlink already exists on disk under `ctx.PathSafetyPolicy`
- `Ensure(ctx Context) error`: ensures the slot root directory
- `EnsureWithResult(ctx Context) (ResultCode, error)`: ensures the slot root directory and returns its outcome
- `RefreshMembers(ctx Context) (RefreshMembersResult, error)`, `Unaccounted(ctx Context) ([]string, error)`, `MemberEligible(name string) bool`: collection-level membership reconciliation helpers

Notable behavior:

- `T` is restricted to the built-in link family: `Link`, `FileLink`, or `DirLink`
- `At` composes items relative to `slotRoot/<name>` and caches them
- `Delete` removes only symlink entries and returns an error when a non-symlink entry exists at the child path
- item names must identify a single direct child; empty, absolute, dot, dot-dot, and separator-containing names are rejected
- `Len`, `Entries`, `All`, and `Keys` are cache-based; they do not list the filesystem directly
- A present `Get` and a successful `At` or `Require` return non-nil pointers; enumeration returns the original
  non-nil pointers.
- `Entries` snapshots membership and pointers, not member state. The mutex protects membership, not arbitrary member mutation.
- the declared-path helpers delegate to the slot root and expose the slot field's own declared fragment
- the composed-path helpers delegate to the slot root and return `ok == false` until the slot has been attached through `ComposeLayout`
- slot operations do not traverse cached items; use `At` and invoke node operations explicitly

### `TextTemplate[C]`

```go
type TextTemplate[C any] struct{}
```

Description:

- stateful raw-text file with cached render context

Exposed API:

- all string-content operations analogous to `Format[string]`
- all inherited `File` methods from embedded raw-text file state

Context methods:

- `SetContext(ctx C)`: replaces cached render context
- `SetDefaultContext(ctx C) bool`: stores default render context only when no context is currently cached
- `GetContext() (C, bool)`: returns cached render context if present
- `MustContext() C`: returns cached render context or panics when unset
- `HasContext() bool`: reports whether render context is currently cached
- `ClearContext()`: clears cached render context
- `RenderTemplate(tpl string) (string, error)`: executes template text against the current render context using the built-in `text/template` renderer
- `SetRendered(value string)`: stores rendered text in the file's cached content

Notable behavior:

- mirrors the same disk and memory state model as `Format[string]`
- resets cached render context when `ComposeLayout` rebinds the file path
- `SetDefaultContext` returns `false` and leaves context unchanged when context is already cached
- provides the built-in templated render path used by `Templatable`
- leaves custom render validation and semantics to the user-defined `Render()` implementation

## Additional Reference

### `Context`

```go
type Context struct {
	ObservationPolicy     policy.Observation
	ConflictPolicy        policy.Conflict
	RefreshStalePolicy    policy.RefreshStale
	RefreshContentPolicy  policy.RefreshContent
	LoadStalePolicy       policy.LoadStale
	LoadUnaccountedPolicy policy.LoadUnaccounted
	SaveExistingPolicy    policy.SaveExisting
	DirMode               os.FileMode
	FileMode              os.FileMode
	ExecMode              os.FileMode
	EnsurePolicy          policy.Ensure
	PathSafetyPolicy      policy.PathSafety
	WritePolicy           policy.Write
	TempFilePlacement     policy.TempPlacement
	TempDir               Dir
	Scope                 scope.Selector
	Reporter              Reporter
}
```

Fields:

- `DirMode`: mode used when creating directories
- `FileMode`: mode used when creating regular files
- `ExecMode`: mode used when creating or ensuring `Exec` files
- `EnsurePolicy`: selects which node kinds `Ensure` may materialize
- `SaveExistingPolicy`: selects whether existing destinations may be overwritten
- `PathSafetyPolicy`: controls whether mutating typed filesystem operations reject symlink parents during path resolution
- `WritePolicy`: selects direct rewrites or atomic replacement for `File.WriteBytes`, `Format.Save`, `Link.Save`, and file-creating `Ensure`
- `TempFilePlacement`: selects where atomic writes stage their temporary file or symlink
- `TempDir`: custom staging directory used when `TempFilePlacement` is `policy.TempDir`
- `Scope`: optional deep-operation traversal pre-filter selector (zero value is unfiltered); see [Scope API](scope.md)
- `Reporter`: optional sink for path-level results recorded by deep operations or callers; local node operations do not invoke it automatically

Methods:

- `ValidateFor(op Operation) error`: validates `Scope` and only the policy fields relevant to `op`, allowing zero values on unrelated policies
- `AllowsEnsure(subject any) bool`: reports whether `EnsurePolicy` permits materializing `subject`

### `DefaultContext()`

Signature:

```go
func DefaultContext() Context
```

Returns a fresh `Context` value:

```go
Context{
	ObservationPolicy:     policy.ObserveAll,
	ConflictPolicy:        policy.ConflictFail,
	RefreshStalePolicy:    policy.RefreshStaleMark,
	RefreshContentPolicy:  policy.RefreshContentOff,
	LoadStalePolicy:       policy.LoadStaleIgnore,
	LoadUnaccountedPolicy: policy.LoadUnaccountedIgnore,
	SaveExistingPolicy:    policy.SaveExistingRequireBaseline,
	DirMode:               0o755,
	FileMode:              0o644,
	ExecMode:              0o755,
	EnsurePolicy:          policy.EnsureAll,
	PathSafetyPolicy:      policy.RejectSymlinkParents,
	WritePolicy:           policy.WriteDirect,
	TempFilePlacement:     policy.TempSystem,
}
```

### `DefaultCopyOptions()`

Signature:

```go
func DefaultCopyOptions() CopyOptions
```

Returns a fresh `CopyOptions` value:

```go
CopyOptions{
	Overwrite:        policy.CopyOverwriteFail,
	Symlinks:         policy.CopySymlinkPreserve,
	PathSafetyPolicy: policy.RejectSymlinkParents,
	PreserveMode:     true,
}
```

Policy enum definitions (`policy.PathSafety`, `policy.Write`, `policy.TempPlacement`, `policy.Ensure`, `policy.Observation`, `policy.Conflict`, `policy.LoadStale`, `policy.LoadUnaccounted`, `policy.SaveExisting`, `policy.RefreshStale`, `policy.RefreshContent`, `policy.Open`, `policy.CopyOverwrite`, `policy.CopySymlink`) live in [Policy API](policy.md).

### `DiskState`

```go
type DiskState uint8
```

Constants:

- `DiskUnknown`: disk state has not been observed, or known state was discarded during composition
- `DiskMissing`: the entry was checked and was absent on disk
- `DiskPresent`: the entry was checked and was present on disk

### `MemoryState`

```go
type MemoryState uint8
```

Constants:

- `MemoryUnknown`: no meaningful in-memory content is currently loaded
- `MemoryLoaded`: in-memory content originated in a successful disk read; it does not establish alignment with a separate
  observation or current disk state
- `MemorySynced`: Save fulfilled intent by applying and observing a write, or verifying it was already satisfied; it does
  not require cached content or prove current disk equality. A Format's absent cache represents empty-byte intent
- `MemoryDirty`: in-memory content was set or changed after load or sync

### `ValidateOptions`

```go
type ValidateOptions struct {
	Reporter         Reporter
	PathSafetyPolicy policy.PathSafety
}
```

Fields:

- `Reporter`: optional sink for per-path validation results
- `PathSafetyPolicy`: controls whether built-in typed filesystem nodes reject symlink parents during validation

### `Report`

```go
type Report struct { ... }
```

Description:

- in-memory collector for path-level operation entries explicitly recorded by callers

Methods:

- `Record(Entry)`: appends one entry to the report
- `Entries() []Entry`: returns a snapshot copy of recorded entries
- `Len() int`: returns the number of recorded entries
- `HasErrors() bool`: reports whether any recorded entry carries an error
- `Filter(func(Entry) bool) []Entry`: returns a filtered snapshot
- `Sort(func(Entry, Entry) bool)`: reorders the recorded entries in place
- `SortByPath()`: sorts entries by path, then operation, then result
- `RenderTree() string`: renders recorded entries as a path-oriented tree

### `Entry`

```go
type Entry struct {
	Op     Operation
	Path   string
	Result ResultCode
	Err    error
	HasMemberEvidence bool
	MemberEvidence    MemberEvidence
}
```

Methods:

- `IsError() bool`: reports whether the entry carries an error
- `IsSkipped() bool`: reports whether the result represents a visited-but-not-applied outcome
- `IsSuccess() bool`: reports whether the entry completed without error
- `ResultName() string`: returns a stable lowercase result name relative to `Op`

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

Constants:

- General effects: `EffectApplied`, `EffectAlreadySatisfied`, `EffectPreserved`, `EffectFailed`,
  `EffectPreservedConflict`, `EffectPreservedPolicy`, `EffectPreservedUnverifiable`.
- Ensure: `EnsureEnsured`, `EnsureSkippedPolicy`, `EnsureFailed`.
- Load: `LoadMissing`, `LoadTraversed`, `LoadPreservedMissing`.
- Refresh membership: `RefreshRetained`, `RefreshMarked`, `RefreshPruned`, `RefreshAdopted`, `RefreshMemberFailure`.
- Validate: `ValidateOK`, `ValidateFailed`.

Methods:

- `IsIncomplete() bool`: reports whether the result represents a failed or policy/conflict-preserved outcome that makes deep-operation completion `CompletionIncomplete`.

`LoadPreservedMissing` is returned by local Load when stale-ignore preserves content. Deep Load reports policy preservation
and incomplete; Refresh treats that explicit missing-presence outcome as fulfilled. Refresh membership entries include
value evidence when `HasMemberEvidence` is true.

### `Codec[T]`

```go
type Codec[T any] interface {
	Marshal(T) ([]byte, error)
	Unmarshal([]byte) (T, error)
}
```

Description:

- codec contract used by `Format[T, C]`

### `Format[T, C]`

```go
type Format[T any, C Codec[T]] struct{}
```

Description:

- codec-backed typed file with explicit disk and memory state

Exposed API:

- all promoted `File` methods from the embedded raw file handle
- `ComposePath(path string)`: binds the format to a path and resets cached content and state
- `Codec() Codec[T]`: returns the node's `Codec[T]` implementation
- `Get() (T, bool)`: returns the cached typed value, if any
- `MustGet() T`: returns the cached value or panics when absent
- `Set(value T)`: replaces cached content and marks memory state dirty
- `SetDefault(value T) bool`: stores a default value only when no content is cached
- `Clear()`: clears cached content and resets memory state to unknown
- `Delete(ctx Context) error`: removes the file from disk, clears cached content, and marks disk state missing
- `Write(value T, ctx Context) error`: marshals and writes a supplied value directly without changing cached state
- `Read(ctx Context) (T, error)`: reads and unmarshals from disk under `ctx.PathSafetyPolicy` without changing cached state
- `ReadIfExists(ctx Context) (T, bool, error)`: reads and unmarshals when the file exists under `ctx.PathSafetyPolicy`
- `LoadOrInit(defaultValue T, ctx Context) (ResultCode, error)`: loads or, on stale-clear, clears and stores a default
- `EnsureWithResult(ctx Context) (ResultCode, error)`: ensures the backing file when `ctx.EnsurePolicy` includes stateful
  nodes, returning its outcome without reporting
- `Save(ctx Context) (ResultCode, error)`: persists or verifies cached intent under the baseline guard
- `Load(ctx Context) (ResultCode, error)`: loads content under stale and conflict policies
- `HasContent() bool`: reports whether a value is currently cached
- `Unload()`: clears cached content and resets memory state to unknown
- `DiskState() DiskState`: returns current disk-state metadata
- `MemoryState() MemoryState`: returns current memory-state metadata
- `HasKnownDiskState() bool`: reports whether disk state is not unknown
- `WasObservedOnDisk() bool`: reports whether the last known disk state is present
- `HasKnownMemoryState() bool`: reports whether memory state is not unknown; use `HasContent` to test value presence
- `IsDirty() bool`: reports whether memory state is dirty

### `Interfaces`

```go
type Node interface {
	Path() string
	Exists(ctx Context) (bool, error)
}
```

```go
type Reporter interface {
	Record(Entry)
}
```

```go
type Loadable interface {
	Load(Context) (ResultCode, error)
	HasContent() bool
	Unload()
}
```

```go
type Saver interface {
	Save(ctx Context) (ResultCode, error)
}
```

```go
type Validator interface {
	Validate(opts ValidateOptions) error
}
```

```go
type EnsurerWithResult interface {
	EnsureWithResult(ctx Context) (ResultCode, error)
}
```

This shallow contract returns one node's outcome and does not invoke a reporter.

`Saver` describes a node-level operation; the root `conduit.Save` traverses existing topology.
Local node operations do not recurse through cached members.
Invoke the relevant operation explicitly on the items you obtain.

## Callback & Scanning Types

### `InspectFunc`

```go
type InspectFunc func(src io.Reader) error
```

Description:

- inspects streamed content from `src` (used by `File.Inspect`)

### `MatchFunc`

```go
type MatchFunc func(src io.Reader) (bool, error)
```

Description:

- matches streamed content from `src` (used by `File.Match` and `File.MatchIfExists`)

### `TokenOptions`

```go
type TokenOptions struct {
	Split         bufio.SplitFunc
	InitialBuffer []byte
	MaxTokenSize  int
}
```

Description:

- configures token-oriented inspection and matching helpers built on `bufio.Scanner` (used by `File.InspectTokens`, `File.MatchTokens`, and `File.MatchTokensIfExists`)

Fields:

- `Split bufio.SplitFunc`: selects tokenization; nil uses `bufio.ScanLines`
- `InitialBuffer []byte`: optional initial scanner buffer
- `MaxTokenSize int`: optional maximum token size; zero uses the scanner default

### `InspectTokenFunc`

```go
type InspectTokenFunc func(token string) error
```

Description:

- inspects one scanned token (used by `File.InspectTokens` and `File.InspectLines`)

### `MatchTokenFunc`

```go
type MatchTokenFunc func(token string) (bool, error)
```

Description:

- matches one scanned token (used by `File.MatchTokens`, `File.MatchTokensIfExists`, `File.MatchLines`, and `File.MatchLinesIfExists`)

## Functions

### `HasDefault` and `SeedDefault`

```go
func HasDefault(subject any) bool
func SeedDefault(subject any) bool
```

Description:

- `HasDefault` reports whether `subject` exposes a typed default-value or default-context provider (`Default() T`).
- `SeedDefault` populates `subject` from its typed default provider when its cache is empty, returning whether a default was applied.

### `NewDir`

```go
func NewDir(path string) Dir
```

Description:

- returns a standalone `Dir` handle for `path`

### `NewFile`

```go
func NewFile(path string) File
```

Description:

- returns a standalone `File` handle for `path`

### `NewExec`

```go
func NewExec(path string) Exec
```

Description:

- returns a standalone `Exec` handle for `path`

### `NewLink`

```go
func NewLink(path string) Link
```

Description:

- returns a standalone `Link` handle for `path`

### `NewSlot[T]`

```go
func NewSlot[T any](root Dir) Slot[T]
```

Description:

- returns a slot rooted at `root` with an empty cache
- requires `conduit.ComposeLayout(root.Path(), &slot)` before a cold `At`; `Put` and cached access work without it

### `NewFileSlot[T]`

```go
func NewFileSlot[T any](root Dir) FileSlot[T]
```

Description:

- returns a file slot rooted at `root` with an empty cache
- requires `conduit.ComposeLayout(root.Path(), &slot)` before a cold `At`; `Put` and cached access work without it

### `NewLinkSlot[T]`

```go
func NewLinkSlot[T LinkSlotItem](root Dir) LinkSlot[T]
```

Description:

- returns a link slot rooted at `root` with an empty cache
- requires `conduit.ComposeLayout(root.Path(), &slot)` before a cold `At`; `Put` and cached access work without it
