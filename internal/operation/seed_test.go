package operation

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/composition"
	"github.com/qlustra/conduit/internal/traversal"
	"github.com/qlustra/conduit/layout"
)

var failure = errors.New("seed failed")
var calls []string

type defaultFile struct {
	layout.File
	Name   string
	Value  string
	Fail   bool
	Hidden defaultInner `conduit:"file" path:"hidden"`
}
type defaultInner struct{ layout.File }

func (*defaultInner) Seed(layout.Context) error { calls = append(calls, "hidden"); return nil }
func (f *defaultFile) Seed(layout.Context) error {
	calls = append(calls, f.Name)
	if f.Value == "" {
		f.Value = "default"
	}
	if f.Fail {
		return failure
	}
	return nil
}
func (*defaultFile) DefaultDeep() error { panic("legacy deep hook called") }

type child struct {
	File defaultFile `conduit:"file" path:"child.txt"`
}

type nestedChild struct {
	Children layout.Slot[child] `conduit:"dir-slot" path:"children"`
}

type childPopulation interface {
	Put(string, *child) error
}

type diskChildPopulation interface {
	Path() string
	Get(string) (*child, bool)
	Put(string, *child) error
}

func testEngine(t *testing.T) *traversal.Engine {
	t.Helper()
	engine, err := traversal.New()
	if err != nil {
		t.Fatal(err)
	}
	return engine
}

func runSeed(target any) error { _, err := Seed(target, layout.Context{}); return err }

func testSeedHooks(hooks *traversal.Hooks) {
	hooks.OnAny().Match[layout.Seeder]("Seed", func(v traversal.HandlerVisit[layout.Seeder]) error {
		return v.Value.Seed(layout.Context{})
	})
}

type formatCodec struct{}

func (formatCodec) Marshal(v string) ([]byte, error)   { return []byte(v), nil }
func (formatCodec) Unmarshal(v []byte) (string, error) { return string(v), nil }

type broadFormat struct {
	layout.Format[string, formatCodec]
	Count int
}

func (f *broadFormat) Seed(layout.Context) error { f.Count++; return nil }

func TestNestedSourcesAndBroadFormat(t *testing.T) {
	var c struct {
		Format broadFormat              `conduit:"file" path:"format"`
		Outer  layout.Slot[nestedChild] `conduit:"dir-slot" path:"outer"`
	}
	n := &nestedChild{}
	p := &child{}
	p.File.Name = "nested"
	if err := n.Children.Put("leaf", p); err != nil {
		t.Fatal(err)
	}
	if err := c.Outer.Put("inner", n); err != nil {
		t.Fatal(err)
	}
	if err := runSeed(&c); err != nil {
		t.Fatal(err)
	}
	if c.Format.Count != 1 || p.File.Value != "default" {
		t.Fatalf("format %d, child %q", c.Format.Count, p.File.Value)
	}
}

func TestPopulationReachesNestedSource(t *testing.T) {
	var c struct {
		Outer layout.Slot[nestedChild] `conduit:"dir-slot" path:"outer"`
	}
	nested := &nestedChild{}
	if err := c.Outer.Put("existing", nested); err != nil {
		t.Fatal(err)
	}
	added := &child{}
	added.File.Name = "added"
	var sources []any
	calls = nil
	var hooks traversal.Hooks
	testSeedHooks(&hooks)
	hooks.OnCollection().Match[carrier.Collection]("population", func(v traversal.HandlerVisit[carrier.Collection]) error {
		sources = append(sources, v.Value)
		if v.Value == &nested.Children {
			return nested.Children.Put("added", added)
		}
		return nil
	})
	err := testEngine(t).Run(&c, hooks)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sources, []any{&c.Outer, &nested.Children}) || !reflect.DeepEqual(calls, []string{"added"}) || added.File.Value != "default" {
		t.Fatalf("sources %v, calls %v, value %q", sources, calls, added.File.Value)
	}
}

func TestTypedPopulation(t *testing.T) {
	var c struct {
		Children layout.Slot[child] `conduit:"dir-slot" path:"children"`
	}
	engine, err := traversal.New()
	if err != nil {
		t.Fatal(err)
	}
	added := &child{}
	var hooks traversal.Hooks
	hooks.OnAny().Match[layout.Seeder]("Seed", func(v traversal.HandlerVisit[layout.Seeder]) error {
		return v.Value.Seed(layout.Context{})
	})
	hooks.OnCollection().Match[childPopulation]("population", func(v traversal.HandlerVisit[childPopulation]) error {
		return v.Value.Put("new", added)
	})
	err = engine.Run(&c, hooks)
	if err != nil || added.File.Value != "default" {
		t.Fatalf("population: %v, value %q", err, added.File.Value)
	}
}

