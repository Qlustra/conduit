package operation

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/qlustra/conduit/internal/carrier"
	"github.com/qlustra/conduit/internal/grammar"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/scope"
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
			ctx := layout.DefaultContext()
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

type scopeMemberLayout struct {
	Log     traversalFile `conduit:"file" path:"build.log" scope:"log"`
	Scratch traversalFile `conduit:"file" path:"scratch.tmp" scope:"scratch"`
}

type scopeSlot struct {
	carrier.DirSlotRole
	carrier.MemberStore[scopeMemberLayout]
	path string
}

func (s *scopeSlot) Path() string { return s.path }

func initScopeSlot(s *scopeSlot, path string, members map[string]*scopeMemberLayout) {
	s.path = path
	carrier.StoreMutate(&s.MemberStore, func(items *map[string]*scopeMemberLayout) {
		*items = members
	})
}

func TestTraversalScopeFilteringAndAncestorHops(t *testing.T) {
	type layoutTree struct {
		Build struct {
			Direct traversalFile `conduit:"file" path:"direct.log" scope:"log"`
			Inner  struct {
				Nested traversalFile `conduit:"file" path:"nested.log" scope:"log"`
			} `conduit:"junction" path:"inner"`
			Targets scopeSlot `conduit:"dir-slot" path:"targets" scope:"target"`
		} `conduit:"junction" path:"build" scope:"build"`
		Sibling struct {
			Other traversalFile `conduit:"file" path:"other.log" scope:"log"`
		} `conduit:"junction" path:"sibling" scope:"sibling"`
	}

	makeTree := func() *layoutTree {
		tree := &layoutTree{}
		tree.Build.Direct.ComposePath("build/direct.log")
		tree.Build.Inner.Nested.ComposePath("build/inner/nested.log")
		tree.Sibling.Other.ComposePath("sibling/other.log")
		m := &scopeMemberLayout{}
		m.Log.ComposePath("build/targets/a/build.log")
		m.Scratch.ComposePath("build/targets/a/scratch.tmp")
		initScopeSlot(&tree.Build.Targets, "build/targets", map[string]*scopeMemberLayout{"a": m})
		return tree
	}

	runWith := func(sel scope.Selector, gateAllow bool) (nodes, handlers, collections []string, gateCalls int) {
		tree := makeTree()
		tr, err := newTraversal(layout.OpSeed, "seed", layout.Context{Scope: sel})
		if err != nil {
			t.Fatalf("newTraversal(%v): %v", sel, err)
		}
		var p pass
		p.EncounterNode().Apply[layout.Pather]("node", func(n layout.Pather) error {
			nodes = append(nodes, n.Path())
			return nil
		})
		p.EncounterHandler().Apply[layout.Pather]("handler", func(n layout.Pather) error {
			handlers = append(handlers, n.Path())
			return nil
		})
		p.EncounterCollection().Apply[layout.Pather]("collection", func(n layout.Pather) error {
			collections = append(collections, n.Path())
			return nil
		})
		p.EncounterMember[carrier.Collection]("gate", func(carrier.Collection, string) (bool, error) {
			gateCalls++
			return gateAllow, nil
		})
		if err := tr.RunRaw(tree, p); err != nil {
			t.Fatalf("RunRaw: %v", err)
		}
		return
	}

	// Non-hereditary: Junction "build" is never a destination; zero nodes match.
	nodes, handlers, collections, gateCalls := runWith(scope.Has("build"), false)
	if len(nodes) != 0 || len(handlers) != 0 || len(collections) != 0 || gateCalls != 0 {
		t.Fatalf("Has(build) = nodes:%v handlers:%v collections:%v gate:%d, want all empty", nodes, handlers, collections, gateCalls)
	}

	// Child across Junction: hits direct child only (NOT nested under untagged Inner, NOT inside Targets slot, NOT sibling).
	nodes, handlers, collections, gateCalls = runWith(scope.Has("build").Child(scope.Has("log")), false)
	wantDirect := []string{"build/direct.log"}
	if !reflect.DeepEqual(nodes, wantDirect) || !reflect.DeepEqual(handlers, wantDirect) || len(collections) != 0 || gateCalls != 0 {
		t.Fatalf("Child(build>log) = nodes:%v handlers:%v collections:%v gate:%d", nodes, handlers, collections, gateCalls)
	}

	// Descendant across Junction + untagged Junction + unselected Slot (member gate MUST be skipped on unselected Slot).
	nodes, handlers, collections, gateCalls = runWith(scope.Has("build").Descendant(scope.Has("log")), false)
	wantDesc := []string{"build/direct.log", "build/inner/nested.log", "build/targets/a/build.log"}
	if !reflect.DeepEqual(nodes, wantDesc) || !reflect.DeepEqual(handlers, wantDesc) || len(collections) != 0 || gateCalls != 0 {
		t.Fatalf("Descendant(build log) = nodes:%v handlers:%v collections:%v gate:%d", nodes, handlers, collections, gateCalls)
	}

	// Child across Slot hop: "target > log" hits member Log, skips unselected Slot & its gate.
	nodes, handlers, collections, gateCalls = runWith(scope.Has("target").Child(scope.Has("log")), false)
	wantSlotChild := []string{"build/targets/a/build.log"}
	if !reflect.DeepEqual(nodes, wantSlotChild) || !reflect.DeepEqual(handlers, wantSlotChild) || len(collections) != 0 || gateCalls != 0 {
		t.Fatalf("Child(target>log) = nodes:%v handlers:%v collections:%v gate:%d", nodes, handlers, collections, gateCalls)
	}

	// Selected Slot: runs collection hook AND member gate (gateAllow=false blocks descent).
	nodes, handlers, collections, gateCalls = runWith(scope.Or(scope.Has("target"), scope.Has("log")), false)
	wantSelectedSlot := []string{"build/direct.log", "build/inner/nested.log", "build/targets", "sibling/other.log"}
	if !reflect.DeepEqual(nodes, wantSelectedSlot) || !reflect.DeepEqual(collections, []string{"build/targets"}) || gateCalls != 1 {
		t.Fatalf("selected slot gate=false: nodes:%v collections:%v gate:%d", nodes, collections, gateCalls)
	}

	// Direct standalone root filtering.
	direct := &traversalFile{File: layout.NewFile("standalone")}
	for _, tc := range []struct {
		name string
		sel  scope.Selector
		want int
	}{
		{"zero", scope.Selector{}, 1},
		{"any", scope.Any(), 1},
		{"not-x", scope.Not(scope.Has("x")), 1},
		{"has-x", scope.Has("x"), 0},
	} {
		tr, err := newTraversal(layout.OpSeed, "seed", layout.Context{Scope: tc.sel})
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		hits := 0
		var p pass
		p.EncounterHandler().Apply[layout.Pather]("hit", func(layout.Pather) error { hits++; return nil })
		if err := tr.RunRaw(direct, p); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if hits != tc.want {
			t.Fatalf("%s: hits=%d, want %d", tc.name, hits, tc.want)
		}
	}
}

