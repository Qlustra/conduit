package layout

import (
	"fmt"
	"strings"
	"testing"
)

func TestKnownMemoryStateQueries(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state MemoryState
		known bool
	}{
		{"unknown", MemoryUnknown, false},
		{"loaded", MemoryLoaded, true},
		{"synced", MemorySynced, true},
		{"dirty", MemoryDirty, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var f Format[string, stringCodec]
			var l Link
			f.setMemory(tc.state)
			l.setMemory(tc.state)
			if got := f.HasKnownMemoryState(); got != tc.known {
				t.Errorf("Format.HasKnownMemoryState() = %v, want %v", got, tc.known)
			}
			if got := l.HasKnownMemoryState(); got != tc.known {
				t.Errorf("Link.HasKnownMemoryState() = %v, want %v", got, tc.known)
			}
		})
	}
}

func TestMemoryStateQueriesAfterClearAndUnload(t *testing.T) {
	var f Format[string, stringCodec]
	var l Link
	for _, clear := range []struct {
		name string
		run  func()
	}{
		{"clear", func() { f.Clear(); l.ClearTarget() }},
		{"unload", func() { f.Unload(); l.Unload() }},
	} {
		t.Run(clear.name, func(t *testing.T) {
			f.Set("value")
			l.SetTarget("target")
			if !f.HasKnownMemoryState() || !l.HasKnownMemoryState() {
				t.Fatal("Set did not make memory state known")
			}
			clear.run()
			if f.MemoryState() != MemoryUnknown || l.MemoryState() != MemoryUnknown ||
				f.HasKnownMemoryState() || l.HasKnownMemoryState() || f.HasContent() || l.HasContent() {
				t.Fatal("clear or unload did not reset memory and content")
			}
		})
	}
}

func TestFormatSetDefaultOnlyWhenContentMissing(t *testing.T) {
	var f Format[string, textCodec]

	if applied := f.SetDefault("first"); !applied {
		t.Fatal("SetDefault() = false, want true")
	}
	if got := f.MustGet(); got != "first" {
		t.Fatalf("MustGet() = %q, want %q", got, "first")
	}
	if got := f.MemoryState(); got != MemoryDirty {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryDirty)
	}

	if applied := f.SetDefault("second"); applied {
		t.Fatal("SetDefault() = true, want false when content already exists")
	}
	if got := f.MustGet(); got != "first" {
		t.Fatalf("MustGet() after second default = %q, want %q", got, "first")
	}
}

func TestTextTemplateSetDefaultContextOnlyWhenContextMissing(t *testing.T) {
	var f TextTemplate[testRenderContext]

	if applied := f.SetDefaultContext(testRenderContext{Name: "first"}); !applied {
		t.Fatal("SetDefaultContext() = false, want true")
	}
	if got := f.MustContext().Name; got != "first" {
		t.Fatalf("MustContext().Name = %q, want %q", got, "first")
	}

	if applied := f.SetDefaultContext(testRenderContext{Name: "second"}); applied {
		t.Fatal("SetDefaultContext() = true, want false when context already exists")
	}
	if got := f.MustContext().Name; got != "first" {
		t.Fatalf("MustContext().Name after second default = %q, want %q", got, "first")
	}
}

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
