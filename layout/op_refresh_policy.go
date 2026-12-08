package layout

import "fmt"

// RefreshStalePolicy selects how a future Refresh treats stale members.
type RefreshStalePolicy uint8

const (
	RefreshStaleMark RefreshStalePolicy = iota + 1
	RefreshStalePrune
)

// Validate rejects unspecified and unknown selections.
func (p RefreshStalePolicy) Validate() error {
	if p < RefreshStaleMark || p > RefreshStalePrune {
		return fmt.Errorf("invalid RefreshStalePolicy %d", p)
	}
	return nil
}

// RefreshContentPolicy selects whether a future Refresh loads content.
type RefreshContentPolicy uint8

const (
	RefreshContentOff RefreshContentPolicy = iota + 1
	RefreshContentOn
)

// Validate rejects unspecified and unknown selections.
func (p RefreshContentPolicy) Validate() error {
	if p < RefreshContentOff || p > RefreshContentOn {
		return fmt.Errorf("invalid RefreshContentPolicy %d", p)
	}
	return nil
}
