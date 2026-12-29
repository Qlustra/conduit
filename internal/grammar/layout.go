// Package grammar describes Conduit declarations, not live filesystem nodes.
// Families accept carriers satisfying their minimum declaration role; composition behavior is not implemented here.
package grammar

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/qlustra/conduit/scope"
	"github.com/qlustra/sail"
	"github.com/qlustra/sail/legend"
)

var (
	compileNavigator = sync.OnceValues(func() (*sail.Navigator[Layout], error) {
		return sail.Compile[Layout]()
	})
	legendCache sync.Map // map[reflect.Type]*Layout
)

// Navigator returns the shared compiled Sail navigator for Layout.
func Navigator() (*sail.Navigator[Layout], error) {
	return compileNavigator()
}

// Populate returns the cached populated Layout legend for structType, building
// it once on first use. Only valid populated legends are cached.
func Populate(structType reflect.Type) (*Layout, error) {
	if structType == nil || structType.Kind() != reflect.Struct {
		return nil, fmt.Errorf("layout type must be a struct, got %v", structType)
	}
	if cached, ok := legendCache.Load(structType); ok {
		return cached.(*Layout), nil
	}
	nav, err := Navigator()
	if err != nil {
		return nil, err
	}
	model, err := nav.Populate(reflect.Zero(structType).Interface())
	if err != nil {
		return nil, err
	}
	actual, _ := legendCache.LoadOrStore(structType, model)
	return actual.(*Layout), nil
}

// Build returns the cached populated Layout legend for struct type L, building
// it once on first use. Only valid populated legends are cached.
func Build[L any]() (*Layout, error) {
	structType := reflect.TypeFor[L]()
	if structType == nil || structType.Kind() != reflect.Struct {
		return nil, fmt.Errorf("layout type must be a struct, got %v", structType)
	}
	if cached, ok := legendCache.Load(structType); ok {
		return cached.(*Layout), nil
	}
	nav, err := Navigator()
	if err != nil {
		return nil, err
	}
	model, err := nav.Build[L]()
	if err != nil {
		return nil, err
	}
	actual, _ := legendCache.LoadOrStore(structType, model)
	return actual.(*Layout), nil
}

// ParseScope parses an optional declaration scope feature into normalized
// scope.Tags. An absent scope feature yields an empty Tags set with nil error;
// a present but empty or malformed scope feature returns an error.
func ParseScope(feature legend.Feature) (scope.Tags, error) {
	if !feature.Present() {
		return scope.Tags{}, nil
	}
	return scope.ParseTags(feature.Get())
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
// Junctions may carry an optional scope tag solely as an ancestor hop for scope selectors.
// Junctions are structural only and reject steward tags.
type Junction struct {
	legend.Region `sail:"region" family:"junction"`
	Path          legend.Feature `sail:"feature" symbol:"path"`
	Scope         legend.Feature `sail:"feature" symbol:"scope"`
	Steward       legend.Feature `sail:"feature" symbol:"steward"`
	Entries       Entries        `sail:"lane"`
}

type Directory struct {
	legend.Landmark `sail:"landmark" family:"dir"`
	Path            legend.Feature   `sail:"feature" symbol:"path"`
	Scope           legend.Feature   `sail:"feature" symbol:"scope"`
	Steward         legend.Feature   `sail:"feature" symbol:"steward"`
	Marker          legend.Qualifier `sail:"qualifier" symbol:"marker"`
}

type File struct {
	legend.Landmark `sail:"landmark" family:"file"`
	Path            legend.Feature   `sail:"feature" symbol:"path"`
	Scope           legend.Feature   `sail:"feature" symbol:"scope"`
	Steward         legend.Feature   `sail:"feature" symbol:"steward"`
	Marker          legend.Qualifier `sail:"qualifier" symbol:"marker"`
}

type Exec struct {
	legend.Landmark `sail:"landmark" family:"executable"`
	Path            legend.Feature   `sail:"feature" symbol:"path"`
	Scope           legend.Feature   `sail:"feature" symbol:"scope"`
	Steward         legend.Feature   `sail:"feature" symbol:"steward"`
	Marker          legend.Qualifier `sail:"qualifier" symbol:"marker"`
}

type Format struct {
	legend.Landmark `sail:"landmark" family:"format"`
	Path            legend.Feature   `sail:"feature" symbol:"path"`
	Scope           legend.Feature   `sail:"feature" symbol:"scope"`
	Steward         legend.Feature   `sail:"feature" symbol:"steward"`
	Marker          legend.Qualifier `sail:"qualifier" symbol:"marker"`
}

type Template struct {
	legend.Landmark `sail:"landmark" family:"template"`
	Path            legend.Feature   `sail:"feature" symbol:"path"`
	Scope           legend.Feature   `sail:"feature" symbol:"scope"`
	Steward         legend.Feature   `sail:"feature" symbol:"steward"`
	Marker          legend.Qualifier `sail:"qualifier" symbol:"marker"`
}

type Link struct {
	legend.Landmark `sail:"landmark" family:"any-link"`
	Path            legend.Feature   `sail:"feature" symbol:"path"`
	Scope           legend.Feature   `sail:"feature" symbol:"scope"`
	Steward         legend.Feature   `sail:"feature" symbol:"steward"`
	Marker          legend.Qualifier `sail:"qualifier" symbol:"marker"`
}

type FileLink struct {
	legend.Landmark `sail:"landmark" family:"file-link"`
	Path            legend.Feature   `sail:"feature" symbol:"path"`
	Scope           legend.Feature   `sail:"feature" symbol:"scope"`
	Steward         legend.Feature   `sail:"feature" symbol:"steward"`
	Marker          legend.Qualifier `sail:"qualifier" symbol:"marker"`
}

type DirLink struct {
	legend.Landmark `sail:"landmark" family:"dir-link"`
	Path            legend.Feature   `sail:"feature" symbol:"path"`
	Scope           legend.Feature   `sail:"feature" symbol:"scope"`
	Steward         legend.Feature   `sail:"feature" symbol:"steward"`
	Marker          legend.Qualifier `sail:"qualifier" symbol:"marker"`
}

// Slots are opaque member sources, not regions expanding member declarations.
type Slot struct {
	legend.Landmark `sail:"landmark" family:"dir-slot"`
	Path            legend.Feature   `sail:"feature" symbol:"path"`
	Scope           legend.Feature   `sail:"feature" symbol:"scope"`
	Steward         legend.Feature   `sail:"feature" symbol:"steward"`
	Marker          legend.Qualifier `sail:"qualifier" symbol:"marker"`
}

type FileSlot struct {
	legend.Landmark `sail:"landmark" family:"file-slot"`
	Path            legend.Feature   `sail:"feature" symbol:"path"`
	Scope           legend.Feature   `sail:"feature" symbol:"scope"`
	Steward         legend.Feature   `sail:"feature" symbol:"steward"`
	Marker          legend.Qualifier `sail:"qualifier" symbol:"marker"`
}

type LinkSlot struct {
	legend.Landmark `sail:"landmark" family:"link-slot"`
	Path            legend.Feature   `sail:"feature" symbol:"path"`
	Scope           legend.Feature   `sail:"feature" symbol:"scope"`
	Steward         legend.Feature   `sail:"feature" symbol:"steward"`
	Marker          legend.Qualifier `sail:"qualifier" symbol:"marker"`
}
