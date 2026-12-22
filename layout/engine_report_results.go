package layout

// ResultCode is an operation-specific outcome code returned by deep
// traversal operations and recorded in reports.
//
// Interpret a ResultCode together with the Operation that produced it.
type ResultCode uint8

// IsIncomplete reports whether r represents a failed or policy-preserved
// outcome that leaves an operation's intended effect incomplete.
func (r ResultCode) IsIncomplete() bool {
	switch r {
	case EffectFailed, EnsureFailed, ValidateFailed, RefreshMemberFailure,
		EffectPreserved, EffectPreservedPolicy, EffectPreservedConflict,
		EffectPreservedUnverifiable, LoadPreservedMissing:
		return true
	default:
		return false
	}
}

// Completion describes effect fulfillment separately from execution error.
// A completion accompanying a non-nil error is not a successful outcome.
type Completion uint8

const (
	CompletionComplete Completion = iota + 1
	CompletionIncomplete
)

// General effect results can be reported for any operation. Preserved denotes
// an intended effect declined by policy, not an execution failure.
const (
	EffectApplied ResultCode = iota + 96
	EffectAlreadySatisfied
	EffectPreserved
	EffectFailed
	EffectPreservedConflict
	EffectPreservedPolicy
	EffectPreservedUnverifiable
)

const (
	// EnsureEnsured reports that the visited node was ensured successfully.
	EnsureEnsured ResultCode = iota + 1

	// EnsureSkippedPolicy reports that ensure was skipped by the current ensure
	// policy.
	EnsureSkippedPolicy

	// EnsureFailed reports that ensure failed.
	EnsureFailed
)

const (
	// LoadMissing reports that the target was observed missing on disk.
	LoadMissing ResultCode = 17

	// LoadTraversed reports that traversal continued through a container node.
	LoadTraversed ResultCode = 18

	// LoadPreservedMissing reports that a local Load retained a missing source's content.
	LoadPreservedMissing ResultCode = 21
)

const (
	RefreshRetained ResultCode = iota + 32
	RefreshMarked
	RefreshPruned
	RefreshAdopted
	RefreshMemberFailure
)

const (
	// ValidateOK reports that validation completed successfully for the visited
	// node.
	ValidateOK ResultCode = 80

	// ValidateFailed reports that validation failed.
	ValidateFailed ResultCode = 83
)
