// Package conduit provides the root deep operations and layout composition
// entry points for Conduit.
//
// Callers use this package for topology-wide operations (`ComposeLayout`,
// `Ensure`, `Load`, `Save`, `AcceptBaseline`, `Refresh`, `Status`, `Validate`,
// `Render`, `Seed`, `Clear`, `Empty`, `Reset`).
//
// Concrete filesystem handlers, `Context`, `DefaultContext()`, observation, and
// reporting types live in package layout. Policy value types live in package
// policy. Scope selectors live in package scope. Higher-level composite
// procedures live in package recipe. Codec-backed typed file wrappers live in
// package formats.
package conduit
