package layout

import (
	"errors"
	"os"

	"github.com/qlustra/conduit/policy"
)

// ValidateOptions carries options for local validation.
type ValidateOptions struct {
	// Reporter, when non-nil, receives path-level results explicitly recorded
	// during validation.
	Reporter Reporter

	// PathSafetyPolicy controls whether validation rejects symlink parents for
	// typed filesystem handlers. Zero is unspecified and is rejected.
	PathSafetyPolicy policy.PathSafety
}

// Validator is implemented by values that can validate their current state
// without mutating disk or memory.
type Validator interface {
	Validate(opts ValidateOptions) error
}

// ErrEnsureNoTarget indicates that a missing link has no cached target to create.
var ErrEnsureNoTarget = errors.New("link has no cached target for ensure")

// EnsurerWithResult ensures a single node without Seed or reporting. EnsureEnsured
// means a new entry was created, EffectAlreadySatisfied means an existing entry
// was preserved, and EnsureSkippedPolicy means the kind was excluded. Executable
// Ensure also adds execute bits to existing non-executable files without
// widening or narrowing their existing read/write permissions, and leaves
// already-executable files untouched.
type EnsurerWithResult interface {
	EnsureWithResult(ctx Context) (ResultCode, error)
}

// Loadable is implemented by stateful values that can load content from disk
// into memory.
type Loadable interface {
	Load(Context) (ResultCode, error)
	HasContent() bool
	Unload()
}

// Load errors distinguish policy conflicts from underlying IO or codec failures.
var (
	ErrLoadStale       = errors.New("load source missing")
	ErrLoadConflict    = errors.New("load would replace divergent unsaved content")
	ErrLoadUnaccounted = errors.New("load found unaccounted member")
	// ErrLoadPreflight marks a failure before the content application pass.
	ErrLoadPreflight = errors.New("load preflight failed")
)

// MemberEvidence records the last complete collection enumeration for a cached
// entry, not a live query or an observation of its descendants. Mode is meaningful
// only for DiskPresent and contains the entry's file type bits.
type MemberEvidence struct {
	State DiskState
	Mode  os.FileMode
}

// RefreshMemberAction describes a membership outcome for an enumerated key.
type RefreshMemberAction uint8

const (
	RefreshMemberRetained RefreshMemberAction = iota + 1
	RefreshMemberMarked
	RefreshMemberPruned
	RefreshMemberAdopted
	RefreshMemberFailed
)

// RefreshMemberResult records an individual membership outcome.
type RefreshMemberResult struct {
	Name     string
	Evidence MemberEvidence
	Action   RefreshMemberAction
	Err      error
}

// RefreshMembersResult retains completed outcomes when construction fails.
// Enumerated is false if membership evidence was not completely acquired.
type RefreshMembersResult struct {
	Enumerated bool
	Members    []RefreshMemberResult
}

// Saver writes its current content to disk under the supplied operation context.
type Saver interface {
	Save(Context) (ResultCode, error)
}

var (
	ErrSaveConflict     = errors.New("save baseline diverged from disk")
	ErrSaveUnverifiable = errors.New("save baseline lacks selected evidence")
	ErrSaveNoTarget     = errors.New("link has no cached target")
)

// Renderable is implemented by values that render derived text through custom
// logic.
type Renderable interface {
	Render() (string, error)
	SetRendered(string)
}

// Templatable is implemented by values that render derived text from a
// template string.
type Templatable interface {
	Template() string
	RenderTemplate(string) (string, error)
	SetRendered(string)
}

// DefaultProvider supplies a typed default for an absent cached value.
type DefaultProvider[T any] interface{ Default() T }

// Seeder customizes in-memory initialization of an encountered subject.
type Seeder interface{ Seed(Context) error }

// ContentClearer removes cached content without removing collection membership.
type ContentClearer interface{ ClearContents() }

type defaultSeeder interface {
	hasDefault(subject any) bool
	seedDefault(subject any) bool
}

// HasDefault reports whether subject supplies a typed Default() matching its
// embedded Format, TextTemplate, or Link Handler.
func HasDefault(subject any) bool {
	s, ok := subject.(defaultSeeder)
	return ok && s.hasDefault(subject)
}

// SeedDefault installs a typed default from subject into its embedded Format,
// TextTemplate, or Link cache when that cache is absent.
func SeedDefault(subject any) bool {
	s, ok := subject.(defaultSeeder)
	return ok && s.seedDefault(subject)
}
