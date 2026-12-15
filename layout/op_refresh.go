package layout

import "os"

// MemberEvidence records the last complete collection enumeration for a cached
// entry, not a live query or an observation of its descendants. Mode is meaningful
// only for DiskPresent and contains the entry's file type bits.
type MemberEvidence struct {
	State DiskState
	Mode  os.FileMode
}

// RefreshMemberAction describes a membership outcome for an enumerated key.
type RefreshMemberAction uint8

const (
	RefreshMemberRetained RefreshMemberAction = iota + 1
	RefreshMemberMarked
	RefreshMemberPruned
	RefreshMemberAdopted
	RefreshMemberFailed
)

// RefreshMemberResult records an individual membership outcome.
type RefreshMemberResult struct {
	Name     string
	Evidence MemberEvidence
	Action   RefreshMemberAction
	Err      error
}

// RefreshMembersResult retains completed outcomes when construction fails.
// Enumerated is false if membership evidence was not completely acquired.
type RefreshMembersResult struct {
	Enumerated bool
	Members    []RefreshMemberResult
}
