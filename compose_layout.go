package conduit

import "github.com/qlustra/conduit/internal/composition"

// ComposeLayout is provisional. It interprets the conduit/path grammar, binds
// supported declarations in memory without filesystem operations, and may leave
// partial bindings if a later declaration fails. For slots, it binds only the
// source roots; member construction retains the legacy layout-tag grammar.
func ComposeLayout(root string, target any) error {
	return composition.Compose(root, target)
}
