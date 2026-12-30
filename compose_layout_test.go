package conduit_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"

	"github.com/qlustra/conduit"
	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
)

type composeLayoutLeaf struct {
	Dir      layout.Dir                    `conduit:"dir" path:"."`
	File     layout.File                   `conduit:"file" path:"nested/data.txt"`
	Exec     layout.Exec                   `conduit:"executable" path:"bin/tool"`
	JSON     formats.JSONFile[int]         `conduit:"format" path:"config.json"`
	Text     layout.TextTemplate[struct{}] `conduit:"template" path:"readme.txt"`
	Link     layout.Link                   `conduit:"any-link" path:"current"`
	FileLink layout.FileLink               `conduit:"file-link" path:"file-current"`
	DirLink  layout.DirLink                `conduit:"dir-link" path:"dir-current"`
	Slot     layout.Slot[layout.File]      `conduit:"dir-slot" path:"items"`
	FileSlot layout.FileSlot[layout.File]  `conduit:"file-slot" path:"documents"`
	LinkSlot layout.LinkSlot[layout.Link]  `conduit:"link-slot" path:"links"`
}

type composeLayoutJunction struct {
	Branch composeLayoutLeaf `conduit:"junction" path:"branch"`
	Nested struct {
		Value layout.File `conduit:"file" path:"value"`
	} `conduit:"junction" path:"deep"`
}

type composeLayoutFixture struct {
	Root   layout.Dir            `conduit:"dir" path:"."`
	Before layout.File           `conduit:"file" path:"before"`
	Group  composeLayoutJunction `conduit:"junction" path:"group"`
	After  layout.File           `conduit:"file" path:"after"`
}

type composeLayoutProbe struct {
	layout.File
	calls int
}

func (p *composeLayoutProbe) ComposePath(path string) {
	p.calls++
	p.File.ComposePath(path)
}

type composeLayoutMembershipOnly struct {
	layout.File
	calls *int
}

// Shadow ComposePath with an incompatible signature so the embedded File still
// supplies carrier membership without satisfying binding.Receiver.
func (m *composeLayoutMembershipOnly) ComposePath() {
	(*m.calls)++
}

func TestComposeLayoutBindsNestedDeclarationsAndHandlerFamilies(t *testing.T) {
	root := filepath.Join(t.TempDir(), "not-created")
	var got composeLayoutFixture
	if err := conduit.ComposeLayout(root, &got); err != nil {
		t.Fatal(err)
	}

	checks := map[string]string{
		"root": got.Root.Path(), "before": got.Before.Path(), "after": got.After.Path(),
		"junction dir":  got.Group.Branch.Dir.Path(),
		"junction file": got.Group.Branch.File.Path(),
		"executable":    got.Group.Branch.Exec.Path(),
		"format":        got.Group.Branch.JSON.Path(), "template": got.Group.Branch.Text.Path(),
		"any link": got.Group.Branch.Link.Path(), "file link": got.Group.Branch.FileLink.Path(),
		"dir link": got.Group.Branch.DirLink.Path(), "dir slot": got.Group.Branch.Slot.Path(),
		"file slot": got.Group.Branch.FileSlot.Path(), "link slot": got.Group.Branch.LinkSlot.Path(),
		"nested junction": got.Group.Nested.Value.Path(),
	}
	want := map[string]string{
		"root": root, "before": filepath.Join(root, "before"), "after": filepath.Join(root, "after"),
		"junction dir":    filepath.Join(root, "group", "branch"),
		"junction file":   filepath.Join(root, "group", "branch", "nested", "data.txt"),
		"executable":      filepath.Join(root, "group", "branch", "bin", "tool"),
		"format":          filepath.Join(root, "group", "branch", "config.json"),
		"template":        filepath.Join(root, "group", "branch", "readme.txt"),
		"any link":        filepath.Join(root, "group", "branch", "current"),
		"file link":       filepath.Join(root, "group", "branch", "file-current"),
		"dir link":        filepath.Join(root, "group", "branch", "dir-current"),
		"dir slot":        filepath.Join(root, "group", "branch", "items"),
		"file slot":       filepath.Join(root, "group", "branch", "documents"),
		"link slot":       filepath.Join(root, "group", "branch", "links"),
		"nested junction": filepath.Join(root, "group", "deep", "value"),
	}
	for name, path := range want {
		if checks[name] != path {
			t.Errorf("%s path = %q, want %q", name, checks[name], path)
		}
	}
	base, ok := got.Group.Branch.File.ComposedBaseDir()
	if !ok || base.Path() != root {
		t.Fatalf("nested file base = %q, present %v; want root %q", base.Path(), ok, root)
	}
	if declared, ok := got.Group.Branch.File.DeclaredPath(); !ok || declared != "nested/data.txt" {
		t.Fatalf("nested file declared path = %q, present %v", declared, ok)
	}
	slotBase, ok := got.Group.Branch.Slot.Root().ComposedBaseDir()
	if !ok || slotBase.Path() != root {
		t.Fatalf("nested slot base = %q, present %v; want root %q", slotBase.Path(), ok, root)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("composition touched the filesystem: stat error = %v", err)
	}
}

