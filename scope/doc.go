// Package scope defines Conduit's typed topology selector algebra.
//
// Scopes follow CSS's non-hereditary class mental model without string-expression
// footguns: declaration tags (scope:"a,b") mark only their direct node, while
// Descendant and Child combinators match ancestor hops through enclosing
// Junctions and Slots.
//
// All types in this package are pure value contracts with zero dependencies on
// layout, policy, Sail, or traversal. The zero Selector is unfiltered and
// matches every node.
package scope
