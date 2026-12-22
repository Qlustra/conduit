package layout

import "github.com/qlustra/conduit/policy"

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

func (n node) validate(opts ValidateOptions, kind expectedNodeKind) error {
	return guardPathMutation(n.Path(), opts.PathSafetyPolicy, kind)
}
