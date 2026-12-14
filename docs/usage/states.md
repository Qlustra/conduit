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

Those combinations are expected. `Load`, `Observe`, `Set`, and `Sync` are distinct operations, not a hidden merge process.

## Disk state

Disk state answers one question: what do we currently know about the file on disk?

Values:

- `DiskUnknown`: no observation has been made yet, or composition reset the state
- `DiskMissing`: the file was checked and was not present
- `DiskPresent`: the file was checked and was present

How disk state changes:

- `ComposeLayout` or `ComposePath` resets it to `DiskUnknown`
- `Observe` sets it to `DiskMissing` or `DiskPresent`
- `Load` sets it to `DiskMissing` or `DiskPresent`
- `Save` and successful `Sync` set it to `DiskPresent`
- `Delete` sets it to `DiskMissing`
- `Clear` and `Unload` do not change it
- `Set` does not change it

```mermaid
stateDiagram
  [*] --> DiskUnknown
  DiskUnknown --> DiskMissing: Observe(ctx) / Load() missing / Delete(ctx)
  DiskUnknown --> DiskPresent: Observe(ctx) / Load() present / Save()
  DiskMissing --> DiskMissing: Observe(ctx) / Load() missing / Delete(ctx)
  DiskMissing --> DiskPresent: Observe(ctx) / Load() present / Save()
  DiskPresent --> DiskMissing: Observe(ctx) / Load() missing / Delete(ctx)
  DiskPresent --> DiskPresent: Observe(ctx) / Load() present / Save()
```

## Memory state

Memory state answers a different question: what do we currently know about the in-memory value?

Values:

- `MemoryUnknown`: no meaningful in-memory content is currently loaded
- `MemoryLoaded`: content was loaded from disk
- `MemorySynced`: content was written to disk by Conduit
- `MemoryDirty`: content exists in memory and has been set or changed since the last load or sync

How memory state changes:

- `ComposeLayout` or `ComposePath` resets it to `MemoryUnknown`
- `Load` sets it to `MemoryLoaded` when the file exists
- `Load` clears it on a missing file only when stale-clear is selected
- `LoadOrInit` sets it to `MemoryDirty` only when the file is missing and the default is installed in memory
- `Set` sets it to `MemoryDirty`
- `Save` and successful `Sync` set it to `MemorySynced`
- `Clear`, `Unload`, and `Delete` set it to `MemoryUnknown`
- `Observe` does not change it
- `Sync` without content is a no-op, so state stays unchanged
- `Sync` with excluded memory or disk policy is also a no-op, so state stays unchanged

```mermaid
stateDiagram
  [*] --> MemoryUnknown
  MemoryUnknown --> MemoryLoaded: Load() present
  MemoryUnknown --> MemoryDirty: Set() / LoadOrInit() missing
  MemoryLoaded --> MemoryLoaded: Load() present
  MemoryLoaded --> MemoryUnknown: Load stale-clear / Clear() / Unload() / Delete(ctx)
  MemoryLoaded --> MemoryDirty: Set()
  MemoryLoaded --> MemorySynced: Save() / Sync()
  MemoryDirty --> MemoryDirty: Set() / LoadOrInit() missing
  MemoryDirty --> MemoryLoaded: Load present and permitted
  MemoryDirty --> MemoryUnknown: Load stale-clear / Clear() / Unload() / Delete(ctx)
  MemoryDirty --> MemorySynced: Save() / Sync()
  MemorySynced --> MemoryDirty: Set()
  MemorySynced --> MemoryLoaded: Load() present
  MemorySynced --> MemoryUnknown: Load stale-clear / Clear() / Unload() / Delete(ctx)
  MemorySynced --> MemorySynced: Save() / Sync()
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
| `Save()`                  | set to present      | set to synced         | write content to disk           |
| `Sync()` with content     | set to present      | set to synced         | write content to disk           |
| `Sync()` without content  | unchanged           | unchanged             | no-op                           |
| `Clear()`                 | unchanged           | set to unknown        | clear content                   |
| `Unload()`                | unchanged           | set to unknown        | clear content                   |
| `Delete(ctx)`             | set to missing      | set to unknown        | delete file and clear content   |

## Important behaviors

### `Observe` preserves memory

`Observe` updates disk evidence according to context, without changing memory or the protective baseline.

If you already have a dirty in-memory value, `Observe` does not overwrite it:

```go
svc.Config.Set(ServiceConfig{Name: "preview", Port: 3000})
_, _ = svc.Config.Observe(conduit.DefaultContext)
```

After this:

- disk state reflects whether the file exists
- memory state is still dirty
- the in-memory value is still `preview:3000`

`Observe` and `Sync` are local node operations. Deep `conduit.Status` and `conduit.Load` traverse existing cached topology.

### `Load` protects memory according to policy

`Load` detects divergent dirty content by comparing encoded cache intent to disk bytes. The selected conflict policy
fails, preserves memory, or permits disk content to replace it. Missing sources are ignored, cleared, or rejected by policy:

```go
result, err := svc.Config.Load(conduit.DefaultContext)
```

DefaultContext ignores a missing source and preserves its cache. Explicit stale-clear clears even dirty content.

### `LoadOrInit` keeps disk and memory separate

`LoadOrInit(defaultValue, ctx)` is not a write and honors the same Load policies.

When the file is missing and stale-clear is selected, it:

1. observes disk as missing
2. installs the default into memory
3. marks memory dirty

Stale-ignore instead preserves the existing cache (including an empty cache) and returns `EffectPreservedPolicy`;
stale-fail returns an error. Stale-clear replaces even a dirty cached value.

That means the resulting combination is intentionally:

- disk missing
- memory dirty

The default is only written if you later call `Save` or `Sync` on that format.

### `Save` and `Sync` are not identical

Both successful operations end in:

- disk present
- memory synced

The difference is precondition behavior:

- `Save` returns an error when no content is loaded
- `Sync` silently does nothing when no content is loaded
- `Sync` also silently does nothing when the current memory or disk state is excluded by `Context.SyncPolicy`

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
| present | synced   | written successfully by Conduit                          |
| present | dirty    | disk exists, but memory has diverged                     |
| missing | unknown  | confirmed absent and nothing loaded                      |
| missing | dirty    | default or new value prepared in memory, not yet written |

## Relationship to the API docs

For the raw method list, see [Formats API](../api/formats.md).

For conceptual guidance on typed files more broadly, see [Formats usage](formats.md).