func TestTraversalRejectsMalformedScopeTagsEvenOnUnmatchedCarriers(t *testing.T) {
	var badJunction struct {
		Group struct {
			File layout.File `conduit:"file" path:"f"`
		} `conduit:"junction" path:"g" scope:"bad name"`
	}
	tr, err := newTraversal(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	if err := tr.RunRaw(&badJunction, pass{}); err == nil || !strings.Contains(err.Error(), "scope tag") {
		t.Fatalf("bad junction scope = %v, want scope tag error", err)
	}

	// Empty pass: Carrier matches NO route, yet malformed scope tag must still fail fast.
	var badCarrier struct {
		Dir layout.Dir `conduit:"dir" path:"d" scope:"a,,b"`
	}
	if err := tr.RunRaw(&badCarrier, pass{}); err == nil || !strings.Contains(err.Error(), "scope tag") {
		t.Fatalf("bad carrier scope = %v, want scope tag error", err)
	}

	// Invalid Context.Scope fails upfront in newTraversal before walking.
	if _, err := newTraversal(layout.OpSeed, "seed", layout.Context{Scope: scope.Has("bad tag")}); err == nil {
		t.Fatal("expected invalid Context.Scope to fail upfront")
	}

	// Malformed/forbidden steward tags fail fast even on an empty pass.
	var badDirSteward struct {
		Dir layout.Dir `conduit:"dir" path:"d" steward:"seeded"`
	}
	if err := tr.RunRaw(&badDirSteward, pass{}); err == nil || !strings.Contains(err.Error(), "steward tag") {
		t.Fatalf("bad dir steward = %v, want steward tag error", err)
	}
	var badJunctionSteward struct {
		G struct {
			F layout.File `conduit:"file" path:"f"`
		} `conduit:"junction" path:"g" steward:"seeded"`
	}
	if err := tr.RunRaw(&badJunctionSteward, pass{}); err == nil || !strings.Contains(err.Error(), "steward tag") {
		t.Fatalf("bad junction steward = %v, want steward tag error", err)
	}
}

func TestTraversalNodeFilterComposesOrthogonallyWithScope(t *testing.T) {
	var tree struct {
		Docs struct {
			User   traversalFile `conduit:"file" path:"user.md" scope:"docs"`
			Seeded traversalFile `conduit:"file" path:"README.md" scope:"docs" steward:"seeded"`
		} `conduit:"junction" path:"docs"`
		Other traversalFile `conduit:"file" path:"other.md" scope:"other" steward:"seeded"`
	}
	tree.Docs.User.ComposePath("docs/user.md")
	tree.Docs.Seeded.ComposePath("docs/README.md")
	tree.Other.ComposePath("other.md")

	tr, err := newFilteredTraversal(layout.OpSeed, "seed", layout.Context{
		Scope: scope.Has("docs"),
	}, func(_ grammar.Carrier, s grammar.Steward) bool {
		return s == grammar.StewardSeeded
	})
	if err != nil {
		t.Fatal(err)
	}
	var visited []string
	var p pass
	p.EncounterHandler().Apply[layout.Pather]("visit", func(n layout.Pather) error {
		visited = append(visited, n.Path())
		return nil
	})
	if err := tr.RunRaw(&tree, p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(visited, []string{"docs/README.md"}) {
		t.Fatalf("visited = %v, want [docs/README.md]", visited)
	}
}

func TestTraversalCycleGuardAndDAGAndZeroSizedMembers(t *testing.T) {
	type cyclicNode struct {
		Children layout.Slot[cyclicNode] `conduit:"dir-slot" path:"children"`
		Leaf     traversalFile           `conduit:"file" path:"leaf"`
	}

	// Direct self-cycle via offset-0 Slot field.
	self := &cyclicNode{}
	self.Children.ComposePath("root/children")
	self.Leaf.ComposePath("root/leaf")
	if err := self.Children.Put("self", self); err != nil {
		t.Fatal(err)
	}
	tr, err := newTraversal(layout.OpSeed, "seed", layout.Context{})
	if err != nil {
		t.Fatal(err)
	}
	if err := tr.RunRaw(self, pass{}); err == nil || !strings.Contains(err.Error(), "cycle detected") {
		t.Fatalf("self-cycle error = %v, want cycle detected", err)
	}

	// Mutual 2-node cycle (a -> b -> a).
	a, b := &cyclicNode{}, &cyclicNode{}
	a.Children.ComposePath("a/children")
	b.Children.ComposePath("b/children")
	if err := a.Children.Put("b", b); err != nil {
		t.Fatal(err)
	}
	if err := b.Children.Put("a", a); err != nil {
		t.Fatal(err)
	}
	if err := tr.RunRaw(a, pass{}); err == nil || !strings.Contains(err.Error(), "cycle detected") {
		t.Fatalf("mutual cycle error = %v, want cycle detected", err)
	}

	// Non-cyclic DAG (shared member in two sibling slots) must succeed.
	shared := &cyclicNode{}
	shared.Leaf.ComposePath("shared/leaf")
	root := &cyclicNode{}
	root.Children.ComposePath("root/children")
	if err := root.Children.Put("first", shared); err != nil {
		t.Fatal(err)
	}
	if err := root.Children.Put("second", shared); err != nil {
		t.Fatal(err)
	}
	hits := 0
	var p pass
	p.EncounterHandler().Apply[layout.Pather]("hit", func(layout.Pather) error { hits++; return nil })
	if err := tr.RunRaw(root, p); err != nil {
		t.Fatalf("DAG traversal error = %v", err)
	}
	if hits != 3 { // root.Leaf + shared.Leaf twice
		t.Fatalf("DAG hits = %d, want 3", hits)
	}

	// Zero-sized struct members sharing runtime.zerobase must not false-positive.
	var emptySlot layout.Slot[struct{}]
	emptySlot.ComposePath("empties")
	if err := emptySlot.Put("one", &struct{}{}); err != nil {
		t.Fatal(err)
	}
	if err := emptySlot.Put("two", &struct{}{}); err != nil {
		t.Fatal(err)
	}
	if err := tr.RunRaw(&emptySlot, pass{}); err != nil {
		t.Fatalf("zero-sized members error = %v", err)
	}
}
