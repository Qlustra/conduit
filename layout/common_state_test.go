package layout

import "testing"

func TestKnownMemoryStateQueries(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state MemoryState
		known bool
	}{
		{"unknown", MemoryUnknown, false},
		{"loaded", MemoryLoaded, true},
		{"synced", MemorySynced, true},
		{"dirty", MemoryDirty, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var f Format[string, stringCodec]
			var l Link
			f.memory = tc.state
			l.memory = tc.state
			if got := f.HasKnownMemoryState(); got != tc.known {
				t.Errorf("Format.HasKnownMemoryState() = %v, want %v", got, tc.known)
			}
			if got := l.HasKnownMemoryState(); got != tc.known {
				t.Errorf("Link.HasKnownMemoryState() = %v, want %v", got, tc.known)
			}
		})
	}
}

func TestMemoryStateQueriesAfterClearAndUnload(t *testing.T) {
	var f Format[string, stringCodec]
	var l Link
	for _, clear := range []struct {
		name string
		run  func()
	}{
		{"clear", func() { f.Clear(); l.ClearTarget() }},
		{"unload", func() { f.Unload(); l.Unload() }},
	} {
		t.Run(clear.name, func(t *testing.T) {
			f.Set("value")
			l.SetTarget("target")
			if !f.HasKnownMemoryState() || !l.HasKnownMemoryState() {
				t.Fatal("Set did not make memory state known")
			}
			clear.run()
			if f.MemoryState() != MemoryUnknown || l.MemoryState() != MemoryUnknown ||
				f.HasKnownMemoryState() || l.HasKnownMemoryState() || f.HasContent() || l.HasContent() {
				t.Fatal("clear or unload did not reset memory and content")
			}
		})
	}
}
