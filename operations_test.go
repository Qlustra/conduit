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
)

var opFailure = errors.New("operation failure")

type renderFile struct {
	layout.File
	Name    string
	Calls   *[]string
	Content string
	Fail    bool
	Panic   bool
	Hidden  renderHidden `conduit:"file" path:"hidden"`
}
type renderHidden struct{ layout.File }

func (*renderHidden) Render() (string, error) { panic("terminal boundary violated") }
func (*renderHidden) SetRendered(string)      {}
func (f *renderFile) Render() (string, error) {
	if f.Calls != nil {
		*f.Calls = append(*f.Calls, f.Name)
	}
	if f.Panic {
		panic("render panic")
	}
	if f.Fail {
		return "discard", opFailure
	}
	return "custom-" + f.Name, nil
}
func (f *renderFile) Template() string                      { panic("custom must win") }
func (f *renderFile) RenderTemplate(string) (string, error) { panic("custom must win") }
func (f *renderFile) SetRendered(s string)                  { f.Content = s }

type templateFile struct {
	layout.File
	Content string
	Fail    bool
}

type panicSetter struct{ layout.File }

func (*panicSetter) Render() (string, error) { return "output", nil }
func (*panicSetter) SetRendered(string)      { panic("setter panic") }

type reportingValidator struct{ layout.File }

func (v *reportingValidator) Validate(opts layout.ValidateOptions) error {
	if opts.Reporter != nil {
		opts.Reporter.Record(layout.Entry{Op: layout.OpValidate, Path: v.Path(), Result: layout.EffectApplied})
	}
	return nil
}

func TestSetterPanicAndCustomValidationDetails(t *testing.T) {
	root := t.TempDir()
	f := &panicSetter{}
	f.ComposePath(filepath.Join(root, "file"))
	report := &layout.Report{}
	result, err := conduit.Render(f, layout.Context{Reporter: report})
	if result != layout.CompletionIncomplete || err == nil || !strings.Contains(err.Error(), "setter panic") || report.Len() != 1 || report.Entries()[0].Result != layout.EffectFailed {
		t.Fatalf("%v %v %#v", result, err, report.Entries())
	}
	v := &reportingValidator{}
	v.ComposePath(filepath.Join(root, "validator"))
	report = &layout.Report{}
	ctx := layout.DefaultContext()
	ctx.Reporter = report
	result, err = conduit.Validate(v, ctx)
	if result != layout.CompletionComplete || err != nil || report.Len() != 2 || report.Entries()[1].Result != layout.ValidateOK {
		t.Fatalf("%v %v %#v", result, err, report.Entries())
	}
}

func (*templateFile) Template() string { return "template" }
func (f *templateFile) RenderTemplate(s string) (string, error) {
	if f.Fail {
		return "discard", opFailure
	}
	return s + "-result", nil
}
func (f *templateFile) SetRendered(s string) { f.Content = s }

type validateFile struct {
	layout.File
	Calls        *[]string
	Name         string
	Fail         bool
	Panic        bool
	ReporterSeen bool
}

func (f *validateFile) Validate(o layout.ValidateOptions) error {
	if f.Calls != nil {
		*f.Calls = append(*f.Calls, f.Name)
	}
	f.ReporterSeen = o.Reporter != nil
	if f.Panic {
		panic("validate panic")
	}
	if f.Fail {
		return opFailure
	}
	return nil
}

type renderChild struct {
	File renderFile `conduit:"file" path:"member"`
}
type renderNested struct {
	Children layout.Slot[renderChild] `conduit:"dir-slot" path:"nested"`
}

type pathlessRender struct {
	layout.File
	Content string
}

func (*pathlessRender) Path(int) string         { return "" }
func (*pathlessRender) Render() (string, error) { return "pathless", nil }
func (f *pathlessRender) SetRendered(s string)  { f.Content = s }

type validateChild struct {
	File validateFile `conduit:"file" path:"file"`
}
type validateNested struct {
	Children layout.Slot[validateChild] `conduit:"dir-slot" path:"children"`
}

