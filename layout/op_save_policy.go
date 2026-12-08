package layout

import "fmt"

// SaveExistingPolicy selects how a future deep Save treats existing subjects.
// It does not configure the existing local Format.Save method.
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
