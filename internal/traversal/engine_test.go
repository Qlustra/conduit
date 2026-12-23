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

type testDefaulter interface{ Default() error }

func TestHandlerAlternatives(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var hooks Hooks
	var calls []string
	lane := hooks.OnAny()
	lane.Match[marker]("first", func(HandlerVisit[marker]) error { calls = append(calls, "first"); return nil })
	lane.Match[testDefaulter]("middle", func(HandlerVisit[testDefaulter]) error { calls = append(calls, "middle"); return nil })
	hooks.OnAny().Match[layout.Pather]("last", func(HandlerVisit[layout.Pather]) error { calls = append(calls, "last"); return nil })
	if hooks.OnAny() != lane {
		t.Fatal("lane replaced")
	}
	if err := e.Run(&layout.File{}, hooks); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"last"}) {
		t.Fatalf("calls %v", calls)
	}
	if err := e.Run(&file{}, hooks); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"last", "middle"}) {
		t.Fatalf("calls %v", calls)
	}
	lane.Match[int]("invalid", func(HandlerVisit[int]) error { return nil })
	if err := e.Run(&file{}, hooks); err == nil || !strings.Contains(err.Error(), "any configuration") || len(calls) != 2 {
		t.Fatalf("invalid matcher: %v; calls %v", err, calls)
	}
}

func TestHandlerSelectedOutcomeAndFailure(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	want := errors.New("failure")
	for _, mode := range []string{"success", "error", "panic"} {
		t.Run(mode, func(t *testing.T) {
			var hooks Hooks
			var events []string
			var observed error
			subject := &file{}
			h := hooks.OnAny()
			h.Match[marker]("unmatched", func(HandlerVisit[marker]) error { t.Fatal("unmatched callback"); return nil }).Outcome(func(marker, error) { t.Fatal("unmatched outcome") })
			h.Match[testDefaulter]("selected", func(v HandlerVisit[testDefaulter]) error {
				events = append(events, "callback")
				if v.Value != subject {
					t.Fatal("wrong subject")
				}
				switch mode {
				case "error":
					return want
				case "panic":
					panic("selected panic")
				}
				return nil
			}).Outcome(func(v testDefaulter, err error) {
				if v != subject {
					t.Fatal("wrong outcome subject")
				}
				events = append(events, "outcome")
				observed = err
			})
			h.Match[layout.Pather]("overlap", func(HandlerVisit[layout.Pather]) error { t.Fatal("fell through"); return nil }).Outcome(func(layout.Pather, error) { t.Fatal("unselected outcome") })
			err := e.Run(subject, hooks)
			if !reflect.DeepEqual(events, []string{"callback", "outcome"}) {
				t.Fatalf("events %v", events)
			}
			switch mode {
			case "success":
				if err != nil || observed != nil {
					t.Fatalf("errors %v / %v", err, observed)
				}
			case "error":
				if !errors.Is(err, want) || !errors.Is(observed, want) {
					t.Fatalf("errors %v / %v", err, observed)
				}
			case "panic":
				if err == nil || observed == nil || !strings.Contains(observed.Error(), "selected panic") {
					t.Fatalf("errors %v / %v", err, observed)
				}
			}
		})
	}
}

func TestMatchResultOutcomeAndPanic(t *testing.T) {
	wantErr := errors.New("result failure")
	for _, mode := range []string{"success", "error", "panic"} {
		t.Run(mode, func(t *testing.T) {
			var hooks Hooks
			var events []string
			var gotRes string
			var gotErr error
			subject := &file{}
			lane := hooks.OnLeaf()
			lane.Match[marker]("unmatched", func(HandlerVisit[marker]) error { t.Fatal("unmatched callback"); return nil })
			lane.MatchResult[testDefaulter, string]("selected", func(v HandlerVisit[testDefaulter]) (string, error) {
				events = append(events, "callback")
				if v.Value != subject {
					t.Fatal("wrong subject")
				}
				switch mode {
				case "error":
					return "partial", wantErr
				case "panic":
					panic("result panic")
				}
				return "applied", nil
			}).Outcome(func(v testDefaulter, res string, err error) {
				if v != subject {
					t.Fatal("wrong outcome subject")
				}
				events = append(events, "outcome")
				gotRes = res
				gotErr = err
			})
			lane.MatchResult[layout.Pather, string]("overlap", func(HandlerVisit[layout.Pather]) (string, error) {
				t.Fatal("fell through")
				return "", nil
			}).Outcome(func(layout.Pather, string, error) { t.Fatal("unselected outcome") })

			err := Run(subject, hooks)
			if !reflect.DeepEqual(events, []string{"callback", "outcome"}) {
				t.Fatalf("events %v", events)
			}
			switch mode {
			case "success":
				if err != nil || gotErr != nil || gotRes != "applied" {
					t.Fatalf("got res=%q err=%v / %v", gotRes, err, gotErr)
				}
			case "error":
				if !errors.Is(err, wantErr) || !errors.Is(gotErr, wantErr) || gotRes != "partial" {
					t.Fatalf("got res=%q err=%v / %v", gotRes, err, gotErr)
				}
			case "panic":
				if err == nil || gotErr == nil || !strings.Contains(gotErr.Error(), "result panic") || gotRes != "" {
					t.Fatalf("got res=%q err=%v / %v", gotRes, err, gotErr)
				}
			}
		})
	}
}

