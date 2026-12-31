# Recipes & scopes usage

Root `conduit` operations (`Load`, `Seed`, `Render`, `Validate`, `Ensure`, `Save`) each perform one explicit pass over a layout. Real CLIs and workspace tools repeatedly combine those passes into a small set of recurring lifecycles: finding a workspace root, scaffolding a baseline, admitting a new slot member, editing one document safely, and regenerating derived outputs.

`github.com/qlustra/conduit/recipe` packages those five workflows into explicit, non-overlapping procedures while keeping `layout.Context` free of workflow-specific options.

## Ownership (`steward`) and recognition (`marker`)

Recipes rely on two orthogonal declaration tags alongside `conduit`, `path`, and `scope`:

- **`conduit:"<role>,marker"`** marks physical recognition signals used by `recipe.Detect`. Any Carrier role may carry `,marker`; junctions reject it.
- **`steward:"..."`** declares who owns a leaf node's content lifecycle:

| `steward` tag | Ownership model | `Scaffold` | `Generate` (default) | `Generate` (`ResetSeeded`) |
|---|---|---|---|---|
| *(absent)* | **User-managed** (default) | Read as input; never created empty | Read as input; never written | Read as input; never written |
| `steward:"seeded"` | **Scaffold-then-hand-over** | Created if missing; existing preserved | Created if missing; existing preserved | Cleared, re-seeded, overwritten |
| `steward:"auto-generated"` | **Framework-managed** | Created if missing; existing preserved | Recomputed and saved | Recomputed and saved |

Tag admission is validated upfront during `conduit.ComposeLayout`:
- `steward:"seeded"` is valid on leaf Carriers (`file`, `executable`, `format`, `template`, `any-link`, `file-link`, `dir-link`) and rejected on `dir`, `*-slot`, and `junction`.
- `steward:"auto-generated"` is valid only on saveable content Carriers (`format`, `template`, `any-link`, `file-link`, `dir-link`) and rejected on bare `file`, `executable`, `dir`, `*-slot`, and `junction`.

## Sharing one topology across CLI commands

A typical multi-command CLI defines one layout struct and feeds it into each recipe:

```go
type Workspace struct {
	Root     layout.Dir                        `conduit:"dir" path:"."`
	Config   formats.YAMLFile[AppConfig]       `conduit:"format,marker" path:"app.yaml" steward:"seeded" scope:"config"`
	Manifest formats.JSONFile[RuntimeManifest] `conduit:"format" path:".generated/runtime.json" steward:"auto-generated" scope:"runtime"`
	Services layout.Slot[Service]              `conduit:"dir-slot" path:"services" scope:"services"`
}
```

### 1. Locate a workspace root (`recipe.Detect`)

Use `Detect` at command startup to find the enclosing workspace root from the caller's working directory:

```go
found, err := recipe.Detect[Workspace](cwd, recipe.DetectOptions{
	Context:     layout.DefaultContext(),
	Search:      recipe.DetectWalkUpward,
	CeilingDirs: []string{homeDir},
})
```

Key behaviors:
- **Presence and kind only:** `Detect` uses `Lstat` and `PathSafetyPolicy` without opening files, decoding codecs, or running `Validate`. A syntax-broken `app.yaml` still recognizes the workspace so `validate` or `doctor` commands can report the real parse error.
- **Broken boundaries halt upward search:** if a candidate directory has a wrong-kind marker (for example, a directory named `app.yaml` where a regular file is expected) or an inaccessible marker, `Detect` returns `recipe.ErrBrokenBoundary` with `found.BrokenBoundary == true` and stops instead of silently matching an unrelated parent workspace.
- **Safe traversal bounds:** `DiscoverAcrossFilesystem` defaults to `false` (stopping before Unix `st_dev` mount boundaries, matching Git), and `CeilingDirs` stops upward search cleanly before inspecting any ceiling directory.

### 2. Establish a baseline (`recipe.Scaffold`)

Use `Scaffold` for `init` and repair commands:

```go
var ws Workspace
if err := conduit.ComposeLayout(root, &ws); err != nil {
	return err
}

out, err := recipe.Scaffold(&ws, recipe.ScaffoldOptions[Workspace]{
	Context:   layout.DefaultContext(),
	Admission: recipe.AdmitEmptyRootOnly,
	Root:      root,
	Prepare: func(w *Workspace) error {
		w.Config.SetDefault(AppConfig{Name: "billing", Port: 8080})
		cfg := w.Config.MustGet()
		w.Manifest.Set(RuntimeManifest{
			AppName: cfg.Name,
			Addr:    fmt.Sprintf("127.0.0.1:%d", cfg.Port),
		})
		return nil
	},
})
```

`Scaffold` runs `Admit` → `Load` → `Seed` → `Prepare` → `Render` → `Validate` → `Ensure`:
- Existing files on disk are loaded first so `Prepare` and `Validate` see authoritative values.
- Validation runs before `Ensure` touches disk.
- `Ensure` creates missing directories, slot roots, missing `seeded` files, and missing `auto-generated` files without overwriting existing files or inventing empty untagged user files.
- Re-running `Scaffold` with `Admission: recipe.AdmitExisting` (the default) idempotently repairs missing baseline structure.

### 3. Add a named slot child (`recipe.ScaffoldMember`)

Use `ScaffoldMember`, `ScaffoldFileMember`, or `ScaffoldLinkMember` for `add <name>` commands:

