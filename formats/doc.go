// Package formats provides codec-backed typed files for Conduit layouts.
//
// The types in this package embed [github.com/qlustra/conduit/layout.Format]
// with a concrete serialization codec: [JSONFile], [YAMLFile] (backed by
// go.yaml.in/yaml/v3), [TOMLFile], and [EnvFile]. Use them when a layout field
// should carry typed content in memory and move explicitly between memory and
// disk under Conduit's observation, baseline, and conflict semantics.
//
// [EnvFile] honors [github.com/qlustra/conduit/layout.Context.FileMode]
// uniformly with other file types; set FileMode to 0o600 explicitly when storing
// secrets or credentials.
package formats
