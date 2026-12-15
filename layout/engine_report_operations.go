package layout

// Operation identifies which deep traversal operation produced a report entry
// or root result.
type Operation uint8

const (
	// OpEnsure identifies a node-level Ensure operation.
	OpEnsure Operation = iota + 1

	// OpLoad identifies a load operation.
	OpLoad

	// OpValidate identifies validation.
	OpValidate Operation = 6
	// Operation names identify report entries; a name alone does not imply an
	// implemented deep driver.
	OpStatus         Operation = 7
	OpRefresh        Operation = 8
	OpSave           Operation = 9
	OpSeed           Operation = 10
	OpClear          Operation = 11
	OpEmpty          Operation = 12
	OpReset          Operation = 13
	OpRender         Operation = 14
	OpAcceptBaseline Operation = 15
)

// String returns the lowercase operation name used in reports.
func (op Operation) String() string {
	switch op {
	case OpEnsure:
		return "ensure"
	case OpLoad:
		return "load"
	case OpValidate:
		return "validate"
	case OpStatus:
		return "status"
	case OpRefresh:
		return "refresh"
	case OpSave:
		return "save"
	case OpAcceptBaseline:
		return "accept_baseline"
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
