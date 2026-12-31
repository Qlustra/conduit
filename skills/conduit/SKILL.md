---
name: conduit
description: >-
  Build, review, or refactor Go applications, CLIs, scaffolders, and workspace managers
  using github.com/qlustra/conduit (conduit, recipe, layout, policy, scope, formats).
  Use when declaring filesystem topologies with Conduit struct tags, implementing
  workspace detection, scaffolding, code/file generation, or safe read-modify-write
  updates, configuring Conduit policies or scopes, or debugging Conduit errors
  (zero policies, baseline conflicts, symlink path safety, slot composition).
---

# Using Conduit (`github.com/qlustra/conduit`)

Conduit is a contract-based filesystem content and lifecycle manager for Go. You declare a directory topology once as typed Go structs, bind it with `conduit.ComposeLayout`, and move state explicitly between disk and memory without hidden reconciliation loops or silent overwrites.

## 1. Pick the Right Layer

| Task | Package / Entry Point |
|---|---|
| Workspace lifecycle: detect root, scaffold baseline, add named slot child, safe single-file RMW, regenerate derived outputs | **`recipe`** (`Detect`, `Scaffold`, `ScaffoldMember`, `Update`, `UpdateLink`, `Generate`) |
| Single-pass traversal over a layout or tag-selected subset | **root `conduit`** (12 deep ops) + **`scope`** (`Context.Scope`) |
| Direct local file, dir, link, exec, or format I/O without a layout struct | **`layout`** + **`formats`** + **`policy`** |
| Simple 1–2 file script with no workspace schema or drift risk | Prefer Go stdlib (`os`, `filepath`) |

## 2. Canonical Pattern (Declare -> Compose -> Operate)

```go
type AppConfig struct {
	Name string `yaml:"name"`
	Port int    `yaml:"port"`
}

type Service struct {
	Root   layout.Dir                  `conduit:"dir" path:"."`
	Config formats.YAMLFile[AppConfig] `conduit:"format" path:"service.yaml" steward:"seeded"`
}

type Workspace struct {
	Root     layout.Dir                  `conduit:"dir" path:"."`
	Config   formats.YAMLFile[AppConfig] `conduit:"format,marker" path:"app.yaml" steward:"seeded"`
	Derived  formats.JSONFile[AppConfig] `conduit:"format" path:".generated/out.json" steward:"auto-generated"`
	Services layout.Slot[Service]        `conduit:"dir-slot" path:"services"`
}

var ws Workspace
if err := conduit.ComposeLayout(root, &ws); err != nil {
	return err
}
ctx := layout.DefaultContext()
```

Typical command wiring:
1. **Find root** from any nested cwd: `recipe.Detect[Workspace](cwd, recipe.DetectOptions{Context: ctx, Search: recipe.DetectWalkUpward})`
2. **Initialize / repair baseline** non-destructively: `recipe.Scaffold(&ws, recipe.ScaffoldOptions[Workspace]{Context: ctx, ...})`
3. **Add a dynamic slot member** atomically in cache (no ghost members on failure): `recipe.ScaffoldMember(&ws.Services, name, recipe.MemberOptions[Service]{...})`
4. **Edit one existing document safely** (Load -> isolated clone edit -> Validate -> baselined Save): `recipe.Update(&ws.Config, func(c *AppConfig) error { ... }, recipe.UpdateOptions[AppConfig]{Context: ctx})`
5. **Recompute derived outputs** without touching user-managed files: `recipe.Generate(&ws, recipe.GenerateOptions[Workspace]{Context: ctx, ...})`

## 3. Non-Negotiable Invariants & Gotchas

These are the most common mistakes when writing Conduit code. Check every one:

