// Package cache provides a zero-export internal seam for snapshotting and
// restoring stateful Handler memory state without adding plumbing exports
// to public layout types.
package cache

// Snapshot holds an opaque memory-state snapshot for rollback.
type Snapshot struct {
	state uint8
}

// Guard is embedded via an unexported alias on stateful Handlers (Format, Link).
// It exposes zero exported methods so embedding it promotes nothing onto public
// Handler surfaces.
type Guard struct {
	state uint8
}

func (g *Guard) snapshotMemory() Snapshot { return Snapshot{state: g.state} }
func (g *Guard) restoreMemory(s Snapshot) { g.state = s.state }

// Read returns the raw state value stored in g.
func Read(g Guard) uint8 { return g.state }

// Write updates the raw state value stored in g.
func Write(g *Guard, state uint8) { g.state = state }

type restorer interface {
	snapshotMemory() Snapshot
	restoreMemory(Snapshot)
}

// Capture snapshots v's internal memory state when v embeds Guard.
func Capture(v any) (Snapshot, bool) {
	r, ok := v.(restorer)
	if !ok {
		return Snapshot{}, false
	}
	return r.snapshotMemory(), true
}

// Restore restores a previously captured memory-state snapshot onto v.
func Restore(v any, s Snapshot) {
	if r, ok := v.(restorer); ok {
		r.restoreMemory(s)
	}
}
