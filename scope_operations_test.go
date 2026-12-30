package conduit_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
	"github.com/qlustra/conduit/scope"
)

type rawTextCodec struct{}

func (rawTextCodec) Marshal(s string) ([]byte, error)   { return []byte(s), nil }
func (rawTextCodec) Unmarshal(b []byte) (string, error) { return string(b), nil }

type scopeTextFile struct {
	layout.Format[string, rawTextCodec]
	def string
}

func (f *scopeTextFile) Default() string { return f.def }

type buildRun struct {
	Manifest scopeTextFile `conduit:"format" path:"manifest.txt" scope:"manifest"`
	Trace    scopeTextFile `conduit:"format" path:"trace.log" scope:"log"`
}

type buildTarget struct {
	Out struct {
		Log     scopeTextFile `conduit:"format" path:"build.log" scope:"log"`
		Scratch scopeTextFile `conduit:"format" path:"scratch.tmp" scope:"scratch"`
	} `conduit:"junction" path:"out" scope:"out"`
	Matrix scopeTextFile         `conduit:"format" path:"matrix.txt" scope:"validation"`
	Runs   layout.Slot[buildRun] `conduit:"dir-slot" path:"runs" scope:"run"`
}

type buildWorkspace struct {
	Build struct {
		Targets layout.Slot[buildTarget]     `conduit:"dir-slot" path:"targets" scope:"target"`
		Outputs layout.FileSlot[layout.File] `conduit:"file-slot" path:"outputs" scope:"outputs"`
	} `conduit:"junction" path:"build" scope:"build"`
	Notes scopeTextFile `conduit:"format" path:"notes.log" scope:"log"`
}

