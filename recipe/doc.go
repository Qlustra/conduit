// Package recipe provides higher-level composite workspace procedures built on
// top of Conduit's deep operations, scope selectors, stewardship declarations
// (steward:"seeded" and steward:"auto-generated"), and recognition markers
// (conduit:"...,marker").
//
// Five non-overlapping procedures cover recurring workspace lifecycles:
//   - [Detect]: locate a workspace root from physical marker presence and kind
//     without opening or decoding files.
//   - [Scaffold]: idempotently establish directories and missing seeded or
//     auto-generated files without creating placeholders for untagged user files.
//   - [ScaffoldMember], [ScaffoldFileMember], and [ScaffoldLinkMember]: validate
//     and materialize a new named slot child with zero ghost members on failure.
//   - [Update] and [UpdateLink]: safe single-node read-modify-write with isolated
//     edit rollback and pre-save baseline protection.
//   - [Generate]: recompute and persist auto-generated outputs with optional
//     DryRun, ResetSeeded, and Force modes.
//
// Each multi-pass recipe returns an [Outcome] carrying both aggregate status
// ([Outcome.OK], [Outcome.Completion], [Outcome.Applied], [Outcome.Report]) and
// constituent per-phase outcomes. Recipe-specific policies and callbacks live
// strictly in this package's option structs, keeping [layout.Context] focused on
// core filesystem and deep-operation policies.
package recipe
