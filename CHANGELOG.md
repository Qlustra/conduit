# Changelog

## Unreleased

Preparing the `v1.0.0` stable release of Conduit.

### Architecture & public packages
- Organized Conduit into six focused public packages with strict dependency boundaries: `conduit`, `recipe`, `layout`, `policy`, `scope`, and `formats` (with `policy` and `scope` stdlib-only and `layout` usable standalone without Sail).
- Rebuilt topology composition (`ComposeLayout`) and deep traversal on Sail v1.1.0 with compiler-sealed Carriers, zero-export composition bindings, and shared pointer-only dynamic collections (`Slot[T]`, `FileSlot[T]`, `LinkSlot[T]`).
- Implemented the 12 explicit deep operations returning `(layout.Completion, error)`: `Ensure`, `Load`, `Save`, `AcceptBaseline`, `Refresh`, `Status`, `Validate`, `Render`, `Seed`, `Clear`, `Empty`, and `Reset`.
- Separated current disk `Observation` from `Save`'s independent protective `Baseline` with relational alignment (`Aligned`, `Diverged`, `Unverifiable`) and shared `ConflictPolicy` semantics.

### Scopes & composite recipes
- Added `package scope` for non-hereditary `scope:"..."` declaration tags and a typed Go selector algebra (`Has`, `Any`, `Or`, `And`, `Not`, `Descendant`, `Child`) wired into `layout.Context.Scope`.
- Added `steward:"seeded"` / `steward:"auto-generated"` lifecycle ownership tags and `conduit:"...,marker"` physical recognition qualifiers.
- Added `package recipe` providing five non-overlapping composite workflows: `Detect`, `Scaffold`, `ScaffoldMember` / `ScaffoldFileMember` / `ScaffoldLinkMember`, `Generate`, and `Update` / `UpdateLink`, each returning an aggregate and per-phase `Outcome`.

### Security & safety hardening
- Enforced fail-closed zero-value rejection across all 14 policy enums in `package policy`, paired with fresh default-profile functions (`layout.DefaultContext()`, `layout.DefaultCopyOptions()`, `layout.DefaultRunOptions()`).
- Enforced `PathSafetyPolicy` uniformly across all filesystem-touching `layout` methods, rejected symlink leaves and special files on `File`/`Dir`/`Exec`/copy operations, and prevented empty paths (`""`) from normalizing to `"."`.
- Hardened atomic replacement (`policy.WriteAtomicReplace`) for both files and symlinks (`Link.Save`) using private `0700` per-operation staging directories with explicit `EXDEV` errors rather than silent destination-adjacent fallback.
- Defaulted `Save` to `policy.SaveExistingRequireBaseline` + `policy.ConflictFail`, added `recipe.Update`/`UpdateLink` pre-save baseline protection and exact `MemoryState` rollback, and normalized relative `Exec` paths with `./` plus bounded execute-bit derivation in `Exec.Ensure`.
- Added `CeilingDirs` and Unix `st_dev` mount-boundary stops (`DiscoverAcrossFilesystem: false` default) to `recipe.Detect`.
- Switched `formats.YAMLFile` to maintained `go.yaml.in/yaml/v3`, added defensive map cloning to `formats.EnvFile`, and added key/NUL validation to `EnvMap`/`EnvList`.
- Published the threat model, non-goals, and caller trust boundaries in `docs/security.md`.

### Documentation, tooling & agent support
- Rewrote first-contact `readme.md` and `docs/readme.md`, added `docs/usage/recipes.md`, and added runnable `Example*` tests across `conduit`, `recipe`, `scope`, and `formats` plus `recipe/readme_quickstart_test.go`.
- Added the portable consumer agent skill under `skills/conduit/` (`SKILL.md` + focused `references/`).
- Updated `Taskfile.yml` and added `.github/workflows/tests.yml` CI validation (`go vet`, `go test -race`, and Windows cross-build).

*(Pre-v1 exploratory tags `v0.0.1`–`v0.0.21` predate the Sail-backed v1 architecture.)*
