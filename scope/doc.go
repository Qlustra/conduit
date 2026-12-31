// Package scope defines Conduit's typed topology selector algebra for
// pre-filtering deep operations via [github.com/qlustra/conduit/layout.Context.Scope].
//
// Scopes follow CSS's non-hereditary class mental model without string-expression
// footguns: declaration tags (scope:"a,b") mark only their direct node, while
// [Selector.Descendant] and [Selector.Child] match ancestor hops through
// enclosing junctions and slots. Combine selectors with [Has], [Any], [Or],
// [And], and [Not].
//
// All types in this package are pure value contracts with zero dependencies on
// layout, policy, Sail, or traversal. The zero [Selector] is unfiltered and
// matches every node.
package scope
