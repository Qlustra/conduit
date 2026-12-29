package policy

import "fmt"

// Observation selects evidence criteria for observation acquisition and comparison.
// Zero and masks containing unknown bits are invalid.
type Observation uint8

const (
	ObserveChecksum Observation = 1 << iota
	ObserveSize
	ObserveModTime
	ObservePermissions
	ObserveAll = ObserveChecksum | ObserveSize | ObserveModTime | ObservePermissions
)

// Validate rejects unspecified and unknown observation criteria.
func (p Observation) Validate() error {
	if p == 0 || p & ^ObserveAll != 0 {
		return fmt.Errorf("invalid ObservationPolicy %d", p)
	}
	return nil
}

// Conflict selects how Load, Refresh, and Save resolve divergent disk/memory state.
type Conflict uint8

const (
	ConflictFail Conflict = iota + 1
	ConflictPreferDiskState
	ConflictPreferMemoryState
)

// Validate rejects unspecified and unknown conflict selections.
func (p Conflict) Validate() error {
	if p < ConflictFail || p > ConflictPreferMemoryState {
		return fmt.Errorf("invalid ConflictPolicy %d", p)
	}
	return nil
}

// LoadStale selects how Load treats stale (missing on disk) sources.
type LoadStale uint8

const (
	LoadStaleFail LoadStale = iota + 1
	LoadStaleIgnore
	LoadStaleClear
)

// Validate rejects unspecified and unknown stale-load selections.
func (p LoadStale) Validate() error {
	if p < LoadStaleFail || p > LoadStaleClear {
		return fmt.Errorf("invalid LoadStalePolicy %d", p)
	}
	return nil
}

// LoadUnaccounted selects how deep Load treats unaccounted disk members.
type LoadUnaccounted uint8

const (
	LoadUnaccountedIgnore LoadUnaccounted = iota + 1
	LoadUnaccountedFail
)

// Validate rejects unspecified and unknown unaccounted-member selections.
func (p LoadUnaccounted) Validate() error {
	if p < LoadUnaccountedIgnore || p > LoadUnaccountedFail {
		return fmt.Errorf("invalid LoadUnaccountedPolicy %d", p)
	}
	return nil
}

// SaveExisting selects how Save treats existing entries on disk.
type SaveExisting uint8

const (
	// SaveExistingPreserve never overwrites an existing entry on disk.
	SaveExistingPreserve SaveExisting = iota + 1

	// SaveExistingRequireBaseline allows overwriting an existing entry only when
	// a protective baseline has been established and aligns with disk; when no
	// baseline exists (DiskUnknown), Save routes through ConflictPolicy as
	// Unverifiable.
	SaveExistingRequireBaseline

	// SaveExistingOverwrite allows overwriting an existing entry even without an
	// established baseline; when a baseline is present, ConflictPolicy still
	// guards against drift.
	SaveExistingOverwrite
)

// Validate rejects unspecified and unknown save-existing selections.
func (p SaveExisting) Validate() error {
	if p < SaveExistingPreserve || p > SaveExistingOverwrite {
		return fmt.Errorf("invalid SaveExistingPolicy %d", p)
	}
	return nil
}

// RefreshStale selects how Refresh treats stale cached dynamic members.
type RefreshStale uint8

const (
	RefreshStaleMark RefreshStale = iota + 1
	RefreshStalePrune
)

// Validate rejects unspecified and unknown stale-refresh selections.
func (p RefreshStale) Validate() error {
	if p < RefreshStaleMark || p > RefreshStalePrune {
		return fmt.Errorf("invalid RefreshStalePolicy %d", p)
	}
	return nil
}

// RefreshContent selects whether Refresh loads content after reconciling membership.
type RefreshContent uint8

const (
	RefreshContentOff RefreshContent = iota + 1
	RefreshContentOn
)

// Validate rejects unspecified and unknown refresh-content selections.
func (p RefreshContent) Validate() error {
	if p < RefreshContentOff || p > RefreshContentOn {
		return fmt.Errorf("invalid RefreshContentPolicy %d", p)
	}
	return nil
}
