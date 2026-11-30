package layout

// EnsurePolicy is a bitmask that controls which node kinds Ensure may
// materialize.
//
// The zero value preserves the historical default behavior and is treated as
// EnsureAll. Use EnsureNone when an explicit no-op ensure pass is desired.
type EnsurePolicy uint8

const (
	// EnsureDirs allows directory materialization.
	EnsureDirs EnsurePolicy = 1 << iota

	// EnsureFiles allows raw File materialization.
	EnsureFiles

	// EnsureExecs allows Exec materialization.
	EnsureExecs

	// EnsureSyncables allows stateful Syncer-backed nodes such as Format-backed
	// typed files to materialize their own backing files during ensure.
	EnsureSyncables

	ensurePolicyNoneSentinel
)

const (
	// EnsureAll preserves the library's historical ensure behavior.
	EnsureAll EnsurePolicy = EnsureDirs | EnsureFiles | EnsureExecs | EnsureSyncables

	// EnsureScaffold materializes only raw filesystem scaffolding and skips
	// stateful syncable nodes.
	EnsureScaffold EnsurePolicy = EnsureDirs | EnsureFiles | EnsureExecs

	// EnsureNone disables ensure materialization explicitly.
	EnsureNone EnsurePolicy = ensurePolicyNoneSentinel
)

func (p EnsurePolicy) normalized() EnsurePolicy {
	if p&EnsureNone != 0 {
		return 0
	}
	p &= EnsureAll
	if p == 0 {
		return EnsureAll
	}
	return p
}

// Allow returns p with bits enabled.
//
// Bits outside the public EnsureAll mask are ignored. Allow clears the
// explicit EnsureNone sentinel so callers can build a policy up from
// EnsureNone.
func (p EnsurePolicy) Allow(bits EnsurePolicy) EnsurePolicy {
	if p&EnsureNone != 0 {
		p = 0
	}
	return p | (bits & EnsureAll)
}

// Deny returns p with bits disabled.
//
// Bits outside the public EnsureAll mask are ignored. When the resulting mask
// would be empty, Deny returns EnsureNone so the explicit no-op intent is
// preserved instead of falling back to default EnsureAll normalization.
func (p EnsurePolicy) Deny(bits EnsurePolicy) EnsurePolicy {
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
// Bits outside the public EnsureAll mask are ignored.
func (p EnsurePolicy) Has(bits EnsurePolicy) bool {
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

func (p EnsurePolicy) allowsSyncable() bool {
	return p.normalized()&EnsureSyncables != 0
}
