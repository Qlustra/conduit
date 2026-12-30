# States usage

Conduit's stateful file wrappers track two independent state axes:

- disk state: what the file layer currently knows about the filesystem
- memory state: what the wrapper currently knows about its in-memory value

This applies directly to `Format[T]` and therefore to `JSONFile[T]`, `YAMLFile[T]`, `TOMLFile[T]`, and `EnvFile`. `TextTemplate[C]` uses the same file-state model for rendered text, and `Link` uses the same disk and memory enums for cached symlink targets.

The important rule is that these axes are deliberately separate. A memory operation does not automatically rewrite disk knowledge, and a disk observation does not automatically replace in-memory content.

## Why the model is split

Conduit avoids implicit reconciliation.

That means a typed file can legitimately be in states like:

- disk present, memory unknown: the file exists, but you have not loaded it
- disk present, memory dirty: you know the file exists, but your in-memory value has diverged from disk
- disk missing, memory dirty: you have prepared a value in memory, but have not written it yet

Those combinations are expected. `Load`, `Observe`, `Set`, and `Save` are distinct operations, not a hidden merge process.

## Disk state

Disk state records the last established evidence about the file, not live truth about the filesystem.
It can become stale after external changes or a write attempt.

Values:

- `DiskUnknown`: no observation has been made yet, or composition reset the state
- `DiskMissing`: the file was checked and was not present
- `DiskPresent`: the file was checked and was present

How disk state changes:

- `ComposeLayout` or `ComposePath` resets it to `DiskUnknown`
- `Observe` sets it to `DiskMissing` or `DiskPresent`
- `Load` sets it to `DiskMissing` or `DiskPresent`
- `Save` acquires fresh evidence; a successful write is followed by another observation
- `Delete` sets it to `DiskMissing`
- `Clear` and `Unload` do not change it
- `Set` does not change it

Failed observation preserves earlier evidence; it does not turn an error into absence or unknown state.
Save publishes its successful pre-decision observation even if a later effect fails, and publishes a post-write
observation only when that acquisition succeeds. A failed post-write observation leaves the earlier evidence and
protective baseline intact and does not sync memory, even if the write changed disk.
Direct `Format.Write` performs no observation and leaves the record unchanged on success or failure.
The operation result reports the outcome; the retained record reports what was last established.
The observation transitions below also apply to successful observations performed inside Load and Save.

```mermaid
stateDiagram
  [*] --> DiskUnknown
  DiskUnknown --> DiskMissing: Observe(ctx) missing / successful Delete(ctx)
  DiskUnknown --> DiskPresent: Observe(ctx) present
  DiskMissing --> DiskMissing: Observe(ctx) missing / successful Delete(ctx)
  DiskMissing --> DiskPresent: Observe(ctx) present
  DiskPresent --> DiskMissing: Observe(ctx) missing / successful Delete(ctx)
  DiskPresent --> DiskPresent: Observe(ctx) present
```

## Memory state

Memory state describes the state of in-memory intent, independently of whether a cached value is present.

Values:

- `MemoryUnknown`: no meaningful in-memory content is currently loaded
- `MemoryLoaded`: content was loaded from disk
- `MemorySynced`: Save fulfilled intent by applying and observing a write, or by verifying it was already satisfied;
  it does not require cached content or prove equality with current disk state
- `MemoryDirty`: content exists in memory and has been set or changed since the last load or sync

How memory state changes:

- `ComposeLayout` or `ComposePath` resets it to `MemoryUnknown`
- `Load` sets it to `MemoryLoaded` when the file exists
- `Load` clears it on a missing file only when stale-clear is selected
- `LoadOrInit` sets it to `MemoryDirty` only when the file is missing and the default is installed in memory
- `Set` sets it to `MemoryDirty`
- applied `Save` sets it to `MemorySynced` after successful post-write observation; verified fulfillment does so without a write
- `Clear`, `Unload`, and `Delete` set it to `MemoryUnknown`
- `Observe` does not change it
- `Save` without cached content intends empty bytes; syncing does not create a cached value
- a policy-preserved or failed Save leaves memory unchanged

`HasKnownMemoryState` tests whether memory state is not unknown; it does not imply a disk read or a cached value.
Use `HasContent` for presence.

```mermaid
stateDiagram
  [*] --> MemoryUnknown
  MemoryUnknown --> MemoryLoaded: Load() present
  MemoryUnknown --> MemoryDirty: Set() / LoadOrInit() missing
  MemoryUnknown --> MemorySynced: Save() empty intent
  MemoryLoaded --> MemoryLoaded: Load() present
  MemoryLoaded --> MemoryUnknown: Load stale-clear / Clear() / Unload() / Delete(ctx)
  MemoryLoaded --> MemoryDirty: Set()
  MemoryLoaded --> MemorySynced: Save()
  MemoryDirty --> MemoryDirty: Set() / LoadOrInit() missing
  MemoryDirty --> MemoryLoaded: Load present and permitted
  MemoryDirty --> MemoryUnknown: Load stale-clear / Clear() / Unload() / Delete(ctx)
  MemoryDirty --> MemorySynced: Save()
  MemorySynced --> MemoryDirty: Set()
  MemorySynced --> MemoryLoaded: Load() present
  MemorySynced --> MemoryUnknown: Load stale-clear / Clear() / Unload() / Delete(ctx)
  MemorySynced --> MemorySynced: Save()
```

