package grammar_test

import (
	"reflect"
	"testing"

	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/sail"
)

func TestScopeFeatureCapturedOnJunctionAndAllCarriers(t *testing.T) {
	type scopedLayout struct {
		Group struct {
			Dir      layout.Dir                   `conduit:"dir" path:"dir" scope:"scaffold"`
			File     layout.File                  `conduit:"file" path:"file" scope:"log,artifact"`
			Exec     layout.Exec                  `conduit:"executable" path:"exec" scope:"tools"`
			Format   formats.JSONFile[int]        `conduit:"format" path:"fmt" scope:"config"`
			Template layout.TextTemplate[string]  `conduit:"template" path:"tpl" scope:"docs"`
			Link     layout.Link                  `conduit:"any-link" path:"link" scope:"links"`
			FileLink layout.FileLink              `conduit:"file-link" path:"flink" scope:"links,files"`
			DirLink  layout.DirLink               `conduit:"dir-link" path:"dlink" scope:"links,dirs"`
			Slot     layout.Slot[struct{}]        `conduit:"dir-slot" path:"slot" scope:"targets"`
			FileSlot layout.FileSlot[layout.File] `conduit:"file-slot" path:"fslot" scope:"outputs"`
			LinkSlot layout.LinkSlot[layout.Link] `conduit:"link-slot" path:"lslot" scope:"refs"`
			Untagged layout.File                  `conduit:"file" path:"plain"`
		} `conduit:"junction" path:"group" scope:"build,release"`
	}

	nav, err := grammar.Navigator()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[scopedLayout]()
	if err != nil {
		t.Fatal(err)
	}

	got := map[string][]string{}
	err = nav.Survey(model, sail.ChartOrder, struct{}{},
		sail.Select[*grammar.Junction]().Encounter(func(_ sail.Encounter, s struct{}, j *grammar.Junction) struct{} {
			tags, err := grammar.ParseScope(j.Scope)
			if err != nil {
				t.Errorf("junction scope: %v", err)
			}
			got[j.Path.Get()] = tags.Values()
			return s
		}),
		sail.Select[grammar.Carrier]().Encounter(func(_ sail.Encounter, s struct{}, c grammar.Carrier) struct{} {
			tags, err := grammar.ParseScope(c.ScopeFeature())
			if err != nil {
				t.Errorf("carrier %q scope: %v", c.PathFeature().Get(), err)
			}
			got[c.PathFeature().Get()] = tags.Values()
			return s
		}),
	)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string][]string{
		"group": {"build", "release"},
		"dir":   {"scaffold"},
		"file":  {"log", "artifact"},
		"exec":  {"tools"},
		"fmt":   {"config"},
		"tpl":   {"docs"},
		"link":  {"links"},
		"flink": {"links", "files"},
		"dlink": {"links", "dirs"},
		"slot":  {"targets"},
		"fslot": {"outputs"},
		"lslot": {"refs"},
		"plain": nil,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("scopes = %#v, want %#v", got, want)
	}
}

func TestParseScopeRejectsEmptyAndMalformedPresentFeature(t *testing.T) {
	type badLayout struct {
		Empty   layout.File `conduit:"file" path:"empty" scope:""`
		BadList layout.File `conduit:"file" path:"bad" scope:"a,,b"`
	}
	nav, err := grammar.Navigator()
	if err != nil {
		t.Fatal(err)
	}
	model, err := nav.Build[badLayout]()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range model.Entries.Files {
		if _, err := grammar.ParseScope(f.Scope); err == nil {
			t.Errorf("ParseScope(%q) succeeded, want error", f.Scope.Get())
		}
	}
}
