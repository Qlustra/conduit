package policy

import "fmt"

// Ensure is a bitmask controlling which Handler kinds Ensure may materialize.
//
// Zero is unspecified. Use EnsureNone for an explicit no-op ensure pass.
type Ensure uint8

const (
	// EnsureDirs allows directory materialization.
	EnsureDirs Ensure = 1 << iota

	// EnsureFiles allows raw File materialization.
	EnsureFiles

	// EnsureExecs allows Exec materialization.
	EnsureExecs

	// EnsureStateful allows stateful handlers (Format, Link) to materialize.
	EnsureStateful

	ensureNoneSentinel
)

const (
	// EnsureAll allows all built-in handler kinds to materialize.
	EnsureAll Ensure = EnsureDirs | EnsureFiles | EnsureExecs | EnsureStateful

	// EnsureScaffold materializes raw filesystem scaffolding and skips stateful handlers.
	EnsureScaffold Ensure = EnsureDirs | EnsureFiles | EnsureExecs

	// EnsureNone disables ensure materialization explicitly.
	EnsureNone Ensure = ensureNoneSentinel

	ensureInvalid Ensure = 1 << 7
)

func (p Ensure) normalized() Ensure {
	if p&EnsureNone != 0 {
		return 0
	}
	return p & EnsureAll
}

// Validate rejects unspecified and malformed ensure policies.
func (p Ensure) Validate() error {
	if p == EnsureNone || (p != 0 && p & ^EnsureAll == 0) {
		return nil
	}
	return fmt.Errorf("invalid EnsurePolicy %d", p)
}

// Allow returns p with bits enabled.
//
// Allow clears EnsureNone so callers can build up from EnsureNone.
// Malformed requested bits produce an invalid policy.
func (p Ensure) Allow(bits Ensure) Ensure {
	if bits & ^EnsureAll != 0 {
		return p | bits | ensureInvalid
	}
	if p == EnsureNone {
		p = 0
		if bits == 0 {
			return EnsureNone
		}
	}
	return p | bits
}

// Deny returns p with bits disabled.
//
// Malformed requested bits produce an invalid policy. When the resulting mask
// would be empty, Deny returns EnsureNone to preserve explicit no-op intent.
func (p Ensure) Deny(bits Ensure) Ensure {
	if bits & ^EnsureAll != 0 {
		return p | bits | ensureInvalid
	}
	if p.Validate() != nil {
		return p
	}
	if p&EnsureNone != 0 {
		return p
	}
	p &^= bits & EnsureAll
	if p == 0 {
		return EnsureNone
	}
	return p
}

// Has reports whether all requested bits are enabled on p.
//
// Invalid masks and invalid requested bits do not match.
func (p Ensure) Has(bits Ensure) bool {
	if p.Validate() != nil || bits == 0 || bits & ^EnsureAll != 0 {
		return false
	}
	p = p.normalized()
	bits &= EnsureAll
	return bits != 0 && p&bits == bits
}
