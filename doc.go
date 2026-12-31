// Package conduit provides topology composition ([ComposeLayout]) and the 12
// deep operations ([Ensure], [Load], [Save], [AcceptBaseline], [Refresh],
// [Status], [Validate], [Render], [Seed], [Clear], [Empty], [Reset]).
//
// Every deep operation accepts a composed layout pointer and a [layout.Context]
// (start from [layout.DefaultContext]; zero policy values are rejected) and
// returns ([layout.Completion], error) so callers can distinguish execution
// errors from clean policy or conflict preservations.
//
// For higher-level workspace workflows (root detection, scaffolding,
// regeneration, and safe read-modify-write), start with package
// [github.com/qlustra/conduit/recipe].
//
// Concrete filesystem handlers, [layout.Context], observation, and reporting
// types live in [github.com/qlustra/conduit/layout]. Policy enums live in
// [github.com/qlustra/conduit/policy]. Scope selectors live in
// [github.com/qlustra/conduit/scope]. Codec-backed typed file wrappers live in
// [github.com/qlustra/conduit/formats].
package conduit
