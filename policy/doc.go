// Package policy defines Conduit's operation and filesystem intent policies.
//
// All policies are pure value contracts with zero dependencies on handlers,
// topology, or traversal, allowing internal primitives, layout handlers, deep
// operations, and callers to share one authoritative policy vocabulary.
package policy
