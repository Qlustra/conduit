package conduit

import (
	"github.com/qlustra/conduit/layout"
)

// Dir is an alias for layout.Dir.
type Dir = layout.Dir

// File is an alias for layout.File.
type File = layout.File

// FileFingerprint is an alias for layout.FileFingerprint.
type FileFingerprint = layout.FileFingerprint

// Context is an alias for layout.Context.
//
// Use it from the root conduit package when you want the convenience facade.
// See layout.Context for the full field and behavior documentation.
type Context = layout.Context

// Policy contracts for future deep operations; the types do not provide drivers.
type ObservationPolicy = layout.ObservationPolicy
type ConflictPolicy = layout.ConflictPolicy
type RefreshStalePolicy = layout.RefreshStalePolicy
type RefreshContentPolicy = layout.RefreshContentPolicy
type LoadStalePolicy = layout.LoadStalePolicy
type LoadUnaccountedPolicy = layout.LoadUnaccountedPolicy
type SaveExistingPolicy = layout.SaveExistingPolicy

const (
	ObserveChecksum           = layout.ObserveChecksum
	ObserveSize               = layout.ObserveSize
	ObserveModTime            = layout.ObserveModTime
	ObservePermissions        = layout.ObservePermissions
	ObserveAll                = layout.ObserveAll
	ConflictFail              = layout.ConflictFail
	ConflictPreferDiskState   = layout.ConflictPreferDiskState
	ConflictPreferMemoryState = layout.ConflictPreferMemoryState
	RefreshStaleMark          = layout.RefreshStaleMark
	RefreshStalePrune         = layout.RefreshStalePrune
	RefreshContentOff         = layout.RefreshContentOff
	RefreshContentOn          = layout.RefreshContentOn
	LoadStaleFail             = layout.LoadStaleFail
	LoadStaleIgnore           = layout.LoadStaleIgnore
	LoadStaleClear            = layout.LoadStaleClear
	LoadUnaccountedIgnore     = layout.LoadUnaccountedIgnore
	LoadUnaccountedFail       = layout.LoadUnaccountedFail
	SaveExistingPreserve      = layout.SaveExistingPreserve
	SaveExistingOverwrite     = layout.SaveExistingOverwrite
)

// Completion is the effect-completeness dimension of an operation outcome.
type Completion = layout.Completion

const (
	CompletionComplete      = layout.CompletionComplete
	CompletionIncomplete    = layout.CompletionIncomplete
	EffectApplied           = layout.EffectApplied
	EffectAlreadySatisfied  = layout.EffectAlreadySatisfied
	EffectPreserved         = layout.EffectPreserved
	EffectFailed            = layout.EffectFailed
	EffectPreservedConflict = layout.EffectPreservedConflict
	EffectPreservedPolicy   = layout.EffectPreservedPolicy
)

// SyncPolicy is an alias for layout.SyncPolicy.
//
// It controls which in-memory states Sync may write. See
// layout.SyncPolicy for the full policy model and constant descriptions.
type SyncPolicy = layout.SyncPolicy

// EnsurePolicy is an alias for layout.EnsurePolicy.
//
// It controls which node kinds node-level Ensure may materialize. See
// layout.EnsurePolicy for the full policy model and constant descriptions.
type EnsurePolicy = layout.EnsurePolicy

// PathSafetyPolicy is an alias for layout.PathSafetyPolicy.
//
// It controls whether mutating filesystem operations reject symlink parents
// while resolving paths. See layout.PathSafetyPolicy for details.
type PathSafetyPolicy = layout.PathSafetyPolicy

// WritePolicy is an alias for layout.WritePolicy.
//
// It controls whether File.WriteBytes rewrites directly or uses per-file atomic
// replacement. See layout.WritePolicy for details.
type WritePolicy = layout.WritePolicy

// TempFilePlacement is an alias for layout.TempFilePlacement.
//
// It controls where atomic writes stage their temporary file. See
// layout.TempFilePlacement for details.
type TempFilePlacement = layout.TempFilePlacement

// OpenPolicy is an alias for layout.OpenPolicy.
//
// It controls creation flags added by File open helpers. See layout.OpenPolicy
// for details.
type OpenPolicy = layout.OpenPolicy

// Reporter is an alias for layout.Reporter.
//
// See layout.Reporter for the reporting contract used when callers record results.
type Reporter = layout.Reporter

// ValidateOptions is an alias for layout.ValidateOptions.
//
// See layout.ValidateOptions for the local validation options.
type ValidateOptions = layout.ValidateOptions

// Report is an alias for layout.Report.
//
// See layout.Report for the full reporting API.
type Report = layout.Report

// Entry is an alias for layout.Entry.
//
// See layout.Entry for the full path-level reporting semantics.
type Entry = layout.Entry

// Operation is an alias for layout.Operation.
//
// See layout.Operation for the operation enum used by reports and result
// interpretation.
type Operation = layout.Operation

// ResultCode is an alias for layout.ResultCode.
//
// See layout.ResultCode for the full result taxonomy.
type ResultCode = layout.ResultCode

// DefaultContext is an initial copy of layout.DefaultContext for callers using
// the root conduit facade. Subsequent variable assignments are independent.
//
// See layout.DefaultContext for the exact default modes and ensure/sync policy.
var DefaultContext = layout.DefaultContext

