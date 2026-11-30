// Package grammar describes Conduit declarations, not live filesystem nodes.
// Carrier acceptance and composition behavior are not defined here yet.
package grammar

import "github.com/qlustra/sail/legend"

// Layout is the root declaration grammar.
type Layout struct {
	legend.Legend `sail:"legend" mark:"conduit"`
	Entries       Entries `sail:"lane"`
}

// Entries permits interleaved declarations at the root and within junctions.
type Entries struct {
	legend.Lane
	Layouts []Junction  `sail:"spot" spot:"multi"`
	Dirs    []Directory `sail:"spot" spot:"multi"`
	Files   []File      `sail:"spot" spot:"multi"`
}

// Junction is a prefix-only declaration, not a filesystem handler.
type Junction struct {
	legend.Region `sail:"region" family:"layout"`
	Path          legend.Feature `sail:"feature" symbol:"path"`
	Entries       Entries        `sail:"lane"`
}

type Directory struct {
	legend.Landmark `sail:"landmark" family:"dir"`
	Path            legend.Feature `sail:"feature" symbol:"path"`
}

type File struct {
	legend.Landmark `sail:"landmark" family:"file"`
	Path            legend.Feature `sail:"feature" symbol:"path"`
}
