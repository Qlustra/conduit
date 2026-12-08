# Layout examples

These examples focus on how to model real directory structures with Conduit.

## Multi-service workspace

This is a common pattern for local orchestration, test fixtures, or generated environments.

```go
type ServiceConfig struct {
	Name string `yaml:"name"`
	Port int    `yaml:"port"`
}

type Service struct {
	Root    layout.Dir                      `conduit:"dir" path:"."`
	Config  formats.YAMLFile[ServiceConfig] `conduit:"format" path:"config.yaml"`
	Logs    layout.Dir                      `conduit:"dir" path:"logs"`
	Runner  layout.Exec                     `conduit:"executable" path:"bin/run"`
}

type Workspace struct {
	Root     layout.Dir            `conduit:"dir" path:"."`
	Services layout.Slot[Service] `conduit:"dir-slot" path:"services"`
}
```

On disk, the layout looks like:

```text
workspace/
  services/
    api/
      config.yaml
      logs/
      bin/
        run
    worker/
      config.yaml
      logs/
      bin/
        run
```

Why this works well:

- `Slot[Service]` keeps each service isolated under its own root
- `Dir`, `YAMLFile`, and `Exec` let one service describe both data and tooling
- the same struct works for bootstrap, load, and sync flows

## Deployment environment with static and dynamic parts

```go
type AppManifest struct {
	Image string `json:"image"`
	Tag   string `json:"tag"`
}

type Deployment struct {
	Root      layout.Dir                     `conduit:"dir" path:"."`
	Env       formats.TOMLFile[map[string]string] `conduit:"format" path:"env.toml"`
	Manifests layout.Slot[ManifestDir]       `conduit:"dir-slot" path:"manifests"`
}

type ManifestDir struct {
	Root    layout.Dir                    `conduit:"dir" path:"."`
	Current formats.JSONFile[AppManifest] `conduit:"format" path:"current.json"`
}
```

This gives you:

- one static root-level environment file
- one dynamic manifest directory per app or region
- typed JSON payloads for generated machine-readable artifacts

## Embedded tooling next to configuration

```go
type Toolchain struct {
	Root     layout.Dir                    `conduit:"dir" path:"."`
	Settings formats.YAMLFile[map[string]any] `conduit:"format" path:"settings.yaml"`
	Scripts struct {
		Build  layout.Exec `conduit:"executable" path:"build"`
		Deploy layout.Exec `conduit:"executable" path:"deploy"`
	} `conduit:"junction" path:"bin"`
}
```

This is useful when the filesystem itself is the contract:

- config lives with the scripts that act on it
- explicit node-level `Ensure` calls can create empty script files with executable permissions
- `Exec` lets the layout invoke those files without hard-coding extra paths elsewhere

## Inspect raw file content without loading it all at once

Use `File.Inspect` when the check is content-sensitive but you do not want Conduit to define the parsing rules for you:

```go
notes := layout.NewFile("/srv/workspace/NOTES.txt")

err := notes.Inspect(layout.DefaultContext, func(src io.Reader) error {
	scanner := bufio.NewScanner(src)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		fmt.Println("first meaningful line:", line)
		return nil
	}
	return scanner.Err()
})
```

Why this works well:

- the callback gets a normal `io.Reader`, so callers can use `bufio.Scanner`, `bufio.Reader`, `io.ReadAll`, decoders, or custom parsing
- Conduit handles the file open and path-safety behavior
- you can stop as soon as your own logic has learned enough

## Reuse the same matcher for files, bytes, and strings

Use `MatchLines` when the check is line-oriented and the result should be a boolean:

```go
hasMeaningfulContent := func(line string) (bool, error) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return false, nil
	}
	return true, nil
}

matched, _ := layout.MatchLinesString("# note\n\nvalue\n", hasMeaningfulContent)
present, _ := layout.NewFile("/srv/workspace/NOTES.txt").MatchLines(layout.DefaultContext, hasMeaningfulContent)

_ = matched
_ = present
```

Why this works well:

- the same matcher can be reused in tests, helpers, and real file checks
- callers keep control of what counts as meaningful content
- later convenience helpers can build on the same boolean shape

## Scan non-line tokens with a custom split

Use token helpers when the input should be split some other way:

```go
var words []string

_ = layout.InspectTokensString("alpha beta\ngamma", layout.TokenOptions{
	Split: bufio.ScanWords,
}, func(token string) error {
	words = append(words, token)
	return nil
})

_ = words
```

Why this works well:

- the token helpers reuse the same callback shape across strings, bytes, readers, and files
- `TokenOptions` exposes `bufio.Scanner` split and sizing controls without dropping back to low-level reader plumbing
- line helpers stay available as the simplest case

## Flat config bundles with `FileSlot[T]`

```go
type ServiceOverride struct {
	Replicas int      `yaml:"replicas"`
	Flags    []string `yaml:"flags"`
}

type Environment struct {
	Root      layout.Dir                                           `conduit:"dir" path:"."`
	Overrides layout.FileSlot[formats.YAMLFile[ServiceOverride]]   `conduit:"file-slot" path:"overrides"`
}
```

On disk, each key maps directly to one file instead of a child directory:

```text
environment/
  overrides/
    api.yaml
    worker.yaml
```

Why this works well:

- `FileSlot[T]` keeps the dynamic key space explicit without inventing an extra directory layer per item
- each file still participates in the normal typed-file lifecycle (`Load`, `Discover`, `Sync`, `Scan`)
- it matches cases where the filename itself is the contract, such as `*.yaml` overrides or per-tenant manifests

## Shared assets through links

```go
type Service struct {
	Root      layout.Dir      `conduit:"dir" path:"."`
	Config    formats.YAMLFile[ServiceConfig] `conduit:"format" path:"config.yaml"`
	SharedEnv layout.FileLink `conduit:"file-link" path:".env"`
	Cache     layout.DirLink  `conduit:"dir-link" path:"cache"`
}
```

This works well when the layout owns the link entry but not the target payload:

- `SharedEnv` can point at a checked-in `.env` template or a generated secret file
- `Cache` can point several services at one shared dependency cache directory
- `Link.Sync` manages only the symlink entry; the linked file or directory stays under separate ownership

## Tenant directories

```go
type Tenant struct {
	Profile formats.YAMLFile[map[string]string] `conduit:"format" path:"profile.yaml"`
}

type Tenants struct {
	Root  layout.Dir             `conduit:"dir" path:"."`
	Items layout.Slot[Tenant]    `conduit:"dir-slot" path:"tenants"`
}
```

This pattern is useful when keys come from user input or when the caller
explicitly manages cached membership:

- `Items.At(name)` composes and caches one named tenant on demand; call `Ensure` on known nodes explicitly
- callers can use `Items.Keys()` and `Items.Get(name)` to inspect cached membership
- `Items.Keys()` gives you a stable list of cached tenant names
