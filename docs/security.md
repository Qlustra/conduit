# Security & Safety Posture

Conduit is designed for **proportionate local safety**: preventing accidental data loss, path escape, filesystem kind confusion, silent clobbering, and structural impostors in local tooling, CLI applications, and workspace managers.

This document states clearly what Conduit guarantees, what it deliberately does **not** guarantee, and where caller trust boundaries sit.

---

## 1. Threat Model & Explicit Non-Goals

### What Conduit defends against
- **Accidental symlink-parent escape:** mutating, reading, inspecting, and executing through an unexpected symlinked parent directory when `policy.RejectSymlinkParents` is active (the default).
- **Filesystem kind confusion:** following a symlink leaf when operating on a `File`, `Dir`, or `Exec`; reading/copying special files (FIFOs, sockets, device nodes) that could hang or behave unexpectedly; or deleting/replacing a non-symlink through a `Link`.
- **Accidental CWD targeting:** empty root or unbound paths (`""`) never normalize to `"."` or operate on the process working directory.
- **Silent overwrites and lost edits:** `Format.Save` and `Link.Save` verify disk state against an independent protective `Baseline` and default to `policy.SaveExistingRequireBaseline` + `policy.ConflictFail`.
- **Silent policy defaults & global default tampering:** every policy enum in `package policy` rejects its zero value as unspecified, and `DefaultContext()`, `DefaultCopyOptions()`, and `DefaultRunOptions()` return fresh copies rather than mutable package globals.
- **Slot traversal & member-name escapes:** dynamic slot member names are restricted to a single direct child (rejecting empty names, `.`, `..`, path separators, NUL bytes, and Windows volume names).
- **Structural-typing impostors:** layout handler roles are compiler-sealed so user structs cannot accidentally or intentionally spoof built-in handlers through method-name coincidence.
- **Executable `$PATH` hijacking & flag injection:** relative `Exec` paths are normalized with `./` before invocation so managed files are never resolved from `$PATH` or parsed as interpreter flags (`-foo`).
- **Unbounded upward root discovery:** `recipe.Detect` (`DetectWalkUpward`) supports explicit `CeilingDirs` and defaults to stopping before crossing Unix filesystem/mount boundaries (`DiscoverAcrossFilesystem: false`).

### Explicit non-goals
- **No cross-file transactions:** Conduit does not provide multi-file atomic commits or rollback across an entire layout tree. Atomic replacement (`policy.WriteAtomicReplace`) is strictly per-file / per-symlink.
- **No descriptor-pinned (`openat2`) TOCTOU immunity against a hostile concurrent local attacker:** path-safety checks (`Lstat` + ancestor inspection + `os.SameFile` on reads) protect against accidental workspace hazards and casual races, not against a privileged or same-UID local adversary actively racing symlinks between syscalls.
- **No background reconciliation or file locking:** `Observation` and `Baseline` are point-in-time value snapshots, not advisory or mandatory OS locks.

---

## 2. Explicit Policy & Zero-Value Discipline

- **All 14 policy types in `package policy` reject zero (`0`) as unspecified.** Passing an uninitialized `layout.Context{}`, `layout.CopyOptions{}`, `layout.RunOptions{}`, or `policy.Open(0)` fails closed instead of silently applying hidden defaults.
- **Fresh default profiles:** `layout.DefaultContext()`, `layout.DefaultCopyOptions()`, and `layout.DefaultRunOptions()` are zero-argument functions returning fresh struct values, eliminating accidental process-global mutation of security defaults.
- **Uniform `Context` enforcement across `layout`:** every filesystem-touching method on `Dir`, `File`, `Exec`, `Link`, `Format`, `FileFingerprint`, and `Slot`/`FileSlot`/`LinkSlot` (including `Exists`, `Stat`, `ReadBytes`, `Read`, `List`, `ChangeTo`, `IsExecutable`, `Readlink`, `TargetExists`, `IsDangling`, `Has`, `Require`, and `Scan*`) takes `layout.Context` and enforces `ctx.PathSafetyPolicy` with no policy-free wrapper exceptions.
- **Upfront operation validation:** `Context.ValidateFor(op)` validates `Scope` and all policies relevant to `op` before any filesystem I/O:
  - `OpEnsure` is bitmask-aware (`policy.EnsureNone` skips unrelated policies; non-none validates `PathSafetyPolicy`; `EnsureFiles|EnsureExecs|EnsureStateful` validates write & atomic staging policies; `EnsureStateful` validates `ObservationPolicy`).
  - `OpSave` validates `ObservationPolicy`, `PathSafetyPolicy`, `SaveExistingPolicy`, `ConflictPolicy`, `WritePolicy`, and atomic staging (`TempFilePlacement`/`TempDir`) upfront before observing or touching disk.

