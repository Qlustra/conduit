// Package layout models filesystem structure as explicit Go values.
//
// Layouts are ordinary structs with layout tags. Compose binds their paths, and
// EnsureDeep materializes the declared structure. Stateful nodes expose local
// Load, Discover, Scan, and Sync operations.
//
// The package exposes raw node types such as Dir, File, Exec, and Link, along
// with higher-level stateful wrappers such as Format, Slot, FileSlot,
// LinkSlot, and TextTemplate.
package layout
