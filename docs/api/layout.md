# Layout API

This page documents the exported `github.com/qlustra/conduit/layout` package.

## Local observation

File, Dir, Link and the three slot types provide `Observe(Context)` and `Observation()` for fresh acquisition and the
last published value snapshot respectively. Slot observation belongs to the actual directory root; `Root()` returns a copy.
Facts in a snapshot can require separate filesystem calls and need not describe one atomic state.
Snapshots are last-known evidence, not filesystem locks: other handles, processes, and legacy value-receiver IO can change
disk without updating them. Rebinding discards evidence, and copies, including narrowed link views, remain independent.

`Observation` exposes presence, coverage, size, modification time, permission bits and checksum as value facts.
Consult coverage before using a fact. `CompareObservations` evaluates selected criteria as `Aligned`, `Diverged`, or
`Unverifiable`; directory checksum is not applicable, and directory size is metadata, not membership evidence. Link checksums
and sizes describe raw target bytes, while timestamps and permissions come from the link entry, not its referent.
Observation checks the requested kind and configured parent path policy; concurrent filesystem changes remain possible.
Format and Link expose `Baseline` and `AcceptBaseline` independently of current observations and memory state.
These are local bookkeeping capabilities, not deep Status or guarded Save operations.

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
- `Exists() bool`: reports whether the path currently exists
- `Stat() (os.FileInfo, error)`: returns `os.Stat` for the directory path
- `Chown(uid, gid int, ctx Context) error`: applies `os.Chown` to the directory path
- `Chmod(mode os.FileMode, ctx Context) error`: applies `os.Chmod` to the directory path
- `Chtimes(atime, mtime time.Time, ctx Context) error`: applies `os.Chtimes` to the directory path
- `Open(ctx Context) (*os.File, error)`: opens the directory path
- `OpenRoot(ctx Context) (*os.Root, error)`: opens the directory as an `os.Root`
- `Join(parts ...string) string`: joins descendant path segments onto the directory path
- `List() ([]os.DirEntry, error)`: returns the directory's direct children using `os.ReadDir`
- `ChangeTo() error`: changes the process working directory to this path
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
- mutating `Dir` operations also reject symlink parents by default; set `Context.PathSafetyPolicy` to `PathSafetyFollowSymlinks` to opt in to path-following behavior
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
- `Exists() bool`: reports whether the path currently exists
- `Stat() (os.FileInfo, error)`: returns `os.Stat` for the file path
- `Chown(uid, gid int, ctx Context) error`: applies `os.Chown` to the file path
- `Chmod(mode os.FileMode, ctx Context) error`: applies `os.Chmod` to the file path
- `Chtimes(atime, mtime time.Time, ctx Context) error`: applies `os.Chtimes` to the file path
- `IsExecutable() bool`: reports whether the current target is an executable regular file
- `Truncate(size int64, ctx Context) error`: resizes the file using `os.Truncate`
- `OpenRead(ctx Context, op OpenPolicy) (*os.File, error)`: opens the file read-only
- `OpenWrite(ctx Context, op OpenPolicy) (*os.File, error)`: opens the file write-only without truncating or appending
- `OpenRewrite(ctx Context, op OpenPolicy) (*os.File, error)`: opens the file write-only and truncates it
- `OpenReadWrite(ctx Context, op OpenPolicy) (*os.File, error)`: opens the file for reading and writing without truncating or appending
- `OpenReadRewrite(ctx Context, op OpenPolicy) (*os.File, error)`: opens the file for reading and writing and truncates it
- `OpenAppend(ctx Context, op OpenPolicy) (*os.File, error)`: opens the file write-only in append mode
- `OpenReadAppend(ctx Context, op OpenPolicy) (*os.File, error)`: opens the file read-write in append mode
- `OpenRewriteAppend(ctx Context, op OpenPolicy) (*os.File, error)`: opens the file write-only, truncates it, and appends writes
- `OpenReadRewriteAppend(ctx Context, op OpenPolicy) (*os.File, error)`: opens the file read-write, truncates it, and appends writes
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
- `ReadBytes() ([]byte, error)`: reads the file contents
- `ReadBytesIfExists() ([]byte, bool, error)`: reads the file if present and returns `ok == false` for missing files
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
- `Open*` helpers create parent directories only when the selected `OpenPolicy` adds `os.O_CREATE`
- concurrent append calls rely on OS append mode for destination offset management, but no whole-call atomicity is guaranteed
- `Concat*` and `Transform*` helpers buffer complete output before rewriting the destination, so failed reads or transforms leave the destination untouched
- `WriteBytes` rewrites file contents directly by default; set `Context.WritePolicy` to `WriteAtomicReplace` for per-file atomic replacement
- atomic replacement stages temporary files in the system temp directory by default and fails rather than creating adjacent watcher noise when an atomic rename cannot be guaranteed
- set `Context.TempFilePlacement` to `TempFileAdjacent` to opt into adjacent temp files, or `TempFileDir` plus `Context.TempDir` to use a specific staging directory
- mutating `File` operations reject symlink leaves; `Link` is the type that manages symlink entries intentionally
- mutating `File` operations reject symlink parents by default; set `Context.PathSafetyPolicy` to `PathSafetyFollowSymlinks` to opt in to path-following behavior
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

