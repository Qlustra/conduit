// Package policy defines Conduit's operation and filesystem intent policies.
//
// Every policy type in this package rejects its zero value (0) as unspecified
// so uninitialized option structs fail closed rather than silently applying
// hidden behavior. Start from [github.com/qlustra/conduit/layout.DefaultContext],
// [github.com/qlustra/conduit/layout.DefaultCopyOptions], or
// [github.com/qlustra/conduit/layout.DefaultRunOptions] and override individual
// fields as needed.
//
// All policies are pure value contracts with zero dependencies on handlers,
// topology, or traversal, allowing internal primitives, layout handlers, deep
// operations, and callers to share one authoritative policy vocabulary.
package policy
