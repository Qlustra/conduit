package layout

// ValidateOptions carries options for local validation.
type ValidateOptions struct {
	// Reporter, when non-nil, receives path-level results explicitly recorded
	// during validation.
	Reporter Reporter

	// PathSafetyPolicy controls whether validation rejects symlink parents for
	// typed filesystem nodes.
	PathSafetyPolicy PathSafetyPolicy
}

// Validator is implemented by values that can validate their current state
// without mutating disk or memory.
type Validator interface {
	Validate(opts ValidateOptions) error
}

// DeepValidator is implemented by values that handle ValidateDeep traversal
// themselves.
type DeepValidator interface {
	ValidateDeep(opts ValidateOptions) (ResultCode, error)
}

func (n node) validate(opts ValidateOptions, kind expectedNodeKind) error {
	return guardPathMutation(n.Path(), opts.PathSafetyPolicy, kind)
}
