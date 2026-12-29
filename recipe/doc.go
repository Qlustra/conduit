// Package recipe provides higher-level composite procedures built on top of
// Conduit's deep operations, scope selectors, stewardship declarations, and
// recognition markers.
//
// Each recipe sequences existing Conduit operations with explicit policies,
// domain hooks, and an honest composite Outcome carrying both top-level
// aggregate status and constituent per-phase results and reports.
//
// Recipe-specific policies and callbacks live strictly in this package's option
// structs, leaving layout.Context focused on core filesystem and deep-operation
// policies.
package recipe
