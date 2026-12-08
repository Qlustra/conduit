package layout

// ResultCode is an operation-specific outcome code returned by deep
// traversal operations and recorded in reports.
//
// Interpret a ResultCode together with the Operation that produced it.
type ResultCode uint8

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
	// LoadLoaded reports that content was loaded from disk.
	LoadLoaded ResultCode = iota + 16

	// LoadMissing reports that the target was observed missing on disk.
	LoadMissing

	// LoadTraversed reports that traversal continued through a container node.
	LoadTraversed

	// LoadNotApplicable reports that load does not apply to the visited node.
	LoadNotApplicable

	// LoadFailed reports that load failed.
	LoadFailed
)

const (
	// DiscoverPresent reports that the target was observed present on disk.
	DiscoverPresent ResultCode = iota + 32

	// DiscoverMissing reports that the target was observed missing on disk.
	DiscoverMissing

	// DiscoverTraversed reports that traversal continued through a container
	// node.
	DiscoverTraversed

	// DiscoverNotApplicable reports that discover does not apply to the visited
	// node.
	DiscoverNotApplicable

	// DiscoverFailed reports that discover failed.
	DiscoverFailed
)

const (
	// ScanPresent reports that the target was observed present on disk.
	ScanPresent ResultCode = iota + 48

	// ScanMissing reports that the target was observed missing on disk.
	ScanMissing

	// ScanTraversed reports that traversal continued through a container node.
	ScanTraversed

	// ScanNotApplicable reports that scan does not apply to the visited node.
	ScanNotApplicable

	// ScanFailed reports that scan failed.
	ScanFailed
)

const (
	// SyncWritten reports that content was written to disk.
	SyncWritten ResultCode = iota + 64

	// SyncTraversed reports that traversal continued through a container node.
	SyncTraversed

	// SyncNotApplicable reports that sync does not apply to the visited node.
	SyncNotApplicable

	// SyncSkippedNoContent reports that sync had nothing cached to write.
	SyncSkippedNoContent

	// SyncSkippedPolicy reports that sync was skipped by the current policy.
	SyncSkippedPolicy

	// SyncFailed reports that sync failed.
	SyncFailed
)

const (
	// ValidateOK reports that validation completed successfully for the visited
	// node.
	ValidateOK ResultCode = iota + 80

	// ValidateTraversed reports that validation continued through a container
	// node.
	ValidateTraversed

	// ValidateNotApplicable reports that validation does not apply to the
	// visited node.
	ValidateNotApplicable

	// ValidateFailed reports that validation failed.
	ValidateFailed
)