func TestComposeLayoutResetsCarrierStateAndSlotCaches(t *testing.T) {
	first, second := filepath.Join(t.TempDir(), "first"), filepath.Join(t.TempDir(), "second")
	var got struct {
		Link layout.Link                 `conduit:"any-link" path:"link"`
		JSON formats.JSONFile[int]       `conduit:"format" path:"data.json"`
		Text layout.TextTemplate[string] `conduit:"template" path:"text"`
		Slot layout.Slot[layout.File]    `conduit:"dir-slot" path:"slot"`
	}
	if err := conduit.ComposeLayout(first, &got); err != nil {
		t.Fatal(err)
	}
	got.Link.SetTarget("cached")
	got.JSON.Set(42)
	got.Text.SetContext("cached")
	old := layout.NewFile("old")
	if err := got.Slot.Put("old", &old); err != nil {
		t.Fatal(err)
	}
	if err := conduit.ComposeLayout(second, &got); err != nil {
		t.Fatal(err)
	}
	if got.Link.Path() != filepath.Join(second, "link") || got.Link.HasTarget() || got.Link.MemoryState() != layout.MemoryUnknown {
		t.Fatalf("link was not rebound and reset: path=%q target=%v state=%v", got.Link.Path(), got.Link.HasTarget(), got.Link.MemoryState())
	}
	if got.JSON.Path() != filepath.Join(second, "data.json") || got.JSON.HasContent() || got.JSON.MemoryState() != layout.MemoryUnknown {
		t.Fatalf("format was not rebound and reset: path=%q content=%v state=%v", got.JSON.Path(), got.JSON.HasContent(), got.JSON.MemoryState())
	}
	if got.Text.Path() != filepath.Join(second, "text") || got.Text.HasContext() || got.Text.HasContent() {
		t.Fatalf("template was not rebound and reset: path=%q context=%v content=%v", got.Text.Path(), got.Text.HasContext(), got.Text.HasContent())
	}
	if got.Slot.Path() != filepath.Join(second, "slot") || got.Slot.Len() != 0 {
		t.Fatalf("slot was not rebound and cleared: path=%q len=%d", got.Slot.Path(), got.Slot.Len())
	}
}

func TestComposeLayoutResetsAllFileRoleStateAndPreservesMetadata(t *testing.T) {
	root := filepath.Join(t.TempDir(), "source-root")
	probe := &composeLayoutProbe{}
	var got struct {
		Exec     layout.Exec                 `conduit:"file" path:"bin/tool"`
		JSON     formats.JSONFile[int]       `conduit:"file" path:"config/data.json"`
		Template layout.TextTemplate[string] `conduit:"file" path:"docs/readme.txt"`
		Probe    composeLayoutProbe          `conduit:"file" path:"wrapped/result"`
	}
	got.JSON.Set(1)
	got.Template.Set("old content")
	got.Template.SetContext("old context")
	got.Probe = *probe
	if err := conduit.ComposeLayout(root, &got); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		name, path, declared string
		base                 string
	}{
		{"exec", got.Exec.Path(), "bin/tool", root},
		{"json", got.JSON.Path(), "config/data.json", root},
		{"template", got.Template.Path(), "docs/readme.txt", root},
		{"wrapper", got.Probe.Path(), "wrapped/result", root},
	} {
		if want := filepath.Join(root, filepath.FromSlash(check.declared)); check.path != want {
			t.Errorf("%s path = %q, want %q", check.name, check.path, want)
		}
		var value interface{ ComposedBaseDir() (layout.Dir, bool) }
		switch check.name {
		case "exec":
			value = &got.Exec
		case "json":
			value = &got.JSON
		case "template":
			value = &got.Template
		case "wrapper":
			value = &got.Probe
		}
		base, ok := value.ComposedBaseDir()
		if !ok || base.Path() != check.base {
			t.Errorf("%s base = %q, %t; want %q", check.name, base.Path(), ok, check.base)
		}
	}
	if got.JSON.HasContent() || got.JSON.MemoryState() != layout.MemoryUnknown || got.Template.HasContent() || got.Template.HasContext() {
		t.Fatal("typed content or template context survived binding")
	}
	for name, declared := range map[string]string{"exec": "bin/tool", "json": "config/data.json", "template": "docs/readme.txt", "wrapper": "wrapped/result"} {
		var value interface{ DeclaredPath() (string, bool) }
		switch name {
		case "exec":
			value = &got.Exec
		case "json":
			value = &got.JSON
		case "template":
			value = &got.Template
		case "wrapper":
			value = &got.Probe
		}
		if actual, ok := value.DeclaredPath(); !ok || actual != declared {
			t.Errorf("%s declared path = %q, %t; want raw %q", name, actual, ok, declared)
		}
	}
	if got.Probe.calls != 1 {
		t.Fatalf("wrapper ComposePath calls = %d, want 1", got.Probe.calls)
	}
}

