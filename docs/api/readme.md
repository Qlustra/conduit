# API reference

This section documents the exported surface across the six public packages:

- `github.com/qlustra/conduit` for topology composition and deep operations
- `github.com/qlustra/conduit/layout` for filesystem handlers, `Context`, observation, validation, and reporting types
- `github.com/qlustra/conduit/policy` for operation and filesystem intent policy enums
- `github.com/qlustra/conduit/scope` for declaration tags and typed traversal pre-filter selectors
- `github.com/qlustra/conduit/recipe` for higher-level composite procedures (`Detect`, `Scaffold`, `ScaffoldMember`, `Generate`, `Update`)
- `github.com/qlustra/conduit/formats` for codec-backed typed files

It is intentionally reference-oriented:

- [Operations API](operations.md) covers the root `conduit` package.
- [Layout API](layout.md) covers the `layout` package.
- [Policy API](policy.md) covers the `policy` package.
- [Scope API](scope.md) covers the `scope` package.
- [Recipe API](recipe.md) covers the `recipe` package.
- [Formats API](formats.md) covers the `formats` package.

For conceptual guidance, use the [usage docs](../usage/layout.md). For longer walkthroughs, use the [examples](../examples/layout.md).
