package traversal

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/sail"
)

type file struct {
	layout.File
	count int
}

func TestHandlerFallbackAndReplacement(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var hooks Hooks
	var calls []string
	hooks.OnHandler[layout.Defaulter]("primary", func(HandlerVisit[layout.Defaulter]) error { calls = append(calls, "primary"); return nil })
	hooks.OnHandlerFallback[layout.Pather]("fallback", func(HandlerVisit[layout.Pather]) error { calls = append(calls, "fallback"); return nil }, nil)
	if err := e.Run(&layout.File{}, hooks); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"fallback"}) {
		t.Fatalf("calls %v", calls)
	}
	hooks.OnHandler[layout.Pather]("replacement", func(HandlerVisit[layout.Pather]) error { calls = append(calls, "replacement"); return nil })
	if err := e.Run(&layout.File{}, hooks); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"fallback", "replacement"}) {
		t.Fatalf("calls %v", calls)
	}
	hooks.OnHandlerFallback[int]("invalid", func(HandlerVisit[int]) error { return nil }, nil)
	if err := e.Run(&layout.File{}, hooks); err == nil || !strings.Contains(err.Error(), "fallback configuration") {
		t.Fatalf("invalid fallback: %v", err)
	}
}

type bareCollection struct {
	member *file
	events *[]string
}

func (c *bareCollection) ConduitCachedMembers(visit func(string, any) error) error {
	*c.events = append(*c.events, "descent")
	return visit("member", c.member)
}

type bothCollection struct {
	carrier.DirSlotRole
	bareCollection
}

func (c *bothCollection) Default() error {
	*c.events = append(*c.events, "default")
	return nil
}

type markerSlot struct{}

func (*markerSlot) ConduitDirSlot() carrier.DirSlotRole { panic("role witness called") }

func TestIndependentRuntimeMembership(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"handler", "bare", "both", "declared-both", "marker"} {
		t.Run(kind, func(t *testing.T) {
			var events []string
			member := &file{}
			bare := bareCollection{member: member, events: &events}
			both := bothCollection{bareCollection: bare}
			marker := &markerSlot{}
			var root any
			switch kind {
			case "handler":
				root = member
			case "bare":
				root = &bare
			case "both":
				root = &both
			case "declared-both":
				root = &struct {
					Slot bothCollection `conduit:"dir-slot" path:"slot"`
				}{Slot: both}
			case "marker":
				root = marker
			}
			var hooks Hooks
			hooks.OnHandler[any]("handler", func(v HandlerVisit[any]) error {
				switch x := v.Value.(type) {
				case *file:
					events = append(events, "member")
				case *bothCollection:
					events = append(events, "handler")
					return x.Default()
				case *markerSlot:
					events = append(events, "marker")
				default:
					t.Fatalf("unexpected handler %T", x)
				}
				return nil
			})
			hooks.OnCollection[any]("collection", func(v HandlerVisit[any]) error {
				events = append(events, "collection")
				return nil
			})
			if err := e.Run(root, hooks); err != nil {
				t.Fatal(err)
			}
			want := map[string][]string{
				"handler": {"member"}, "bare": {"collection", "descent", "member"},
				"both":          {"handler", "default", "collection", "descent", "member"},
				"declared-both": {"handler", "default", "collection", "descent", "member"},
				"marker":        {"marker"},
			}[kind]
			if !reflect.DeepEqual(events, want) {
				t.Fatalf("events %v, want %v", events, want)
			}
		})
	}
}

func (f *file) Default() error { f.count++; return nil }

type broken struct {
	layout.File
	layout.Defaulter
}
type branch struct {
	File file `conduit:"file" path:"leaf"`
}
type junction struct {
	File file `conduit:"file" path:"inside"`
}

func (*junction) Mark() {}

type marker interface{ Mark() }

func TestReusableEngineAndTypedEncounters(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	nav := e.nav
	var root struct {
		Junction junction            `conduit:"junction" path:"j"`
		Plain    layout.File         `conduit:"file" path:"plain"`
		Children layout.Slot[branch] `conduit:"dir-slot" path:"children"`
	}
	child := &branch{}
	if err := root.Children.Put("x", child); err != nil {
		t.Fatal(err)
	}
	var handlers, junctions, collections int
	var hooks Hooks
	hooks.OnHandler[layout.Defaulter]("Default", func(v HandlerVisit[layout.Defaulter]) error {
		if v.Token == nil {
			t.Fatal("missing handler token")
		}
		handlers++
		return v.Value.Default()
	})
	hooks.OnJunction[marker]("Mark", func(v JunctionVisit[marker]) error {
		if v.Token.Path.Get() != "j" {
			t.Fatal("wrong junction")
		}
		junctions++
		v.Value.Mark()
		return nil
	})
	hooks.OnCollection[carrier.Collection]("population", func(v HandlerVisit[carrier.Collection]) error {
		if _, ok := v.Token.(*grammar.Slot); !ok {
			t.Fatalf("wrong token %T", v.Token)
		}
		collections++
		return nil
	})
	if err := e.Run(&root, hooks); err != nil {
		t.Fatal(err)
	}
	if handlers != 2 || junctions != 1 || collections != 1 || child.File.count != 1 {
		t.Fatalf("handlers %d junctions %d collections %d child %d", handlers, junctions, collections, child.File.count)
	}
	if err := e.Run(nil, hooks); err == nil {
		t.Fatal("nil root accepted")
	}
	var second struct {
		File file `conduit:"file" path:"other"`
	}
	if err := e.Run(&second, hooks); err != nil {
		t.Fatal(err)
	}
	if second.File.count != 1 || e.nav != nav {
		t.Fatal("engine did not reuse navigator or retained run state")
	}
}