func TestComposeLayoutPathValidation(t *testing.T) {
	root := t.TempDir()
	var unsafe struct {
		Good  layout.File `conduit:"file" path:"good"`
		Bad   layout.File `conduit:"file" path:"../escape"`
		Later layout.File `conduit:"file" path:"later"`
	}
	if err := conduit.ComposeLayout(root, &unsafe); err == nil {
		t.Fatal("expected escaping path to be rejected")
	}
	if unsafe.Good.Path() != filepath.Join(root, "good") {
		t.Fatalf("valid declaration before error was not bound: %q", unsafe.Good.Path())
	}

}

func TestComposeLayoutSlotMemberUsesNewGrammar(t *testing.T) {
	root := filepath.Join(t.TempDir(), "source")
	type member struct {
		File layout.File `conduit:"file" path:"member.txt"`
	}
	var got struct {
		Source layout.Slot[member] `conduit:"dir-slot" path:"members"`
	}
	if err := conduit.ComposeLayout(root, &got); err != nil {
		t.Fatal(err)
	}
	item, err := got.Source.At("one")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "members", "one", "member.txt")
	if item.File.Path() != want {
		t.Fatalf("legacy member path = %q, want %q", item.File.Path(), want)
	}
	if base, ok := item.File.ComposedBaseDir(); !ok || base.Path() != root {
		t.Fatalf("legacy member base = %q, %t; want original root %q", base.Path(), ok, root)
	}
	if declared, ok := item.File.DeclaredPath(); !ok || declared != "member.txt" {
		t.Fatalf("legacy member declared path = %q, %t", declared, ok)
	}
}

func TestComposeLayoutEmptyAndDotFragments(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	var got struct {
		EmptyJunction struct {
			EmptyHandler layout.File `conduit:"file" path:""`
			DotHandler   layout.File `conduit:"file" path:"."`
		} `conduit:"junction" path:""`
		DotJunction struct {
			Leaf layout.File `conduit:"file" path:"leaf"`
		} `conduit:"junction" path:"."`
	}
	if err := conduit.ComposeLayout(root, &got); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct{ name, got, want string }{
		{"empty fragment handler", got.EmptyJunction.EmptyHandler.Path(), filepath.Join(root, "")},
		{"dot fragment handler", got.EmptyJunction.DotHandler.Path(), filepath.Join(root, ".")},
		{"dot junction descendant", got.DotJunction.Leaf.Path(), filepath.Join(root, "leaf")},
	} {
		if check.got != check.want {
			t.Errorf("%s path = %q, want %q", check.name, check.got, check.want)
		}
	}

	var missingPath struct {
		Leaf layout.File `conduit:"file"`
	}
	if err := conduit.ComposeLayout(root, &missingPath); err == nil {
		t.Fatal("expected missing path feature to fail")
	}
	var missingJunction struct {
		Nested struct{} `conduit:"junction"`
	}
	if err := conduit.ComposeLayout(root, &missingJunction); err == nil {
		t.Fatal("expected missing junction path feature to fail")
	}
}

func TestComposeLayoutRejectsAbsoluteFragmentsAndAllowsContainedParentSegments(t *testing.T) {
	root := t.TempDir()
	absolutePath := filepath.Join(t.TempDir(), "absolute")
	tag := `conduit:"file" path:` + strconv.Quote(absolutePath)
	leaf := reflect.StructOf([]reflect.StructField{{Name: "Leaf", Type: reflect.TypeOf(layout.File{}), Tag: reflect.StructTag(tag)}})
	absoluteType := reflect.StructOf([]reflect.StructField{{Name: "Nested", Type: leaf, Tag: `conduit:"junction" path:"nested"`}})
	absolute := reflect.New(absoluteType).Interface()
	if err := conduit.ComposeLayout(root, absolute); err == nil {
		t.Fatal("expected absolute declaration path to fail")
	}
	var innerParent struct {
		Nested struct {
			Leaf layout.File `conduit:"file" path:"../sibling/file"`
		} `conduit:"junction" path:"nested"`
	}
	if err := conduit.ComposeLayout(root, &innerParent); err != nil {
		t.Fatalf("contained inner parent segment rejected: %v", err)
	}
	if want := filepath.Join(root, "sibling", "file"); innerParent.Nested.Leaf.Path() != want {
		t.Fatalf("contained path = %q, want %q", innerParent.Nested.Leaf.Path(), want)
	}
}

