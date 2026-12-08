package layout

import (
	"fmt"

	"github.com/qlustra/conduit/internal/composition/binding"
)

func composeSlotMember[T any](composer binding.MemberComposer, path string, root Dir) (*T, error) {
	if composer == nil {
		return nil, fmt.Errorf("slot is not configured for member construction; bind it with conduit.ComposeLayout")
	}
	base := root.Path()
	if composed, ok := root.ComposedBaseDir(); ok {
		base = composed.Path()
	}
	item := new(T)
	if err := composer(path, base, item); err != nil {
		return nil, err
	}
	return item, nil
}
