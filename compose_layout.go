package conduit

import "github.com/qlustra/conduit/internal/composition"

// ComposeLayout binds a supported direct carrier or declared layout struct to
// root in memory without touching the filesystem.
//
// The root path must be non-empty ("" is rejected rather than normalized to
// "."), target must be a non-nil pointer to a struct, and declared handler
// fields must be value fields (not pointers). Role, path, scope, steward, and
// marker tags are validated upfront, and slots are configured for member
// construction before Slot.At is called. Binding is sequential and may leave
// earlier fields bound if a later declaration fails.
func ComposeLayout(root string, target any) error {
	return composition.Compose(root, target)
}
