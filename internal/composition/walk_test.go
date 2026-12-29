package composition_test

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/qlustra/conduit/internal/composition"
	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/layout"
)

type walkLeaf struct {
	File   layout.File `conduit:"file" path:"nested-file"`
	Hidden layout.File `conduit:"file" path:"must-not-walk"`
}

type terminalWrapper struct {
	layout.File
	Hidden layout.File `conduit:"file" path:"not-a-declaration"`
}

type walkChart struct {
	File     layout.File     `conduit:"file" path:"file"`
	Wrapper  terminalWrapper `conduit:"file" path:"wrapper"`
	Junction struct {
		Dir  layout.Dir `conduit:"dir" path:"dir"`
		Leaf walkLeaf   `conduit:"junction" path:"nested"`
	} `conduit:"junction" path:"group"`
	Exec     layout.Exec                      `conduit:"executable" path:"exec"`
	Format   layout.Format[string, walkCodec] `conduit:"format" path:"format"`
	Template layout.TextTemplate[walkCodec]   `conduit:"template" path:"template"`
	Link     layout.Link                      `conduit:"any-link" path:"link"`
	FileLink layout.FileLink                  `conduit:"file-link" path:"file-link"`
	DirLink  layout.DirLink                   `conduit:"dir-link" path:"dir-link"`
	Slot     layout.Slot[walkLeaf]            `conduit:"dir-slot" path:"slot"`
	FileSlot layout.FileSlot[walkLeaf]        `conduit:"file-slot" path:"file-slot"`
	LinkSlot layout.LinkSlot[layout.Link]     `conduit:"link-slot" path:"link-slot"`
}

// walkCodec provides the format contract needed by the live format carriers.
type walkCodec struct{}

func (walkCodec) Marshal(value string) ([]byte, error)  { return []byte(value), nil }
func (walkCodec) Unmarshal(data []byte) (string, error) { return string(data), nil }