- `Overwrite CopyOverwritePolicy`: controls whether an existing destination is rejected or replaced
- `Symlinks CopySymlinkPolicy`: controls whether symlinks are preserved, followed, or rejected
- `PathSafetyPolicy PathSafetyPolicy`: controls whether destination path resolution rejects symlink parents
- `PreserveMode bool`: when true, copies use source permission bits for new files and directories
- `FileMode os.FileMode`: fallback file mode when `PreserveMode` is false
- `DirMode os.FileMode`: fallback directory mode when `PreserveMode` is false

Notable behavior:

- `DefaultCopyOptions` preserves source symlinks, preserves source modes, rejects symlink parents in destination paths, and fails when the destination already exists
- select `DefaultCopyOptions` explicitly for the default profile; a zero path safety policy is invalid
- when `PreserveMode` is false and a mode field is zero, copy falls back to `DefaultContext.FileMode` or `DefaultContext.DirMode`

### `CopyOverwritePolicy`

```go
type CopyOverwritePolicy uint8
```

Constants:

- `CopyOverwriteFail`: return an error when the destination path already exists
- `CopyOverwriteReplace`: remove the existing destination path before copying

### `CopySymlinkPolicy`

```go
type CopySymlinkPolicy uint8
```

Constants:

- `CopySymlinkPreserve`: recreate symlinks as symlinks using the raw source target string
- `CopySymlinkFollow`: copy the symlink target payload instead of the symlink entry
- `CopySymlinkReject`: fail when a symlink is encountered

### `OpenPolicy`

```go
type OpenPolicy uint8
```

Description:

- creation policy used by `File` open helpers

Constants:

- `OpenExisting`: add no creation flags; the file must already exist unless the explicit open flags allow otherwise
- `OpenOrCreate`: add `os.O_CREATE`
- `OpenOrCreateExclusive`: add `os.O_CREATE | os.O_EXCL`

Notable behavior:

- `OpenRead`, `OpenWrite`, `OpenRewrite`, `OpenReadWrite`, `OpenReadRewrite`, `OpenAppend`, `OpenReadAppend`, `OpenRewriteAppend`, and `OpenReadRewriteAppend` combine their fixed access flags with the flags selected by `OpenPolicy`
- `OpenFile` accepts explicit flags and is the lower-level escape hatch for open modes not covered by the named helpers
- when the final flags include `os.O_CREATE`, parent directories are created with `Context.DirMode` before opening the file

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

- policy object for package-level and `File` concat helpers

Fields:

- `Header`: bytes written once before any entries
- `Footer`: bytes written once after all entries and any final separator
- `Separator`: bytes written between entries
- `FinalSeparator`: also writes `Separator` after the final entry when at least one entry exists
- `EntryPrefix`: bytes written before each entry payload
- `EntrySuffix`: bytes written after each entry payload

Notable behavior:

- package-level `Concat*` helpers return buffered output in memory
- `File.Concat*` helpers write only after all inputs have been read and concatenated successfully

### `TransformFunc`

```go
type TransformFunc func(dst io.Writer, src io.Reader) error
```

Description:

- streaming callback used by package-level and `File` transform helpers

Notable behavior:

- package-level `Transform*` helpers buffer complete transformed output in memory and return it
- `File.Transform*` helpers rewrite the destination only after the transform succeeds

