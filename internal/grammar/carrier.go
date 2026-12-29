package grammar

import (
	"github.com/qlustra/intel/logic"
	"github.com/qlustra/sail"
	"github.com/qlustra/sail/legend"
)

// Carrier is a terminal declaration in the Topology grammar, regardless of its
// admission family.
type Carrier interface {
	PathFeature() legend.Feature
	ScopeFeature() legend.Feature
	ChartLocation() (*sail.ChartLocation, logic.Check)
}

func (d Directory) PathFeature() legend.Feature  { return d.Path }
func (f File) PathFeature() legend.Feature       { return f.Path }
func (e Exec) PathFeature() legend.Feature       { return e.Path }
func (f Format) PathFeature() legend.Feature     { return f.Path }
func (t Template) PathFeature() legend.Feature   { return t.Path }
func (l Link) PathFeature() legend.Feature       { return l.Path }
func (l FileLink) PathFeature() legend.Feature   { return l.Path }
func (l DirLink) PathFeature() legend.Feature    { return l.Path }
func (s Slot) PathFeature() legend.Feature       { return s.Path }
func (s FileSlot) PathFeature() legend.Feature   { return s.Path }
func (s LinkSlot) PathFeature() legend.Feature   { return s.Path }
func (d Directory) ScopeFeature() legend.Feature { return d.Scope }
func (f File) ScopeFeature() legend.Feature      { return f.Scope }
func (e Exec) ScopeFeature() legend.Feature      { return e.Scope }
func (f Format) ScopeFeature() legend.Feature    { return f.Scope }
func (t Template) ScopeFeature() legend.Feature  { return t.Scope }
func (l Link) ScopeFeature() legend.Feature      { return l.Scope }
func (l FileLink) ScopeFeature() legend.Feature  { return l.Scope }
func (l DirLink) ScopeFeature() legend.Feature   { return l.Scope }
func (s Slot) ScopeFeature() legend.Feature      { return s.Scope }
func (s FileSlot) ScopeFeature() legend.Feature  { return s.Scope }
func (s LinkSlot) ScopeFeature() legend.Feature  { return s.Scope }
