# Scope API

This page documents the exported `github.com/qlustra/conduit/scope` package.

Package `scope` defines the stdlib-only tag vocabulary and typed selector algebra used to pre-filter Conduit deep operations through `layout.Context.Scope`.

## Declaration tags

Fields in a Conduit layout struct may carry an optional `scope` struct tag alongside `conduit` and `path`:

```go
type BuildTarget struct {
	Out struct {
		Log     formats.JSONFile[Log] `conduit:"format" path:"build.log" scope:"log, artifact"`
		Scratch layout.File           `conduit:"file" path:"scratch.tmp" scope:"scratch"`
	} `conduit:"junction" path:"out" scope:"out"`
	Matrix formats.YAMLFile[Matrix] `conduit:"format" path:"matrix.yaml" scope:"validation"`
}
```

- Tag values are comma-separated scope names trimmed of outer whitespace; each name must match `[A-Za-z0-9_-]+`.
- Empty tags (`scope:""`), empty segments (`scope:"a,,b"`), and malformed names (`scope:"bad name"`) fail fast during `conduit.ComposeLayout` and deep-operation traversal.
- Scope tags are **non-hereditary**: tagging a node marks only that node, never its descendants.
- `Junction`s (`conduit:"junction"`) may carry `scope` tags strictly as ancestor hops for `Descendant` and `Child` selectors; deep operations never target or execute on junctions.
- Collections (`Slot[T]`, `FileSlot[T]`, `LinkSlot[T]`) act both as targetable nodes and as the immediate parent hop for their cached members.
- Unselected nodes are wholesale ignored by deep operations: no hooks run, no `layout.Reporter` entries are emitted, and `Completion` is unaffected. Traversal still descends through unselected junctions and unselected collections (skipping collection hooks and member-eligibility gates) to reach selected descendants.

## Types

### `Selector`

```go
type Selector struct { ... }
```

Immutable value type selecting target nodes from their own `Tags` and enclosing ancestor `Tags` trail.

- The zero `Selector` (`var s scope.Selector`) is unfiltered: `s.IsZero() == true` and it matches every node.
- Constructed selectors are validated upfront by `layout.Context.ValidateFor(op)` across all 12 deep operations before visiting any node.

Constructors:

- `Has(names ...string) Selector`: matches a node carrying **all** listed scope names; requires at least one valid name
- `Any() Selector`: matches any node (wildcard `*`, e.g., `scope.Has("outputs").Child(scope.Any())`)
- `Or(selectors ...Selector) Selector`: matches when at least one child selector matches; requires at least one non-zero valid child
- `And(selectors ...Selector) Selector`: matches when every child selector matches; requires at least one non-zero valid child
- `Not(selector Selector) Selector`: matches when `selector` does not match; requires a non-zero valid child

Combinator methods (left-to-right ancestor/parent order):

- `(parent Selector) Descendant(target Selector) Selector`: matches when `target` matches the node and some ancestor in its enclosing `Junction`/`Slot` chain matches `parent`
- `(parent Selector) Child(target Selector) Selector`: matches when `target` matches the node and its immediate enclosing `Junction`/`Slot` parent matches `parent`

Evaluation and inspection methods:

- `(s Selector) IsZero() bool`: reports whether `s` is the unfiltered zero selector
- `(s Selector) Validate() error`: validates `s` and all nested selectors; returns `nil` for the zero selector
- `(s Selector) Matches(ancestors []Tags, node Tags) bool`: reports whether a node with `node` tags and enclosing `ancestors` trail (outermost to immediate parent) satisfies `s`

### `Tags`

```go
type Tags struct { ... }
```

Immutable normalized set of scope names attached to one declaration node.

Functions and methods:

- `ParseTags(raw string) (Tags, error)`: parses a comma-separated scope tag value, trims outer whitespace around each name, validates every name, and deduplicates while preserving order
- `ValidateName(name string) error`: validates a single scope name against `[A-Za-z0-9_-]+`
- `(t Tags) Has(name string) bool`: reports whether `t` contains `name`
- `(t Tags) Len() int`: returns the number of distinct scope names in `t`
- `(t Tags) IsEmpty() bool`: reports whether `t` has no names
- `(t Tags) Values() []string`: returns a defensive copy of the names in `t`

## Example

```go
ctx := layout.DefaultContext()
ctx.Scope = scope.Or(
	scope.Has("build").Descendant(scope.Has("log")),
	scope.Has("validation"),
	scope.Has("manifest"),
)

completion, err := conduit.Load(&workspace, ctx)
```
