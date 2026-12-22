package layout

import (
	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/composition/binding"
)

// Unexported aliases hide embedded Carrier role witnesses, composition anchors,
// and sealed collection stores from the public Handler surface while keeping
// them compiler-sealed.
type (
	directoryRole  = carrier.DirectoryRole
	fileRole       = carrier.FileRole
	executableRole = carrier.ExecutableRole
	formatRole     = carrier.FormatRole
	templateRole   = carrier.TemplateRole
	anyLinkRole    = carrier.AnyLinkRole
	fileLinkRole   = carrier.FileLinkRole
	dirLinkRole    = carrier.DirLinkRole
	dirSlotRole    = carrier.DirSlotRole
	fileSlotRole   = carrier.FileSlotRole
	linkSlotRole   = carrier.LinkSlotRole

	compositionAnchor  = binding.Anchor
	memberStore[T any] = carrier.MemberStore[T]
)
