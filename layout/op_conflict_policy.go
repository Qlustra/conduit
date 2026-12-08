package layout

import "fmt"

// ConflictPolicy selects how future operations resolve divergent content.
type ConflictPolicy uint8

const (
	ConflictFail ConflictPolicy = iota + 1
	ConflictPreferDiskState
	ConflictPreferMemoryState
)

// Validate rejects unspecified and unknown conflict selections.
func (p ConflictPolicy) Validate() error {
	if p < ConflictFail || p > ConflictPreferMemoryState {
		return fmt.Errorf("invalid ConflictPolicy %d", p)
	}
	return nil
}