func TestScopeBuildSystemQueryAndFileSlotChildHop(t *testing.T) {
	root := t.TempDir()
	var ws buildWorkspace
	if err := conduit.ComposeLayout(root, &ws); err != nil {
		t.Fatal(err)
	}

	// Populate cached Slot members (2 build targets, each with 1 run, plus 2 FileSlot outputs).
	app, err := ws.Build.Targets.At("app")
	if err != nil {
		t.Fatal(err)
	}
	appRun, err := app.Runs.At("r1")
	if err != nil {
		t.Fatal(err)
	}
	lib, err := ws.Build.Targets.At("lib")
	if err != nil {
		t.Fatal(err)
	}
	libRun, err := lib.Runs.At("r1")
	if err != nil {
		t.Fatal(err)
	}
	out1, err := ws.Build.Outputs.At("a.bin")
	if err != nil {
		t.Fatal(err)
	}
	out2, err := ws.Build.Outputs.At("b.bin")
	if err != nil {
		t.Fatal(err)
	}

	// Write files on disk for every handler so Load can verify exact selection.
	files := map[string]string{
		app.Out.Log.Path():     "app-log",
		app.Out.Scratch.Path(): "app-scratch",
		app.Matrix.Path():      "app-matrix",
		appRun.Manifest.Path(): "app-manifest",
		appRun.Trace.Path():    "app-trace",
		lib.Out.Log.Path():     "lib-log",
		lib.Out.Scratch.Path(): "lib-scratch",
		lib.Matrix.Path():      "lib-matrix",
		libRun.Manifest.Path(): "lib-manifest",
		libRun.Trace.Path():    "lib-trace",
		ws.Notes.Path():        "outside-notes",
		out1.Path():            "bin-a",
		out2.Path():            "bin-b",
	}
	for p, body := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Query: logs under build, plus validation matrices, plus run manifests.
	query := scope.Or(
		scope.Has("build").Descendant(scope.Has("log")),
		scope.Has("validation"),
		scope.Has("manifest"),
	)
	report := &layout.Report{}
	ctx := layout.DefaultContext()
	ctx.Scope = query
	ctx.Reporter = report

	comp, err := conduit.Load(&ws, ctx)
	if err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Load: comp=%v err=%v", comp, err)
	}

	// Selected nodes loaded their content.
	for name, tc := range map[string]struct {
		got  string
		want string
	}{
		"app.Out.Log":     {app.Out.Log.MustGet(), "app-log"},
		"app.Matrix":      {app.Matrix.MustGet(), "app-matrix"},
		"appRun.Manifest": {appRun.Manifest.MustGet(), "app-manifest"},
		"appRun.Trace":    {appRun.Trace.MustGet(), "app-trace"},
		"lib.Out.Log":     {lib.Out.Log.MustGet(), "lib-log"},
		"lib.Matrix":      {lib.Matrix.MustGet(), "lib-matrix"},
		"libRun.Manifest": {libRun.Manifest.MustGet(), "lib-manifest"},
		"libRun.Trace":    {libRun.Trace.MustGet(), "lib-trace"},
	} {
		if tc.got != tc.want {
			t.Fatalf("%s = %q, want %q", name, tc.got, tc.want)
		}
	}

	// Unselected nodes remained untouched (including outside Notes even though it has scope:"log").
	for name, f := range map[string]*scopeTextFile{
		"app.Out.Scratch": &app.Out.Scratch,
		"lib.Out.Scratch": &lib.Out.Scratch,
		"ws.Notes":        &ws.Notes,
	} {
		if f.HasContent() {
			t.Fatalf("unselected %s was loaded: %q", name, f.MustGet())
		}
	}

	// Reporter contains ONLY the 8 selected nodes (zero entries for unselected nodes, slots, or junctions).
	wantPaths := []string{
		app.Out.Log.Path(),
		app.Matrix.Path(),
		appRun.Manifest.Path(),
		appRun.Trace.Path(),
		lib.Out.Log.Path(),
		lib.Matrix.Path(),
		libRun.Manifest.Path(),
		libRun.Trace.Path(),
	}
	if got := reportPaths(report); !reflect.DeepEqual(got, wantPaths) {
		t.Fatalf("reported paths:\n got: %v\nwant: %v", got, wantPaths)
	}

	// FileSlot direct members: Has("outputs") hits ONLY the slot (non-hereditary);
	// Has("outputs").Child(Any()) hits ONLY its direct *layout.File cached members.
	slotReport := &layout.Report{}
	slotCtx := layout.DefaultContext()
	slotCtx.Scope = scope.Has("outputs")
	slotCtx.Reporter = slotReport
	if comp, err := conduit.Status(&ws, slotCtx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Status(outputs): %v %v", comp, err)
	}
	if got := reportPaths(slotReport); !reflect.DeepEqual(got, []string{ws.Build.Outputs.Path()}) {
		t.Fatalf("Has(outputs) paths = %v, want [%s]", got, ws.Build.Outputs.Path())
	}

	childReport := &layout.Report{}
	childCtx := layout.DefaultContext()
	childCtx.Scope = scope.Has("outputs").Child(scope.Any())
	childCtx.Reporter = childReport
	if comp, err := conduit.Status(&ws, childCtx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Status(outputs > *): %v %v", comp, err)
	}
	if got := reportPaths(childReport); !reflect.DeepEqual(got, []string{out1.Path(), out2.Path()}) {
		t.Fatalf("Has(outputs).Child(Any()) paths = %v, want [%s %s]", got, out1.Path(), out2.Path())
	}
}

