# Carriers, Struct Tags, Slots, and Hooks

Reference for declaring Conduit topologies and extending handlers with custom wrappers.

## 1. Roles (`conduit:"..."`) & Permitted Tags

All 11 Carrier roles are compiler-sealed (`internal/carrier`) so Go structural typing cannot spoof a built-in handler. Custom wrappers must embed the concrete handler type as a value field.

| `conduit` role | Go type (or wrapper embedding it) | `marker` qualifier | `steward:"seeded"` | `steward:"auto-generated"` |
|---|---|---|---|---|
| `junction` | Nested Go struct (no handler) | Rejected | Rejected | Rejected |
| `dir` | `layout.Dir` | Yes | Rejected | Rejected |
| `file` | `layout.File` | Yes | Yes | Rejected |
| `executable` | `layout.Exec` | Yes | Yes | Rejected |
| `format` | `layout.Format[T, C]`, `formats.JSONFile[T]`, `YAMLFile[T]`, `TOMLFile[T]`, `EnvFile` | Yes | Yes | Yes |
| `template` | `layout.TextTemplate[C]` | Yes | Yes | Yes |
| `any-link` | `layout.Link` | Yes | Yes | Yes |
| `file-link` | `layout.FileLink` | Yes | Yes | Yes |
| `dir-link` | `layout.DirLink` | Yes | Yes | Yes |
| `dir-slot` | `layout.Slot[T]` | Yes | Rejected | Rejected |
| `file-slot` | `layout.FileSlot[T]` | Yes | Rejected | Rejected |
| `link-slot` | `layout.LinkSlot[T]` | Yes | Rejected | Rejected |

### Tag syntax rules
- **Declaration fields must be values, never pointers.**
- **`path:"..."`**: Relative path fragment under the parent (or compose root). Absolute paths and `..` escapes beyond the compose root fail in `ComposeLayout`. `path:"."` binds to the current base; `path:""` is valid on a field inside a struct with a non-empty root, while `ComposeLayout("", &ws)` always errors.
- **`conduit:"<role>,marker"`**: Adds the Sail `marker` qualifier for `recipe.Detect[L]`. Any of the 11 Carriers may carry `,marker`; `junction` rejects it.
- **`steward:"seeded"` | `steward:"auto-generated"`**: Optional lifecycle ownership tag (absent = user-managed).
- **`scope:"a,b"`**: Comma-separated names matching `[A-Za-z0-9_-]+` (outer whitespace trimmed). Empty tags (`scope:""`), empty segments (`scope:"a,,b"`), and invalid characters fail fast at `ComposeLayout`. Non-hereditary; `junction` and `*-slot` act as ancestor hops.
- **Unmarked struct fields** (no `conduit` tag) are ignored by Conduit.

## 2. Formats & `TextTemplate[C]`

- `formats.JSONFile[T]` — indented JSON with trailing newline.
- `formats.YAMLFile[T]` — YAML via `go.yaml.in/yaml/v3`.
- `formats.TOMLFile[T]` — TOML via `github.com/pelletier/go-toml/v2`.
- `formats.EnvFile` — `map[string]string` backed by `EnvCodec` (normalized output; does not preserve comments/order/quoting; `Get`/`MustGet`/`Set`/`SetDefault` defensively clone the map). Also offers `ResolveWithProcess(defaults, processEnv, opts)`, plus package helpers `EnvMap`, `EnvList`, `ResolveEnv`.
- Custom codec: embed `layout.Format[T, MyCodec]` where `MyCodec` implements `Marshal(T) ([]byte, error)` and `Unmarshal([]byte) (T, error)`.
- `layout.TextTemplate[C]` embeds `Format[string, textCodec]` and adds an independent in-memory render context `C`:
  - `SetContext(C)`, `SetDefaultContext(C) bool`, `GetContext() (C, bool)`, `MustContext() C`, `HasContext() bool`, `ClearContext()`.
  - `RenderTemplate(tpl string) (string, error)` uses Go `text/template` with `missingkey=error`.
  - `SetRendered(string)` stores rendered text as the file's cached content.
  - `ClearContents()` clears both rendered content and render context.

## 3. Dynamic Collections (`Slot[T]`, `FileSlot[T]`, `LinkSlot[T]`)

- Store and expose shared non-nil `*T` pointers (`Put(name, nil)` errors without mutating membership).
- Member names must be a single direct child (rejects empty, `.`, `..`, `/`, `\`, NUL bytes, Windows volume names).
- Core methods: `At(name) (*T, error)`, `MustAt(name) *T`, `Get(name) (*T, bool)`, `Put(name, *T) error`, `Has(name, ctx) (bool, error)`, `Require(name, ctx) (*T, error)`, `Remove(name) bool`, `Delete(name, ctx) error`, `Names() []string`, `Entries()`, `All()`.
- Always call `conduit.ComposeLayout(root, &layout)` (or `ComposeLayout(dir, &standaloneSlot)`) before calling `At(name)`.
- `Refresh` discovers on-disk members into slots; `Load` and `Save` never adopt new members.

## 4. Custom Wrapper Hooks

Embed a handler in a custom struct to attach domain behavior recognized automatically by deep operations and recipes:

```go
type ReadmeFile struct {
	layout.TextTemplate[ReadmeData]
}

// DefaultProvider[T] — used by Seed / Ensure / Scaffold when cache/context is empty.
func (ReadmeFile) Default() ReadmeData {
	return ReadmeData{Title: "Untitled"}
}

// Templatable — used by Render (uses missingkey=error).
func (ReadmeFile) Template() string {
	return "# {{ .Title }}\n"
}

// Validator — used by Validate, Scaffold, Generate, and Update before disk writes.
func (r *ReadmeFile) Validate(opts layout.ValidateOptions) error {
	if err := r.TextTemplate.Validate(opts); err != nil {
		return err
	}
	if ctx, ok := r.GetContext(); ok && ctx.Title == "" {
		return errors.New("title must not be empty")
	}
	return nil
}
```

Available hook interfaces in `package layout`:
- `layout.DefaultProvider[T]` (`Default() T`) — typed fallback default for `Format`, `TextTemplate` (context `C`), or `Link` (`string` target).
- `layout.Seeder` (`Seed(layout.Context) error`) — custom seeding; takes precedence over `DefaultProvider[T]`.
- `layout.Renderable` (`Render() (string, error)` + `SetRendered(string)`) — custom rendering; takes precedence over `Templatable`.
- `layout.Templatable` (`Template() string` + `RenderTemplate(string) (string, error)` + `SetRendered(string)`) — satisfied automatically when embedding `layout.TextTemplate[C]` and adding `Template() string`.
- `layout.Validator` (`Validate(layout.ValidateOptions) error`) — non-mutating validation; remember to delegate to the embedded handler's `Validate(opts)` if you want path/kind checks preserved.
- `layout.ContentClearer` (`ClearContents()`) — invoked by `conduit.Clear` and `conduit.Reset`.
