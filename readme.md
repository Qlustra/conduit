Conduit
=======

Conduit is a contract-based content manager for Go.

The module is split into six public packages:

- `github.com/qlustra/conduit` for topology composition (`ComposeLayout`) and deep operations (`Ensure`, `Load`, `Save`, `AcceptBaseline`, `Refresh`, `Status`, `Validate`, `Render`, `Seed`, `Clear`, `Empty`, `Reset`)
- `github.com/qlustra/conduit/layout` for filesystem handlers (`Dir`, `File`, `Link`, `FileLink`, `DirLink`, `Exec`, `Slot[T]`, `FileSlot[T]`, `LinkSlot[T]`, `Format[T, C]`, `TextTemplate[C]`), `Context` / `DefaultContext()`, observation, validation, and reporting types
- `github.com/qlustra/conduit/policy` for pure operation and filesystem intent policy enums
- `github.com/qlustra/conduit/scope` for non-hereditary declaration tags and typed traversal pre-filter selectors (`Context.Scope`)
- `github.com/qlustra/conduit/recipe` for higher-level composite procedures (`Detect`, `Scaffold`, `ScaffoldMember`, `Generate`, `Update`, `UpdateLink`)
- `github.com/qlustra/conduit/formats` for codec-backed typed files such as `JSONFile[T]`, `YAMLFile[T]`, `TOMLFile[T]`, and `EnvFile`

It lets you describe a filesystem as semantic Go types, then move state explicitly between disk and memory:

- `ComposeLayout` binds paths to a layout.
- `Ensure` seeds and materializes the existing topology without replacing existing content.
- `Format.Save` and `Link.Save` persist guarded node state to disk.

Root `Ensure`, `Render`, `Validate`, `Status`, `Refresh`, `Load`, `Save`, `AcceptBaseline`, `Seed`, `Clear`, `Empty`, and `Reset` traverse declared handlers and cached members.
Local `Ensure`, `Load`, `Observe`, and `Save` act on individual nodes; use `At` to compose or retrieve named slot members.
A caller-supplied `layout.Reporter` receives per-path outcomes.
`ComposeLayout` interprets conduit role and path tags to bind declared topology and paths.

`layout.EnsurerWithResult` describes a local `EnsureWithResult(ctx)` hook that
returns a result code and error. Built-in nodes and slot roots implement it; the hook does not Seed or report automatically.

There is no implicit reconciliation loop, merge policy, or background sync. You decide which side is authoritative and when data moves.

## Install

```bash
go get github.com/qlustra/conduit
```

## Quick start

```go
package main

import (
	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
)

type AppConfig struct {
	Name string `yaml:"name"`
	Port int    `yaml:"port"`
}

type App struct {
	Root   layout.Dir                  `conduit:"dir" path:"."`
	Config formats.YAMLFile[AppConfig] `conduit:"format" path:"config.yaml"`
}

func main() {
	var app App

	_ = conduit.ComposeLayout("/workspace/app", &app)
	_ = app.Root.Ensure(layout.DefaultContext())
	_ = app.Config.Ensure(layout.DefaultContext())

	loadCtx := layout.DefaultContext()
	loadCtx.LoadStalePolicy = policy.LoadStaleClear
	_, _ = app.Config.LoadOrInit(AppConfig{
		Name: "billing",
		Port: 8080,
	}, loadCtx)

	cfg := app.Config.MustGet()
	cfg.Port = 9000
	app.Config.Set(cfg)

	_, _ = app.Config.Save(layout.DefaultContext())
}
```

## Representative examples

Dynamic collections use `Slot[T]` to model repeated children:

```go
type Workspace struct {
	Root layout.Dir       `conduit:"dir" path:"."`
	Apps layout.Slot[App] `conduit:"dir-slot" path:"apps"`
}

var ws Workspace
_ = conduit.ComposeLayout("/workspace", &ws)

_ = ws.Apps.Ensure(layout.DefaultContext())
app, _ := ws.Apps.At("billing")
_ = app.Root.Ensure(layout.DefaultContext())
_ = app.Config.Ensure(layout.DefaultContext())
loadCtx := layout.DefaultContext()
loadCtx.LoadStalePolicy = policy.LoadStaleClear
_, _ = app.Config.LoadOrInit(AppConfig{Name: "billing", Port: 8080}, loadCtx)

_, _ = app.Config.Save(layout.DefaultContext())
```

Slot type arguments name the member type: `Slot[App]` stores shared `*App` members.
A present `Get` and a successful `At` or `Require` return non-nil pointers; enumeration retains those same pointers.
`Put(name, item)` rejects nil without changing membership. The slot protects its membership, not arbitrary member mutation.
Members can themselves contain slots.

Direct child files can be modeled with `FileSlot[T]`:

```go
type Workspace struct {
	Configs layout.FileSlot[formats.YAMLFile[AppConfig]] `conduit:"file-slot" path:"configs"`
}

var ws Workspace
_ = conduit.ComposeLayout("/workspace", &ws)

_ = ws.Configs.Ensure(layout.DefaultContext())
cfg, _ := ws.Configs.At("billing.yaml")
_ = cfg.Ensure(layout.DefaultContext())
loadCtx := layout.DefaultContext()
loadCtx.LoadStalePolicy = policy.LoadStaleClear
_, _ = cfg.LoadOrInit(AppConfig{Name: "billing", Port: 8080}, loadCtx)
_, _ = cfg.Save(layout.DefaultContext())
```

`FileSlot[T]` and `LinkSlot[T]` likewise store and expose pointers to their member
type (`*T`) and share the same `At`, `Get`, `Put`, `Remove`, `Delete`, `Require`,
and cache-enumeration API as `Slot[T]`. Obtain or compose a named link member
with `At(name)`, set its target, and call `Ensure` or `Save` to materialize the symlink.

Save observes disk and compares against an independent retained baseline. `AcceptBaseline` deliberately replaces that
baseline without writing or syncing cached memory. Observation and payload reads are independent, not an atomic snapshot.

Managed executables stay part of the layout and can be run through `Exec`:

```go
import (
	"context"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/layout"
)

type Tooling struct {
	Root  layout.Dir  `conduit:"dir" path:"."`
	Build layout.Exec `conduit:"executable" path:"bin/build"`
}

var tools Tooling
_ = conduit.ComposeLayout("/workspace", &tools)

opts := layout.DefaultRunOptions()
opts.Args = []string{"--check"}
opts.Dir = tools.Root.Path()
out, _ := tools.Build.Output(context.Background(), opts)

_ = out
```

## Documentation

Start with the usage guides and security posture:

- [Docs index](docs/readme.md)
- [Security & Safety Posture](docs/security.md)
- [Layout usage](docs/usage/layout.md)
- [Operations usage](docs/usage/operations.md)
- [Formats usage](docs/usage/formats.md)
- [States usage](docs/usage/states.md)

For raw exported API reference:

- [API index](docs/api/readme.md)
- [Operations API](docs/api/operations.md)
- [Layout API](docs/api/layout.md)
- [Policy API](docs/api/policy.md)
- [Scope API](docs/api/scope.md)
- [Recipe API](docs/api/recipe.md)
- [Formats API](docs/api/formats.md)

Then browse the longer, real-world examples:

- [Layout examples](docs/examples/layout.md)
- [Operations examples](docs/examples/operations.md)
- [Formats examples](docs/examples/formats.md)

## License

Apache 2.0

Conduit is maintained within the Qlustra Engineering Tooling Lab.
https://github.com/Qlustra
