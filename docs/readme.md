# Documentation

Conduit is organized into six public packages:

- `github.com/qlustra/conduit`: topology composition (`ComposeLayout`) and the 12 deep operations
- `github.com/qlustra/conduit/recipe`: higher-level composite procedures (`Detect`, `Scaffold`, `ScaffoldMember`, `Generate`, `Update`, `UpdateLink`)
- `github.com/qlustra/conduit/layout`: filesystem handlers, slots, text templates, `Context` / `DefaultContext()`, observation, validation, and reporting types
- `github.com/qlustra/conduit/policy`: stdlib-only operation and filesystem intent policy enums
- `github.com/qlustra/conduit/scope`: stdlib-only non-hereditary declaration tags and typed traversal pre-filter selectors
- `github.com/qlustra/conduit/formats`: JSON, YAML, TOML, and managed `.env` typed files

## Start here

If you are new to Conduit, follow this path:

1. Read the [README quick start](../readme.md#quick-start) to see a complete workspace lifecycle (`ComposeLayout` → `Scaffold` → `Detect` → `ScaffoldMember` → `Update` → `Generate`).
2. Read [Layout usage](usage/layout.md) to learn carriers, paths, junctions, and dynamic slots.
3. Read [Recipes & scopes usage](usage/recipes.md) for high-level workspace procedures (`steward` tags, `marker` qualifiers, and `scope` composition).
4. Read [Security & Safety Posture](security.md) for Conduit's defaults, guarantees, non-goals, and caller trust boundaries.
5. Dive into [Operations usage](usage/operations.md), [States usage](usage/states.md), and [API reference](api/readme.md) when you need custom multi-node traversals or conflict policies.

If you are using an AI coding agent in a project that imports Conduit, see the portable skill at [`skills/conduit/SKILL.md`](../skills/conduit/SKILL.md).

## Guides by intent

### Usage guides (concepts & mental model)

- [Layout usage](usage/layout.md) — handlers, tags, junctions, slots, and composition
- [Recipes & scopes usage](usage/recipes.md) — `Detect`, `Scaffold`, `ScaffoldMember`, `Update`, `Generate`, `steward`, `marker`, and `scope`
- [Operations usage](usage/operations.md) — deep operations, contexts, completion, and reporting
- [States usage](usage/states.md) — observations, protective baselines, alignment, and conflicts
- [Formats usage](usage/formats.md) — typed JSON/YAML/TOML/Env files and `TextTemplate[C]`
- [Security & Safety Posture](security.md) — threat model, fail-closed policies, atomic staging, and trust boundaries

### API reference (exported package surfaces)

- [API index](api/readme.md)
- [Recipe API](api/recipe.md)
- [Operations API](api/operations.md)
- [Scope API](api/scope.md)
- [Layout API](api/layout.md)
- [Policy API](api/policy.md)
- [Formats API](api/formats.md)

### Examples (end-to-end patterns)

- [Layout examples](examples/layout.md)
- [Operations examples](examples/operations.md)
- [Formats examples](examples/formats.md)
