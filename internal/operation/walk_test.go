package operation

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/layout"
)

type walkFile struct {
	layout.File
	count int
}

func (f *walkFile) Default() error { f.count++; return nil }

type walkDefaulter interface{ Default() error }
type walkMarker interface{ Mark() }

type walkBroken struct {
	layout.File
	walkDefaulter
}

type bareWalkCollection struct {
	carrier.MemberStore[walkFile]
	path string
}

func (c *bareWalkCollection) Path() string { return c.path }

func initBareWalkCollection(c *bareWalkCollection, path string, member *walkFile) {
	c.path = path
	carrier.StoreMutate(&c.MemberStore, func(items *map[string]*walkFile) {
		*items = map[string]*walkFile{"member": member}
	})
}

type bothWalkCollection struct {
	carrier.DirSlotRole
	bareWalkCollection
}

type markerWalkSlot struct {
	carrier.DirSlotRole
}

func TestEncounterAlternatives(t *testing.T) {
	w, err := newWalk(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	nodes := w.EncounterNode()
	nodes.Apply[walkMarker]("first", func(walkMarker) error { calls = append(calls, "first"); return nil })
	nodes.Apply[walkDefaulter]("middle", func(walkDefaulter) error { calls = append(calls, "middle"); return nil })
	w.EncounterNode().Apply[layout.Pather]("last", func(layout.Pather) error { calls = append(calls, "last"); return nil })
	if w.EncounterNode() != nodes {
		t.Fatal("encounter group replaced")
	}
	if err := w.ExecuteRaw(&layout.File{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"last"}) {
		t.Fatalf("calls %v", calls)
	}
	if err := w.ExecuteRaw(&walkFile{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"last", "middle"}) {
		t.Fatalf("calls %v", calls)
	}
	nodes.Apply[int]("invalid", func(int) error { return nil })
	if err := w.ExecuteRaw(&walkFile{}); err == nil || !strings.Contains(err.Error(), "node configuration") || len(calls) != 2 {
		t.Fatalf("invalid route: %v; calls %v", err, calls)
	}
}

func TestEncounterNodeHandlerCollectionSeparation(t *testing.T) {
	for _, kind := range []string{"handler", "bare", "both", "declared-both", "marker"} {
		t.Run(kind, func(t *testing.T) {
			var events []string
			member := &walkFile{}
			var root any
			switch kind {
			case "handler":
				root = member
			case "bare":
				bare := &bareWalkCollection{}
				initBareWalkCollection(bare, "bare", member)
				root = bare
			case "both":
				both := &bothWalkCollection{}
				initBareWalkCollection(&both.bareWalkCollection, "both", member)
				root = both
			case "declared-both":
				declared := &struct {
					Slot bothWalkCollection `conduit:"dir-slot" path:"slot"`
				}{}
				initBareWalkCollection(&declared.Slot.bareWalkCollection, "slot", member)
				root = declared
			case "marker":
				root = &markerWalkSlot{}
			}

			w, err := newWalk(layout.OpSeed, "seed", layout.Context{})
			if err != nil {
				t.Fatal(err)
			}
			w.EncounterNode().Apply[any]("node", func(n any) error {
				switch n.(type) {
				case *walkFile:
					events = append(events, "node:file")
				case *bothWalkCollection:
					events = append(events, "node:both")
				case *markerWalkSlot:
					events = append(events, "node:marker")
				default:
					t.Fatalf("unexpected EncounterNode subject %T", n)
				}
				return nil
			})
			w.EncounterHandler().Apply[any]("handler", func(n any) error {
				switch n.(type) {
				case *walkFile:
					events = append(events, "handler:file")
				case *markerWalkSlot:
					events = append(events, "handler:marker")
				default:
					t.Fatalf("unexpected EncounterHandler subject %T", n)
				}
				return nil
			})
			w.EncounterCollection().Apply[any]("collection", func(c any) error {
				switch c.(type) {
				case *bareWalkCollection:
					events = append(events, "collection:bare")
				case *bothWalkCollection:
					events = append(events, "collection:both")
				default:
					t.Fatalf("unexpected EncounterCollection subject %T", c)
				}
				return nil
			})

			if err := w.ExecuteRaw(root); err != nil {
				t.Fatal(err)
			}
			want := map[string][]string{
				"handler":       {"node:file", "handler:file"},
				"bare":          {"collection:bare", "node:file", "handler:file"},
				"both":          {"node:both", "collection:both", "node:file", "handler:file"},
				"declared-both": {"node:both", "collection:both", "node:file", "handler:file"},
				"marker":        {"node:marker", "handler:marker"},
			}[kind]
			if !reflect.DeepEqual(events, want) {
				t.Fatalf("events %v, want %v", events, want)
			}
		})
	}
}

func TestRecordApplyIfAndGuardOutcomesAndPanics(t *testing.T) {
	wantErr := errors.New("boom")

	t.Run("Record", func(t *testing.T) {
		for _, mode := range []string{"complete", "incomplete", "error", "panic"} {
			report := &layout.Report{}
			ctx := layout.DefaultContext
			ctx.Reporter = report
			w, err := newWalk(layout.OpSave, "save", ctx)
			if err != nil {
				t.Fatal(err)
			}
			subject := &walkFile{File: layout.NewFile("f")}
			w.EncounterHandler().Record[walkDefaulter]("Save", func(walkDefaulter) (layout.ResultCode, error) {
				switch mode {
				case "complete":
					return layout.EffectApplied, nil
				case "incomplete":
					return layout.EffectPreservedConflict, nil
				case "error":
					return layout.EffectApplied, wantErr
				default:
					panic("record panic")
				}
			})
			comp, err := w.Execute(subject)
			entries := report.Entries()
			if len(entries) != 1 || entries[0].Path != "f" {
				t.Fatalf("%s: entries %+v", mode, entries)
			}
			switch mode {
			case "complete":
				if comp != layout.CompletionComplete || err != nil || entries[0].Result != layout.EffectApplied {
					t.Fatalf("complete: %v %v %+v", comp, err, entries)
				}
			case "incomplete":
				if comp != layout.CompletionIncomplete || err != nil || entries[0].Result != layout.EffectPreservedConflict {
					t.Fatalf("incomplete: %v %v %+v", comp, err, entries)
				}
			case "error":
				if comp != layout.CompletionIncomplete || !errors.Is(err, wantErr) || entries[0].Result != layout.EffectFailed {
					t.Fatalf("error: %v %v %+v", comp, err, entries)
				}
			case "panic":
				if comp != layout.CompletionIncomplete || err == nil || !strings.Contains(err.Error(), "record panic") || entries[0].Result != layout.EffectFailed {
					t.Fatalf("panic: %v %v %+v", comp, err, entries)
				}
			}
		}
	})

	t.Run("ApplyIf", func(t *testing.T) {
		for _, mode := range []string{"skipped", "applied", "error", "panic"} {
			report := &layout.Report{}
			w, err := newWalk(layout.OpSeed, "seed", layout.Context{Reporter: report})
			if err != nil {
				t.Fatal(err)
			}
			subject := &walkFile{File: layout.NewFile("f")}
			w.EncounterHandler().ApplyIf[walkDefaulter]("default", func(walkDefaulter) (bool, error) {
				switch mode {
				case "skipped":
					return false, nil
				case "applied":
					return true, nil
				case "error":
					return false, wantErr
				default:
					panic("apply-if panic")
				}
			})
			comp, err := w.Execute(subject)
			entries := report.Entries()
			switch mode {
			case "skipped":
				if comp != layout.CompletionComplete || err != nil || len(entries) != 0 {
					t.Fatalf("skipped: %v %v %+v", comp, err, entries)
				}
			case "applied":
				if comp != layout.CompletionComplete || err != nil || len(entries) != 1 || entries[0].Result != layout.EffectApplied {
					t.Fatalf("applied: %v %v %+v", comp, err, entries)
				}
			case "error":
				if comp != layout.CompletionIncomplete || !errors.Is(err, wantErr) || len(entries) != 1 || entries[0].Result != layout.EffectFailed {
					t.Fatalf("error: %v %v %+v", comp, err, entries)
				}
			case "panic":
				if comp != layout.CompletionIncomplete || err == nil || !strings.Contains(err.Error(), "apply-if panic") || len(entries) != 1 || entries[0].Result != layout.EffectFailed {
					t.Fatalf("panic: %v %v %+v", comp, err, entries)
				}
			}
		}
	})

	t.Run("Guard", func(t *testing.T) {
		for _, mode := range []string{"ok", "error", "panic"} {
			var onErrCalled bool
			var gotErr error
			w, err := newWalk(layout.OpSeed, "seed", layout.Context{})
			if err != nil {
				t.Fatal(err)
			}
			subject := &walkFile{File: layout.NewFile("f")}
			w.EncounterHandler().Guard[walkDefaulter]("check", func(walkDefaulter) error {
				switch mode {
				case "error":
					return wantErr
				case "panic":
					panic("guard panic")
				default:
					return nil
				}
			}, func(_ walkDefaulter, err error) {
				onErrCalled = true
				gotErr = err
			})
			comp, err := w.Execute(subject)
			switch mode {
			case "ok":
				if comp != layout.CompletionComplete || err != nil || onErrCalled {
					t.Fatalf("ok: %v %v called=%v", comp, err, onErrCalled)
				}
			case "error":
				if comp != layout.CompletionIncomplete || !errors.Is(err, wantErr) || !onErrCalled || !errors.Is(gotErr, wantErr) {
					t.Fatalf("error: %v %v called=%v got=%v", comp, err, onErrCalled, gotErr)
				}
			case "panic":
				if comp != layout.CompletionIncomplete || err == nil || !onErrCalled || gotErr == nil || !strings.Contains(gotErr.Error(), "guard panic") {
					t.Fatalf("panic: %v %v called=%v got=%v", comp, err, onErrCalled, gotErr)
				}
			}
		}
	})
}

func TestEncounterMemberSelectionAndFailure(t *testing.T) {
	root := &bareWalkCollection{}
	initBareWalkCollection(root, "slot", &walkFile{})

	// Filtered out -> member not visited
	visited := 0
	w, err := newWalk(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	w.EncounterHandler().Apply[walkDefaulter]("member", func(walkDefaulter) error { visited++; return nil })
	w.EncounterMember[carrier.Collection]("select", func(c carrier.Collection, name string) (bool, error) {
		if c != root || name != "member" {
			t.Fatalf("wrong selection subject %v %q", c, name)
		}
		return false, nil
	})
	if err := w.ExecuteRaw(root); err != nil || visited != 0 {
		t.Fatalf("filtered: %v visited=%d", err, visited)
	}

	// Non-matching collection descends by default
	w, err = newWalk(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	w.EncounterHandler().Apply[walkDefaulter]("member", func(walkDefaulter) error { visited++; return nil })
	w.EncounterMember[walkMarker]("unmatched", func(walkMarker, string) (bool, error) {
		t.Fatal("unmatched selector invoked")
		return false, nil
	})
	if err := w.ExecuteRaw(root); err != nil || visited != 1 {
		t.Fatalf("nonmatch: %v visited=%d", err, visited)
	}

	// Error and panic record member path entry
	sentinel := errors.New("selector error")
	for _, panicCase := range []bool{false, true} {
		report := &layout.Report{}
		w, err := newWalk(layout.OpSeed, "seed", layout.Context{Reporter: report})
		if err != nil {
			t.Fatal(err)
		}
		w.EncounterMember[carrier.Collection]("select", func(carrier.Collection, string) (bool, error) {
			if panicCase {
				panic("selector panic")
			}
			return false, sentinel
		})
		comp, err := w.Execute(root)
		entries := report.Entries()
		if comp != layout.CompletionIncomplete || err == nil || len(entries) != 1 || entries[0].Path != filepath.Join("slot", "member") || entries[0].Result != layout.EffectFailed {
			t.Fatalf("panic=%v comp=%v err=%v entries=%+v", panicCase, comp, err, entries)
		}
		if panicCase && !strings.Contains(err.Error(), "selector panic") {
			t.Fatalf("panic err %v", err)
		}
		if !panicCase && !errors.Is(err, sentinel) {
			t.Fatalf("error %v", err)
		}
	}
}

func TestWalkFailFastNilInterfaceAndCollectionErrors(t *testing.T) {
	var root struct {
		First  walkFile   `conduit:"file" path:"first"`
		Broken walkBroken `conduit:"file" path:"broken"`
		Later  walkFile   `conduit:"file" path:"later"`
	}
	w, err := newWalk(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	w.EncounterNode().Apply[walkDefaulter]("Default", func(d walkDefaulter) error { return d.Default() })
	err = w.ExecuteRaw(&root)
	if err == nil || !strings.Contains(err.Error(), "invoke Default") || !strings.Contains(err.Error(), "broken") || root.First.count != 1 || root.Later.count != 0 {
		t.Fatalf("broken: %v counts=%d,%d", err, root.First.count, root.Later.count)
	}

	// Collection errors propagate cleanly without "populate source" wrapping
	sentinel := errors.New("collection failed")
	bare := &bareWalkCollection{}
	initBareWalkCollection(bare, "bare", &walkFile{})
	w, err = newWalk(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	w.EncounterCollection().Apply[carrier.Collection]("prepare", func(carrier.Collection) error { return sentinel })
	err = w.ExecuteRaw(bare)
	if !errors.Is(err, sentinel) || strings.Contains(err.Error(), "populate source") {
		t.Fatalf("collection err %v", err)
	}
}

func TestWalkConfigurationRequiresInterfaceAndReusesNavigator(t *testing.T) {
	w1, err := newWalk(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	w2, err := newWalk(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	if w1.exec.nav != w2.exec.nav {
		t.Fatal("walks did not share compiled grammar.Navigator")
	}

	cases := map[string]func(*walk){
		"node": func(w *walk) { w.EncounterNode().Apply[*walkFile]("x", func(*walkFile) error { return nil }) },
		"handler": func(w *walk) {
			w.EncounterHandler().Record[*walkFile]("x", func(*walkFile) (layout.ResultCode, error) { return 0, nil })
		},
		"collection": func(w *walk) { w.EncounterCollection().Apply[*walkFile]("x", func(*walkFile) error { return nil }) },
		"member": func(w *walk) {
			w.EncounterMember[*walkFile]("x", func(*walkFile, string) (bool, error) { return false, nil })
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			w, err := newWalk(layout.OpSeed, "seed", layout.Context{})
			if err != nil {
				t.Fatal(err)
			}
			setup(w)
			err = w.ExecuteRaw(&struct{}{})
			if err == nil || !strings.Contains(err.Error(), name+" configuration") || !strings.Contains(err.Error(), "must be an interface") {
				t.Fatalf("configuration %s: %v", name, err)
			}
		})
	}
}
