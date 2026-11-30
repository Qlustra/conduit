package layout

// DeepEnsurer is implemented by custom values that provide their own recursive
// ensure operation. Conduit does not provide or invoke a recursive ensure
// walker.
type DeepEnsurer interface {
	EnsureDeep(ctx Context) (ResultCode, error)
}

// EnsurerWithResult ensures a single node and returns its outcome without
// reporting it. Callers may record the returned outcome with a Reporter.
type EnsurerWithResult interface {
	EnsureWithResult(ctx Context) (ResultCode, error)
}
