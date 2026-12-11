package layout

import "fmt"

// ObservationPolicy selects evidence for local observation and comparison.
// Zero and masks containing unknown bits are invalid.
type ObservationPolicy uint8

const (
	ObserveChecksum ObservationPolicy = 1 << iota
	ObserveSize
	ObserveModTime
	ObservePermissions
	ObserveAll = ObserveChecksum | ObserveSize | ObserveModTime | ObservePermissions
)

// Validate rejects unspecified and unknown criteria.
func (p ObservationPolicy) Validate() error {
	if p == 0 || p & ^ObserveAll != 0 {
		return fmt.Errorf("invalid ObservationPolicy %d", p)
	}
	return nil
}
