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
	// These names describe report vocabulary, not available deep drivers.
	OpStatus
	OpRefresh
	OpSave
	OpSeed
	OpClear
	OpEmpty
	OpReset
	OpRender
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
	case OpStatus:
		return "status"
	case OpRefresh:
		return "refresh"
	case OpSave:
		return "save"
	case OpSeed:
		return "seed"
	case OpClear:
		return "clear"
	case OpEmpty:
		return "empty"
	case OpReset:
		return "reset"
	case OpRender:
		return "render"
	default:
		return "unknown"
	}
}
