package layout_test

import (
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit/internal/composition/binding"
	"github.com/qlustra/conduit/layout"
)

type bindingWrapper struct {
	layout.File
	calls int
}

func (w *bindingWrapper) ComposePath(path string) {
	w.calls++
	w.File.ComposePath(filepath.Join("wrapped", path))
}

type bindingContext struct{ Name string }

func TestBindingResetsAndAppliesNodeMetadata(t *testing.T) {
	f := layout.NewFile("old/path")
	binding.Bind(&f, binding.Binding{Path: filepath.Join("new", "path"), Base: "new", DeclaredPath: "configs/file"})
	if f.Path() != filepath.Join("new", "path") {
		t.Fatalf("path = %q", f.Path())
	}
	base, ok := f.ComposedBaseDir()
	if !ok || base.Path() != "new" {
		t.Fatalf("base = %q, %v", base.Path(), ok)
	}
	if path, ok := f.DeclaredPath(); !ok || path != "configs/file" {
		t.Fatalf("declared path = %q, %v", path, ok)
	}
}

func TestBindingForwardsToNamedSlotRoot(t *testing.T) {
	s := layout.Slot[layout.File]{}
	binding.Bind(&s, binding.Binding{Path: filepath.Join("slot", "path"), Base: "root", DeclaredPath: "artifacts"})
	if s.Path() != filepath.Join("slot", "path") {
		t.Fatalf("slot path = %q", s.Path())
	}
	base, ok := s.Root().ComposedBaseDir()
	if !ok || base.Path() != "root" {
		t.Fatalf("root base = %q, %v", base.Path(), ok)
	}
	if path, ok := s.Root().DeclaredPath(); !ok || path != "artifacts" {
		t.Fatalf("root declared path = %q, %v", path, ok)
	}
}

func TestBindingUsesWrapperComposePathThenInheritedMetadata(t *testing.T) {
	w := bindingWrapper{File: layout.NewFile("old")}
	binding.Bind(&w, binding.Binding{Path: "new", Base: "base", DeclaredPath: "declared"})
	if w.calls != 1 || w.Path() != filepath.Join("wrapped", "new") {
		t.Fatalf("wrapper calls/path = %d/%q", w.calls, w.Path())
	}
	base, ok := w.ComposedBaseDir()
	if !ok || base.Path() != "base" {
		t.Fatalf("base = %q, %v", base.Path(), ok)
	}
	if path, ok := w.DeclaredPath(); !ok || path != "declared" {
		t.Fatalf("declared path = %q, %v", path, ok)
	}
}

func TestBindingResetsFormatAndTemplateState(t *testing.T) {
	f := layout.Format[string, bindingTestCodec]{}
	f.Set("cached")
	binding.Bind(&f, binding.Binding{Path: "format", Base: "root", DeclaredPath: "format"})
	if _, ok := f.Get(); ok {
		t.Fatal("format cache survived rebind")
	}
	if path, ok := f.DeclaredPath(); !ok || path != "format" {
		t.Fatalf("format declared path = %q, %v", path, ok)
	}

	template := layout.TextTemplate[bindingContext]{}
	template.Set("cached")
	template.SetContext(bindingContext{Name: "old"})
	binding.Bind(&template, binding.Binding{Path: "template", Base: "root", DeclaredPath: "template"})
	if _, ok := template.Get(); ok {
		t.Fatal("template format cache survived rebind")
	}
	if _, ok := template.GetContext(); ok {
		t.Fatal("template context survived rebind")
	}
	if path, ok := template.DeclaredPath(); !ok || path != "template" {
		t.Fatalf("template declared path = %q, %v", path, ok)
	}
}

type bindingTestCodec struct{}

func (bindingTestCodec) Marshal(value string) ([]byte, error)  { return []byte(value), nil }
func (bindingTestCodec) Unmarshal(data []byte) (string, error) { return string(data), nil }

func TestBindingResetsLinkAndAllSlotCaches(t *testing.T) {
	link := layout.Link{}
	link.SetTarget("old")
	binding.Bind(&link, binding.Binding{Path: "link", Base: "root", DeclaredPath: "link"})
	if _, ok := link.Target(); ok {
		t.Fatal("link target survived rebind")
	}

	checkRoot := func(name string, root layout.Dir) {
		t.Helper()
		base, ok := root.ComposedBaseDir()
		if !ok || base.Path() != "root" {
			t.Errorf("%s root base = %q, %v", name, base.Path(), ok)
		}
		if path, ok := root.DeclaredPath(); !ok || path != name {
			t.Errorf("%s root declared path = %q, %v", name, path, ok)
		}
	}

	dirs := layout.Slot[layout.File]{}
	oldDir := layout.NewFile("old")
	if err := dirs.Put("old", &oldDir); err != nil {
		t.Fatal(err)
	}
	binding.Bind(&dirs, binding.Binding{Path: "dirs", Base: "root", DeclaredPath: "dirs"})
	if dirs.Len() != 0 {
		t.Error("directory slot cache survived rebind")
	}
	checkRoot("dirs", dirs.Root())

	files := layout.FileSlot[layout.File]{}
	oldFile := layout.NewFile("old")
	if err := files.Put("old", &oldFile); err != nil {
		t.Fatal(err)
	}
	binding.Bind(&files, binding.Binding{Path: "files", Base: "root", DeclaredPath: "files"})
	if files.Len() != 0 {
		t.Error("file slot cache survived rebind")
	}
	checkRoot("files", files.Root())

	links := layout.LinkSlot[layout.Link]{}
	if err := links.Put("old", &layout.Link{}); err != nil {
		t.Fatal(err)
	}
	binding.Bind(&links, binding.Binding{Path: "links", Base: "root", DeclaredPath: "links"})
	if links.Len() != 0 {
		t.Error("link slot cache survived rebind")
	}
	checkRoot("links", links.Root())
}
