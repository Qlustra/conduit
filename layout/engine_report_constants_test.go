package layout

import "testing"

func TestOperationValuesRemainStable(t *testing.T) {
	values := []Operation{OpEnsure, OpLoad, OpAcceptBaseline, OpValidate, OpStatus, OpRefresh, OpSave, OpSeed, OpClear, OpEmpty, OpReset, OpRender}
	want := []Operation{1, 2, 15, 6, 7, 8, 9, 10, 11, 12, 13, 14}
	for i, got := range values {
		if got != want[i] {
			t.Errorf("operation %d = %d, want %d", i, got, want[i])
		}
	}
}
