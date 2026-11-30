package layout

// Operation identifies which deep traversal operation produced a report entry
// or root result.
type Operation uint8

const (
	// OpEnsure identifies a node-level Ensure operation.
	OpEnsure Operation = iota + 1

	// OpLoad identifies a load operation.
	OpLoad

	// OpDiscover identifies a discover operation.
	OpDiscover

	// OpScan identifies a scan operation.
	OpScan

	// OpSync identifies Sync.
	OpSync

	// OpValidate identifies validation.
	OpValidate
)

// String returns the lowercase operation name used in reports.
func (op Operation) String() string {
	switch op {
	case OpEnsure:
		return "ensure"
	case OpLoad:
		return "load"
	case OpDiscover:
		return "discover"
	case OpScan:
		return "scan"
	case OpSync:
		return "sync"
	case OpValidate:
		return "validate"
	default:
		return "unknown"
	}
}