func TestNoHandlerMatchStillDescendsCollection(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var events []string
	root := &bothCollection{}
	initBareCollection(&root.bareCollection, &file{}, &events)
	var hooks Hooks
	hooks.OnAny().Match[marker]("unmatched", func(HandlerVisit[marker]) error { t.Fatal("unexpected match"); return nil })
	hooks.OnCollection().Match[carrier.Collection]("prepare", func(HandlerVisit[carrier.Collection]) error { events = append(events, "prepare"); return nil })
	if err := e.Run(root, hooks); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(events, []string{"prepare"}) {
		t.Fatalf("events %v", events)
	}
}

type bareCollection struct {
	carrier.MemberStore[file]
	events *[]string
}

func initBareCollection(c *bareCollection, member *file, events *[]string) {
	c.events = events
	carrier.StoreMutate(&c.MemberStore, func(items *map[string]*file) {
		*items = map[string]*file{"member": member}
	})
}

type bothCollection struct {
	carrier.DirSlotRole
	bareCollection
}

func (c *bothCollection) Default() error {
	*c.events = append(*c.events, "default")
	return nil
}

type markerSlot struct {
	carrier.DirSlotRole
}

func TestThreeLaneDispatch(t *testing.T) {
	for _, kind := range []string{"leaf", "bare", "both", "declared-both", "marker"} {
		t.Run(kind, func(t *testing.T) {
			var events []string
			member := &file{}
			var root any
			switch kind {
			case "leaf":
				root = member
			case "bare":
				bare := &bareCollection{}
				initBareCollection(bare, member, &events)
				root = bare
			case "both":
				both := &bothCollection{}
				initBareCollection(&both.bareCollection, member, &events)
				root = both
			case "declared-both":
				declared := &struct {
					Slot bothCollection `conduit:"dir-slot" path:"slot"`
				}{}
				initBareCollection(&declared.Slot.bareCollection, member, &events)
				root = declared
			case "marker":
				root = &markerSlot{}
			}

			var hooks Hooks
			hooks.OnAny().Match[any]("any", func(v HandlerVisit[any]) error {
				switch v.Value.(type) {
				case *file:
					events = append(events, "any:file")
				case *bothCollection:
					events = append(events, "any:both")
				case *markerSlot:
					events = append(events, "any:marker")
				default:
					t.Fatalf("unexpected OnAny subject %T", v.Value)
				}
				return nil
			})
			hooks.OnLeaf().Match[any]("leaf", func(v HandlerVisit[any]) error {
				switch v.Value.(type) {
				case *file:
					events = append(events, "leaf:file")
				case *markerSlot:
					events = append(events, "leaf:marker")
				default:
					t.Fatalf("unexpected OnLeaf subject %T", v.Value)
				}
				return nil
			})
			hooks.OnCollection().Match[any]("collection", func(v HandlerVisit[any]) error {
				switch v.Value.(type) {
				case *bareCollection:
					events = append(events, "collection:bare")
				case *bothCollection:
					events = append(events, "collection:both")
				default:
					t.Fatalf("unexpected OnCollection subject %T", v.Value)
				}
				return nil
			})

			if err := Run(root, hooks); err != nil {
				t.Fatal(err)
			}
			want := map[string][]string{
				"leaf":          {"any:file", "leaf:file"},
				"bare":          {"collection:bare", "any:file", "leaf:file"},
				"both":          {"any:both", "collection:both", "any:file", "leaf:file"},
				"declared-both": {"any:both", "collection:both", "any:file", "leaf:file"},
				"marker":        {"any:marker", "leaf:marker"},
			}[kind]
			if !reflect.DeepEqual(events, want) {
				t.Fatalf("events %v, want %v", events, want)
			}
		})
	}
}

