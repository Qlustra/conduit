package layout

// EnsurerWithResult ensures a single node and returns its outcome without
// reporting it. Callers may record the returned outcome with a Reporter.
type EnsurerWithResult interface {
	EnsureWithResult(ctx Context) (ResultCode, error)
}
