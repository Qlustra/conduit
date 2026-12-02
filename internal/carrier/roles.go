// Package carrier defines internal carrier roles and integration contracts.
// Role evidence does not bind a carrier to a path or perform any operation.
package carrier

// Directory identifies directory carriers.
type Directory interface{ ConduitDirectory() DirectoryRole }

// DirectoryRole is zero-state directory membership evidence.
type DirectoryRole struct{}

func (DirectoryRole) ConduitDirectory() DirectoryRole { return DirectoryRole{} }

// File identifies file carriers.
type File interface{ ConduitFile() FileRole }

// FileRole is zero-state file membership evidence.
type FileRole struct{}

func (FileRole) ConduitFile() FileRole { return FileRole{} }

// Executable identifies executable file carriers.
type Executable interface {
	File
	ConduitExecutable() ExecutableRole
}

// ExecutableRole is zero-state executable membership evidence.
type ExecutableRole struct{}

func (ExecutableRole) ConduitExecutable() ExecutableRole { return ExecutableRole{} }

// Format identifies codec-backed file carriers.
type Format interface {
	File
	ConduitFormat() FormatRole
}

// FormatRole is zero-state format membership evidence.
type FormatRole struct{}

func (FormatRole) ConduitFormat() FormatRole { return FormatRole{} }

// Template identifies template format carriers.
type Template interface {
	Format
	ConduitTemplate() TemplateRole
}

// TemplateRole is zero-state template membership evidence.
type TemplateRole struct{}

func (TemplateRole) ConduitTemplate() TemplateRole { return TemplateRole{} }

// AnyLink identifies link carriers.
type AnyLink interface{ ConduitAnyLink() AnyLinkRole }

// AnyLinkRole is zero-state link membership evidence.
type AnyLinkRole struct{}

func (AnyLinkRole) ConduitAnyLink() AnyLinkRole { return AnyLinkRole{} }

// FileLink identifies file-target link carriers.
type FileLink interface {
	AnyLink
	ConduitFileLink() FileLinkRole
}

// FileLinkRole is zero-state file-link membership evidence.
type FileLinkRole struct{}

func (FileLinkRole) ConduitFileLink() FileLinkRole { return FileLinkRole{} }

// DirLink identifies directory-target link carriers.
type DirLink interface {
	AnyLink
	ConduitDirLink() DirLinkRole
}

// DirLinkRole is zero-state directory-link membership evidence.
type DirLinkRole struct{}

func (DirLinkRole) ConduitDirLink() DirLinkRole { return DirLinkRole{} }

// DirSlot identifies directory slot carriers.
type DirSlot interface{ ConduitDirSlot() DirSlotRole }

// DirSlotRole is zero-state directory-slot membership evidence.
type DirSlotRole struct{}

func (DirSlotRole) ConduitDirSlot() DirSlotRole { return DirSlotRole{} }

// FileSlot identifies file slot carriers.
type FileSlot interface{ ConduitFileSlot() FileSlotRole }

// FileSlotRole is zero-state file-slot membership evidence.
type FileSlotRole struct{}

func (FileSlotRole) ConduitFileSlot() FileSlotRole { return FileSlotRole{} }

// LinkSlot identifies link slot carriers.
type LinkSlot interface{ ConduitLinkSlot() LinkSlotRole }

// LinkSlotRole is zero-state link-slot membership evidence.
type LinkSlotRole struct{}

func (LinkSlotRole) ConduitLinkSlot() LinkSlotRole { return LinkSlotRole{} }
