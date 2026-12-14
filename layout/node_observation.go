package layout

type observationState struct{ current Observation }

// Observation returns the latest successfully published evidence, without IO.
func (n node) Observation() Observation { return n.current }

func (n *node) applyObservation(o Observation) { n.current = o }
func (n *node) applyPresenceObservation(kind expectedNodeKind, state DiskState) {
	n.applyObservation(Observation{path: n.Path(), kind: kind, disk: state})
}

func (n *node) updateObservation(kind expectedNodeKind, ctx Context) (Observation, error) {
	o, err := acquireObservation(n.Path(), kind, ctx)
	if err == nil {
		n.applyObservation(o)
	}
	return o, err
}