### `FileFingerprint`

```go
type FileFingerprint struct{}
```

Description:

- stateful observer for a `File` that tracks current and previous successful metadata and content observations for cheap change detection

Methods:

- `File() File`: returns the bound file handle
- `ScanMetadata() (DiskState, error)`: refreshes size and modification-time observation state from `os.Stat`
- `ScanContent() (DiskState, error)`: refreshes SHA-256 checksum observation state and also refreshes metadata; acquisition is not atomic
- `Scan() (DiskState, error)`: refreshes both metadata and content observations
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
- `Exists() bool`
- promoted raw `File` helpers such as `Stat`, `Lstat`, `Chmod`, `Chtimes`, `Open*`, `Append*`, `Concat*`, `Inspect`, `Match`, `MatchIfExists`, `InspectTokens`, `MatchTokens`, `MatchTokensIfExists`, `InspectLines`, `MatchLines`, `MatchLinesIfExists`, `Transform*`, `Hash`, `HashHex`, `ReadBytes`, `WriteBytes`, and `CopyTo*`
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
- `ReadBytes() ([]byte, error)`
- `ReadBytesIfExists() ([]byte, bool, error)`
- `WriteBytes(data []byte, ctx Context) error`
- `DeleteIfExists(ctx Context) error`
- `CopyToPath(path string, opts CopyOptions) error`
- `CopyToFile(dst File, opts CopyOptions) error`
- `CopyIntoDir(dir Dir, opts CopyOptions) error`
- `Validate(opts ValidateOptions) error`: validates executable file shape and validation-path policy
- `Ensure(ctx Context) error`: creates the file and ensures executable permissions
- `EnsureExecutable(ctx Context) error`: same executable materialization behavior as `Ensure`
- `IsExecutable() bool`: reports whether the current target is an executable regular file
- `Command(ctx context.Context, opts RunOptions) *exec.Cmd`: builds an `exec.Cmd`
- `Run(ctx context.Context, opts RunOptions) error`: runs the executable
- `Output(ctx context.Context, opts RunOptions) ([]byte, error)`: runs and captures stdout
- `CombinedOutput(ctx context.Context, opts RunOptions) ([]byte, error)`: runs and captures combined stdout and stderr
- `EnsureWithResult(ctx Context) (ResultCode, error)`: ensures the executable node and returns its outcome without reporting

Notable behavior:

- `Ensure` and `EnsureExecutable` apply `Context.ExecMode`, or `FileMode` with execute bits added when `ExecMode` is zero
- mutating `Exec` operations reject symlink leaves and reject symlink parents by default; set `Context.PathSafetyPolicy` to `PathSafetyFollowSymlinks` to opt in to path-following behavior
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
- `Exists() bool`: reports whether a symlink exists at the path
- `Stat() (os.FileInfo, error)`: returns `os.Lstat` for the symlink path, including dangling links
- `Readlink() (string, error)`: returns `os.Readlink` for the symlink path
- `Target() (string, bool)`: returns the cached raw symlink target string
- `MustTarget() string`: returns the cached target string or panics when it is absent
- `SetTarget(target string)`: stores a raw symlink target string in memory and marks it dirty
- `SetDefaultTarget(target string) bool`: sets the target only when it is currently absent
- `HasTarget() bool`: reports whether a target string is currently cached
- `HasContent() bool`: same cached-target check used by the generic load/sync contracts
- `ClearTarget()`: drops the cached target string
- `ResolvedTargetPath() (string, bool)`: resolves the cached target against the link's parent directory when it is relative
- `TargetExists() (bool, error)`: reports whether the resolved target currently exists
- `IsDangling() (bool, error)`: reports whether the cached target is currently missing
- `Delete(ctx Context) error`: removes the symlink when it exists
- `Validate(opts ValidateOptions) error`: validates that the path is either missing or a symlink and that validation policy accepts the path shape
- `AsFileLink(policy PathSafetyPolicy) (FileLink, error)` and `AsDirLink(policy PathSafetyPolicy) (DirLink, error)`: validate and narrow without loading
- `Load(ctx Context) (ResultCode, error)`: reads the raw symlink target under the selected policies
- `Unload()`: drops the cached target string without touching disk
- `Discover() (DiskState, error)`: observes the symlink's presence on disk without loading a new target
- `Scan() (DiskState, error)`: observes the symlink's presence on disk without changing cached memory content
- `Sync(ctx Context) (ResultCode, error)`: creates or rewrites the symlink from the cached target string when policy allows
- `DiskState() DiskState`: returns the cached disk state
- `MemoryState() MemoryState`: returns the cached memory state
- `HasKnownDiskState() bool`: reports whether disk state has been observed
- `WasObservedOnDisk() bool`: reports whether the last disk observation found a symlink
- `HasBeenLoaded() bool`: reports whether target state has been loaded, synced, or dirtied in memory
- `IsDirty() bool`: reports whether the cached target has been modified in memory since load or sync

