package layout

import (
	"fmt"
	"strings"
	"testing"
)

type testRenderContext struct {
	Name  string
	Items []string
}

type testTemplateFile struct {
	TextTemplate[testRenderContext]
}

func (f *testTemplateFile) Render() (string, error) {
	ctx, ok := f.GetContext()
	if !ok {
		return "", fmt.Errorf("render context is not set")
	}

	return ctx.Name + ":" + strings.Join(ctx.Items, ","), nil
}

type testTemplatedFile struct {
	TextTemplate[testRenderContext]
}

func (f *testTemplatedFile) Template() string {
	return "{{ .Name }}:{{ range $i, $item := .Items }}{{ if $i }},{{ end }}{{ $item }}{{ end }}"
}

func TestTextTemplateRenderTemplateReportsTemplateErrors(t *testing.T) {
	var f testTemplatedFile
	f.SetContext(testRenderContext{Name: "root"})

	_, err := f.RenderTemplate("{{ .Missing }}")
	if err == nil {
		t.Fatal("RenderTemplate() error = nil, want non-nil")
	}
	if got := err.Error(); !strings.Contains(got, "can't evaluate field Missing") {
		t.Fatalf("RenderTemplate() error = %q, want message containing %q", got, "can't evaluate field Missing")
	}
}

func TestTextTemplateRenderAndSetRendered(t *testing.T) {
	var f testTemplatedFile
	f.SetContext(testRenderContext{Name: "built-in", Items: []string{"x", "y"}})
	got, err := f.RenderTemplate(f.Template())
	if err != nil {
		t.Fatalf("RenderTemplate() error = %v", err)
	}
	if got != "built-in:x,y" {
		t.Fatalf("RenderTemplate() = %q, want %q", got, "built-in:x,y")
	}
	f.SetRendered(got)
	if got := f.MustGet(); got != "built-in:x,y" {
		t.Fatalf("MustGet() = %q, want %q", got, "built-in:x,y")
	}
	if got := f.MemoryState(); got != MemoryDirty {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryDirty)
	}
}

func TestCustomRenderUsesTemplateContext(t *testing.T) {
	var file testTemplateFile
	file.SetContext(testRenderContext{Name: "custom", Items: []string{"a", "b"}})

	got, err := file.Render()
	if err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	if got != "custom:a,b" {
		t.Fatalf("Render() = %q, want %q", got, "custom:a,b")
	}
}

func TestCustomRenderRequiresContext(t *testing.T) {
	var file testTemplateFile
	_, err := file.Render()
	if err == nil || !strings.Contains(err.Error(), "render context is not set") {
		t.Fatalf("Render() error = %v, want missing context error", err)
	}
}
