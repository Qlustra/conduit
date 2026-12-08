package layout

import "fmt"

// LoadStalePolicy selects how a future Load treats stale sources.
type LoadStalePolicy uint8

const (
	LoadStaleFail LoadStalePolicy = iota + 1
	LoadStaleIgnore
	LoadStaleClear
)

// Validate rejects unspecified and unknown selections.
func (p LoadStalePolicy) Validate() error {
	if p < LoadStaleFail || p > LoadStaleClear {
		return fmt.Errorf("invalid LoadStalePolicy %d", p)
	}
	return nil
}

// LoadUnaccountedPolicy selects how a future Load treats unaccounted members.
type LoadUnaccountedPolicy uint8

const (
	LoadUnaccountedIgnore LoadUnaccountedPolicy = iota + 1
	LoadUnaccountedFail
)

// Validate rejects unspecified and unknown selections.
func (p LoadUnaccountedPolicy) Validate() error {
	if p < LoadUnaccountedIgnore || p > LoadUnaccountedFail {
		return fmt.Errorf("invalid LoadUnaccountedPolicy %d", p)
	}
	return nil
}