func TestCachedDirectAndPathlessSubjects(t *testing.T) {
	var slot layout.FileSlot[renderFile]
	f := &renderFile{Name: "direct"}
	if err := slot.Put("member", f); err != nil {
		t.Fatal(err)
	}
	result, err := conduit.Render(&slot, layout.Context{})
	if result != layout.CompletionComplete || err != nil || f.Content != "custom-direct" {
		t.Fatalf("%v %v %q", result, err, f.Content)
	}
	p := &pathlessRender{}
	report := &layout.Report{}
	result, err = conduit.Render(p, layout.Context{Reporter: report})
	if result != layout.CompletionComplete || err != nil || p.Content != "pathless" || report.Len() != 0 {
		t.Fatalf("%v %v %q %v", result, err, p.Content, report.Entries())
	}
	var outer layout.Slot[validateNested]
	nested := &validateNested{}
	child := &validateChild{}
	if err := nested.Children.Put("child", child); err != nil {
		t.Fatal(err)
	}
	if err := outer.Put("nested", nested); err != nil {
		t.Fatal(err)
	}
	child.File.ComposePath(filepath.Join(t.TempDir(), "child"))
	report = &layout.Report{}
	ctx := layout.DefaultContext()
	ctx.Reporter = report
	result, err = conduit.Validate(&outer, ctx)
	if result != layout.CompletionComplete || err != nil || !child.File.ReporterSeen || report.Len() != 1 {
		t.Fatalf("%v %v %#v", result, err, report.Entries())
	}
}

func TestRenderCachedPrecedenceAndFailure(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "disk-only"), 0755); err != nil {
		t.Fatal(err)
	}
	var calls []string
	var tree struct {
		First    renderFile                `conduit:"file" path:"first"`
		Template templateFile              `conduit:"file" path:"template"`
		Outer    layout.Slot[renderNested] `conduit:"dir-slot" path:"slots"`
		Last     renderFile                `conduit:"file" path:"last"`
	}
	if err := conduit.ComposeLayout(root, &tree); err != nil {
		t.Fatal(err)
	}
	tree.First.Name, tree.First.Calls = "first", &calls
	tree.Last.Name, tree.Last.Calls = "last", &calls
	child := &renderChild{}
	child.File.Name = "member"
	child.File.Calls = &calls
	child.File.Fail = true
	child.File.Content = "old"
	nested := &renderNested{}
	if err := nested.Children.Put("child", child); err != nil {
		t.Fatal(err)
	}
	if err := tree.Outer.Put("cached", nested); err != nil {
		t.Fatal(err)
	}
	report := &layout.Report{}
	completion, err := conduit.Render(&tree, layout.Context{Reporter: report})
	if completion != layout.CompletionIncomplete || !errors.Is(err, opFailure) {
		t.Fatalf("completion %v error %v", completion, err)
	}
	if !reflect.DeepEqual(calls, []string{"first", "member"}) || tree.First.Content != "custom-first" || tree.Template.Content != "template-result" || child.File.Content != "old" {
		t.Fatalf("calls %v first %q template %q child %q", calls, tree.First.Content, tree.Template.Content, child.File.Content)
	}
	if tree.Outer.Len() != 1 || nested.Children.Len() != 1 {
		t.Fatal("membership changed")
	}
	entries := report.Entries()
	if len(entries) != 3 || entries[2].Result != layout.EffectFailed || !errors.Is(entries[2].Err, opFailure) {
		t.Fatalf("entries %#v", entries)
	}
	if _, err := os.Stat(filepath.Join(root, "first")); !os.IsNotExist(err) {
		t.Fatalf("render wrote disk: %v", err)
	}
}

