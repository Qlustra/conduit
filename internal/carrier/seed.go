package carrier

// DefaultSeed bridges a typed carrier cache and the encountered outer subject.
type DefaultSeed interface{ ConduitSeedDefault(any) bool }

// Emptier removes cached membership, not filesystem entries.
type Emptier interface{ Empty() }