## Operation summary

The table below focuses on `Format[T]` behavior.

| Operation                 | Disk state effect   | Memory state effect   | Content effect                  |
|---------------------------|---------------------|-----------------------|---------------------------------|
| `ComposeLayout` / `ComposePath` | reset to unknown    | reset to unknown      | clears content                  |
| `Observe(ctx)` present    | set to present      | unchanged             | unchanged                       |
| `Observe(ctx)` missing    | set to missing      | unchanged             | unchanged                       |
| `Load(ctx)` present        | set to present      | policy-dependent      | load or preserve cached content |
| `Load(ctx)` missing        | set to missing      | policy-dependent      | preserve, clear, or fail        |
| `LoadOrInit()` present     | set to present      | policy-dependent      | load or preserve cached content |
| `LoadOrInit()` missing     | set to missing      | policy-dependent      | clear and initialize, preserve, or fail |
| `Set(value)`              | unchanged           | set to dirty          | replace content in memory       |
| `Save()` with content     | observed            | synced on success     | write or verify content         |
| `Save()` without content  | observed            | synced on success     | write or verify empty bytes; cache remains absent |
| `Clear()`                 | unchanged           | set to unknown        | clear content                   |
| `Unload()`                | unchanged           | set to unknown        | clear content                   |
| `Delete(ctx)`             | set to missing      | set to unknown        | delete file and clear content   |

## Important behaviors

### `Observe` preserves memory

`Observe` updates disk evidence according to context, without changing memory or the protective baseline.

If you already have a dirty in-memory value, `Observe` does not overwrite it:

```go
svc.Config.Set(ServiceConfig{Name: "preview", Port: 3000})
_, _ = svc.Config.Observe(layout.DefaultContext())
```

After this:

- disk state records whether the file existed when successfully observed
- memory state is still dirty
- the in-memory value is still `preview:3000`

`Observe` and `Save` are local node operations. Deep `conduit.Status`, `Load`, and `Save` traverse existing cached topology.

### `Load` protects memory according to policy

`Load` detects divergent dirty content by comparing encoded cache intent to disk bytes. The selected conflict policy
fails, preserves memory, or permits disk content to replace it. Missing sources are ignored, cleared, or rejected by policy:

```go
result, err := svc.Config.Load(layout.DefaultContext())
```

DefaultContext() ignores a missing source and preserves its cache. Explicit stale-clear clears even dirty content.

### `LoadOrInit` keeps disk and memory separate

`LoadOrInit(defaultValue, ctx)` is not a write and honors the same Load policies.

When the file is missing and stale-clear is selected, it:

1. observes disk as missing
2. installs the default into memory
3. marks memory dirty

Stale-ignore instead preserves the existing cache (including an empty cache) and returns `LoadPreservedMissing`;
stale-fail returns an error. Stale-clear replaces even a dirty cached value.

That means the resulting combination is intentionally:

- disk missing
- memory dirty

The default is only written if you later call `Save` on that format.

### `Save` retains independent protective evidence

Save compares a fresh observation with its retained baseline before a needed mutation. An actual payload comparison that
verifies intended content completes without writing, even if the old baseline differs. Observations and payload reads are
independent acquisitions, not an atomic snapshot. Manual baseline acceptance does not synchronize memory.

### `Clear` and `Unload` only affect memory

Both operations clear cached content and reset memory state to unknown.

They do not erase the last known disk observation. If the file was previously known to be present, disk state stays present.

### `Delete` is stronger than `Clear`

`Delete` removes the file from disk if it exists, clears memory, and marks disk state missing.

That makes it the only state-changing operation here that explicitly updates both axes toward absence.

## Common state combinations

| Disk    | Memory   | Meaning                                                  |
|---------|----------|----------------------------------------------------------|
| unknown | unknown  | freshly composed, or state was reset                     |
| present | unknown  | observed on disk, not currently loaded                   |
| present | loaded   | loaded from disk and unchanged since load                |
| present | synced   | intent written and observed, or verified already present |
| present | dirty    | last observed present; cached intent was set or changed   |
| missing | unknown  | last established absent; memory state unknown            |
| missing | dirty    | last established absent; cached intent was set or changed |

## Relationship to the API docs

For the raw method list, see [Formats API](../api/formats.md).

For conceptual guidance on typed files more broadly, see [Formats usage](formats.md).
