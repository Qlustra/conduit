// Package layout models filesystem handlers, dynamic collections, observations,
// validation contracts, and execution contexts as explicit Go values.
//
// Handlers ([Dir], [File], [Exec], [Link], [FileLink], [DirLink], [Format],
// [TextTemplate], [Slot], [FileSlot], [LinkSlot]) work both standalone—without
// importing Sail or composing a layout—and inside declarative layout structs
// bound by [github.com/qlustra/conduit.ComposeLayout].
//
// For topology-wide traversals see [github.com/qlustra/conduit]; for
// higher-level workspace workflows see [github.com/qlustra/conduit/recipe].
//
// All filesystem-touching methods enforce explicit policies from
// [github.com/qlustra/conduit/policy] and reject zero policy values. Start from
// [DefaultContext], [DefaultCopyOptions], or [DefaultRunOptions] rather than
// constructing zero-value option structs.
package layout