func TestScopeUnselectedSlotSkipsRefreshAndPreflightChecks(t *testing.T) {
	root := t.TempDir()
	var ws buildWorkspace
	if err := conduit.ComposeLayout(root, &ws); err != nil {
		t.Fatal(err)
	}

	app, err := ws.Build.Targets.At("app")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(app.Out.Log.Path()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(app.Out.Log.Path(), []byte("fresh-log"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Create an unaccounted sibling directory on disk under ws.Build.Targets.
	if err := os.MkdirAll(filepath.Join(ws.Build.Targets.Path(), "extra-on-disk"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Note: ws.Notes and app.Out.Scratch do NOT exist on disk (missing).

	// 1. Refresh targeting ONLY logs under build:
	//    - Targets slot is unselected -> RefreshMembers does NOT run (extra-on-disk NOT adopted),
	//      MemberEligible is skipped (even though Targets has DiskUnknown evidence for "app"),
	//      yet cached member app.Out.Log IS refreshed and loaded!
	refreshReport := &layout.Report{}
	refreshCtx := layout.DefaultContext()
	refreshCtx.Scope = scope.Has("build").Descendant(scope.Has("log"))
	refreshCtx.RefreshContentPolicy = policy.RefreshContentOn
	refreshCtx.Reporter = refreshReport
	comp, err := conduit.Refresh(&ws, refreshCtx)
	if err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Refresh: comp=%v err=%v", comp, err)
	}
	if names := ws.Build.Targets.Keys(); !reflect.DeepEqual(names, []string{"app"}) {
		t.Fatalf("unselected slot adopted disk entries: %v", names)
	}
	if app.Out.Log.MustGet() != "fresh-log" {
		t.Fatalf("selected descendant Log = %q, want fresh-log", app.Out.Log.MustGet())
	}
	if got := reportPaths(refreshReport); !reflect.DeepEqual(got, []string{app.Out.Log.Path()}) {
		t.Fatalf("Refresh reported paths = %v, want [%s]", got, app.Out.Log.Path())
	}

	// 2. Load with strict LoadStaleFail + LoadUnaccountedFail targeting ONLY logs under build:
	//    - Unselected missing files (ws.Notes, app.Out.Scratch) do NOT trigger LoadStaleFail.
	//    - Unselected Targets slot with unaccounted "extra-on-disk" does NOT trigger LoadUnaccountedFail.
	//    - Selected app.Out.Log loads cleanly.
	if err := os.WriteFile(app.Out.Log.Path(), []byte("reloaded-log"), 0o644); err != nil {
		t.Fatal(err)
	}
	loadReport := &layout.Report{}
	loadCtx := layout.DefaultContext()
	loadCtx.Scope = scope.Has("build").Descendant(scope.Has("log"))
	loadCtx.LoadStalePolicy = policy.LoadStaleFail
	loadCtx.LoadUnaccountedPolicy = policy.LoadUnaccountedFail
	loadCtx.Reporter = loadReport
	comp, err = conduit.Load(&ws, loadCtx)
	if err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Load: comp=%v err=%v", comp, err)
	}
	if app.Out.Log.MustGet() != "reloaded-log" {
		t.Fatalf("Log = %q, want reloaded-log", app.Out.Log.MustGet())
	}
	if got := reportPaths(loadReport); !reflect.DeepEqual(got, []string{app.Out.Log.Path()}) {
		t.Fatalf("Load reported paths = %v, want [%s]", got, app.Out.Log.Path())
	}
}

type failingRenderNode struct {
	layout.File
	rendered string
	shouldOk bool
}

func (f *failingRenderNode) Render() (string, error) {
	if !f.shouldOk {
		return "", errors.New("unselected render must not run")
	}
	return "rendered-ok", nil
}
func (f *failingRenderNode) SetRendered(s string) { f.rendered = s }

type failingValidateNode struct {
	layout.File
	shouldOk bool
	called   int
}

func (f *failingValidateNode) Validate(layout.ValidateOptions) error {
	f.called++
	if !f.shouldOk {
		return errors.New("unselected validate must not run")
	}
	return nil
}

type scopeAllOpsLayout struct {
	SelectedDoc  scopeTextFile         `conduit:"format" path:"selected.txt" scope:"keep"`
	IgnoredDoc   scopeTextFile         `conduit:"format" path:"ignored.txt" scope:"skip"`
	SelectedRend failingRenderNode     `conduit:"file" path:"selected.rend" scope:"keep"`
	IgnoredRend  failingRenderNode     `conduit:"file" path:"ignored.rend" scope:"skip"`
	SelectedVal  failingValidateNode   `conduit:"file" path:"selected.val" scope:"keep"`
	IgnoredVal   failingValidateNode   `conduit:"file" path:"ignored.val" scope:"skip"`
	SelectedSlot layout.Slot[buildRun] `conduit:"dir-slot" path:"selected-slot" scope:"keep"`
	IgnoredSlot  layout.Slot[buildRun] `conduit:"dir-slot" path:"ignored-slot" scope:"skip"`
}

func TestScopeAcrossAllTwelveOperations(t *testing.T) {
	root := t.TempDir()
	var tree scopeAllOpsLayout
	tree.SelectedRend.shouldOk = true
	tree.SelectedVal.shouldOk = true
	tree.SelectedDoc.def = "default-selected"
	tree.IgnoredDoc.def = "default-ignored"
	if err := conduit.ComposeLayout(root, &tree); err != nil {
		t.Fatal(err)
	}
	if _, err := tree.SelectedSlot.At("m1"); err != nil {
		t.Fatal(err)
	}
	if _, err := tree.IgnoredSlot.At("m1"); err != nil {
		t.Fatal(err)
	}

	makeCtx := func() (layout.Context, *layout.Report) {
		report := &layout.Report{}
		ctx := layout.DefaultContext()
		ctx.Scope = scope.Has("keep")
		ctx.Reporter = report
		return ctx, report
	}

	// 1. Seed
	ctx, rep := makeCtx()
	if comp, err := conduit.Seed(&tree, ctx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Seed: %v %v", comp, err)
	}
	if !tree.SelectedDoc.HasContent() || tree.SelectedDoc.MustGet() != "default-selected" {
		t.Fatalf("Seed did not seed SelectedDoc: has=%v val=%q", tree.SelectedDoc.HasContent(), tree.SelectedDoc.MustGet())
	}
	if tree.IgnoredDoc.HasContent() {
		t.Fatalf("Seed touched IgnoredDoc")
	}
	if got := reportPaths(rep); !reflect.DeepEqual(got, []string{tree.SelectedDoc.Path()}) {
		t.Fatalf("Seed reported %v", got)
	}

	// 2. Render (IgnoredRend would return error if visited)
	ctx, rep = makeCtx()
	if comp, err := conduit.Render(&tree, ctx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Render: %v %v", comp, err)
	}
	if tree.SelectedRend.rendered != "rendered-ok" || tree.IgnoredRend.rendered != "" {
		t.Fatalf("Render state: selected=%q ignored=%q", tree.SelectedRend.rendered, tree.IgnoredRend.rendered)
	}
	if got := reportPaths(rep); !reflect.DeepEqual(got, []string{tree.SelectedRend.Path()}) {
		t.Fatalf("Render reported %v", got)
	}

	// 3. Validate (IgnoredVal would return error if visited)
	ctx, rep = makeCtx()
	if comp, err := conduit.Validate(&tree, ctx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Validate: %v %v", comp, err)
	}
	if tree.SelectedVal.called != 1 || tree.IgnoredVal.called != 0 {
		t.Fatalf("Validate calls: selected=%d ignored=%d", tree.SelectedVal.called, tree.IgnoredVal.called)
	}
	assertNoIgnoredPath(t, rep, "ignored")

	// 4. Ensure (materializes only keep nodes, not skip nodes)
	ctx, rep = makeCtx()
	if comp, err := conduit.Ensure(&tree, ctx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Ensure: %v %v", comp, err)
	}
	if _, err := os.Stat(tree.SelectedDoc.Path()); err != nil {
		t.Fatalf("SelectedDoc not materialized: %v", err)
	}
	if _, err := os.Stat(tree.IgnoredDoc.Path()); !os.IsNotExist(err) {
		t.Fatalf("IgnoredDoc should not exist, stat err=%v", err)
	}
	if _, err := os.Stat(tree.IgnoredSlot.Path()); !os.IsNotExist(err) {
		t.Fatalf("IgnoredSlot should not exist, stat err=%v", err)
	}
	assertNoIgnoredPath(t, rep, "ignored")

	// 5. Status
	ctx, rep = makeCtx()
	if comp, err := conduit.Status(&tree, ctx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Status: %v %v", comp, err)
	}
	assertNoIgnoredPath(t, rep, "ignored")

	// 6. AcceptBaseline
	ctx, rep = makeCtx()
	if comp, err := conduit.AcceptBaseline(&tree, ctx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("AcceptBaseline: %v %v", comp, err)
	}
	if tree.SelectedDoc.Baseline().DiskState() == layout.DiskUnknown || tree.IgnoredDoc.Baseline().DiskState() != layout.DiskUnknown {
		t.Fatalf("AcceptBaseline baselines: selected=%v ignored=%v", tree.SelectedDoc.Baseline().DiskState(), tree.IgnoredDoc.Baseline().DiskState())
	}
	assertNoIgnoredPath(t, rep, "ignored")

	// 7. Save (modify both in memory; only SelectedDoc writes to disk)
	tree.SelectedDoc.Set("updated-selected")
	tree.IgnoredDoc.Set("updated-ignored")
	ctx, rep = makeCtx()
	if comp, err := conduit.Save(&tree, ctx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Save: %v %v", comp, err)
	}
	data, err := os.ReadFile(tree.SelectedDoc.Path())
	if err != nil || string(data) != "updated-selected" {
		t.Fatalf("SelectedDoc disk = %q err=%v", string(data), err)
	}
	if _, err := os.Stat(tree.IgnoredDoc.Path()); !os.IsNotExist(err) {
		t.Fatalf("IgnoredDoc must not be saved, err=%v", err)
	}
	assertNoIgnoredPath(t, rep, "ignored")

	// 8. Load (modify SelectedDoc on disk; IgnoredDoc stays untouched in memory)
	if err := os.WriteFile(tree.SelectedDoc.Path(), []byte("from-disk"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, rep = makeCtx()
	if comp, err := conduit.Load(&tree, ctx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Load: %v %v", comp, err)
	}
	if tree.SelectedDoc.MustGet() != "from-disk" || tree.IgnoredDoc.MustGet() != "updated-ignored" {
		t.Fatalf("Load values: selected=%q ignored=%q", tree.SelectedDoc.MustGet(), tree.IgnoredDoc.MustGet())
	}
	assertNoIgnoredPath(t, rep, "ignored")

	// 9. Refresh
	ctx, rep = makeCtx()
	if comp, err := conduit.Refresh(&tree, ctx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Refresh: %v %v", comp, err)
	}
	assertNoIgnoredPath(t, rep, "ignored")

	// 10. Clear (clears SelectedDoc, preserves IgnoredDoc)
	ctx, rep = makeCtx()
	if comp, err := conduit.Clear(&tree, ctx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Clear: %v %v", comp, err)
	}
	if tree.SelectedDoc.HasContent() || !tree.IgnoredDoc.HasContent() {
		t.Fatalf("Clear state: selected=%v ignored=%v", tree.SelectedDoc.HasContent(), tree.IgnoredDoc.HasContent())
	}
	assertNoIgnoredPath(t, rep, "ignored")

	// 11. Reset (two-pass clear + seed on keep only; IgnoredDoc stays "updated-ignored")
	tree.SelectedDoc.Set("temp-value")
	ctx, rep = makeCtx()
	if comp, err := conduit.Reset(&tree, ctx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Reset: %v %v", comp, err)
	}
	if tree.SelectedDoc.MustGet() != "default-selected" || tree.IgnoredDoc.MustGet() != "updated-ignored" {
		t.Fatalf("Reset values: selected=%q ignored=%q", tree.SelectedDoc.MustGet(), tree.IgnoredDoc.MustGet())
	}
	assertNoIgnoredPath(t, rep, "ignored")

	// 12. Empty (empties SelectedSlot only, preserves IgnoredSlot cached member)
	ctx, rep = makeCtx()
	if comp, err := conduit.Empty(&tree, ctx); err != nil || comp != layout.CompletionComplete {
		t.Fatalf("Empty: %v %v", comp, err)
	}
	if len(tree.SelectedSlot.Keys()) != 0 || !reflect.DeepEqual(tree.IgnoredSlot.Keys(), []string{"m1"}) {
		t.Fatalf("Empty slots: selected=%v ignored=%v", tree.SelectedSlot.Keys(), tree.IgnoredSlot.Keys())
	}
	assertNoIgnoredPath(t, rep, "ignored")
}

func TestScopeFailFastAndDirectStandaloneRoots(t *testing.T) {
	// Invalid Context.Scope rejected upfront across all 12 ops, including Ensure with EnsureNone.
	badCtx := layout.DefaultContext()
	badCtx.Scope = scope.Has("bad tag")
	badCtx.EnsurePolicy = policy.EnsureNone
	var empty struct{}
	ops := map[string]func(any, layout.Context) (layout.Completion, error){
		"Ensure":         conduit.Ensure,
		"Load":           conduit.Load,
		"Save":           conduit.Save,
		"AcceptBaseline": conduit.AcceptBaseline,
		"Refresh":        conduit.Refresh,
		"Status":         conduit.Status,
		"Validate":       conduit.Validate,
		"Render":         conduit.Render,
		"Seed":           conduit.Seed,
		"Clear":          conduit.Clear,
		"Empty":          conduit.Empty,
		"Reset":          conduit.Reset,
	}
	for name, op := range ops {
		comp, err := op(&empty, badCtx)
		if err == nil || comp != layout.CompletionIncomplete || !strings.Contains(err.Error(), "invalid scope name") {
			t.Fatalf("%s invalid scope: comp=%v err=%v", name, comp, err)
		}
	}
	for _, sel := range []scope.Selector{scope.Or(), scope.Has("a").Child(scope.Selector{})} {
		ctx := layout.DefaultContext()
		ctx.Scope = sel
		if comp, err := conduit.Status(&empty, ctx); err == nil || comp != layout.CompletionIncomplete {
			t.Fatalf("invalid combinator %v: comp=%v err=%v", sel, comp, err)
		}
	}

	// Malformed scope tag on uncomposed struct fails fast even when Carrier doesn't match the operation's capability.
	var uncomposed struct {
		Dir layout.Dir `conduit:"dir" path:"d" scope:"bad tag"`
	}
	if comp, err := conduit.Save(&uncomposed, layout.DefaultContext()); err == nil || comp != layout.CompletionIncomplete || !strings.Contains(err.Error(), "scope tag") {
		t.Fatalf("Save on malformed uncomposed tag: comp=%v err=%v", comp, err)
	}

	// Direct standalone root with scope selectors.
	f := &scopeTextFile{def: "hello"}
	f.ComposePath(filepath.Join(t.TempDir(), "standalone.txt"))

	rep := &layout.Report{}
	ctx := layout.Context{Scope: scope.Has("only"), Reporter: rep}
	if comp, err := conduit.Seed(f, ctx); err != nil || comp != layout.CompletionComplete || f.HasContent() || rep.Len() != 0 {
		t.Fatalf("standalone Has(only): comp=%v err=%v has=%v entries=%d", comp, err, f.HasContent(), rep.Len())
	}
	ctx = layout.Context{Scope: scope.Not(scope.Has("only")), Reporter: rep}
	if comp, err := conduit.Seed(f, ctx); err != nil || comp != layout.CompletionComplete || f.MustGet() != "hello" || rep.Len() != 1 {
		t.Fatalf("standalone Not(Has(only)): comp=%v err=%v val=%q entries=%d", comp, err, f.MustGet(), rep.Len())
	}
}

func reportPaths(r *layout.Report) []string {
	var paths []string
	for _, e := range r.Entries() {
		paths = append(paths, e.Path)
	}
	return paths
}

func assertNoIgnoredPath(t *testing.T, r *layout.Report, fragment string) {
	t.Helper()
	for _, e := range r.Entries() {
		if strings.Contains(e.Path, fragment) {
			t.Fatalf("unexpected report entry for unselected node: %+v", e)
		}
	}
}