func TestWalkVisitsAllRolesDepthFirstWithLiveAddresses(t *testing.T) {
	chart := walkChart{}
	chart.File.ComposePath("sentinel/file")
	chart.Format.ComposePath("sentinel/format")
	chart.Format.Set("cached content")
	chart.Template.ComposePath("sentinel/template")
	chart.Template.SetContext(walkCodec{})
	chart.Link.ComposePath("sentinel/link")
	chart.Link.SetTarget("cached target")
	chart.Slot.ComposePath("sentinel/slot")
	if err := chart.Slot.Put("member", &walkLeaf{File: layout.NewFile("cached/member")}); err != nil {
		t.Fatal(err)
	}
	type expectedVisit struct {
		name string
		addr any
	}
	want := []expectedVisit{
		{"file", &chart.File},
		{"file", &chart.Wrapper},
		{"junction", &chart.Junction},
		{"dir", &chart.Junction.Dir},
		{"junction", &chart.Junction.Leaf},
		{"file", &chart.Junction.Leaf.File},
		{"file", &chart.Junction.Leaf.Hidden},
		{"executable", &chart.Exec},
		{"format", &chart.Format},
		{"template", &chart.Template},
		{"any-link", &chart.Link},
		{"file-link", &chart.FileLink},
		{"dir-link", &chart.DirLink},
		{"dir-slot", &chart.Slot},
		{"file-slot", &chart.FileSlot},
		{"link-slot", &chart.LinkSlot},
	}
	depths := []int{1, 1, 1, 2, 2, 3, 3, 1, 1, 1, 1, 1, 1, 1, 1, 1}
	var got []expectedVisit
	err := composition.Walk("root", &chart, func(v composition.Visit) error {
		if v.Token == nil || v.Location == nil || v.Address == nil {
			t.Fatalf("visit has missing metadata: %+v", v)
		}
		got = append(got, expectedVisit{tokenFamily(v.Token), v.Address})
		if i := len(got) - 1; i >= len(depths) || v.Encounter.Depth() != depths[i] {
			t.Errorf("visit %d depth = %d", i, v.Encounter.Depth())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := composition.Walk("root", &chart, nil); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("visits = %d, want %d: %#v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].name != want[i].name {
			t.Errorf("visit %d family = %q, want %q", i, got[i].name, want[i].name)
		}
		address := reflect.ValueOf(got[i].addr)
		if address.Kind() != reflect.Pointer || address.Pointer() != reflect.ValueOf(want[i].addr).Pointer() {
			t.Errorf("visit %d address = %v, want live field address %v", i, got[i].addr, want[i].addr)
		}
	}
	for _, path := range []struct{ got, want string }{
		{chart.File.Path(), "sentinel/file"},
		{chart.Format.Path(), "sentinel/format"},
		{chart.Template.Path(), "sentinel/template"},
		{chart.Link.Path(), "sentinel/link"},
		{chart.Slot.Path(), "sentinel/slot"},
	} {
		if path.got != path.want {
			t.Errorf("path after walk = %q, want %q", path.got, path.want)
		}
	}
	if value, ok := chart.Format.Get(); !ok || value != "cached content" {
		t.Error("walk changed format content")
	}
	if _, ok := chart.Template.GetContext(); !ok {
		t.Error("walk changed template context")
	}
	if value, ok := chart.Link.Target(); !ok || value != "cached target" {
		t.Error("walk changed link target")
	}
	if value, ok := chart.Slot.Get("member"); !ok || value.File.Path() != "cached/member" || chart.Slot.Len() != 1 {
		t.Error("walk changed cached slot member")
	}
}

func TestWalkCarriesScopedPaths(t *testing.T) {
	target := struct {
		Apps struct {
			Backend struct {
				Config layout.File `conduit:"file" path:"config.yaml"`
			} `conduit:"junction" path:"backend"`
			Terminal layout.Dir  `conduit:"dir" path:"."`
			Index    layout.File `conduit:"file" path:"index.txt"`
		} `conduit:"junction" path:"apps"`
		RootReadme layout.File `conduit:"file" path:"README.md"`
		Empty      struct{}    `conduit:"junction" path:"empty"`
	}{}

	type expectedVisit struct {
		base  string
		path  string
		depth int
		addr  any
	}
	apps := filepath.Join("root", "apps")
	backend := filepath.Join(apps, "backend")
	want := []expectedVisit{
		{"root", apps, 1, &target.Apps},
		{apps, backend, 2, &target.Apps.Backend},
		{backend, filepath.Join(backend, "config.yaml"), 3, &target.Apps.Backend.Config},
		{apps, apps, 2, &target.Apps.Terminal},
		{apps, filepath.Join(apps, "index.txt"), 2, &target.Apps.Index},
		{"root", filepath.Join("root", "README.md"), 1, &target.RootReadme},
		{"root", filepath.Join("root", "empty"), 1, &target.Empty},
	}
	var got []expectedVisit
	err := composition.Walk("root", &target, func(v composition.Visit) error {
		if v.Prefix.Root != "root" {
			t.Errorf("visit prefix root = %q, want %q", v.Prefix.Root, "root")
		}
		got = append(got, expectedVisit{v.Prefix.Base, v.Path, v.Encounter.Depth(), v.Address})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("visits = %d, want %d: %#v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].base != want[i].base {
			t.Errorf("visit %d base = %q, want %q", i, got[i].base, want[i].base)
		}
		if got[i].path != want[i].path {
			t.Errorf("visit %d path = %q, want %q", i, got[i].path, want[i].path)
		}
		if got[i].depth != want[i].depth {
			t.Errorf("visit %d depth = %d, want %d", i, got[i].depth, want[i].depth)
		}
		if reflect.ValueOf(got[i].addr).Pointer() != reflect.ValueOf(want[i].addr).Pointer() {
			t.Errorf("visit %d address = %v, want live field address %v", i, got[i].addr, want[i].addr)
		}
	}
}

func tokenFamily(token any) string {
	switch token.(type) {
	case *grammar.Junction:
		return "junction"
	case *grammar.Directory:
		return "dir"
	case *grammar.File:
		return "file"
	case *grammar.Exec:
		return "executable"
	case *grammar.Format:
		return "format"
	case *grammar.Template:
		return "template"
	case *grammar.Link:
		return "any-link"
	case *grammar.FileLink:
		return "file-link"
	case *grammar.DirLink:
		return "dir-link"
	case *grammar.Slot:
		return "dir-slot"
	case *grammar.FileSlot:
		return "file-slot"
	case *grammar.LinkSlot:
		return "link-slot"
	default:
		return reflect.TypeOf(token).String()
	}
}

func TestWalkNoopAndRootValidation(t *testing.T) {
	if err := composition.Walk("root", (*walkChart)(nil), func(composition.Visit) error {
		t.Fatal("visited nil target")
		return nil
	}); err == nil {
		t.Fatal("nil pointer target accepted")
	}
	var pointer *walkChart
	for _, target := range []any{nil, walkChart{}, new(int), &pointer} {
		if err := composition.Walk("root", target, nil); err == nil {
			t.Errorf("invalid target %T accepted", target)
		}
	}
	chart := walkChart{}
	if err := composition.Walk("root", &chart, nil); err != nil {
		t.Fatalf("nil visitor: %v", err)
	}
}

func TestWalkRejectsIncompatibleCarrier(t *testing.T) {
	target := struct {
		File string `conduit:"file" path:"file"`
	}{}
	calls := 0
	err := composition.Walk("root", &target, func(composition.Visit) error { calls++; return nil })
	if err == nil || !strings.Contains(err.Error(), "populate grammar") {
		t.Fatalf("Walk error = %v, want grammar population failure", err)
	}
	if calls != 0 {
		t.Fatal("visitor called on population failure")
	}
}

func TestWalkPreservesVisitorError(t *testing.T) {
	sentinel := errors.New("stop")
	chart := walkChart{}
	calls := 0
	err := composition.Walk("root", &chart, func(composition.Visit) error {
		calls++
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("Walk error = %v, want wrapped sentinel", err)
	}
	if calls != 1 {
		t.Fatalf("visitor calls after failure = %d, want 1", calls)
	}
}

func TestComposeValidatesScopeTagsEarly(t *testing.T) {
	var valid struct {
		Build struct {
			Log   layout.File `conduit:"file" path:"build.log" scope:"log, artifact"`
			Plain layout.File `conduit:"file" path:"plain.txt"`
		} `conduit:"junction" path:"out" scope:"build"`
	}
	if err := composition.Compose(t.TempDir(), &valid); err != nil {
		t.Fatalf("valid scopes rejected: %v", err)
	}

	var emptyCarrier struct {
		Bad layout.File `conduit:"file" path:"bad" scope:""`
	}
	if err := composition.Compose(t.TempDir(), &emptyCarrier); err == nil || !strings.Contains(err.Error(), "scope tag") {
		t.Fatalf("empty carrier scope = %v, want scope tag error", err)
	}

	var badJunction struct {
		Group struct {
			File layout.File `conduit:"file" path:"f"`
		} `conduit:"junction" path:"g" scope:"bad name"`
	}
	if err := composition.Compose(t.TempDir(), &badJunction); err == nil || !strings.Contains(err.Error(), "scope tag") {
		t.Fatalf("malformed junction scope = %v, want scope tag error", err)
	}

	var emptySegment struct {
		Bad layout.File `conduit:"file" path:"bad" scope:"a,,b"`
	}
	if err := composition.Compose(t.TempDir(), &emptySegment); err == nil || !strings.Contains(err.Error(), "scope tag") {
		t.Fatalf("empty segment scope = %v, want scope tag error", err)
	}
}

func TestComposeValidatesStewardAndMarkerEarly(t *testing.T) {
	var valid struct {
		Root    layout.Dir                  `conduit:"dir,marker" path:"."`
		Readme  layout.File                 `conduit:"file" path:"README.md" scope:"docs" steward:"seeded"`
		Summary layout.TextTemplate[string] `conduit:"template,marker" path:"SUMMARY.md" scope:"docs" steward:"auto-generated"`
	}
	if err := composition.Compose(t.TempDir(), &valid); err != nil {
		t.Fatalf("valid steward+marker rejected: %v", err)
	}

	var dirSeeded struct {
		Dir layout.Dir `conduit:"dir" path:"d" steward:"seeded"`
	}
	if err := composition.Compose(t.TempDir(), &dirSeeded); err == nil || !strings.Contains(err.Error(), "steward tag") {
		t.Fatalf("dir steward = %v, want steward tag error", err)
	}

	var fileAuto struct {
		File layout.File `conduit:"file" path:"f" steward:"auto-generated"`
	}
	if err := composition.Compose(t.TempDir(), &fileAuto); err == nil || !strings.Contains(err.Error(), "steward tag") {
		t.Fatalf("file auto-generated = %v, want steward tag error", err)
	}

	var junctionSteward struct {
		Group struct {
			File layout.File `conduit:"file" path:"f"`
		} `conduit:"junction" path:"g" steward:"seeded"`
	}
	if err := composition.Compose(t.TempDir(), &junctionSteward); err == nil || !strings.Contains(err.Error(), "steward tag") {
		t.Fatalf("junction steward = %v, want steward tag error", err)
	}
}
