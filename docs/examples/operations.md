# Operations examples

These examples show the intent behind each operation and how they fit together in realistic flows.

## Bootstrap a new service

Goal: create the filesystem contract first, then write initial config.

```go
var ws Workspace

_ = conduit.ComposeLayout("/srv/workspace", &ws)
_ = ws.Root.Ensure(conduit.DefaultContext)
_ = ws.Services.Ensure(conduit.DefaultContext)

svc, _ := ws.Services.At("api")
_ = svc.Root.Ensure(conduit.DefaultContext)
_ = svc.Config.Ensure(conduit.DefaultContext)
svc.Config.Set(ServiceConfig{
	Name: "api",
	Port: 8080,
})

_, _ = svc.Config.Sync(conduit.DefaultContext)
```

Why the sequence matters:

- `ComposeLayout` binds paths
- explicit `Ensure` calls materialize the known nodes
- `At` composes one named dynamic child
- `Config.Sync` persists that node's in-memory config

## Sync only dirty content

Goal: avoid rewriting typed files that are already loaded or already synced.

```go
ctx := conduit.DefaultContext
ctx.SyncPolicy = conduit.SyncIfDirty

_, _ = svc.Config.Sync(ctx)
```

Why the policy matters:

- dirty typed files are written
- loaded-but-unchanged typed files are skipped
- already-synced typed files are skipped

## Work with one cached item

Slot membership is managed explicitly; Conduit does not recursively discover,
load, or scan slot entries. Obtain or compose an item, then call its local
`Load`, `Discover`, or `Scan` methods as needed:

```go
svc, err := ws.Services.At("api")
if err != nil {
	return err
}

_, err = svc.Config.Load(conduit.DefaultContext)
if err != nil {
	return err
}
if svc.Config.HasContent() {
	cfg := svc.Config.MustGet()
	cfg.Port = 9090
	svc.Config.Set(cfg)
	_, err = svc.Config.Sync(conduit.DefaultContext)
}
return err
```

Use `svc.Config.Discover()` or `svc.Config.Scan()` to update disk knowledge for
that typed file without loading or replacing its cached content. These shallow
operations do not enumerate other slot items. The subsequent local `Sync` call
persists only that typed file; call `Sync` separately for any other relevant
format-backed or link node. Deep `conduit.Load` traverses existing topology; it does not discover members or provide a
higher-level recipe engine.

## Initialize defaults lazily

Goal: keep a default in memory only when a file is missing.

```go
svc := ws.Services.MustAt("worker")

loadCtx := conduit.DefaultContext
loadCtx.LoadStalePolicy = conduit.LoadStaleClear
_, _ = svc.Config.LoadOrInit(ServiceConfig{
	Name: "worker",
	Port: 7000,
}, loadCtx)

ctx := conduit.DefaultContext
ctx.SyncPolicy = conduit.SyncIfMissing

_, _ = svc.Config.Sync(ctx)
```

This writes the default only after the file has been observed missing, and it skips later sync passes once the file exists.

## Require force only when a file has meaningful content

Goal: treat whitespace-only or comment-only files as safe to replace, while requiring explicit force for real content.

```go
hasMeaningfulContent := func(line string) (bool, error) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return false, nil
	}
	return true, nil
}

readme := layout.NewFile("/srv/workspace/README.md")

matched, err := readme.MatchLinesIfExists(layout.DefaultContext, hasMeaningfulContent)
if err != nil {
	return err
}

if matched && !force {
	return fmt.Errorf("refusing to replace %s without --force", readme.Path())
}

if err := readme.WriteBytes([]byte("# generated\n"), layout.DefaultContext); err != nil {
	return err
}
```

Why the sequence matters:

- `MatchLinesIfExists` keeps your notion of meaningful content in one small callback
- `MatchLinesIfExists` folds the common missing-file case into `false`
- `MatchLinesIfExists` removes the `bufio.Scanner` boilerplate for the common line-oriented case
- the matcher can stop at the first line that proves `--force` is needed
- the write path stays separate and explicit

Root `conduit.Render` and `conduit.Validate` traverse declared handlers and cached
members and can report per-path outcomes. Other current operations shown here remain
local. Validation options remain available to node-level implementations.
