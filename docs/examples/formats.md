# Formats examples

These examples focus on when each typed file format is a good fit.

## YAML for operator-edited service config

```go
type ServiceConfig struct {
	Name      string   `yaml:"name"`
	Port      int      `yaml:"port"`
	Upstreams []string `yaml:"upstreams"`
}

type Service struct {
	Config formats.YAMLFile[ServiceConfig] `conduit:"format" path:"config.yaml"`
}
```

Typical flow:

```go
svc := ws.Services.MustAt("api")

loadCtx := layout.DefaultContext()
loadCtx.LoadStalePolicy = policy.LoadStaleClear
if _, err := svc.Config.LoadOrInit(ServiceConfig{
	Name:      "api",
	Port:      8080,
	Upstreams: []string{"worker:7000"},
}, loadCtx); err != nil {
	return err
}

cfg := svc.Config.MustGet()
cfg.Upstreams = append(cfg.Upstreams, "search:7200")
svc.Config.Set(cfg)

if _, err := svc.Config.Save(layout.DefaultContext()); err != nil {
	return err
}
```

Why YAML here:

- friendly for hand editing
- good for nested operational config
- common in infrastructure workflows

## JSON for generated manifests

```go
type Manifest struct {
	Name     string            `json:"name"`
	Image    string            `json:"image"`
	Labels   map[string]string `json:"labels"`
}

type ArtifactDir struct {
	Manifest formats.JSONFile[Manifest] `conduit:"format" path:"manifest.json"`
}
```

Typical flow:

```go
artifact.Manifest.Set(Manifest{
	Name:  "api",
	Image: "registry.example/api:1.4.2",
	Labels: map[string]string{
		"team": "platform",
	},
})

if _, err := artifact.Manifest.Save(layout.DefaultContext()); err != nil {
	return err
}
```

Why JSON here:

- easy for downstream tooling to parse
- deterministic pretty-printed output
- good fit for generated artifacts and lock-style files

## TOML for settings files

```go
type DevSettings struct {
	Profile string `toml:"profile"`
	Debug   bool   `toml:"debug"`
}

type Environment struct {
	Settings formats.TOMLFile[DevSettings] `conduit:"format" path:"dev.toml"`
}
```

Typical flow:

```go
if _, err := env.Settings.Load(layout.DefaultContext()); err != nil {
	return err
}
if !env.Settings.HasContent() {
	env.Settings.Set(DevSettings{
		Profile: "local",
		Debug:   true,
	})
}

if _, err := env.Settings.Save(layout.DefaultContext()); err != nil {
	return err
}
```

Why TOML here:

- compact for small settings documents
- readable for humans
- useful when the file is mostly key/value configuration

## Env files for managed runtime key/value config

```go
type RuntimeFiles struct {
	Env formats.EnvFile `conduit:"format" path:".env"`
}
```

Typical flow:

```go
loadCtx := layout.DefaultContext()
loadCtx.LoadStalePolicy = policy.LoadStaleClear
if _, err := runtime.Env.LoadOrInit(map[string]string{
	"PORT":     "8080",
	"LOG_LEVEL": "debug",
}, loadCtx); err != nil {
	return err
}

env := runtime.Env.MustGet()
env["PORT"] = "9000"
runtime.Env.Set(env)

if _, err := runtime.Env.Save(layout.DefaultContext()); err != nil {
	return err
}
```

Why EnvFile here:

- good fit when the contract is really `map[string]string`
- saves back to normalized managed `.env` content
- keeps `.env` files in the same explicit load/set/save lifecycle as the other formats

Resolving defaults, process values, and file values:

```go
processEnv, err := formats.EnvMap(os.Environ())
if err != nil {
	return err
}

resolved, ok := runtime.Env.ResolveWithProcess(
	map[string]string{
		"PORT":      "8080",
		"LOG_LEVEL": "info",
	},
	processEnv,
	formats.EnvResolveOptions{
		Precedence: formats.EnvProcessWins,
		Scope:      formats.EnvKeepFile,
	},
)
if !ok {
	return fmt.Errorf("runtime env is not loaded")
}

_ = resolved
```

Why this helps:

- defaults define the expected key set and fallback values
- precedence decides whether process or file values win on overlaps
- scope decides whether extra process or file keys can enter the result

## Mixing formats in one layout

You can use different file formats in the same tree based on who consumes each file:

```go
type Project struct {
	Runtime  formats.YAMLFile[RuntimeConfig] `conduit:"format" path:"runtime.yaml"`
	Manifest formats.JSONFile[Manifest]      `conduit:"format" path:"manifest.json"`
	Local    formats.TOMLFile[LocalDev]      `conduit:"format" path:"dev.toml"`
}
```

A practical rule:

- YAML for shared runtime config
- JSON for machine-generated output
- TOML for local developer settings

## Generated text with `TextTemplate`

When the output is fully derived text rather than operator-edited structured data, use `layout.TextTemplate[C]`:

```go
type NotesContext struct {
	Service string
	Port    int
}

type NotesFile struct {
	layout.TextTemplate[NotesContext]
}

func (f *NotesFile) Template() string {
	return "service={{ .Service }}\nport={{ .Port }}\n"
}
```

Typical flow:

```go
notes.SetContext(NotesContext{
	Service: "api",
	Port:    8080,
})

rendered, err := notes.RenderTemplate(notes.Template())
if err != nil {
	return err
}
notes.SetRendered(rendered)
if _, err := notes.Save(layout.DefaultContext()); err != nil {
	return err
}
```

Why `TextTemplate` here:

- it keeps generated text in the same disk/memory state model as the structured formats
- render context stays separate from rendered file content
- it fits scripts, README fragments, and other derived text artifacts

## Defaults in memory

Use typed defaults to prepare memory when a file is missing:

```go
loadCtx := layout.DefaultContext()
loadCtx.LoadStalePolicy = policy.LoadStaleClear
if _, err := svc.Config.LoadOrInit(ServiceConfig{
	Name: "worker",
	Port: 7000,
}, loadCtx); err != nil {
	return err
}

if _, err := svc.Config.Save(layout.DefaultContext()); err != nil {
	return err
}
```

Why this works:

- `LoadOrInit` keeps the default only in memory when the file is missing
- Save observes disk freshly and applies its normal guards; it is not create-only initialization
