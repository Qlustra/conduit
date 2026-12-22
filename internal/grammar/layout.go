// Package grammar describes Conduit declarations, not live filesystem nodes.
// Families accept carriers satisfying their minimum declaration role; composition behavior is not implemented here.
package grammar

import (
	"sync"

	"github.com/qlustra/sail"
	"github.com/qlustra/sail/legend"
)

var compileNavigator = sync.OnceValues(func() (*sail.Navigator[Layout], error) {
	return sail.Compile[Layout]()
})

// Navigator returns the shared compiled Sail navigator for Layout.
func Navigator() (*sail.Navigator[Layout], error) {
	return compileNavigator()
}

// Layout is the root declaration grammar.
type Layout struct {
	legend.Legend `sail:"legend" mark:"conduit"`
	Entries       Entries `sail:"lane"`
}

// Entries permits interleaved declarations at the root and within junctions.
type Entries struct {
	legend.Lane
	Junctions []Junction  `sail:"spot" spot:"multi"`
	Dirs      []Directory `sail:"spot" spot:"multi"`
	Files     []File      `sail:"spot" spot:"multi"`
	Execs     []Exec      `sail:"spot" spot:"multi"`
	Formats   []Format    `sail:"spot" spot:"multi"`
	Templates []Template  `sail:"spot" spot:"multi"`
	Links     []Link      `sail:"spot" spot:"multi"`
	FileLinks []FileLink  `sail:"spot" spot:"multi"`
	DirLinks  []DirLink   `sail:"spot" spot:"multi"`
	Slots     []Slot      `sail:"spot" spot:"multi"`
	FileSlots []FileSlot  `sail:"spot" spot:"multi"`
	LinkSlots []LinkSlot  `sail:"spot" spot:"multi"`
}

// Junction is the only role that opens nested static declarations; all handler roles, including slots, are terminal.
type Junction struct {
	legend.Region `sail:"region" family:"junction"`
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

type Exec struct {
	legend.Landmark `sail:"landmark" family:"executable"`
	Path            legend.Feature `sail:"feature" symbol:"path"`
}

type Format struct {
	legend.Landmark `sail:"landmark" family:"format"`
	Path            legend.Feature `sail:"feature" symbol:"path"`
}

type Template struct {
	legend.Landmark `sail:"landmark" family:"template"`
	Path            legend.Feature `sail:"feature" symbol:"path"`
}

type Link struct {
	legend.Landmark `sail:"landmark" family:"any-link"`
	Path            legend.Feature `sail:"feature" symbol:"path"`
}

type FileLink struct {
	legend.Landmark `sail:"landmark" family:"file-link"`
	Path            legend.Feature `sail:"feature" symbol:"path"`
}

type DirLink struct {
	legend.Landmark `sail:"landmark" family:"dir-link"`
	Path            legend.Feature `sail:"feature" symbol:"path"`
}

// Slots are opaque member sources, not regions expanding member declarations.
type Slot struct {
	legend.Landmark `sail:"landmark" family:"dir-slot"`
	Path            legend.Feature `sail:"feature" symbol:"path"`
}

type FileSlot struct {
	legend.Landmark `sail:"landmark" family:"file-slot"`
	Path            legend.Feature `sail:"feature" symbol:"path"`
}

type LinkSlot struct {
	legend.Landmark `sail:"landmark" family:"link-slot"`
	Path            legend.Feature `sail:"feature" symbol:"path"`
}
