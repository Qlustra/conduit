# Documentation

The module is split by package:

- `github.com/qlustra/conduit`: layout composition (`ComposeLayout`) and deep operations
- `github.com/qlustra/conduit/layout`: filesystem handlers, slots, text templates, `Context`, observation, validation, and reporting types
- `github.com/qlustra/conduit/policy`: pure operation and filesystem intent policy enums
- `github.com/qlustra/conduit/scope`: non-hereditary declaration tags and typed traversal pre-filter selectors
- `github.com/qlustra/conduit/recipe`: higher-level composite procedures (`Detect`, `Scaffold`, `ScaffoldMember`, `Generate`, `Update`)
- `github.com/qlustra/conduit/formats`: JSON, YAML, TOML, and managed `.env` typed files

The docs are split by intent:

- [Usage](usage/layout.md) explains the concepts and operational model.
- [Security & Safety Posture](security.md) documents Conduit's guarantees, non-goals, policy discipline, and trust boundaries.
- [API](api/readme.md) documents the exported package surface directly.
- [Examples](examples/layout.md) shows larger, realistic layouts and workflows.

## Usage guides

- [Layout usage](usage/layout.md)
- [Operations usage](usage/operations.md)
- [Formats usage](usage/formats.md)
- [States usage](usage/states.md)

## API reference

- [API index](api/readme.md)
- [Operations API](api/operations.md)
- [Layout API](api/layout.md)
- [Policy API](api/policy.md)
- [Scope API](api/scope.md)
- [Recipe API](api/recipe.md)
- [Formats API](api/formats.md)

## Examples

- [Layout examples](examples/layout.md)
- [Operations examples](examples/operations.md)
- [Formats examples](examples/formats.md)
