package scope

import "slices"

import "fmt"

type expr interface {
	matches(ancestors []Tags, node Tags) bool
}

// Selector is an immutable pre-filter evaluated against a node's own declared
// Tags and its enclosing ancestor trail (Junctions and Slots).
//
// The zero Selector is unfiltered and matches every node. Invalid combinator
// configurations record an error surfaced upfront by Validate.
type Selector struct {
	node expr
	err  error
}

// IsZero reports whether s is the unfiltered zero Selector.
func (s Selector) IsZero() bool {
	return s.node == nil && s.err == nil
}

// Validate reports any configuration error recorded while constructing s.
// The zero Selector is valid.
func (s Selector) Validate() error {
	return s.err
}

// Matches evaluates s against a node's enclosing ancestor trail (ordered from
// outermost ancestor to immediate parent) and the node's own declared Tags.
// The zero Selector matches every node; an invalid Selector matches nothing.
func (s Selector) Matches(ancestors []Tags, node Tags) bool {
	if s.err != nil {
		return false
	}
	if s.node == nil {
		return true
	}
	return s.node.matches(ancestors, node)
}

type hasExpr struct {
	names []string
}

func (e hasExpr) matches(_ []Tags, node Tags) bool {
	for _, name := range e.names {
		if !node.Has(name) {
			return false
		}
	}
	return true
}

// Has matches a node that directly carries every listed scope name
// (analogous to CSS compound classes such as .log.error).
func Has(names ...string) Selector {
	if len(names) == 0 {
		return Selector{err: fmt.Errorf("scope.Has requires at least one scope name")}
	}
	seen := make(map[string]struct{}, len(names))
	copied := make([]string, 0, len(names))
	for _, name := range names {
		if err := ValidateName(name); err != nil {
			return Selector{err: fmt.Errorf("scope.Has: %w", err)}
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		copied = append(copied, name)
	}
	return Selector{node: hasExpr{names: copied}}
}

type anyExpr struct{}

func (anyExpr) matches([]Tags, Tags) bool { return true }

// Any matches any node regardless of its own tags (analogous to CSS *).
// Use Any with Descendant or Child to opt into matching all nodes below a
// tagged ancestor (for example, scope.Has("build").Descendant(scope.Any())).
func Any() Selector {
	return Selector{node: anyExpr{}}
}

type descendantExpr struct {
	parent expr
	target expr
}

func (e descendantExpr) matches(ancestors []Tags, node Tags) bool {
	if !e.target.matches(ancestors, node) {
		return false
	}
	for i, ancestor := range slices.Backward(ancestors) {
		if e.parent.matches(ancestors[:i], ancestor) {
			return true
		}
	}
	return false
}

// Descendant matches a node satisfying target that has at least one enclosing
// ancestor (Junction or Slot) satisfying parent (analogous to CSS "parent target").
func (parent Selector) Descendant(target Selector) Selector {
	if parent.err != nil {
		return Selector{err: fmt.Errorf("scope.Descendant parent: %w", parent.err)}
	}
	if parent.node == nil {
		return Selector{err: fmt.Errorf("scope.Descendant requires a non-zero parent selector")}
	}
	if target.err != nil {
		return Selector{err: fmt.Errorf("scope.Descendant target: %w", target.err)}
	}
	if target.node == nil {
		return Selector{err: fmt.Errorf("scope.Descendant requires a non-zero target selector")}
	}
	return Selector{node: descendantExpr{parent: parent.node, target: target.node}}
}

type childExpr struct {
	parent expr
	target expr
}

func (e childExpr) matches(ancestors []Tags, node Tags) bool {
	if len(ancestors) == 0 {
		return false
	}
	if !e.target.matches(ancestors, node) {
		return false
	}
	last := len(ancestors) - 1
	return e.parent.matches(ancestors[:last], ancestors[last])
}

// Child matches a node satisfying target whose immediate enclosing parent
// (Junction or Slot) satisfies parent (analogous to CSS "parent > target").
func (parent Selector) Child(target Selector) Selector {
	if parent.err != nil {
		return Selector{err: fmt.Errorf("scope.Child parent: %w", parent.err)}
	}
	if parent.node == nil {
		return Selector{err: fmt.Errorf("scope.Child requires a non-zero parent selector")}
	}
	if target.err != nil {
		return Selector{err: fmt.Errorf("scope.Child target: %w", target.err)}
	}
	if target.node == nil {
		return Selector{err: fmt.Errorf("scope.Child requires a non-zero target selector")}
	}
	return Selector{node: childExpr{parent: parent.node, target: target.node}}
}

type orExpr struct {
	children []expr
}

func (e orExpr) matches(ancestors []Tags, node Tags) bool {
	for _, c := range e.children {
		if c.matches(ancestors, node) {
			return true
		}
	}
	return false
}

// Or matches when at least one listed selector matches (analogous to CSS "a, b").
func Or(selectors ...Selector) Selector {
	if len(selectors) == 0 {
		return Selector{err: fmt.Errorf("scope.Or requires at least one selector")}
	}
	children := make([]expr, len(selectors))
	for i, s := range selectors {
		if s.err != nil {
			return Selector{err: fmt.Errorf("scope.Or selector %d: %w", i+1, s.err)}
		}
		if s.node == nil {
			return Selector{err: fmt.Errorf("scope.Or selector %d must not be zero", i+1)}
		}
		children[i] = s.node
	}
	return Selector{node: orExpr{children: children}}
}

type andExpr struct {
	children []expr
}

func (e andExpr) matches(ancestors []Tags, node Tags) bool {
	for _, c := range e.children {
		if !c.matches(ancestors, node) {
			return false
		}
	}
	return true
}

// And matches when every listed selector matches.
func And(selectors ...Selector) Selector {
	if len(selectors) == 0 {
		return Selector{err: fmt.Errorf("scope.And requires at least one selector")}
	}
	children := make([]expr, len(selectors))
	for i, s := range selectors {
		if s.err != nil {
			return Selector{err: fmt.Errorf("scope.And selector %d: %w", i+1, s.err)}
		}
		if s.node == nil {
			return Selector{err: fmt.Errorf("scope.And selector %d must not be zero", i+1)}
		}
		children[i] = s.node
	}
	return Selector{node: andExpr{children: children}}
}

type notExpr struct {
	inner expr
}

func (e notExpr) matches(ancestors []Tags, node Tags) bool {
	return !e.inner.matches(ancestors, node)
}

// Not matches when inner does not match (analogous to CSS :not(...)).
func Not(inner Selector) Selector {
	if inner.err != nil {
		return Selector{err: fmt.Errorf("scope.Not: %w", inner.err)}
	}
	if inner.node == nil {
		return Selector{err: fmt.Errorf("scope.Not requires a non-zero selector")}
	}
	return Selector{node: notExpr{inner: inner.node}}
}