```go
svc, out, err := recipe.ScaffoldMember(&ws.Services, "api", recipe.MemberOptions[Service]{
	Parent: recipe.ParentRequireExisting,
	Scaffold: recipe.ScaffoldOptions[Service]{
		Context: layout.DefaultContext(),
		Prepare: func(s *Service) error {
			s.Config.SetDefault(AppConfig{Name: "api", Port: 9001})
			return nil
		},
	},
})
```

The candidate member is composed, prepared, rendered, and validated *before* disk materialization or insertion into `ws.Services`. If validation or admission fails (`recipe.ErrMemberExists`, `recipe.ErrParentMissing`, invalid member name), no ghost member is left in the slot cache.

### 4. Edit one document safely (`recipe.Update` / `recipe.UpdateLink`)

Use `Update` (or `UpdateLink` for symlinks) for targeted mutating commands like `config set-port 9000`:

```go
out, err := recipe.Update(&ws.Config, func(cfg *AppConfig) error {
	cfg.Port = 9000
	return nil
}, recipe.UpdateOptions[AppConfig]{
	Context: layout.DefaultContext(),
	Validate: func(cfg AppConfig) error {
		if cfg.Port <= 0 || cfg.Port > 65535 {
			return fmt.Errorf("invalid port %d", cfg.Port)
		}
		return nil
	},
})
```

`Update` runs `Load` (failing if the file is missing rather than inventing a new one) → `edit` on an isolated codec-cloned copy → `Validate` (rollback on failure restores exact prior cache and `MemoryState`) → `Save`. When the node entered with no prior baseline (`DiskUnknown`), `Update` installs the `Load` observation as the protective `Baseline` right before saving so concurrent external edits are caught without silently rebasing an existing baseline.

`Update` intentionally touches only one node. When derived files depend on the edited file, follow `Update` with an explicit `Generate` call.

### 5. Regenerate derived outputs (`recipe.Generate`)

Use `Generate` to recompute `steward:"auto-generated"` outputs from authoritative inputs:

```go
out, err := recipe.Generate(&ws, recipe.GenerateOptions[Workspace]{
	Context: layout.DefaultContext(),
	Force:   true, // fresh CLI process overwriting unbaselined auto-generated output
	Prepare: func(w *Workspace) error {
		cfg := w.Config.MustGet()
		w.Manifest.Set(RuntimeManifest{
			AppName: cfg.Name,
			Addr:    fmt.Sprintf("127.0.0.1:%d", cfg.Port),
		})
		return nil
	},
})
```

Notable behaviors:
- **Corrupted outputs regenerate cleanly:** `Generate` loads untagged and `seeded` inputs, deliberately skipping `auto-generated` files during `Load` so malformed generated files do not block regeneration.
- **Fresh-process baseline protection:** `layout.DefaultContext()` uses `policy.SaveExistingRequireBaseline` + `policy.ConflictFail`. In the same process after `Scaffold`, generated nodes already hold a protective baseline. In a fresh CLI process where `ws` starts with `Baseline == DiskUnknown`, overwriting an existing divergent `auto-generated` file fails with `layout.ErrSaveUnverifiable` unless you explicitly pass `Force: true`, set `policy.SaveExistingOverwrite`, or establish a baseline first.
- **`DryRun: true`** runs `Load` → `Seed` → `Prepare` → `Render` → `Validate` in memory without writing to disk.
- **`ResetSeeded: true`** additionally resets and overwrites saveable `steward:"seeded"` nodes while still leaving untagged user-managed files untouched.

## Composing recipes with `scope` and per-phase `Contexts`

`scope` tags are non-hereditary: tagging a `Junction` or `Slot` does not tag its children, and selectors match ancestors explicitly via `.Descendant(...)` and `.Child(...)`.

When regenerating a single scoped subset whose inputs live outside that scope, override `Contexts.Load` with an unfiltered (or input-scoped) `layout.Context`:

```go
baseCtx := layout.DefaultContext()

genCtx := baseCtx
genCtx.Scope = scope.Has("runtime")

out, err := recipe.Generate(&ws, recipe.GenerateOptions[Workspace]{
	Context: genCtx,
	Contexts: recipe.GenerateContexts{
		Load: &baseCtx, // load inputs across the full layout before saving only "runtime"
	},
	Force:   true,
	Prepare: prepareRuntime,
})
```

Per-phase overrides in `ScaffoldContexts`, `GenerateContexts`, and `UpdateContexts` replace that phase's `layout.Context` whole (fields are not merged).

## Reading `recipe.Outcome`

Every multi-pass recipe returns `(recipe.Outcome, error)`:

- Check `err != nil` for execution, I/O, or validation failures (`out.FailedPhase` identifies which phase failed; `out.Applied` reports whether any disk-mutating phase ran).
- Check `out.OK()` to confirm both `err == nil` and `out.Completion == layout.CompletionComplete` (no policy/conflict preservations left work incomplete).
- Inspect `out.Report` for the aggregate per-path log, or `out.Phases` for per-phase results.

## When to drop down to root `conduit` operations

Use root `conduit` deep operations directly when you need a single explicit pass—such as `conduit.Status` for drift reporting, `conduit.Refresh` to discover dynamic slot members from disk, `conduit.AcceptBaseline` to rebase without writing, or `conduit.Validate` for a standalone check. See [Operations usage](operations.md), [States usage](states.md), [Recipe API](../api/recipe.md), and [Scope API](../api/scope.md).