Notable behavior:

- `Exists` uses `os.Lstat`, so dangling symlinks still count as existing
- `Load` succeeds for dangling symlinks because `os.Readlink` returns the raw target string
- `Scan`, `Discover`, and `Load` fail when the path exists but is not a symlink
- `Sync` manages only the symlink entry at `Path()` and its parent directory
- `Link` has no ensure operation; materialize it by calling `Sync` after setting a target

### `FileLink`

```go
type FileLink struct{}
```

Description:

- symlink wrapper that exposes the resolved target as a `File` handle

Methods:

- all promoted `Link` methods
- `Validate(opts ValidateOptions) error`: validates the link entry plus resolved target file type when a target is cached
- `TargetFile(policy PathSafetyPolicy) (File, error)`: validates and resolves the cached target to a `File` handle
- `MustTargetFile(policy PathSafetyPolicy) File`: panicking version of `TargetFile`

### `DirLink`

```go
type DirLink struct{}
```

Description:

- symlink wrapper that exposes the resolved target as a `Dir` handle

Methods:

- all promoted `Link` methods
- `Validate(opts ValidateOptions) error`: validates the link entry plus resolved target directory type when a target is cached
- `TargetDir(policy PathSafetyPolicy) (Dir, error)`: validates and resolves the cached target to a `Dir` handle
- `MustTargetDir(policy PathSafetyPolicy) Dir`: panicking version of `TargetDir`
Typed link conversions validate the link and any cached target. Target access validates the cached target and fails if
none is cached; missing filesystem entries are allowed. Validation follows the configured path-safety policy; it is not a guarantee against filesystem
changes after validation.

### `RunOptions`

```go
type RunOptions struct {
	Dir         string
	Args        []string
	Env         []string
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	Interpreter []string
}
```

Fields:

- `Dir`: working directory for the spawned process
- `Args`: arguments passed to the executable or interpreter invocation
- `Env`: additional environment variables appended to the current process environment
- `Stdin`: reader connected to process stdin
- `Stdout`: writer connected to process stdout
- `Stderr`: writer connected to process stderr
- `Interpreter`: command prefix used to invoke the file through another program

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
- `Exists() bool`: reports whether the slot root exists on disk
- `Root() Dir`: returns the slot root as a `Dir`
- `Len() int`: returns the number of cached items
- `Has(name string) bool`: reports whether a named child directory exists on disk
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
- `Require(name string) (*T, error)`: returns an item only when the child root already exists on disk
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
- `Exists() bool`: reports whether the slot root exists on disk
- `Root() Dir`: returns the slot root as a `Dir`
- `Len() int`: returns the number of cached items
- `Has(name string) bool`: reports whether a named child file exists on disk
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
- `Require(name string) (*T, error)`: returns an item only when the child file already exists on disk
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
- `Exists() bool`: reports whether the slot root exists on disk
- `Root() Dir`: returns the slot root as a `Dir`
- `Len() int`: returns the number of cached items
- `Has(name string) bool`: reports whether a named child symlink exists on disk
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
- `Add(name string, ctx Context) (*T, error)`: ensures the slot root, composes the link item, and caches it
- `Require(name string) (*T, error)`: returns an item only when the child symlink already exists on disk
- `Ensure(ctx Context) error`: ensures the slot root directory

Notable behavior:

