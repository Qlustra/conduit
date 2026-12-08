// Package layout models filesystem structure as explicit Go values.
//
// Layouts are ordinary structs with conduit and path tags. The root package's
// ComposeLayout operation binds their paths and configures slot construction.
// Filesystem operations act on individual nodes. Callers that need to work over
// a topology compose their own operations from the declared values. Stateful
// nodes expose local Load, Discover, Scan, and Sync operations.
//
// The package exposes raw node types such as Dir, File, Exec, and Link, along
// with higher-level stateful wrappers such as Format, Slot, FileSlot,
// LinkSlot, and TextTemplate.
package layout
