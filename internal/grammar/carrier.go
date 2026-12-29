package grammar

import (
	"github.com/qlustra/intel/logic"
	"github.com/qlustra/sail"
	"github.com/qlustra/sail/legend"
)

// EntryKind classifies the physical filesystem entry kind expected by a
// Carrier family (used by Detect and Scaffold filtering).
type EntryKind uint8

const (
	EntryDir EntryKind = iota + 1
	EntryFile
	EntryLink
)

// String returns the lowercase physical entry kind name.
func (k EntryKind) String() string {
	switch k {
	case EntryDir:
		return "dir"
	case EntryFile:
		return "file"
	case EntryLink:
		return "link"
	default:
		return "unknown"
	}
}

// Carrier is a terminal declaration in the Topology grammar, regardless of its
// admission family.
type Carrier interface {
	PathFeature() legend.Feature
	ScopeFeature() legend.Feature
	StewardFeature() legend.Feature
	MarkerQualifier() legend.Qualifier
	EntryKind() EntryKind
	FamilyName() string
	ChartLocation() (*sail.ChartLocation, logic.Check)
}

func (d Directory) PathFeature() legend.Feature { return d.Path }
func (f File) PathFeature() legend.Feature      { return f.Path }
func (e Exec) PathFeature() legend.Feature      { return e.Path }
func (f Format) PathFeature() legend.Feature    { return f.Path }
func (t Template) PathFeature() legend.Feature  { return t.Path }
func (l Link) PathFeature() legend.Feature      { return l.Path }
func (l FileLink) PathFeature() legend.Feature  { return l.Path }
func (l DirLink) PathFeature() legend.Feature   { return l.Path }
func (s Slot) PathFeature() legend.Feature      { return s.Path }
func (s FileSlot) PathFeature() legend.Feature  { return s.Path }
func (s LinkSlot) PathFeature() legend.Feature  { return s.Path }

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

func (d Directory) StewardFeature() legend.Feature { return d.Steward }
func (f File) StewardFeature() legend.Feature      { return f.Steward }
func (e Exec) StewardFeature() legend.Feature      { return e.Steward }
func (f Format) StewardFeature() legend.Feature    { return f.Steward }
func (t Template) StewardFeature() legend.Feature  { return t.Steward }
func (l Link) StewardFeature() legend.Feature      { return l.Steward }
func (l FileLink) StewardFeature() legend.Feature  { return l.Steward }
func (l DirLink) StewardFeature() legend.Feature   { return l.Steward }
func (s Slot) StewardFeature() legend.Feature      { return s.Steward }
func (s FileSlot) StewardFeature() legend.Feature  { return s.Steward }
func (s LinkSlot) StewardFeature() legend.Feature  { return s.Steward }

func (d Directory) MarkerQualifier() legend.Qualifier { return d.Marker }
func (f File) MarkerQualifier() legend.Qualifier      { return f.Marker }
func (e Exec) MarkerQualifier() legend.Qualifier      { return e.Marker }
func (f Format) MarkerQualifier() legend.Qualifier    { return f.Marker }
func (t Template) MarkerQualifier() legend.Qualifier  { return t.Marker }
func (l Link) MarkerQualifier() legend.Qualifier      { return l.Marker }
func (l FileLink) MarkerQualifier() legend.Qualifier  { return l.Marker }
func (l DirLink) MarkerQualifier() legend.Qualifier   { return l.Marker }
func (s Slot) MarkerQualifier() legend.Qualifier      { return s.Marker }
func (s FileSlot) MarkerQualifier() legend.Qualifier  { return s.Marker }
func (s LinkSlot) MarkerQualifier() legend.Qualifier  { return s.Marker }

func (Directory) EntryKind() EntryKind { return EntryDir }
func (File) EntryKind() EntryKind      { return EntryFile }
func (Exec) EntryKind() EntryKind      { return EntryFile }
func (Format) EntryKind() EntryKind    { return EntryFile }
func (Template) EntryKind() EntryKind  { return EntryFile }
func (Link) EntryKind() EntryKind      { return EntryLink }
func (FileLink) EntryKind() EntryKind  { return EntryLink }
func (DirLink) EntryKind() EntryKind   { return EntryLink }
func (Slot) EntryKind() EntryKind      { return EntryDir }
func (FileSlot) EntryKind() EntryKind  { return EntryDir }
func (LinkSlot) EntryKind() EntryKind  { return EntryDir }

func (Directory) FamilyName() string { return "dir" }
func (File) FamilyName() string      { return "file" }
func (Exec) FamilyName() string      { return "executable" }
func (Format) FamilyName() string    { return "format" }
func (Template) FamilyName() string  { return "template" }
func (Link) FamilyName() string      { return "any-link" }
func (FileLink) FamilyName() string  { return "file-link" }
func (DirLink) FamilyName() string   { return "dir-link" }
func (Slot) FamilyName() string      { return "dir-slot" }
func (FileSlot) FamilyName() string  { return "file-slot" }
func (LinkSlot) FamilyName() string  { return "link-slot" }
