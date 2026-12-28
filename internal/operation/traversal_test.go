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

type traversalFile struct {
	layout.File
	count int
}

func (f *traversalFile) Default() error { f.count++; return nil }

type traversalDefaulter interface{ Default() error }
type traversalMarker interface{ Mark() }

type traversalBroken struct {
	layout.File
	traversalDefaulter
}

type bareTraversalCollection struct {
	carrier.MemberStore[traversalFile]
	path string
}

func (c *bareTraversalCollection) Path() string { return c.path }

func initBareTraversalCollection(c *bareTraversalCollection, path string, member *traversalFile) {
	c.path = path
	carrier.StoreMutate(&c.MemberStore, func(items *map[string]*traversalFile) {
		*items = map[string]*traversalFile{"member": member}
	})
}

type bothTraversalCollection struct {
	carrier.DirSlotRole
	bareTraversalCollection
}

type markerTraversalSlot struct {
	carrier.DirSlotRole
}

func TestEncounterAlternatives(t *testing.T) {
	tr, err := newTraversal(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	var p pass
	nodes := p.EncounterNode()
	nodes.Apply[traversalMarker]("first", func(traversalMarker) error { calls = append(calls, "first"); return nil })
	nodes.Apply[traversalDefaulter]("middle", func(traversalDefaulter) error { calls = append(calls, "middle"); return nil })
	p.EncounterNode().Apply[layout.Pather]("last", func(layout.Pather) error { calls = append(calls, "last"); return nil })
	if p.EncounterNode() != nodes {
		t.Fatal("encounter group replaced")
	}
	if err := tr.RunRaw(&layout.File{}, p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"last"}) {
		t.Fatalf("calls %v", calls)
	}
	if err := tr.RunRaw(&traversalFile{}, p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(calls, []string{"last", "middle"}) {
		t.Fatalf("calls %v", calls)
	}
	nodes.Apply[int]("invalid", func(int) error { return nil })
	if err := tr.RunRaw(&traversalFile{}, p); err == nil || !strings.Contains(err.Error(), "node configuration") || len(calls) != 2 {
		t.Fatalf("invalid route: %v; calls %v", err, calls)
	}
}

func TestEncounterNodeHandlerCollectionSeparation(t *testing.T) {
	for _, kind := range []string{"handler", "bare", "both", "declared-both", "marker"} {
		t.Run(kind, func(t *testing.T) {
			var events []string
			member := &traversalFile{}
			var root any
			switch kind {
			case "handler":
				root = member
			case "bare":
				bare := &bareTraversalCollection{}
				initBareTraversalCollection(bare, "bare", member)
				root = bare
			case "both":
				both := &bothTraversalCollection{}
				initBareTraversalCollection(&both.bareTraversalCollection, "both", member)
				root = both
			case "declared-both":
				declared := &struct {
					Slot bothTraversalCollection `conduit:"dir-slot" path:"slot"`
				}{}
				initBareTraversalCollection(&declared.Slot.bareTraversalCollection, "slot", member)
				root = declared
			case "marker":
				root = &markerTraversalSlot{}
			}

			tr, err := newTraversal(layout.OpSeed, "seed", layout.Context{})
			if err != nil {
				t.Fatal(err)
			}
			var p pass
			p.EncounterNode().Apply[any]("node", func(n any) error {
				switch n.(type) {
				case *traversalFile:
					events = append(events, "node:file")
				case *bothTraversalCollection:
					events = append(events, "node:both")
				case *markerTraversalSlot:
					events = append(events, "node:marker")
				default:
					t.Fatalf("unexpected EncounterNode subject %T", n)
				}
				return nil
			})
			p.EncounterHandler().Apply[any]("handler", func(n any) error {
				switch n.(type) {
				case *traversalFile:
					events = append(events, "handler:file")
				case *markerTraversalSlot:
					events = append(events, "handler:marker")
				default:
					t.Fatalf("unexpected EncounterHandler subject %T", n)
				}
				return nil
			})
			p.EncounterCollection().Apply[any]("collection", func(c any) error {
				switch c.(type) {
				case *bareTraversalCollection:
					events = append(events, "collection:bare")
				case *bothTraversalCollection:
					events = append(events, "collection:both")
				default:
					t.Fatalf("unexpected EncounterCollection subject %T", c)
				}
				return nil
			})

			if err := tr.RunRaw(root, p); err != nil {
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
			tr, err := newTraversal(layout.OpSave, "save", ctx)
			if err != nil {
				t.Fatal(err)
			}
			subject := &traversalFile{File: layout.NewFile("f")}
			var p pass
			p.EncounterHandler().Record[traversalDefaulter]("Save", func(traversalDefaulter) (layout.ResultCode, error) {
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
			comp, err := tr.Run(subject, p)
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
			tr, err := newTraversal(layout.OpSeed, "seed", layout.Context{Reporter: report})
			if err != nil {
				t.Fatal(err)
			}
			subject := &traversalFile{File: layout.NewFile("f")}
			var p pass
			p.EncounterHandler().ApplyIf[traversalDefaulter]("default", func(traversalDefaulter) (bool, error) {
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
			comp, err := tr.Run(subject, p)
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
			tr, err := newTraversal(layout.OpSeed, "seed", layout.Context{})
			if err != nil {
				t.Fatal(err)
			}
			subject := &traversalFile{File: layout.NewFile("f")}
			var p pass
			p.EncounterHandler().Guard[traversalDefaulter]("check", func(traversalDefaulter) error {
				switch mode {
				case "error":
					return wantErr
				case "panic":
					panic("guard panic")
				default:
					return nil
				}
			}, func(_ traversalDefaulter, err error) {
				onErrCalled = true
				gotErr = err
			})
			comp, err := tr.Run(subject, p)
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
	root := &bareTraversalCollection{}
	initBareTraversalCollection(root, "slot", &traversalFile{})

	// Filtered out -> member not visited
	visited := 0
	tr, err := newTraversal(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	var p pass
	p.EncounterHandler().Apply[traversalDefaulter]("member", func(traversalDefaulter) error { visited++; return nil })
	p.EncounterMember[carrier.Collection]("select", func(c carrier.Collection, name string) (bool, error) {
		if c != root || name != "member" {
			t.Fatalf("wrong selection subject %v %q", c, name)
		}
		return false, nil
	})
	if err := tr.RunRaw(root, p); err != nil || visited != 0 {
		t.Fatalf("filtered: %v visited=%d", err, visited)
	}

	// Non-matching collection descends by default
	tr, err = newTraversal(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	p = pass{}
	p.EncounterHandler().Apply[traversalDefaulter]("member", func(traversalDefaulter) error { visited++; return nil })
	p.EncounterMember[traversalMarker]("unmatched", func(traversalMarker, string) (bool, error) {
		t.Fatal("unmatched selector invoked")
		return false, nil
	})
	if err := tr.RunRaw(root, p); err != nil || visited != 1 {
		t.Fatalf("nonmatch: %v visited=%d", err, visited)
	}

	// Error and panic record member path entry
	sentinel := errors.New("selector error")
	for _, panicCase := range []bool{false, true} {
		report := &layout.Report{}
		tr, err := newTraversal(layout.OpSeed, "seed", layout.Context{Reporter: report})
		if err != nil {
			t.Fatal(err)
		}
		var p pass
		p.EncounterMember[carrier.Collection]("select", func(carrier.Collection, string) (bool, error) {
			if panicCase {
				panic("selector panic")
			}
			return false, sentinel
		})
		comp, err := tr.Run(root, p)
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

func TestTraversalFailFastNilInterfaceAndCollectionErrors(t *testing.T) {
	var root struct {
		First  traversalFile   `conduit:"file" path:"first"`
		Broken traversalBroken `conduit:"file" path:"broken"`
		Later  traversalFile   `conduit:"file" path:"later"`
	}
	tr, err := newTraversal(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	var p pass
	p.EncounterNode().Apply[traversalDefaulter]("Default", func(d traversalDefaulter) error { return d.Default() })
	err = tr.RunRaw(&root, p)
	if err == nil || !strings.Contains(err.Error(), "invoke Default") || !strings.Contains(err.Error(), "broken") || root.First.count != 1 || root.Later.count != 0 {
		t.Fatalf("broken: %v counts=%d,%d", err, root.First.count, root.Later.count)
	}

	// Collection errors propagate cleanly without "populate source" wrapping
	sentinel := errors.New("collection failed")
	bare := &bareTraversalCollection{}
	initBareTraversalCollection(bare, "bare", &traversalFile{})
	tr, err = newTraversal(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	p = pass{}
	p.EncounterCollection().Apply[carrier.Collection]("prepare", func(carrier.Collection) error { return sentinel })
	err = tr.RunRaw(bare, p)
	if !errors.Is(err, sentinel) || strings.Contains(err.Error(), "populate source") {
		t.Fatalf("collection err %v", err)
	}
}

func TestTraversalConfigurationRequiresInterfaceAndReusesNavigator(t *testing.T) {
	t1, err := newTraversal(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	t2, err := newTraversal(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	if t1.nav != t2.nav {
		t.Fatal("traversals did not share compiled grammar.Navigator")
	}

	cases := map[string]func(*pass){
		"node": func(p *pass) { p.EncounterNode().Apply[*traversalFile]("x", func(*traversalFile) error { return nil }) },
		"handler": func(p *pass) {
			p.EncounterHandler().Record[*traversalFile]("x", func(*traversalFile) (layout.ResultCode, error) { return 0, nil })
		},
		"collection": func(p *pass) {
			p.EncounterCollection().Apply[*traversalFile]("x", func(*traversalFile) error { return nil })
		},
		"member": func(p *pass) {
			p.EncounterMember[*traversalFile]("x", func(*traversalFile, string) (bool, error) { return false, nil })
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			tr, err := newTraversal(layout.OpSeed, "seed", layout.Context{})
			if err != nil {
				t.Fatal(err)
			}
			var p pass
			setup(&p)
			err = tr.RunRaw(&struct{}{}, p)
			if err == nil || !strings.Contains(err.Error(), name+" configuration") || !strings.Contains(err.Error(), "must be an interface") {
				t.Fatalf("configuration %s: %v", name, err)
			}
		})
	}
}
