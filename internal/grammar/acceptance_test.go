package grammar_test

import (
	"reflect"
	"testing"

	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/layout"
)

type userFile struct{ layout.File }

// structuralImpostor mimics File methods structurally without embedding a
// Conduit Handler, so compiler-sealed Carrier roles must reject it.
type structuralImpostor struct{}

func (structuralImpostor) Path() string                       { return "" }
func (structuralImpostor) Exists(layout.Context) (bool, error) { return false, nil }
func (*structuralImpostor) ComposePath(string) {}
func (structuralImpostor) Observe(layout.Context) (layout.Observation, error) {
	return layout.Observation{}, nil
}

func TestMinimumRoleAcceptance(t *testing.T) {
	nav, err := grammar.Navigator()
	if err != nil {
		t.Fatal(err)
	}
	type candidate struct {
		name string
		typ  reflect.Type
	}
	file := candidate{"file", reflect.TypeFor[layout.File]()}
	exec := candidate{"exec", reflect.TypeFor[layout.Exec]()}
	format := candidate{"format", reflect.TypeFor[layout.Format[struct{}, formats.JSONCodec[struct{}]]]()}
	template := candidate{"template", reflect.TypeFor[layout.TextTemplate[struct{}]]()}
	json := candidate{"json", reflect.TypeFor[formats.JSONFile[struct{}]]()}
	toml := candidate{"toml", reflect.TypeFor[formats.TOMLFile[struct{}]]()}
	yaml := candidate{"yaml", reflect.TypeFor[formats.YAMLFile[struct{}]]()}
	env := candidate{"env", reflect.TypeFor[formats.EnvFile]()}
	user := candidate{"user-wrapper", reflect.TypeFor[userFile]()}
	impostor := candidate{"structural-impostor", reflect.TypeFor[structuralImpostor]()}
	dir := candidate{"dir", reflect.TypeFor[layout.Dir]()}
	link := candidate{"link", reflect.TypeFor[layout.Link]()}
	fileLink := candidate{"file-link", reflect.TypeFor[layout.FileLink]()}
	dirLink := candidate{"dir-link", reflect.TypeFor[layout.DirLink]()}
	dirSlot := candidate{"dir-slot", reflect.TypeFor[layout.Slot[struct{}]]()}
	fileSlot := candidate{"file-slot", reflect.TypeFor[layout.FileSlot[struct{}]]()}
	linkSlot := candidate{"link-slot", reflect.TypeFor[layout.LinkSlot[layout.Link]]()}

	cases := []struct {
		family string
		yes    []candidate
		no     []candidate
	}{
		{"file", []candidate{file, exec, format, template, json, toml, yaml, env, user}, []candidate{dir, link, impostor}},
		{"executable", []candidate{exec}, []candidate{file, format}},
		{"format", []candidate{format, template, json, toml, yaml, env}, []candidate{file, exec}},
		{"template", []candidate{template}, []candidate{format, json, file}},
		{"dir", []candidate{dir}, []candidate{dirSlot, file}},
		{"any-link", []candidate{link, fileLink, dirLink}, []candidate{file, linkSlot}},
		{"file-link", []candidate{fileLink}, []candidate{link, dirLink}},
		{"dir-link", []candidate{dirLink}, []candidate{link, fileLink}},
		{"dir-slot", []candidate{dirSlot}, []candidate{fileSlot, linkSlot, dir}},
		{"file-slot", []candidate{fileSlot}, []candidate{dirSlot, linkSlot, dir}},
		{"link-slot", []candidate{linkSlot}, []candidate{dirSlot, fileSlot, dir}},
	}
	for _, tc := range cases {
		for _, group := range []struct {
			want  bool
			items []candidate
		}{{true, tc.yes}, {false, tc.no}} {
			for _, item := range group.items {
				t.Run(tc.family+"/"+item.name, func(t *testing.T) {
					chartType := reflect.StructOf([]reflect.StructField{{
						Name: "Node", Type: item.typ, Tag: reflect.StructTag(`conduit:"` + tc.family + `"`),
					}})
					_, err := nav.Populate(reflect.Zero(chartType).Interface())
					if (err == nil) != group.want {
						t.Fatalf("Populate error = %v; acceptance wanted %v", err, group.want)
					}
				})
			}
		}
	}
}
