package layout

// ValidateOptions carries options for local validation.
type ValidateOptions struct {
	// Reporter, when non-nil, receives path-level results explicitly recorded
	// during validation.
	Reporter Reporter

	// PathSafetyPolicy controls whether validation rejects symlink parents for
	// typed filesystem nodes. Zero is unspecified and is rejected by those nodes.
	PathSafetyPolicy PathSafetyPolicy
}

// Validator is implemented by values that can validate their current state
// without mutating disk or memory.
type Validator interface {
	Validate(opts ValidateOptions) error
}

func (n node) validate(opts ValidateOptions, kind expectedNodeKind) error {
	return guardPathMutation(n.Path(), opts.PathSafetyPolicy, kind)
}
