Conduit
=======

Conduit is a contract-based content manager for Go.

The module is split into three public packages:

- `github.com/qlustra/conduit` for operations, `Context`, policy, validation, and reporting types
- `github.com/qlustra/conduit/layout` for structural nodes such as `Dir`, `File`, `Link`, `Exec`, `Slot[T]`, `FileSlot[T]`, `LinkSlot[T]`, and `TextTemplate[C]`
- `github.com/qlustra/conduit/formats` for codec-backed typed files such as `JSONFile[T]`, `YAMLFile[T]`, `TOMLFile[T]`, and `EnvFile`

It lets you describe a filesystem as semantic Go types, then move state explicitly between disk and memory:

- `ComposeLayout` binds paths to a layout.
- `Ensure` seeds and materializes the existing topology without replacing existing content.
- `Format.Save` and `Link.Save` persist guarded node state to disk.

Root `Ensure`, `Render`, `Validate`, `Status`, `Load`, `Save`, and `AcceptBaseline` traverse declared handlers and cached members.
Local `Ensure`, `Load`, `Observe`, and `Save` act on individual nodes; use `At` to compose or retrieve named slot members.
A caller-supplied reporter receives per-path outcomes.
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
	_ = app.Root.Ensure(conduit.DefaultContext)
	_ = app.Config.Ensure(conduit.DefaultContext)

	loadCtx := conduit.DefaultContext
	loadCtx.LoadStalePolicy = conduit.LoadStaleClear
	_, _ = app.Config.LoadOrInit(AppConfig{
		Name: "billing",
		Port: 8080,
	}, loadCtx)

	cfg := app.Config.MustGet()
	cfg.Port = 9000
	app.Config.Set(cfg)

	_, _ = app.Config.Save(conduit.DefaultContext)
}
```

## Representative examples

Dynamic collections use `Slot[T]` to model repeated children:

```go
type Workspace struct {
	Root layout.Dir        `conduit:"dir" path:"."`
	Apps layout.Slot[App]  `conduit:"dir-slot" path:"apps"`
}

var ws Workspace
_ = conduit.ComposeLayout("/workspace", &ws)

_ = ws.Apps.Ensure(conduit.DefaultContext)
app, _ := ws.Apps.At("billing")
_ = app.Root.Ensure(conduit.DefaultContext)
_ = app.Config.Ensure(conduit.DefaultContext)
loadCtx := conduit.DefaultContext
loadCtx.LoadStalePolicy = conduit.LoadStaleClear
_, _ = app.Config.LoadOrInit(AppConfig{Name: "billing", Port: 8080}, loadCtx)

_, _ = app.Config.Save(conduit.DefaultContext)
```

Slot type arguments name the member type: `Slot[App]` stores shared `*App` members.
A present `Get` and a successful `At` or `Require` return non-nil pointers; enumeration retains those same pointers.
`Put(name, item)` rejects nil without changing membership. The slot protects its membership, not arbitrary member mutation.
Members can themselves contain slots.

`FileSlot[T]` retains cached members and supports `At` lookup; create and
ensure nodes using explicit shallow calls rather than a slot `Add` operation.
Direct child files can be modeled with `FileSlot[T]`:

```go
type Workspace struct {
	Configs layout.FileSlot[formats.YAMLFile[AppConfig]] `conduit:"file-slot" path:"configs"`
}

var ws Workspace
_ = conduit.ComposeLayout("/workspace", &ws)

_ = ws.Configs.Ensure(conduit.DefaultContext)
cfg, _ := ws.Configs.At("billing.yaml")
_ = cfg.Ensure(conduit.DefaultContext)
loadCtx := conduit.DefaultContext
loadCtx.LoadStalePolicy = conduit.LoadStaleClear
_, _ = cfg.LoadOrInit(AppConfig{Name: "billing", Port: 8080}, loadCtx)
_, _ = cfg.Save(conduit.DefaultContext)
```

`FileSlot` and `LinkSlot` likewise store and expose pointers to their member
type (`*T`). Their `Put` methods return an error for nil pointers and preserve
existing membership on rejection. `LinkSlot[T].Add(name, ctx)` remains available to ensure the slot root and
obtain/cache a link node; set its target and call `Save` to materialize its symlink.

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
	Root  layout.Dir   `conduit:"dir" path:"."`
	Build layout.Exec  `conduit:"executable" path:"bin/build"`
}

var tools Tooling
_ = conduit.ComposeLayout("/workspace", &tools)

out, _ := tools.Build.Output(context.Background(), layout.RunOptions{
	Args: []string{"--check"},
	Dir:  tools.Root.Path(),
})

_ = out
```

## Documentation

Start with the usage guides:

- [Docs index](docs/readme.md)
- [Layout usage](docs/usage/layout.md)
- [Operations usage](docs/usage/operations.md)
- [Formats usage](docs/usage/formats.md)
- [States usage](docs/usage/states.md)

For raw exported API reference:

- [API index](docs/api/readme.md)
- [Operations API](docs/api/operations.md)
- [Layout API](docs/api/layout.md)
- [Formats API](docs/api/formats.md)

Then browse the longer, real-world examples:

- [Layout examples](docs/examples/layout.md)
- [Operations examples](docs/examples/operations.md)
- [Formats examples](docs/examples/formats.md)

## License

Apache 2.0

Conduit is maintained within the Qlustra Engineering Tooling Lab.
https://github.com/Qlustra