const (
	EnsureDirs      EnsurePolicy = layout.EnsureDirs
	EnsureFiles     EnsurePolicy = layout.EnsureFiles
	EnsureExecs     EnsurePolicy = layout.EnsureExecs
	EnsureSyncables EnsurePolicy = layout.EnsureSyncables

	EnsureAll      EnsurePolicy = layout.EnsureAll
	EnsureScaffold EnsurePolicy = layout.EnsureScaffold
	EnsureNone     EnsurePolicy = layout.EnsureNone
)

const (
	PathSafetyRejectSymlinkParents PathSafetyPolicy = layout.PathSafetyRejectSymlinkParents
	PathSafetyFollowSymlinks       PathSafetyPolicy = layout.PathSafetyFollowSymlinks
)

const (
	// WriteDirect rewrites destination file contents directly.
	WriteDirect WritePolicy = layout.WriteDirect
	// WriteAtomicReplace stages content in a temp file and atomically replaces
	// the destination when the filesystem can guarantee it.
	WriteAtomicReplace WritePolicy = layout.WriteAtomicReplace
)

const (
	// TempFileSystem creates atomic-write temp files in the system temp directory.
	TempFileSystem TempFilePlacement = layout.TempFileSystem
	// TempFileDir creates atomic-write temp files in Context.TempDir.
	TempFileDir TempFilePlacement = layout.TempFileDir
	// TempFileAdjacent creates atomic-write temp files next to the destination.
	TempFileAdjacent TempFilePlacement = layout.TempFileAdjacent
)

const (
	OpenExisting          OpenPolicy = layout.OpenExisting
	OpenOrCreate          OpenPolicy = layout.OpenOrCreate
	OpenOrCreateExclusive OpenPolicy = layout.OpenOrCreateExclusive
)

const (
	SyncOnLoaded      SyncPolicy = layout.SyncOnLoaded
	SyncOnSynced      SyncPolicy = layout.SyncOnSynced
	SyncOnDirty       SyncPolicy = layout.SyncOnDirty
	SyncOnDiskUnknown SyncPolicy = layout.SyncOnDiskUnknown
	SyncOnDiskMissing SyncPolicy = layout.SyncOnDiskMissing
	SyncOnDiskPresent SyncPolicy = layout.SyncOnDiskPresent

	SyncRewrite    SyncPolicy = layout.SyncRewrite
	SyncIfDirty    SyncPolicy = layout.SyncIfDirty
	SyncIfUnsynced SyncPolicy = layout.SyncIfUnsynced
	SyncIfMissing  SyncPolicy = layout.SyncIfMissing
)

const (
	OpEnsure   Operation = layout.OpEnsure
	OpLoad     Operation = layout.OpLoad
	OpDiscover Operation = layout.OpDiscover
	OpScan     Operation = layout.OpScan
	OpSync     Operation = layout.OpSync
	OpValidate Operation = layout.OpValidate
	OpStatus   Operation = layout.OpStatus
	OpRefresh  Operation = layout.OpRefresh
	OpSave     Operation = layout.OpSave
	OpSeed     Operation = layout.OpSeed
	OpClear    Operation = layout.OpClear
	OpEmpty    Operation = layout.OpEmpty
	OpReset    Operation = layout.OpReset
	OpRender   Operation = layout.OpRender
)

const (
	EnsureEnsured       ResultCode = layout.EnsureEnsured
	EnsureSkippedPolicy ResultCode = layout.EnsureSkippedPolicy
	EnsureFailed        ResultCode = layout.EnsureFailed

	LoadLoaded        ResultCode = layout.LoadLoaded
	LoadMissing       ResultCode = layout.LoadMissing
	LoadTraversed     ResultCode = layout.LoadTraversed
	LoadNotApplicable ResultCode = layout.LoadNotApplicable
	LoadFailed        ResultCode = layout.LoadFailed

	DiscoverPresent       ResultCode = layout.DiscoverPresent
	DiscoverMissing       ResultCode = layout.DiscoverMissing
	DiscoverTraversed     ResultCode = layout.DiscoverTraversed
	DiscoverNotApplicable ResultCode = layout.DiscoverNotApplicable
	DiscoverFailed        ResultCode = layout.DiscoverFailed

	ScanPresent       ResultCode = layout.ScanPresent
	ScanMissing       ResultCode = layout.ScanMissing
	ScanTraversed     ResultCode = layout.ScanTraversed
	ScanNotApplicable ResultCode = layout.ScanNotApplicable
	ScanFailed        ResultCode = layout.ScanFailed

	SyncWritten          ResultCode = layout.SyncWritten
	SyncTraversed        ResultCode = layout.SyncTraversed
	SyncNotApplicable    ResultCode = layout.SyncNotApplicable
	SyncSkippedNoContent ResultCode = layout.SyncSkippedNoContent
	SyncSkippedPolicy    ResultCode = layout.SyncSkippedPolicy
	SyncFailed           ResultCode = layout.SyncFailed

	ValidateOK            ResultCode = layout.ValidateOK
	ValidateTraversed     ResultCode = layout.ValidateTraversed
	ValidateNotApplicable ResultCode = layout.ValidateNotApplicable
	ValidateFailed        ResultCode = layout.ValidateFailed
)