func TestRenderDirectFallbackAndPanicReport(t *testing.T) {
	tmpl := &templateFile{Content: "old", Fail: true}
	result, err := conduit.Render(tmpl, layout.Context{})
	if result != layout.CompletionIncomplete || !errors.Is(err, opFailure) || tmpl.Content != "old" {
		t.Fatalf("%v %v %q", result, err, tmpl.Content)
	}
	f := &renderFile{Panic: true}
	f.ComposePath(filepath.Join(t.TempDir(), "panic"))
	report := &layout.Report{}
	result, err = conduit.Render(f, layout.Context{Reporter: report})
	if result != layout.CompletionIncomplete || err == nil || !strings.Contains(err.Error(), "render panic") {
		t.Fatalf("%v %v", result, err)
	}
	entries := report.Entries()
	if len(entries) != 1 || entries[0].Result != layout.EffectFailed || entries[0].Err == nil {
		t.Fatalf("%#v", entries)
	}
}

func TestValidateFailFastReportingAndPolicy(t *testing.T) {
	var calls []string
	var tree struct {
		First validateFile `conduit:"file" path:"first"`
		Fail  validateFile `conduit:"file" path:"fail"`
		Last  validateFile `conduit:"file" path:"last"`
	}
	if err := conduit.ComposeLayout(t.TempDir(), &tree); err != nil {
		t.Fatal(err)
	}
	tree.First.Name, tree.First.Calls = "first", &calls
	tree.Fail.Name, tree.Fail.Calls, tree.Fail.Fail = "fail", &calls, true
	tree.Last.Name, tree.Last.Calls = "last", &calls
	report := &layout.Report{}
	ctx := layout.DefaultContext()
	ctx.Reporter = report
	result, err := conduit.Validate(&tree, ctx)
	if result != layout.CompletionIncomplete || !errors.Is(err, opFailure) || !reflect.DeepEqual(calls, []string{"first", "fail"}) || !tree.First.ReporterSeen {
		t.Fatalf("%v %v calls %v", result, err, calls)
	}
	entries := report.Entries()
	if len(entries) != 2 || entries[0].Result != layout.ValidateOK || entries[1].Result != layout.ValidateFailed {
		t.Fatalf("%#v", entries)
	}
	tree.Fail.Panic, tree.Fail.Fail = true, false
	report = &layout.Report{}
	ctx.Reporter = report
	result, err = conduit.Validate(&tree, ctx)
	if result != layout.CompletionIncomplete || err == nil || !strings.Contains(err.Error(), "validate panic") || len(report.Entries()) != 2 || report.Entries()[1].Err == nil {
		t.Fatalf("%v %v %#v", result, err, report.Entries())
	}
	calls = nil
	report = &layout.Report{}
	result, err = conduit.Validate(&tree, layout.Context{Reporter: report})
	if result != layout.CompletionIncomplete || err == nil || len(calls) != 0 || report.Len() != 0 {
		t.Fatalf("upfront invalid policy: %v %v calls=%v entries=%#v", result, err, calls, report.Entries())
	}
	file := layout.NewFile(filepath.Join(t.TempDir(), "file"))
	result, err = conduit.Validate(&file, layout.Context{})
	if result != layout.CompletionIncomplete || err == nil {
		t.Fatalf("invalid policy: %v %v", result, err)
	}
	result, err = conduit.Validate(&file, layout.DefaultContext())
	if result != layout.CompletionComplete || err != nil {
		t.Fatalf("valid policy: %v %v", result, err)
	}
}

func TestEmptyTraversalCompletes(t *testing.T) {
	var tree struct {
		Dir layout.Dir `conduit:"dir" path:"dir"`
	}
	result, err := conduit.Render(&tree, layout.Context{})
	if result != layout.CompletionComplete || err != nil {
		t.Fatalf("%v %v", result, err)
	}
}

func TestValidateForwardsPathSafety(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "actual"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "actual"), filepath.Join(root, "alias")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	file := layout.NewFile(filepath.Join(root, "alias", "file"))
	result, err := conduit.Validate(&file, layout.DefaultContext())
	if result != layout.CompletionIncomplete || err == nil {
		t.Fatalf("reject: %v %v", result, err)
	}
	ctx := layout.DefaultContext()
	ctx.PathSafetyPolicy = policy.FollowSymlinks
	result, err = conduit.Validate(&file, ctx)
	if result != layout.CompletionComplete || err != nil {
		t.Fatalf("follow: %v %v", result, err)
	}
}
