package conduit

import "github.com/qlustra/conduit/internal/composition"

// ComposeLayout binds a supported direct carrier or conduit/path declaration
// layout in memory. Slots are configured for member construction; binding may
// leave partial changes if a later declaration fails. No filesystem IO occurs.
func ComposeLayout(root string, target any) error {
	return composition.Compose(root, target)
}
