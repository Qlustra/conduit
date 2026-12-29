package grammar_test

import (
	"reflect"
	"testing"

	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/sail"
	"github.com/qlustra/sail/legend"
)

type candidateEntries struct {
	Exec     layout.Exec                   `conduit:"executable" path:"exec"`
	Format   formats.JSONFile[struct{}]    `conduit:"format" path:"format"`
	Template layout.TextTemplate[struct{}] `conduit:"template" path:"template"`
	Link     layout.Link                   `conduit:"any-link" path:"link"`
	FileLink layout.FileLink               `conduit:"file-link" path:"file-link"`
	DirLink  layout.DirLink                `conduit:"dir-link" path:"dir-link"`
	Slot     layout.Slot[struct{}]         `conduit:"dir-slot" path:"slot"`
	FileSlot layout.FileSlot[struct{}]     `conduit:"file-slot" path:"file-slot"`
	LinkSlot layout.LinkSlot[layout.Link]  `conduit:"link-slot" path:"link-slot"`
}

type familyChart struct {
	Exec     layout.Exec                   `conduit:"executable" path:"exec"`
	Format   formats.JSONFile[struct{}]    `conduit:"format" path:"format"`
	Template layout.TextTemplate[struct{}] `conduit:"template" path:"template"`
	Link     layout.Link                   `conduit:"any-link" path:"link"`
	Nested   candidateEntries              `conduit:"junction" path:"nested"`
	FileLink layout.FileLink               `conduit:"file-link" path:"file-link"`
	DirLink  layout.DirLink                `conduit:"dir-link" path:"dir-link"`
	Slot     layout.Slot[struct{}]         `conduit:"dir-slot" path:"slot"`
	FileSlot layout.FileSlot[struct{}]     `conduit:"file-slot" path:"file-slot"`
	LinkSlot layout.LinkSlot[layout.Link]  `conduit:"link-slot" path:"link-slot"`
}

func TestCandidateFamilies(t *testing.T) {
	nav, err := sail.Compile[grammar.Layout]()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[familyChart]()
	if err != nil {
		t.Fatal(err)
	}
	if len(model.Entries.Junctions) != 1 {
		t.Fatalf("junctions = %d, want 1", len(model.Entries.Junctions))
	}
	check := func(label string, e grammar.Entries) {
		t.Helper()
		counts := []int{
			len(e.Execs), len(e.Formats), len(e.Templates), len(e.Links),
			len(e.FileLinks), len(e.DirLinks), len(e.Slots), len(e.FileSlots), len(e.LinkSlots),
		}
		if !reflect.DeepEqual(counts, []int{1, 1, 1, 1, 1, 1, 1, 1, 1}) {
			t.Fatalf("%s counts = %v", label, counts)
		}
		features := []legend.Feature{
			e.Execs[0].Path, e.Formats[0].Path, e.Templates[0].Path, e.Links[0].Path,
			e.FileLinks[0].Path, e.DirLinks[0].Path, e.Slots[0].Path, e.FileSlots[0].Path, e.LinkSlots[0].Path,
		}
		for i, name := range []string{"exec", "format", "template", "link", "file-link", "dir-link", "slot", "file-slot", "link-slot"} {
			if !features[i].Present() || features[i].Get() != name {
				t.Errorf("%s %s path = %q (present %v)", label, name, features[i].Get(), features[i].Present())
			}
		}
	}
	check("root", model.Entries)
	check("nested", model.Entries.Junctions[0].Entries)
	if p := model.Entries.Junctions[0].Path; !p.Present() || p.Get() != "nested" {
		t.Errorf("junction path = %q (present %v)", p.Get(), p.Present())
	}
	var order []string
	err = nav.Survey(model, sail.ChartOrder, "",
		sail.Select[*grammar.Junction]().Encounter(func(_ sail.Encounter, parent string, v *grammar.Junction) string {
			order = append(order, "junction:"+parent+v.Path.Get())
			return parent + v.Path.Get() + "/"
		}),
		sail.Select[*grammar.Exec]().Encounter(func(_ sail.Encounter, p string, v *grammar.Exec) string {
			order = append(order, "executable:"+p+v.Path.Get())
			return p
		}),
		sail.Select[*grammar.Format]().Encounter(func(_ sail.Encounter, p string, v *grammar.Format) string {
			order = append(order, "format:"+p+v.Path.Get())
			return p
		}),
		sail.Select[*grammar.Template]().Encounter(func(_ sail.Encounter, p string, v *grammar.Template) string {
			order = append(order, "template:"+p+v.Path.Get())
			return p
		}),
		sail.Select[*grammar.Link]().Encounter(func(_ sail.Encounter, p string, v *grammar.Link) string {
			order = append(order, "any-link:"+p+v.Path.Get())
			return p
		}),
		sail.Select[*grammar.FileLink]().Encounter(func(_ sail.Encounter, p string, v *grammar.FileLink) string {
			order = append(order, "file-link:"+p+v.Path.Get())
			return p
		}),
		sail.Select[*grammar.DirLink]().Encounter(func(_ sail.Encounter, p string, v *grammar.DirLink) string {
			order = append(order, "dir-link:"+p+v.Path.Get())
			return p
		}),
		sail.Select[*grammar.Slot]().Encounter(func(_ sail.Encounter, p string, v *grammar.Slot) string {
			order = append(order, "dir-slot:"+p+v.Path.Get())
			return p
		}),
		sail.Select[*grammar.FileSlot]().Encounter(func(_ sail.Encounter, p string, v *grammar.FileSlot) string {
			order = append(order, "file-slot:"+p+v.Path.Get())
			return p
		}),
		sail.Select[*grammar.LinkSlot]().Encounter(func(_ sail.Encounter, p string, v *grammar.LinkSlot) string {
			order = append(order, "link-slot:"+p+v.Path.Get())
			return p
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"executable:exec",
		"format:format",
		"template:template",
		"any-link:link",
		"junction:nested",
		"executable:nested/exec",
		"format:nested/format",
		"template:nested/template",
		"any-link:nested/link",
		"file-link:nested/file-link",
		"dir-link:nested/dir-link",
		"dir-slot:nested/slot",
		"file-slot:nested/file-slot",
		"link-slot:nested/link-slot",
		"file-link:file-link",
		"dir-link:dir-link",
		"dir-slot:slot",
		"file-slot:file-slot",
		"link-slot:link-slot",
	}
	if !reflect.DeepEqual(order, want) {
		t.Errorf("chart order = %v, want %v", order, want)
	}
}