func TestPanicAndErrorFailFast(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var root struct {
		First  file   `conduit:"file" path:"first"`
		Broken broken `conduit:"file" path:"broken"`
		Later  file   `conduit:"file" path:"later"`
	}
	var hooks Hooks
	hooks.OnHandler[layout.Defaulter]("Default", func(v HandlerVisit[layout.Defaulter]) error { return v.Value.Default() })
	err = e.Run(&root, hooks)
	if err == nil || !strings.Contains(err.Error(), "invoke Default") || !strings.Contains(err.Error(), "broken") || root.First.count != 1 || root.Later.count != 0 {
		t.Fatalf("panic: %v, counts %d %d", err, root.First.count, root.Later.count)
	}
	var good struct {
		File file `conduit:"file" path:"good"`
	}
	if err := e.Run(&good, hooks); err != nil || good.File.count != 1 {
		t.Fatalf("reuse after panic: %v, count %d", err, good.File.count)
	}
	hooks.OnHandler[layout.Defaulter]("callback", func(HandlerVisit[layout.Defaulter]) error { panic("callback panic") })
	err = e.Run(&root, hooks)
	if err == nil || !strings.Contains(err.Error(), "callback panic") {
		t.Fatalf("callback panic: %v", err)
	}
	want := errors.New("ordinary")
	hooks.OnHandler[layout.Defaulter]("Default", func(HandlerVisit[layout.Defaulter]) error { return want })
	err = e.Run(&root, hooks)
	if !errors.Is(err, want) {
		t.Fatalf("identity: %v", err)
	}
}

func TestConfigurationRequiresInterface(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var handler, collection, junctionHooks Hooks
	handler.OnHandler[*file]("x", func(HandlerVisit[*file]) error { t.Fatal("called"); return nil })
	collection.OnCollection[*file]("x", func(HandlerVisit[*file]) error { t.Fatal("called"); return nil })
	junctionHooks.OnJunction[*junction]("x", func(JunctionVisit[*junction]) error { t.Fatal("called"); return nil })
	for name, hooks := range map[string]Hooks{
		"handler": handler, "collection": collection, "junction": junctionHooks,
	} {
		t.Run(name, func(t *testing.T) {
			err := e.Run(&struct{}{}, hooks)
			if err == nil || !strings.Contains(err.Error(), name+" configuration") || !strings.Contains(err.Error(), "must be an interface") {
				t.Fatalf("configuration: %v", err)
			}
		})
	}
}

func TestDirectCarrierAndCollectionEvidence(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var slot layout.FileSlot[file]
	if err := slot.Put("value", &file{}); err != nil {
		t.Fatal(err)
	}
	var delivered, collections int
	var hooks Hooks
	hooks.OnHandler[layout.Defaulter]("Default", func(v HandlerVisit[layout.Defaulter]) error {
		if v.Token != nil || v.Encounter != (sail.Encounter{}) {
			t.Fatal("fabricated member evidence")
		}
		delivered++
		return v.Value.Default()
	})
	hooks.OnCollection[carrier.Collection]("collection", func(v HandlerVisit[carrier.Collection]) error {
		if v.Token != nil || v.Encounter != (sail.Encounter{}) || v.Value != &slot {
			t.Fatal("incorrect direct collection evidence")
		}
		collections++
		return nil
	})
	if err := e.Run(&slot, hooks); err != nil {
		t.Fatal(err)
	}
	v, _ := slot.Get("value")
	if delivered != 1 || collections != 1 || v.count != 1 {
		t.Fatalf("delivery %d collections %d count %d", delivered, collections, v.count)
	}
	var pointerSlot layout.FileSlot[file]
	p := &file{}
	if err := pointerSlot.Put("pointer", p); err != nil {
		t.Fatal(err)
	}
	var handlerOnly Hooks
	handlerOnly.OnHandler[layout.Defaulter]("Default", func(v HandlerVisit[layout.Defaulter]) error { return v.Value.Default() })
	if err := e.Run(&pointerSlot, handlerOnly); err != nil {
		t.Fatal(err)
	}
	got, _ := pointerSlot.Get("pointer")
	if got != p || p.count != 1 {
		t.Fatal("pointer member lost identity or update")
	}
}