1. **Never pass zero-value option structs.** All 14 `policy.*` enums reject `0` as unspecified. Always start from `layout.DefaultContext()`, `layout.DefaultCopyOptions()`, or `layout.DefaultRunOptions()` (fresh copies, never mutable globals) and mutate the returned value.
2. **Layout fields must be values, never pointers.** Declare `Config formats.YAMLFile[T]` and `Services layout.Slot[Service]`, never `*formats.YAMLFile[T]`. `Slot[T]`, `FileSlot[T]`, and `LinkSlot[T]` store and return shared non-nil `*T` pointers internally.
3. **Call `ComposeLayout` before `Slot.At` or deep ops.** `ComposeLayout` is pure in-memory binding (zero disk I/O) and rejects `root == ""` (empty paths never normalize to `"."`). Calling `At(name)` on an uncomposed slot returns an error.
4. **Observation is not Baseline.** `Status`, `Load`, and `Refresh` update `Observation` without advancing `Save`'s protective `Baseline`. Rejected conflicts preserve the old `Baseline`. Call `AcceptBaseline` explicitly only when you intentionally accept current disk state as the new guard.
5. **Fresh-process `Save` / `Generate` on existing files.** `DefaultContext()` uses `SaveExistingRequireBaseline` + `ConflictFail`. Creating missing files and saving byte-identical content succeed, but overwriting an existing *divergent* file whose `Baseline` is `DiskUnknown` fails with `layout.ErrSaveUnverifiable`. In a fresh CLI process regenerating `auto-generated` files via `recipe.Generate`, explicitly pass `Force: true` or `SaveExistingPolicy: policy.SaveExistingOverwrite` (or establish a baseline first).
6. **`LoadOrInit` requires `LoadStaleClear`.** `DefaultContext().LoadStalePolicy` is `policy.LoadStaleIgnore` (returns `LoadPreservedMissing` on absent files, so `LoadOrInit` will **not** install the default). Set `loadCtx.LoadStalePolicy = policy.LoadStaleClear` when calling `LoadOrInit`.
7. **`steward` tag compatibility is strict.**
   - Absent = user-managed (never created by `Scaffold`, never overwritten by `Generate`).
   - `steward:"seeded"` = allowed on leaves (`file`, `executable`, `format`, `template`, `any-link`, `file-link`, `dir-link`); **rejected** on `dir`, `*-slot`, and `junction`.
   - `steward:"auto-generated"` = allowed only on saveable content carriers (`format`, `template`, `any-link`, `file-link`, `dir-link`); **rejected** on bare `file`, `executable`, `dir`, `*-slot`, and `junction`.
8. **`scope` tags are non-hereditary.** `scope:"a,b"` marks only that field, never descendants. Match nested nodes via ancestor hops (`Junction` or `Slot`) using `scope.Has("parent").Descendant(scope.Has("child"))` or `.Child(...)`.
9. **Atomic writes and `EXDEV`.** `DefaultContext().WritePolicy` is `policy.WriteDirect` and `TempFilePlacement` is `policy.TempSystem`. Set `ctx.WritePolicy = policy.WriteAtomicReplace` for per-file/per-symlink atomic replacement (staged in private `0700` temp dirs). On cross-device `EXDEV`, Conduit fails explicitly instead of leaving debris — set `TempFilePlacement: policy.TempAdjacent` or `TempDir` on the target mount.
10. **Symlinked roots (e.g., macOS `/tmp`, `/var`).** `policy.RejectSymlinkParents` is on by default across all `layout` filesystem methods and `recipe.Detect` ceilings. Either canonicalize roots with `filepath.EvalSymlinks` first or explicitly opt into `policy.FollowSymlinks`.
11. **`Exec` and `EnvFile` trust boundaries.**
    - Relative `Exec` paths are normalized with `./` (never resolved via `$PATH`); use `RunOptions.Interpreter` for `$PATH` binaries like `sh` or `python3`.
    - `EnvFile` uses `ctx.FileMode` (`0o644` default) — explicitly set `ctx.FileMode = 0o600` for secrets.
    - Do not feed untrusted `.env` files via `EnvKeepFile` straight into `Exec` `RunOptions.Env` (restrict to `EnvBaselineOnly` or allowlist keys).
12. **Check both `Completion` and `error`.** Deep operations return `(layout.Completion, error)`. A `nil` error with `layout.CompletionIncomplete` means policy/conflict preservation occurred cleanly. For `recipe`, check `err == nil && out.OK()`.

## 4. Verification Checklist

After implementing or modifying Conduit-backed code:

1. Run `go vet ./...` and `go test -race -count=1 ./...`.
2. Verify both **fresh-workspace** (`Scaffold` -> `Detect` -> `Update` -> `Generate`) and **existing-divergent-file** paths (confirming conflict/unverifiable handling behaves as intended).
3. If using `recipe.Detect` with `DetectWalkUpward`, test `CeilingDirs` or broken-marker (`recipe.ErrBrokenBoundary`) behavior where relevant.
4. For cross-platform CLIs, verify `GOOS=windows go build ./...`.

## 5. Detailed References & `go doc` (Load On Demand)

For conceptual contracts and gotchas, read these compact sheets only when needed:

- **Carriers, tags, slots, templates, and custom hooks (`Seeder`, `DefaultProvider`, `Validator`, `Renderable`, `Templatable`):** [references/carriers-and-tags.md](./references/carriers-and-tags.md)
- **All 5 recipes, all 12 deep operations, and `scope.Selector` algebra:** [references/recipes-and-operations.md](./references/recipes-and-operations.md)
- **All 14 policy enums, exact defaults, `ValidateFor` matrix, sentinel errors, and security boundaries:** [references/policies-and-errors.md](./references/policies-and-errors.md)

For exact method lists, option struct fields, or version-exact signatures against the project's `go.mod`, inspect Conduit's built-in Go doc comments directly with `go doc` instead of guessing:

```bash
go doc github.com/qlustra/conduit/recipe
go doc github.com/qlustra/conduit/layout.File
go doc github.com/qlustra/conduit/layout.Format.LoadOrInit
go doc -all github.com/qlustra/conduit/policy
```
