package layout

import "fmt"

// EnsurePolicy is a bitmask that controls which node kinds Ensure may
// materialize.
//
// Zero is unspecified. Use EnsureNone for an explicit no-op ensure pass.
type EnsurePolicy uint8

const (
	// EnsureDirs allows directory materialization.
	EnsureDirs EnsurePolicy = 1 << iota

	// EnsureFiles allows raw File materialization.
	EnsureFiles

	// EnsureExecs allows Exec materialization.
	EnsureExecs

	// EnsureStateful allows stateful nodes such as Format-backed
	// typed files to materialize their own backing files during ensure.
	EnsureStateful

	ensurePolicyNoneSentinel
)

const (
	// EnsureAll preserves the library's historical ensure behavior.
	EnsureAll EnsurePolicy = EnsureDirs | EnsureFiles | EnsureExecs | EnsureStateful

	// EnsureScaffold materializes only raw filesystem scaffolding and skips
	// stateful nodes.
	EnsureScaffold EnsurePolicy = EnsureDirs | EnsureFiles | EnsureExecs

	// EnsureNone disables ensure materialization explicitly.
	EnsureNone EnsurePolicy = ensurePolicyNoneSentinel

	ensurePolicyInvalid EnsurePolicy = 1 << 7
)

func (p EnsurePolicy) normalized() EnsurePolicy {
	if p&EnsureNone != 0 {
		return 0
	}
	return p & EnsureAll
}

func (p EnsurePolicy) validate() error {
	if p == EnsureNone || (p != 0 && p & ^EnsureAll == 0) {
		return nil
	}
	return fmt.Errorf("invalid EnsurePolicy %d", p)
}

// Validate rejects unspecified and malformed ensure policies.
func (p EnsurePolicy) Validate() error { return p.validate() }

// Allow returns p with bits enabled.
//
// Allow clears EnsureNone so callers can build a policy up from EnsureNone.
// An unspecified receiver may also be used as a builder by enabling kind bits.
// Malformed requested bits produce an invalid policy.
func (p EnsurePolicy) Allow(bits EnsurePolicy) EnsurePolicy {
	if bits & ^EnsureAll != 0 {
		return p | bits | ensurePolicyInvalid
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
// Malformed requested bits produce an invalid policy. When the resulting mask would be empty, Deny
// returns EnsureNone to preserve explicit no-op intent.
func (p EnsurePolicy) Deny(bits EnsurePolicy) EnsurePolicy {
	if bits & ^EnsureAll != 0 {
		return p | bits | ensurePolicyInvalid
	}
	if p.validate() != nil {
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
func (p EnsurePolicy) Has(bits EnsurePolicy) bool {
	if p.validate() != nil || bits == 0 || bits & ^EnsureAll != 0 {
		return false
	}
	p = p.normalized()
	bits &= EnsureAll
	return bits != 0 && p&bits == bits
}

func (p EnsurePolicy) allowsDir() bool {
	return p.normalized()&EnsureDirs != 0
}

func (p EnsurePolicy) allowsFile() bool {
	return p.normalized()&EnsureFiles != 0
}

func (p EnsurePolicy) allowsExec() bool {
	return p.normalized()&EnsureExecs != 0
}

func (p EnsurePolicy) allowsStateful() bool {
	return p.normalized()&EnsureStateful != 0
}
