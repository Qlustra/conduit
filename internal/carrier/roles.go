// Package carrier defines compiler-sealed Carrier roles and integration contracts.
// Role evidence admits Topology identity; it does not bind paths or perform operations.
package carrier

import "reflect"

// Directory identifies directory carriers.
type Directory interface{ carrierDirectory() }

// DirectoryRole is zero-state directory membership evidence.
type DirectoryRole struct{}

func (DirectoryRole) carrierDirectory() {}

// File identifies file carriers.
type File interface{ carrierFile() }

// FileRole is zero-state file membership evidence.
type FileRole struct{}

func (FileRole) carrierFile() {}

// Executable identifies executable file carriers.
type Executable interface {
	File
	carrierExecutable()
}

// ExecutableRole is zero-state executable membership evidence.
type ExecutableRole struct{}

func (ExecutableRole) carrierExecutable() {}

// Format identifies codec-backed file carriers.
type Format interface {
	File
	carrierFormat()
}

// FormatRole is zero-state format membership evidence.
type FormatRole struct{}

func (FormatRole) carrierFormat() {}

// Template identifies template format carriers.
type Template interface {
	Format
	carrierTemplate()
}

// TemplateRole is zero-state template membership evidence.
type TemplateRole struct{}

func (TemplateRole) carrierTemplate() {}

// AnyLink identifies link carriers.
type AnyLink interface{ carrierAnyLink() }

// AnyLinkRole is zero-state link membership evidence.
type AnyLinkRole struct{}

func (AnyLinkRole) carrierAnyLink() {}

// FileLink identifies file-target link carriers.
type FileLink interface {
	AnyLink
	carrierFileLink()
}

// FileLinkRole is zero-state file-link membership evidence.
type FileLinkRole struct{}

func (FileLinkRole) carrierFileLink() {}

// DirLink identifies directory-target link carriers.
type DirLink interface {
	AnyLink
	carrierDirLink()
}

// DirLinkRole is zero-state directory-link membership evidence.
type DirLinkRole struct{}

func (DirLinkRole) carrierDirLink() {}

// DirSlot identifies directory slot carriers.
type DirSlot interface{ carrierDirSlot() }

// DirSlotRole is zero-state directory-slot membership evidence.
type DirSlotRole struct{}

func (DirSlotRole) carrierDirSlot() {}

// FileSlot identifies file slot carriers.
type FileSlot interface{ carrierFileSlot() }

// FileSlotRole is zero-state file-slot membership evidence.
type FileSlotRole struct{}

func (FileSlotRole) carrierFileSlot() {}

// LinkSlot identifies link slot carriers.
type LinkSlot interface{ carrierLinkSlot() }

// LinkSlotRole is zero-state link-slot membership evidence.
type LinkSlotRole struct{}

func (LinkSlotRole) carrierLinkSlot() {}

var baseCarrierRoles = [...]reflect.Type{
	reflect.TypeFor[Directory](),
	reflect.TypeFor[File](),
	reflect.TypeFor[AnyLink](),
	reflect.TypeFor[DirSlot](),
	reflect.TypeFor[FileSlot](),
	reflect.TypeFor[LinkSlot](),
}

// IsCarrierType reports whether t satisfies any base Conduit Carrier role.
func IsCarrierType(t reflect.Type) bool {
	if t == nil {
		return false
	}
	for _, role := range baseCarrierRoles {
		if t.Implements(role) {
			return true
		}
	}
	return false
}

// IsCarrier reports whether v satisfies any base Conduit Carrier role.
func IsCarrier(v any) bool {
	if v == nil {
		return false
	}
	return IsCarrierType(reflect.TypeOf(v))
}