---

## 3. Path Safety, Leaf Strictness, and Copy Hygiene

- **Parent path safety (`policy.PathSafety`):** `policy.RejectSymlinkParents` inspects existing ancestor segments via `os.Lstat` and rejects symlink parents before reading, writing, statting, or mutating. Opt into `policy.FollowSymlinks` explicitly when operating inside a legitimately symlinked root (for example, macOS `/var/folders/...` if paths are not first canonicalized with `filepath.EvalSymlinks`).
- **Strict leaf kind:**
  - `File`, `Exec`, and `Format` expect regular files; `Dir` expects directories; `Link` expects symlinks.
  - `File.ReadBytes`, `Format.Read`, `Format.Load`, `Observe`, and `FileFingerprint` inspect via `Lstat`, open the file, and verify the opened descriptor matches the inspected entry (`os.SameFile` + regular-file mode), preventing symlink-leaf following and blocking on FIFOs.
  - `Stat(ctx)` inspects via `fsys.Inspect` and enforces both `ctx.PathSafetyPolicy` and the handle's expected kind.
- **Empty paths:** `conduit.ComposeLayout("", &target)` returns an error (`path:""` struct field tags inside a layout with a non-empty root remain valid, and explicit `"."` remains valid). Constructors (`NewDir("")`, etc.) and `ComposePath("")` preserve `""` rather than normalizing to `"."`, and all filesystem operations and `Validate` methods reject empty paths.
- **Safe copying (`CopyToPath` / `CopyToDir` / `CopyIntoDir`):**
  - Enforces `PathSafetyPolicy` on both source and destination parents.
  - Canonicalizes real paths before checking self-containment so symlinked or mixed relative/absolute paths cannot trigger infinite recursive self-copies.
  - Rejects non-regular special files (FIFOs, sockets, devices) rather than hanging.
  - Uses `O_EXCL` under `policy.CopyOverwriteFail` and applies permissions via FD-based `Chmod`.

---

## 4. Atomic Replacement & Staging Hygiene

When `Context.WritePolicy` is `policy.WriteAtomicReplace`:
- Both file writes (`File.WriteBytes`, `Format.Save`, `Ensure` file creation) and symlink updates (`Link.Save`) stage a temporary file or symlink and replace the destination atomically via `os.Rename` (or create-only `os.Link` for `Ensure`).
- Under `policy.TempSystem` (the default) and `policy.TempDir`, Conduit creates a private per-operation `0700` staging directory (`os.MkdirTemp`) so staged payloads are never exposed with predictable names in shared temp directories, and removes both the staged entry and staging directory on success or failure (joining cleanup errors).
- On cross-device rename failure (`EXDEV`), Conduit returns an explicit actionable error rather than silently falling back to destination-adjacent temp files (avoiding unexpected watcher or upload debris next to managed files). Set `TempFilePlacement: policy.TempAdjacent` or `policy.TempDir` on the same filesystem explicitly when needed.

---

## 5. Protective Baselines & Conflict Semantics

- **Observation vs. Baseline asymmetry:** `Status`, `Load`, and `Refresh` publish fresh `Observation` evidence without silently advancing a node's protective `Baseline`. Failed reads or writes retain last-established evidence without erasing it.
- **Unbaselined existing entries on `Save`:** `DefaultContext()` uses `policy.SaveExistingRequireBaseline` + `policy.ConflictFail`.
  - Missing files are created cleanly.
  - Existing files whose on-disk bytes already match in-memory intent return `EffectAlreadySatisfied` and establish a baseline without writing.
  - Existing divergent files with no baseline (`DiskUnknown`) route through `ConflictPolicy` as `Unverifiable` (`ErrSaveUnverifiable` under `ConflictFail`, `EffectPreservedUnverifiable` under `ConflictPreferDiskState`, or write under `ConflictPreferMemoryState`), unless the caller explicitly selects `policy.SaveExistingOverwrite` or establishes a baseline via `AcceptBaseline`.
