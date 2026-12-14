package layout

type cacheState struct {
	baseline Observation
	memory   MemoryState
}

func (c *cacheState) acceptBaseline(o Observation) { c.baseline = o }
func (c *cacheState) markSynced()                  { c.memory = MemorySynced }
