# Conduit

[![Go Reference](https://pkg.go.dev/badge/github.com/qlustra/conduit.svg)](https://pkg.go.dev/github.com/qlustra/conduit)
[![Tests](https://github.com/Qlustra/conduit/actions/workflows/tests.yml/badge.svg)](https://github.com/Qlustra/conduit/actions/workflows/tests.yml)

Conduit is a contract-based filesystem content and lifecycle manager for Go.

Declare a directory tree as typed Go structs — directories, typed config files, templates, symlinks, executables, and dynamic collections — then detect, scaffold, update, and regenerate it with explicit, drift-aware data movement.

There is no implicit reconciliation loop, background watcher, or hidden merge policy. You decide which side is authoritative and when data moves.

## When Conduit shines

Conduit is built for local tooling, CLIs, scaffolders, and workspace/project managers where:

- A structured directory tree mixes **user-edited**, **seeded**, and **auto-generated** files.
- Multiple commands (`init`, `add`, `update`, `generate`, `status`, `validate`) share one typed filesystem contract.
- Silently clobbering user edits, escaping through symlinks, or mixing up entry kinds is a real product bug.

*(If you only need to read and write a single config file, the Go standard library is simpler.)*

## Install

```bash
go get github.com/qlustra/conduit
```

## Quick start

Declare a workspace topology once using struct tags for carrier roles (`conduit`), relative paths (`path`), workspace recognition (`marker`), and file ownership (`steward`):

```go
package main

import (
	"fmt"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/recipe"
)

type AppConfig struct {
	Name string `yaml:"name"`
	Port int    `yaml:"port"`
}

type RuntimeManifest struct {
	AppName string `json:"app_name"`
	Addr    string `json:"addr"`
}

type Service struct {
	Root   layout.Dir                  `conduit:"dir" path:"."`
	Config formats.YAMLFile[AppConfig] `conduit:"format" path:"service.yaml" steward:"seeded"`
}

type Workspace struct {
	Root     layout.Dir                        `conduit:"dir" path:"."`
	Config   formats.YAMLFile[AppConfig]       `conduit:"format,marker" path:"app.yaml" steward:"seeded"`
	Manifest formats.JSONFile[RuntimeManifest] `conduit:"format" path:".generated/runtime.json" steward:"auto-generated"`
	Services layout.Slot[Service]              `conduit:"dir-slot" path:"services"`
}

func main() {
	root := "/workspace/billing"
	ctx := layout.DefaultContext()

	// 1. Bind the declared topology to a root path (does not touch disk).
	var ws Workspace
	_ = conduit.ComposeLayout(root, &ws)

	// 2. Scaffold the workspace non-destructively (dirs + missing seeded/generated files).
	_, _ = recipe.Scaffold(&ws, recipe.ScaffoldOptions[Workspace]{
		Context:   ctx,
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

	// 3. Discover the workspace root from any nested directory via marker tags.
	found, _ := recipe.Detect[Workspace](root+"/services", recipe.DetectOptions{
		Context: ctx,
		Search:  recipe.DetectWalkUpward,
	})
	_ = found.Root // "/workspace/billing"

	// 4. Admit and scaffold a new named member inside a dynamic Slot.
	_, _, _ = recipe.ScaffoldMember(&ws.Services, "api", recipe.MemberOptions[Service]{
		Scaffold: recipe.ScaffoldOptions[Service]{
			Context: ctx,
			Prepare: func(s *Service) error {
				s.Config.SetDefault(AppConfig{Name: "api", Port: 9001})
				return nil
			},
		},
	})

	// 5. Perform a safe single-node read-modify-write (Load -> isolated edit -> Validate -> Save).
	_, _ = recipe.Update(&ws.Config, func(cfg *AppConfig) error {
		cfg.Port = 9000
		return nil
	}, recipe.UpdateOptions[AppConfig]{Context: ctx})

	// 6. Recompute and persist auto-generated outputs without touching user-managed files.
	_, _ = recipe.Generate(&ws, recipe.GenerateOptions[Workspace]{
		Context: ctx,
		Prepare: func(w *Workspace) error {
			cfg := w.Config.MustGet()
			w.Manifest.Set(RuntimeManifest{
				AppName: cfg.Name,
				Addr:    fmt.Sprintf("127.0.0.1:%d", cfg.Port),
			})
			return nil
		},
	})
}
```

In a fresh CLI process where `ws` has not previously observed `.generated/runtime.json`, `recipe.Generate` respects `DefaultContext()`'s `SaveExistingRequireBaseline` guard by default; pass `Force: true` or `policy.SaveExistingOverwrite` when regenerating unbaselined auto-generated outputs.

## Three ways to work with Conduit

Conduit is layered so you can start at the highest level that fits and drop down when you need finer control:

### 1. Composite workflows (`recipe`)

Start here for recurring workspace lifecycles:

- `recipe.Detect[L]` — locate a workspace root from `marker` tags without opening or decoding files (stops at Unix mount boundaries and optional `CeilingDirs`).
- `recipe.Scaffold[L]` — idempotently establish directories and missing `seeded`/`auto-generated` files without creating empty placeholders for untagged user files.
- `recipe.ScaffoldMember` / `ScaffoldFileMember` / `ScaffoldLinkMember` — validate and materialize a new named slot child with zero ghost members on failure.
- `recipe.Update[T]` / `recipe.UpdateLink` — safe single-node read-modify-write with isolated edit rollback and pre-save baseline protection.
- `recipe.Generate[L]` — recompute and save `auto-generated` outputs (with optional `DryRun`, `ResetSeeded`, and `Force`).

### 2. Deep operations & scopes (`conduit` + `scope`)

When you want explicit single-pass traversals over a composed layout, root `conduit` exposes 12 deep operations: `Ensure`, `Load`, `Save`, `AcceptBaseline`, `Refresh`, `Status`, `Validate`, `Render`, `Seed`, `Clear`, `Empty`, and `Reset`.

Tag nodes with non-hereditary `scope:"..."` labels and target subsets with typed selectors:

```go
ctx := layout.DefaultContext()
ctx.Scope = scope.Or(
	scope.Has("services").Descendant(scope.Has("config")),
	scope.Has("manifest"),
)

completion, err := conduit.Load(&ws, ctx)
```

Every deep operation returns `(layout.Completion, error)` so you can distinguish execution errors from clean policy/conflict preservations (`layout.CompletionIncomplete`), and streams per-path outcomes to `ctx.Reporter` when supplied.

### 3. Standalone handlers (`layout`, `formats`, `policy`)

Handlers (`Dir`, `File`, `Link`, `FileLink`, `DirLink`, `Exec`, `Slot[T]`, `FileSlot[T]`, `LinkSlot[T]`, `Format[T, C]`, `TextTemplate[C]`, `JSONFile`, `YAMLFile`, `TOMLFile`, `EnvFile`) work both inside layouts and standalone with zero Sail dependency:

```go
tools := layout.NewExec("/workspace/bin/build")

opts := layout.DefaultRunOptions()
opts.Args = []string{"--check"}
opts.Dir = "/workspace"

out, err := tools.Output(context.Background(), opts)
```

Dynamic collections (`Slot[T]`, `FileSlot[T]`, `LinkSlot[T]`) store shared non-nil `*T` pointers managed explicitly via `At`, `Get`, `Put`, `Remove`, `Delete`, `Require`, and `Refresh`.

## Safety & explicitness by default

- **Fail-closed policies:** All 14 policy enums in `policy` reject their zero value. Always start from `layout.DefaultContext()`, `layout.DefaultCopyOptions()`, or `layout.DefaultRunOptions()`.
- **Symlink & kind hygiene:** `policy.RejectSymlinkParents` is on by default; `File`, `Dir`, and `Exec` reject symlink leaves and special files (FIFOs, sockets, devices); empty paths (`""`) never normalize to `"."`.
- **Drift-aware persistence:** Current disk `Observation` is tracked independently of `Save`'s protective `Baseline`. `Save` defaults to `SaveExistingRequireBaseline` + `ConflictFail` and skips writes when encoded bytes already match disk.
- **Atomic replacement:** Set `ctx.WritePolicy = policy.WriteAtomicReplace` for per-file and per-symlink atomic replacement staged inside private `0700` temp directories (with explicit `EXDEV` errors rather than silent destination-adjacent debris).
- **Safe process launch:** `Exec` normalizes relative paths with `./` to prevent `$PATH` hijacking and `-flag` injection, and inspects the file under `RunOptions.PathSafetyPolicy` before execution.

See [Security & Safety Posture](docs/security.md) for the full threat model, explicit non-goals, and caller trust boundaries.

## Package map

| Package | Responsibility |
|---|---|
| `github.com/qlustra/conduit` | Topology composition (`ComposeLayout`) and the 12 deep operations |
| `github.com/qlustra/conduit/recipe` | Higher-level composite procedures (`Detect`, `Scaffold`, `ScaffoldMember`, `Generate`, `Update`, `UpdateLink`) |
| `github.com/qlustra/conduit/layout` | Filesystem handlers, slots, `TextTemplate[C]`, `Context` / `DefaultContext()`, observation, validation, and reporting |
| `github.com/qlustra/conduit/policy` | Stdlib-only operation and filesystem intent policy enums |
| `github.com/qlustra/conduit/scope` | Stdlib-only non-hereditary declaration tags and typed selector algebra |
| `github.com/qlustra/conduit/formats` | Codec-backed typed files (`JSONFile[T]`, `YAMLFile[T]`, `TOMLFile[T]`, `EnvFile`) |

## Using Conduit with AI coding agents

This repository ships a portable agent skill at [`skills/conduit/SKILL.md`](skills/conduit/SKILL.md) (with focused lookup references under `skills/conduit/references/`). Add it to your agent's skill configuration so coding agents apply Conduit's layout tags, fail-closed policy defaults, baseline/conflict rules, and `recipe` workflows idiomatically without cold-start guesswork.

## Documentation

- [Docs index](docs/readme.md) — task-oriented reading path
- [Security & Safety Posture](docs/security.md) — guarantees, non-goals, and trust boundaries
- **Usage guides:** [Layout](docs/usage/layout.md) · [Recipes & Scopes](docs/usage/recipes.md) · [Operations](docs/usage/operations.md) · [Formats](docs/usage/formats.md) · [States](docs/usage/states.md)
- **API reference:** [Index](docs/api/readme.md) · [Recipe](docs/api/recipe.md) · [Operations](docs/api/operations.md) · [Scope](docs/api/scope.md) · [Layout](docs/api/layout.md) · [Policy](docs/api/policy.md) · [Formats](docs/api/formats.md)
- **Examples:** [Layout](docs/examples/layout.md) · [Operations](docs/examples/operations.md) · [Formats](docs/examples/formats.md)

## License

Apache 2.0

Conduit is maintained within the Qlustra Engineering Tooling Lab.
https://github.com/Qlustra