- **Recipe RMW & generation guards:**
  - `recipe.Update` and `recipe.UpdateLink` capture the `PhaseLoad` observation as a protective baseline right before `PhaseSave` *only* when the node had no prior baseline (protecting fresh-struct read-modify-write against concurrent edits without silently rebasing existing baselines or mutating baseline on failed edits/validations).
  - `recipe.Generate` respects `SaveExistingRequireBaseline` by default on fresh structs; pass `Force: true` or `policy.SaveExistingOverwrite` explicitly when a fresh process is expected to overwrite existing divergent `auto-generated` outputs.

---

## 6. Process Execution (`Exec`) & Root Discovery (`recipe.Detect`)

### `layout.Exec`
- **No `$PATH` hijacking or `-`-flag injection:** relative executable paths without a separator (e.g. `hook.sh`) or starting with `-` (e.g. `-script.sh`) are normalized with `./` before being passed to `os/exec` or appended after `RunOptions.Interpreter`. Use `RunOptions.Interpreter` explicitly to invoke `$PATH` commands such as `sh` or `python3`.
- **Pre-execution inspection:** `RunOptions.PathSafetyPolicy` is required (zero is rejected; start from `layout.DefaultRunOptions()`). `Command`/`Run`/`Output`/`CombinedOutput` inspect the target regular file under `PathSafetyPolicy` before launching.
- **Bounded executable permissions:** `Exec.Ensure` creates missing files using `ctx.ExecMode` (or `ctx.FileMode` with execute bits derived only from its read bits, never blindly ORing `0o111` onto a private `0o600` mode). Existing already-executable files retain their exact permissions; existing non-executable files keep their read/write permissions and gain execute bits only for principals that already have read access and are permitted by the target executable mode (falling back to owner execute `0o100`).

### `recipe.Detect`
- **`PathSafetyPolicy` required:** `DetectOptions.Context.PathSafetyPolicy` must be explicitly specified (zero is rejected).
- **Exclusive `CeilingDirs`:** stops `DetectWalkUpward` cleanly before inspecting any ceiling directory. Non-existent ceilings are allowed (supporting portable deny lists), while existing ceilings are validated with `fsys.Inspect(..., KindDir, safety)` — unconditionally rejecting symlink leaves and non-directories and enforcing `Context.PathSafetyPolicy` on ceiling ancestors. Starting `root` equal to a ceiling or passing `CeilingDirs` with `DetectExact` returns an error.
- **Mount-point boundary (`DiscoverAcrossFilesystem`):** defaults to `false`, stopping `DetectWalkUpward` cleanly on Unix before crossing onto a parent directory with a different `st_dev` (matching Git's discovery boundary). Opt in via `DiscoverAcrossFilesystem: true` only when intentionally crossing mount points. Setting `DiscoverAcrossFilesystem: true` with `DetectExact` returns an error.

---

## 7. Trust Boundaries & Caller Responsibilities

Conduit intentionally leaves the following domains under caller control rather than imposing hidden restrictions:

- **`layout.TextTemplate`:** built on Go's `text/template`. Treat template source strings as **trusted developer-authored assets**:
  - untrusted templates can invoke any exported method on the context type `C`;
  - rendered output is plain text with no automatic escaping for HTML, shell, SQL, JSON, or YAML.
- **`layout.Link`, `FileLink`, and `DirLink`:** links are subject-bound and intentionally permit dangling targets and targets outside `ComposedBaseDir` (such as shared toolchains or assets). If symlink targets come from an untrusted source, verify resolved-path containment explicitly before operating on `TargetFile` / `TargetDir`.
- **`formats.EnvFile` permissions:** `EnvFile` honors `Context.FileMode` uniformly with every other file type (`DefaultContext().FileMode` is `0o644`). When writing `.env` files that store credentials or API keys, explicitly set `ctx.FileMode = 0o600`. (`EnvFile` defensively clones maps on `Get`/`MustGet`/`Set`/`SetDefault` so external mutations cannot bypass dirty tracking.)
- **`formats.ResolveEnv` + `Exec`:** `ResolveEnv` and `EnvFile.ResolveWithProcess` with `EnvKeepFile` (especially combined with `EnvFileWins`) admit arbitrary keys from `.env` files. Feeding an untrusted `.env` file into `Exec` `RunOptions.Env` can inject or override sensitive variables (`PATH`, `LD_PRELOAD`, `DYLD_*`, `BASH_ENV`, etc.). Restrict `Scope` to `EnvBaselineOnly` or explicitly allowlist keys when `.env` files are not fully trusted.
- **`formats.EnvList` & `EnvMap`:** both validate keys (rejecting empty keys, `=`, CR/LF, and NUL) and reject NUL bytes in values, preventing malformed environment entries from reaching child processes.
