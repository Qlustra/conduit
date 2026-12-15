package layout

import "fmt"

// SaveExistingPolicy selects how Save treats existing subjects.
type SaveExistingPolicy uint8

const (
	SaveExistingPreserve SaveExistingPolicy = iota + 1
	SaveExistingOverwrite
)

// Validate rejects unspecified and unknown selections.
func (p SaveExistingPolicy) Validate() error {
	if p < SaveExistingPreserve || p > SaveExistingOverwrite {
		return fmt.Errorf("invalid SaveExistingPolicy %d", p)
	}
	return nil
}