func TestCacheCallbackUnlockedAndNestedMember(t *testing.T) {
	var s layout.FileSlot[defaultFile]
	if err := s.Put("x", &defaultFile{}); err != nil {
		t.Fatal(err)
	}
	if err := carrier.WalkMembers(&s, func(_ string, _ any) error { _ = s.Len(); return nil }); err != nil {
		t.Fatal(err)
	}
	var nested layout.Slot[nestedChild]
	if err := carrier.WalkMembers(&nested, func(string, any) error { t.Fatal("unexpected callback"); return nil }); err != nil {
		t.Fatalf("empty source: %v", err)
	}
	member := &nestedChild{}
	if err := nested.Put("entry", member); err != nil {
		t.Fatal(err)
	}
	if err := carrier.WalkMembers(&nested, func(_ string, got any) error {
		if got != member {
			t.Fatal("identity changed")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

type chart struct {
	First  defaultFile `conduit:"file" path:"first"`
	Nested struct {
		Second defaultFile `conduit:"file" path:"second"`
	} `conduit:"junction" path:"nested"`
	Dirs  layout.Slot[child]           `conduit:"dir-slot" path:"dirs"`
	Files layout.FileSlot[defaultFile] `conduit:"file-slot" path:"files"`
}

func TestSeedCachedAndFailure(t *testing.T) {
	calls = nil
	var c chart
	c.First.Name = "first"
	c.First.Value = "existing"
	c.Nested.Second.Name = "second"
	p := &child{}
	p.File.Name = "pointer"
	if err := c.Dirs.Put("p", p); err != nil {
		t.Fatal(err)
	}
	if err := c.Files.Put("v", &defaultFile{Name: "value", Fail: true}); err != nil {
		t.Fatal(err)
	}
	if err := c.Files.Put("z", &defaultFile{Name: "later"}); err != nil {
		t.Fatal(err)
	}
	err := runSeed(&c)
	if !errors.Is(err, failure) || !strings.Contains(err.Error(), "member \"v\"") {
		t.Fatalf("error: %v", err)
	}
	if !reflect.DeepEqual(calls, []string{"first", "second", "pointer", "value"}) {
		t.Fatalf("calls %v", calls)
	}
	if c.First.Value != "existing" || p.File.Value != "default" {
		t.Fatal("state not preserved")
	}
	v, _ := c.Files.Get("v")
	if v.Value != "default" {
		t.Fatal("failed value update lost")
	}
	got, _ := c.Dirs.Get("p")
	if got != p {
		t.Fatal("identity changed")
	}
}

func TestPopulationFailureRetainsInsertionAndStops(t *testing.T) {
	var c struct {
		First layout.Slot[child] `conduit:"dir-slot" path:"first"`
		Later layout.Slot[child] `conduit:"dir-slot" path:"later"`
		Last  defaultFile        `conduit:"file" path:"last"`
	}
	m := &child{}
	m.File.Name = "inserted"
	calls = nil
	populations := 0
	var hooks traversal.Hooks
	testSeedHooks(&hooks)
	hooks.OnCollection().Match[carrier.Collection]("population", func(v traversal.HandlerVisit[carrier.Collection]) error {
		populations++
		if v.Value != &c.First {
			t.Fatal("later population invoked")
		}
		if err := c.First.Put("inserted", m); err != nil {
			return err
		}
		return failure
	})
	err := testEngine(t).Run(&c, hooks)
	if !errors.Is(err, failure) || populations != 1 || len(calls) != 0 {
		t.Fatalf("err %v populations %d calls %v", err, populations, calls)
	}
	if got, ok := c.First.Get("inserted"); !ok || got != m || got.File.Value != "" {
		t.Fatal("inserted member lost or traversed")
	}
}

func TestLocalFailureSuppressesLaterPopulation(t *testing.T) {
	var c struct {
		Files layout.FileSlot[defaultFile] `conduit:"file-slot" path:"files"`
		Later layout.Slot[child]           `conduit:"dir-slot" path:"later"`
		Last  defaultFile                  `conduit:"file" path:"last"`
	}
	if err := c.Files.Put("a", &defaultFile{Name: "failure", Fail: true}); err != nil {
		t.Fatal(err)
	}
	if err := c.Files.Put("b", &defaultFile{Name: "later member"}); err != nil {
		t.Fatal(err)
	}
	calls = nil
	populations := 0
	var hooks traversal.Hooks
	testSeedHooks(&hooks)
	hooks.OnCollection().Match[carrier.Collection]("population", func(v traversal.HandlerVisit[carrier.Collection]) error {
		populations++
		if v.Value != &c.Files {
			t.Fatal("later source populated")
		}
		return nil
	})
	err := testEngine(t).Run(&c, hooks)
	if !errors.Is(err, failure) || populations != 1 || !reflect.DeepEqual(calls, []string{"failure"}) {
		t.Fatalf("err %v populations %d calls %v", err, populations, calls)
	}
}

func TestSailRejectsPointerDeclarations(t *testing.T) {
	for _, target := range []any{
		&struct {
			Field *defaultFile `conduit:"file" path:"field"`
		}{Field: &defaultFile{}},
		&struct {
			Field *layout.Slot[child] `conduit:"dir-slot" path:"field"`
		}{Field: &layout.Slot[child]{}},
	} {
		if err := runSeed(target); err == nil || !strings.Contains(err.Error(), "must be a value, not a pointer") {
			t.Fatalf("pointer admission: %v", err)
		}
	}
}

func TestLinkSlotPointerMutationOnFailure(t *testing.T) {
	var s layout.LinkSlot[layout.Link]
	original := layout.NewLink("link")
	if err := s.Put("link", &original); err != nil {
		t.Fatal(err)
	}
	err := carrier.WalkMembers(&s, func(_ string, member any) error {
		member.(*layout.Link).SetTarget("target")
		return failure
	})
	if !errors.Is(err, failure) {
		t.Fatalf("error %v", err)
	}
	link, ok := s.Get("link")
	if !ok || link != &original {
		t.Fatal("missing link")
	}
	if target, ok := link.Target(); !ok || target != "target" {
		t.Fatalf("target %q, present %v", target, ok)
	}
}

func TestPopulationContrast(t *testing.T) {
	root := t.TempDir()
	var c chart
	if err := composition.Compose(root, &c); err != nil {
		t.Fatal(err)
	}
	old := &child{}
	if err := composition.Compose(filepath.Join(c.Dirs.Path(), "old"), old); err != nil {
		t.Fatal(err)
	}
	old.File.Name = "old"
	old.File.Value = "existing"
	if err := c.Dirs.Put("old", old); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(c.Dirs.Path(), "new"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(c.Dirs.Path(), "not-dir"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := runSeed(&c); err != nil {
		t.Fatal(err)
	}
	if c.Dirs.Len() != 1 {
		t.Fatal("cached traversal populated")
	}
	var hooks traversal.Hooks
	hooks.OnCollection().Match[diskChildPopulation]("population", func(v traversal.HandlerVisit[diskChildPopulation]) error {
		s := v.Value
		entries, err := os.ReadDir(s.Path())
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			if _, ok := s.Get(e.Name()); ok {
				continue
			}
			m := &child{}
			if err := composition.Compose(filepath.Join(s.Path(), e.Name()), m); err != nil {
				return err
			}
			m.File.Name = e.Name()
			if err := s.Put(e.Name(), m); err != nil {
				return err
			}
		}
		return nil
	})
	if err := testEngine(t).Run(&c, hooks); err != nil {
		t.Fatal(err)
	}
	n, ok := c.Dirs.Get("new")
	if !ok || n.File.Value != "" {
		t.Fatal("population pass unexpectedly defaulted new member")
	}
	if err := runSeed(&c); err != nil {
		t.Fatal(err)
	}
	n, ok = c.Dirs.Get("new")
	if !ok || n.File.Value != "default" || n.File.Path() != filepath.Join(c.Dirs.Path(), "new", "child.txt") {
		t.Fatalf("new member: %+v", n)
	}
	if got, _ := c.Dirs.Get("old"); got != old || got.File.Value != "existing" {
		t.Fatal("existing member changed")
	}
	if base, ok := n.File.ComposedBaseDir(); !ok || base.Path() != filepath.Join(c.Dirs.Path(), "new") {
		t.Fatal("missing new binding metadata")
	}
}

func TestInvalidAndPopulationError(t *testing.T) {
	for _, v := range []any{nil, 1, (*chart)(nil)} {
		if runSeed(v) == nil {
			t.Fatalf("accepted %v", v)
		}
	}
	var c chart
	if err := c.Dirs.Put("nil", nil); err == nil {
		t.Fatal("nil member accepted")
	}
	calls = nil
	var hooks traversal.Hooks
	testSeedHooks(&hooks)
	hooks.OnCollection().Match[carrier.Collection]("population", func(traversal.HandlerVisit[carrier.Collection]) error { return failure })
	err := testEngine(t).Run(&c, hooks)
	if !errors.Is(err, failure) || !reflect.DeepEqual(calls, []string{"", ""}) {
		t.Fatalf("failure %v calls %v", err, calls)
	}
	var invalid struct {
		Wrong string `conduit:"file" path:"x"`
	}
	if runSeed(&invalid) == nil {
		t.Fatal("invalid carrier accepted")
	}
}