func TestIndependentRuntimeMembership(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"handler", "bare", "both", "declared-both", "marker"} {
		t.Run(kind, func(t *testing.T) {
			var events []string
			member := &file{}
			var root any
			switch kind {
			case "handler":
				root = member
			case "bare":
				bare := &bareCollection{}
				initBareCollection(bare, member, &events)
				root = bare
			case "both":
				both := &bothCollection{}
				initBareCollection(&both.bareCollection, member, &events)
				root = both
			case "declared-both":
				declared := &struct {
					Slot bothCollection `conduit:"dir-slot" path:"slot"`
				}{}
				initBareCollection(&declared.Slot.bareCollection, member, &events)
				root = declared
			case "marker":
				root = &markerSlot{}
			}
			var hooks Hooks
			hooks.OnAny().Match[any]("handler", func(v HandlerVisit[any]) error {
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
			hooks.OnCollection().Match[any]("collection", func(v HandlerVisit[any]) error {
				events = append(events, "collection")
				return nil
			})
			if err := e.Run(root, hooks); err != nil {
				t.Fatal(err)
			}
			want := map[string][]string{
				"handler":       {"member"},
				"bare":          {"collection", "member"},
				"both":          {"handler", "default", "collection", "member"},
				"declared-both": {"handler", "default", "collection", "member"},
				"marker":        {"marker"},
			}[kind]
			if !reflect.DeepEqual(events, want) {
				t.Fatalf("events %v, want %v", events, want)
			}
		})
	}
}

func TestCollectionErrorPropagatesCleanly(t *testing.T) {
	sentinel := errors.New("collection failed")
	var hooks Hooks
	hooks.OnCollection().Match[carrier.Collection]("prepare", func(HandlerVisit[carrier.Collection]) error {
		return sentinel
	})

	var events []string
	bare := &bareCollection{}
	initBareCollection(bare, &file{}, &events)
	err := Run(bare, hooks)
	if !errors.Is(err, sentinel) {
		t.Fatalf("direct collection error %v, want %v", err, sentinel)
	}
	if strings.Contains(err.Error(), "populate source") {
		t.Fatalf("unexpected populate source wrapper: %v", err)
	}

	declared := &struct {
		Slot bothCollection `conduit:"dir-slot" path:"slot"`
	}{}
	initBareCollection(&declared.Slot.bareCollection, &file{}, &events)
	err = Run(declared, hooks)
	if !errors.Is(err, sentinel) || !strings.Contains(err.Error(), `field path "slot"`) {
		t.Fatalf("declared collection error %v", err)
	}
	if strings.Contains(err.Error(), "populate source") {
		t.Fatalf("unexpected populate source wrapper: %v", err)
	}
}

func TestPackageRunReusesSharedNavigator(t *testing.T) {
	e1, err := New()
	if err != nil {
		t.Fatal(err)
	}
	e2, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if e1.nav != e2.nav {
		t.Fatal("New did not reuse shared grammar.Navigator")
	}
	var root struct {
		File file `conduit:"file" path:"leaf"`
	}
	var hooks Hooks
	hooks.OnLeaf().Match[testDefaulter]("Default", func(v HandlerVisit[testDefaulter]) error {
		return v.Value.Default()
	})
	if err := Run(&root, hooks); err != nil {
		t.Fatal(err)
	}
	if root.File.count != 1 {
		t.Fatalf("count %d, want 1", root.File.count)
	}
}

func (f *file) Default() error { f.count++; return nil }

type broken struct {
	layout.File
	testDefaulter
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
	hooks.OnAny().Match[testDefaulter]("Default", func(v HandlerVisit[testDefaulter]) error {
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
	hooks.OnCollection().Match[carrier.Collection]("population", func(v HandlerVisit[carrier.Collection]) error {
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
	hooks.OnAny().Match[testDefaulter]("Default", func(v HandlerVisit[testDefaulter]) error { return v.Value.Default() })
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
	hooks = Hooks{}
	hooks.OnAny().Match[testDefaulter]("callback", func(HandlerVisit[testDefaulter]) error { panic("callback panic") })
	err = e.Run(&root, hooks)
	if err == nil || !strings.Contains(err.Error(), "callback panic") {
		t.Fatalf("callback panic: %v", err)
	}
	want := errors.New("ordinary")
	hooks = Hooks{}
	hooks.OnAny().Match[testDefaulter]("Default", func(HandlerVisit[testDefaulter]) error { return want })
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
	var anyHooks, leafHooks, collectionHooks, junctionHooks, memberHooks Hooks
	anyHooks.OnAny().Match[*file]("x", func(HandlerVisit[*file]) error { t.Fatal("called"); return nil })
	leafHooks.OnLeaf().MatchResult[*file, int]("x", func(HandlerVisit[*file]) (int, error) { t.Fatal("called"); return 0, nil })
	collectionHooks.OnCollection().Match[*file]("x", func(HandlerVisit[*file]) error { t.Fatal("called"); return nil })
	junctionHooks.OnJunction[*junction]("x", func(JunctionVisit[*junction]) error { t.Fatal("called"); return nil })
	memberHooks.OnMember[*file]("x", func(*file, string) (bool, error) { t.Fatal("called"); return false, nil })
	for name, hooks := range map[string]Hooks{
		"any":        anyHooks,
		"leaf":       leafHooks,
		"collection": collectionHooks,
		"junction":   junctionHooks,
		"member":     memberHooks,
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
	hooks.OnAny().Match[testDefaulter]("Default", func(v HandlerVisit[testDefaulter]) error {
		if v.Token != nil || v.Encounter != (sail.Encounter{}) {
			t.Fatal("fabricated member evidence")
		}
		delivered++
		return v.Value.Default()
	})
	hooks.OnCollection().Match[carrier.Collection]("collection", func(v HandlerVisit[carrier.Collection]) error {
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
	handlerOnly.OnAny().Match[testDefaulter]("Default", func(v HandlerVisit[testDefaulter]) error { return v.Value.Default() })
	if err := e.Run(&pointerSlot, handlerOnly); err != nil {
		t.Fatal(err)
	}
	got, _ := pointerSlot.Get("pointer")
	if got != p || p.count != 1 {
		t.Fatal("pointer member lost identity or update")
	}
}