- `T` is restricted to the built-in link family: `Link`, `FileLink`, or `DirLink`
- `At` composes items relative to `slotRoot/<name>` and caches them
- `Add` ensures the slot root and obtains or composes/caches the link without materializing it; call `Sync` on the link
- `Delete` removes only symlink entries and returns an error when a non-symlink entry exists at the child path
- item names must identify a single direct child; empty, absolute, dot, dot-dot, and separator-containing names are rejected
- `Len`, `Entries`, `All`, and `Keys` are cache-based; they do not list the filesystem directly
- A present `Get` and a successful `At`, `Add`, or `Require` return non-nil pointers; enumeration returns the original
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
	ObservationPolicy ObservationPolicy
	ConflictPolicy ConflictPolicy
	RefreshStalePolicy RefreshStalePolicy
	RefreshContentPolicy RefreshContentPolicy
	LoadStalePolicy LoadStalePolicy
	LoadUnaccountedPolicy LoadUnaccountedPolicy
	SaveExistingPolicy SaveExistingPolicy
	DirMode          os.FileMode
	FileMode         os.FileMode
	ExecMode         os.FileMode
	EnsurePolicy     EnsurePolicy
	SyncPolicy       SyncPolicy
	PathSafetyPolicy PathSafetyPolicy
	WritePolicy       WritePolicy
	TempFilePlacement TempFilePlacement
	TempDir           Dir
	Reporter         Reporter
}
```

Fields:

- `DirMode`: mode used when creating directories
- `FileMode`: mode used when creating regular files
- `ExecMode`: mode used when creating or ensuring `Exec` files
- `EnsurePolicy`: selects which node kinds node-level `Ensure` may materialize
- `SyncPolicy`: selects which stateful memory states node-level `Sync` may write, with optional disk-state filters
- `PathSafetyPolicy`: controls whether mutating typed filesystem operations reject symlink parents during path resolution
- `WritePolicy`: selects direct rewrites or per-file atomic replacement for `File.WriteBytes`
- `TempFilePlacement`: selects where atomic writes create their temporary file
- `TempDir`: custom staging directory used when `TempFilePlacement` is `TempFileDir`
- `Reporter`: optional sink for caller-recorded path-level results; node operations do not invoke it automatically

### `DefaultContext`

Type:

```go
var DefaultContext Context
```

Default value:

```go
Context{
	ObservationPolicy: ObserveAll,
	ConflictPolicy: ConflictFail,
	RefreshStalePolicy: RefreshStaleMark,
	RefreshContentPolicy: RefreshContentOff,
	LoadStalePolicy: LoadStaleIgnore,
	LoadUnaccountedPolicy: LoadUnaccountedIgnore,
	SaveExistingPolicy: SaveExistingOverwrite,
	DirMode:          0o755,
	FileMode:         0o644,
	ExecMode:         0o755,
	EnsurePolicy:     EnsureAll,
	SyncPolicy:       SyncRewrite,
	PathSafetyPolicy: PathSafetyRejectSymlinkParents,
	WritePolicy:      WriteDirect,
	TempFilePlacement: TempFileSystem,
}
```

### `DefaultCopyOptions`

Type:

```go
var DefaultCopyOptions CopyOptions
```

Default value:

```go
CopyOptions{
	Overwrite:        CopyOverwriteFail,
	Symlinks:         CopySymlinkPreserve,
	PathSafetyPolicy: PathSafetyRejectSymlinkParents,
	PreserveMode:     true,
}
```

### `PathSafetyPolicy`

```go
type PathSafetyPolicy uint8
```

Constants:

- `PathSafetyRejectSymlinkParents`: reject existing symlink parents during mutating path resolution
- `PathSafetyFollowSymlinks`: preserve path-following behavior for mutating operations

### `WritePolicy`

```go
type WritePolicy uint8
```

Constants:

- `WriteDirect`: rewrite the destination path directly
- `WriteAtomicReplace`: write to a temporary file, then atomically replace the destination when the filesystem can guarantee an atomic rename

Atomic replacement is per-file only. It is not a multi-file transaction and does
not roll back earlier successful writes when a later write fails.

### `TempFilePlacement`

```go
type TempFilePlacement uint8
```

Constants:

- `TempFileSystem`: create temporary files in the system temp directory
- `TempFileDir`: create temporary files in `Context.TempDir`
- `TempFileAdjacent`: create temporary files next to the destination file

`DefaultContext` explicitly selects `TempFileSystem`. It avoids temp files beside watched
destinations. If the temp file cannot be atomically renamed over the destination,
the write fails with corrective actions instead of falling back to adjacent temp
files.

Zero is unspecified for path safety, write, staging, and Ensure policies; operations reject invalid relevant selections.
Irrelevant selections are ignored. Policies for future deep operations do not implement those operations.

### `EnsurePolicy`

```go
type EnsurePolicy uint8
```

Constants:

- `EnsureDirs`: include raw directories
- `EnsureFiles`: include raw files
- `EnsureExecs`: include executable files
- `EnsureSyncables`: include syncable stateful wrappers such as `Format`
- `EnsureAll`: historical ensure behavior
- `EnsureScaffold`: raw `Dir`, `File`, and `Exec` scaffolding only
- `EnsureNone`: explicit no-op ensure policy

Methods:

- `Allow(bits EnsurePolicy) EnsurePolicy`: enables public ensure-policy bits
- `Deny(bits EnsurePolicy) EnsurePolicy`: disables public ensure-policy bits
- `Has(bits EnsurePolicy) bool`: reports whether all requested public bits are enabled

### `SyncPolicy`

```go
type SyncPolicy uint8
```

Constants:

- `SyncOnLoaded`: include `MemoryLoaded`
- `SyncOnSynced`: include `MemorySynced`
- `SyncOnDirty`: include `MemoryDirty`
- `SyncOnDiskUnknown`: include `DiskUnknown`
- `SyncOnDiskMissing`: include `DiskMissing`
- `SyncOnDiskPresent`: include `DiskPresent`
- `SyncRewrite`: include loaded, synced, and dirty states
- `SyncIfDirty`: include only dirty state
- `SyncIfUnsynced`: include loaded and dirty states
- `SyncIfMissing`: include any writable memory state, but only when the last known disk state is missing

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
- `MemorySynced`: in-memory content was written to disk by Conduit
- `MemoryDirty`: in-memory content was set or changed after load or sync

### `ValidateOptions`

```go
type ValidateOptions struct {
	Reporter Reporter
	PathSafetyPolicy PathSafetyPolicy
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

- `OpEnsure`
- `OpLoad`
- `OpDiscover`
- `OpScan`
- `OpSync`
- `OpValidate`

Methods:

- `String() string`: returns the lowercase operation name used in reports

### `ResultCode`

```go
type ResultCode uint8
```

Constants:

- ensure results: `EnsureEnsured`, `EnsureSkippedPolicy`, `EnsureFailed`
- load results: `LoadLoaded`, `LoadMissing`, `LoadTraversed`, `LoadNotApplicable`, `LoadFailed`
- discover results: `DiscoverPresent`, `DiscoverMissing`, `DiscoverTraversed`, `DiscoverNotApplicable`, `DiscoverFailed`
- scan results: `ScanPresent`, `ScanMissing`, `ScanTraversed`, `ScanNotApplicable`, `ScanFailed`
- sync results: `SyncWritten`, `SyncTraversed`, `SyncNotApplicable`, `SyncSkippedNoContent`, `SyncSkippedPolicy`, `SyncFailed`
- validate results: `ValidateOK`, `ValidateTraversed`, `ValidateNotApplicable`, `ValidateFailed`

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
- `Get() (T, bool)`: returns the cached typed value, if any
- `MustGet() T`: returns the cached value or panics when absent
- `Set(value T)`: replaces cached content and marks memory state dirty
- `SetDefault(value T) bool`: stores a default value only when no content is cached
- `Clear()`: clears cached content and resets memory state to unknown
- `Delete(ctx Context) error`: removes the file from disk, clears cached content, and marks disk state missing
- `Write(value T, ctx Context) error`: marshals and writes a supplied value directly without changing cached state
- `Read() (T, error)`: reads and unmarshals from disk without changing cached state
- `ReadIfExists() (T, bool, error)`: reads and unmarshals when the file exists
- `LoadOrInit(defaultValue T, ctx Context) (ResultCode, error)`: loads or, on stale-clear, clears and stores a default
- `EnsureWithResult(ctx Context) (ResultCode, error)`: ensures the backing file when `ctx.EnsurePolicy` includes syncable
  nodes, returning its outcome without reporting
- `Save(ctx Context) error`: writes the cached value and marks memory state synced
- `Load(ctx Context) (ResultCode, error)`: loads content under stale and conflict policies
- `HasContent() bool`: reports whether a value is currently cached
- `Unload()`: clears cached content and resets memory state to unknown
- `Discover() (DiskState, error)`: refreshes disk-state metadata without replacing cached content
- `Sync(ctx Context) (ResultCode, error)`: writes cached content when present and allowed by `ctx.SyncPolicy`
- `DiskState() DiskState`: returns current disk-state metadata
- `MemoryState() MemoryState`: returns current memory-state metadata
- `HasKnownDiskState() bool`: reports whether disk state is not unknown
- `WasObservedOnDisk() bool`: reports whether the last known disk state is present
- `HasBeenLoaded() bool`: reports whether memory state has reached loaded, synced, or dirty
- `IsDirty() bool`: reports whether memory state is dirty
- `Scan() (DiskState, error)`: refreshes disk-state metadata without replacing cached content

### `Interfaces`

```go
type Node interface {
	Path() string
	Exists() bool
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
type Discoverable interface {
	Discover() (DiskState, error)
}
```

```go
type Syncer interface {
	Sync(ctx Context) (ResultCode, error)
}
```

```go
type Scannable interface {
	Scan() (DiskState, error)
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

`Syncer` describes a node-level operation; no public recursive sync walker is provided.
Local node operations do not recurse through cached members.
Invoke the relevant operation explicitly on the items you obtain.

## Functions

### `ConcatReaders`

```go
func ConcatReaders(opts ConcatOptions, srcs ...io.Reader) ([]byte, error)
```

Description:

- reads sources in order and returns the complete concatenated output in memory

Notable behavior:

- returns an error when any source reader is nil or fails while reading
- applies `Header`, `Footer`, `Separator`, `FinalSeparator`, `EntryPrefix`, and `EntrySuffix` from `ConcatOptions`

### `ConcatBytes`

```go
func ConcatBytes(opts ConcatOptions, srcs ...[]byte) []byte
```

Description:

- returns the complete concatenated byte output in memory

### `ConcatStrings`

```go
func ConcatStrings(opts ConcatOptions, srcs ...string) string
```

Description:

- returns the complete concatenated string output in memory

### `TransformReader`

```go
func TransformReader(src io.Reader, transform TransformFunc) ([]byte, error)
```

Description:

- applies `transform` to `src` and returns the complete transformed output in memory

Notable behavior:

- returns an error when `src` or `transform` is nil
- the transform receives streaming interfaces, but the helper buffers all output before returning

### `TransformBytes`

```go
func TransformBytes(data []byte, transform TransformFunc) ([]byte, error)
```

Description:

- applies `transform` to byte data and returns transformed bytes in memory

### `TransformString`

```go
func TransformString(data string, transform TransformFunc) (string, error)
```

Description:

- applies `transform` to string data and returns transformed text in memory

### `InspectFunc`

```go
type InspectFunc func(src io.Reader) error
```

Description:

- inspects streamed content from `src`

### `MatchFunc`

```go
type MatchFunc func(src io.Reader) (bool, error)
```

Description:

- matches streamed content from `src`

### `TokenOptions`

```go
type TokenOptions struct {
	Split         bufio.SplitFunc
	InitialBuffer []byte
	MaxTokenSize  int
}
```

Description:

- configures token-oriented inspection and matching helpers built on `bufio.Scanner`

Fields:

- `Split bufio.SplitFunc`: selects tokenization; nil uses `bufio.ScanLines`
- `InitialBuffer []byte`: optional initial scanner buffer
- `MaxTokenSize int`: optional maximum token size; zero uses the scanner default

### `InspectTokenFunc`

```go
type InspectTokenFunc func(token string) error
```

Description:

- inspects one scanned token

### `MatchTokenFunc`

```go
type MatchTokenFunc func(token string) (bool, error)
```

Description:

- matches one scanned token

### `InspectReader`

```go
func InspectReader(src io.Reader, inspect InspectFunc) error
```

Description:

- passes `src` to `inspect` without buffering the full content in memory

Notable behavior:

- returns an error when `src` or `inspect` is nil

### `InspectBytes`

```go
func InspectBytes(data []byte, inspect InspectFunc) error
```

Description:

- passes byte data to `inspect` without requiring a `File` handle

### `InspectString`

```go
func InspectString(data string, inspect InspectFunc) error
```

Description:

- passes string data to `inspect` without requiring a `File` handle

### `MatchReader`

```go
func MatchReader(src io.Reader, match MatchFunc) (bool, error)
```

Description:

- passes `src` to `match` without buffering the full content in memory

Notable behavior:

- returns an error when `src` or `match` is nil

### `MatchBytes`

```go
func MatchBytes(data []byte, match MatchFunc) (bool, error)
```

Description:

- passes byte data to `match` without requiring a `File` handle

### `MatchString`

```go
func MatchString(data string, match MatchFunc) (bool, error)
```

Description:

- passes string data to `match` without requiring a `File` handle

### `InspectTokensReader`

```go
func InspectTokensReader(src io.Reader, opts TokenOptions, inspect InspectTokenFunc) error
```

Description:

- scans `src` into tokens and passes them to `inspect`

Notable behavior:

- returns an error when `src` or `inspect` is nil
- returns an error when `opts.MaxTokenSize` is negative

### `InspectTokensBytes`

```go
func InspectTokensBytes(data []byte, opts TokenOptions, inspect InspectTokenFunc) error
```

Description:

- scans byte data into tokens and passes them to `inspect`

### `InspectTokensString`

```go
func InspectTokensString(data string, opts TokenOptions, inspect InspectTokenFunc) error
```

Description:

- scans string data into tokens and passes them to `inspect`

### `MatchTokensReader`

```go
func MatchTokensReader(src io.Reader, opts TokenOptions, match MatchTokenFunc) (bool, error)
```

Description:

- scans `src` into tokens and passes them to `match` until one matches or scanning ends

Notable behavior:

- returns an error when `src` or `match` is nil
- returns an error when `opts.MaxTokenSize` is negative

### `MatchTokensBytes`

```go
func MatchTokensBytes(data []byte, opts TokenOptions, match MatchTokenFunc) (bool, error)
```

Description:

- scans byte data into tokens and passes them to `match`

### `MatchTokensString`

```go
func MatchTokensString(data string, opts TokenOptions, match MatchTokenFunc) (bool, error)
```

Description:

- scans string data into tokens and passes them to `match`

### `InspectLinesReader`

```go
func InspectLinesReader(src io.Reader, inspect InspectTokenFunc) error
```

Description:

- scans `src` line by line and passes each line to `inspect`

### `InspectLinesBytes`

```go
func InspectLinesBytes(data []byte, inspect InspectTokenFunc) error
```

Description:

- scans byte data line by line and passes each line to `inspect`

### `InspectLinesString`

```go
func InspectLinesString(data string, inspect InspectTokenFunc) error
```

Description:

- scans string data line by line and passes each line to `inspect`

### `MatchLinesReader`

```go
func MatchLinesReader(src io.Reader, match MatchTokenFunc) (bool, error)
```

Description:

- scans `src` line by line and passes each line to `match`

### `MatchLinesBytes`

```go
func MatchLinesBytes(data []byte, match MatchTokenFunc) (bool, error)
```

Description:

- scans byte data line by line and passes each line to `match`

### `MatchLinesString`

```go
func MatchLinesString(data string, match MatchTokenFunc) (bool, error)
```

Description:

- scans string data line by line and passes each line to `match`

### `HashReader`

```go
func HashReader(src io.Reader, h hash.Hash) ([]byte, error)
```

Description:

- reads `src` into `h` and returns digest bytes

Notable behavior:

- resets `h` before hashing
- returns an error when `src` or `h` is nil

### `HashBytes`

```go
func HashBytes(data []byte, h hash.Hash) []byte
```

Description:

- returns digest bytes for `data`

Notable behavior:

- resets `h` before hashing
- `h` must not be nil

### `HashString`

```go
func HashString(data string, h hash.Hash) []byte
```

Description:

- returns digest bytes for `data`

### `HashHexReader`

```go
func HashHexReader(src io.Reader, h hash.Hash) (string, error)
```

Description:

- reads `src` into `h` and returns the digest as lowercase hex

### `HashHexBytes`

```go
func HashHexBytes(data []byte, h hash.Hash) string
```

Description:

- returns the digest for `data` as lowercase hex

### `HashHexString`

```go
func HashHexString(data string, h hash.Hash) string
```

Description:

- returns the digest for `data` as lowercase hex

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
