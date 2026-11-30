package grammar_test

import (
	"reflect"
	"testing"

	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/sail"
	"github.com/qlustra/sail/legend"
)

// The tagged field inside a leaf must not be treated as a child declaration.
type leaf struct {
	layout.File
	Hidden string `conduit:"file" path:"hidden"`
	Value  string
}

func TestLayoutDeclarationModel(t *testing.T) {
	chart := struct {
		First leaf `conduit:"file" path:"first"`
		Group struct {
			Dir   layout.Dir `conduit:"dir" path:"dir"`
			Inner struct {
				File layout.File `conduit:"file" path:"inner-file"`
			} `conduit:"junction" path:"inner"`
			Empty struct{} `conduit:"junction" path:""`
		} `conduit:"junction" path:"group"`
		Missing leaf       `conduit:"file"`
		Last    layout.Dir `conduit:"dir" path:"last"`
	}{First: leaf{Hidden: "keep", Value: "unchanged"}, Missing: leaf{Value: "missing"}}
	chart.Group.Dir.ComposePath("existing-dir")
	chart.Group.Inner.File.ComposePath("existing-file")
	before := chart

	nav, err := sail.Compile[grammar.Layout]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Populate(chart)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(chart, before) {
		t.Fatal("population mutated live chart")
	}
	if len(model.Entries.Junctions) != 1 || len(model.Entries.Files) != 2 || len(model.Entries.Dirs) != 1 {
		t.Fatalf("unexpected root entries: %+v", model.Entries)
	}
	group := model.Entries.Junctions[0]
	if len(group.Entries.Dirs) != 1 || len(group.Entries.Junctions) != 2 || len(group.Entries.Files) != 0 {
		t.Fatalf("unexpected group entries: %+v", group.Entries)
	}
	inner, empty := group.Entries.Junctions[0], group.Entries.Junctions[1]
	if len(inner.Entries.Files) != 1 || len(empty.Entries.Junctions)+len(empty.Entries.Dirs)+len(empty.Entries.Files) != 0 {
		t.Fatal("nested or empty junction has unexpected entries")
	}
	checkFeature := func(name string, f legend.Feature, present bool, value string) {
		t.Helper()
		if f.Present() != present || f.Get() != value {
			t.Errorf("%s path: present=%v value=%q, want %v %q", name, f.Present(), f.Get(), present, value)
		}
	}
	// Feature capture does not establish the composition rules for missing or empty paths.
	checkFeature("group", group.Path, true, "group")
	checkFeature("empty", empty.Path, true, "")
	checkFeature("missing", model.Entries.Files[1].Path, false, "")

	var order []string
	err = nav.Survey(model, sail.ChartOrder, "",
		sail.Select[*grammar.Junction]().Encounter(func(_ sail.Encounter, parent string, j *grammar.Junction) string {
			name := parent + "/" + j.Path.Get()
			order = append(order, "junction:"+name)
			return name
		}),
		sail.Select[*grammar.Directory]().Encounter(func(_ sail.Encounter, parent string, d *grammar.Directory) string {
			order = append(order, "dir:"+parent+"/"+d.Path.Get())
			return parent
		}),
		sail.Select[*grammar.File]().Encounter(func(_ sail.Encounter, parent string, f *grammar.File) string {
			order = append(order, "file:"+parent+"/"+f.Path.Get())
			return parent
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"file:/first",
		"junction:/group",
		"dir:/group/dir",
		"junction:/group/inner",
		"file:/group/inner/inner-file",
		"junction:/group/",
		"file:/",
		"dir:/last",
	}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("chart order = %v, want %v", order, want)
	}
	if !reflect.DeepEqual(chart, before) {
		t.Fatal("survey mutated live chart")
	}
}