func TestComposeLayoutLeavesLaterFieldsUntouchedAfterPathError(t *testing.T) {
	var got struct {
		Bad   layout.File `conduit:"file" path:"../escape"`
		Later layout.File `conduit:"file" path:"later"`
	}
	got.Later = layout.NewFile("sentinel")
	if err := conduit.ComposeLayout(t.TempDir(), &got); err == nil {
		t.Fatal("expected escaping path to fail")
	}
	if got.Later.Path() != "sentinel" {
		t.Fatalf("later field was touched after failure: %q", got.Later.Path())
	}
}

func TestComposeLayoutRejectsInvalidRootsAndAdmissionWithoutCallingCarriers(t *testing.T) {
	probe := &composeLayoutProbe{}
	var accepted struct {
		File *composeLayoutProbe `conduit:"file" path:"file"`
	}
	accepted.File = probe
	for _, target := range []any{nil, accepted, new(int), (*struct{})(nil)} {
		if err := conduit.ComposeLayout(t.TempDir(), target); err == nil {
			t.Errorf("ComposeLayout(%T) succeeded, want invalid root failure", target)
		}
	}
	var rejected struct {
		Probe *composeLayoutProbe `conduit:"file" path:"file"`
	}
	rejected.Probe = probe
	if err := conduit.ComposeLayout(t.TempDir(), &rejected); err == nil {
		t.Fatal("expected an inadmissible declaration to fail")
	}
	if probe.calls != 0 {
		t.Fatalf("carrier binding called before validation: %d calls", probe.calls)
	}
}

func TestComposeLayoutMembershipWithoutBindingReceiverFailsBeforeMethodCall(t *testing.T) {
	var got struct {
		File composeLayoutMembershipOnly `conduit:"file" path:"file"`
	}
	called := 0
	got.File.calls = &called
	// The embedded File supplies the declared role membership, but this wrapper
	// deliberately does not implement the complete composition receiver contract.
	if err := conduit.ComposeLayout(t.TempDir(), &got); err == nil {
		t.Fatal("expected membership without a binding receiver to fail")
	}
	if called != 0 {
		t.Fatalf("receiver method called despite failed admission: %d", called)
	}
}

func TestComposeLayoutDirectMembershipWithoutBindingReceiverFails(t *testing.T) {
	calls := 0
	value := composeLayoutMembershipOnly{calls: &calls}
	if err := conduit.ComposeLayout(t.TempDir(), &value); err == nil {
		t.Fatal("expected missing binding receiver error")
	}
	if calls != 0 {
		t.Fatal("called ComposePath without a binding receiver")
	}
}

func TestComposeLayoutEmptyJunctionIsInertButLeafEnsureCreatesParents(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	var got struct {
		Empty struct{}    `conduit:"junction" path:"empty"`
		Leaf  layout.File `conduit:"file" path:"nested/leaf"`
	}
	if err := conduit.ComposeLayout(root, &got); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatalf("empty junction materialized filesystem: %v", err)
	}
	if err := got.Leaf.Ensure(layout.DefaultContext()); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(got.Leaf.Path()); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("leaf Ensure did not create file: info=%v err=%v", info, err)
	}
}

func TestComposeLayoutRejectsEmptyRootButAllowsExplicitDotAndEmptyFieldTag(t *testing.T) {
	type tree struct {
		Root layout.Dir  `conduit:"dir" path:""`
		Leaf layout.File `conduit:"file" path:"leaf.txt"`
	}
	for _, bad := range []string{"", "   "} {
		var l tree
		if err := conduit.ComposeLayout(bad, &l); err == nil {
			t.Fatalf("ComposeLayout(%q) succeeded, want error", bad)
		}
	}

	var dot tree
	if err := conduit.ComposeLayout(".", &dot); err != nil {
		t.Fatalf("ComposeLayout(\".\") error = %v", err)
	}
	if dot.Root.Path() != "." || dot.Leaf.Path() != "leaf.txt" {
		t.Fatalf("ComposeLayout(\".\") paths = %q, %q", dot.Root.Path(), dot.Leaf.Path())
	}

	root := t.TempDir()
	var full tree
	if err := conduit.ComposeLayout(root, &full); err != nil {
		t.Fatalf("ComposeLayout(root) with path:\"\" field tag error = %v", err)
	}
	if full.Root.Path() != root {
		t.Fatalf("empty field tag path = %q, want %q", full.Root.Path(), root)
	}
}
