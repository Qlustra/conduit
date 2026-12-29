package recipe_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qlustra/conduit/formats"
	"github.com/qlustra/conduit/layout"
	"github.com/qlustra/conduit/policy"
	"github.com/qlustra/conduit/recipe"
	"github.com/qlustra/conduit/scope"
)

type panicValidatingManifest struct {
	formats.JSONFile[map[string]any]
}

func (*panicValidatingManifest) Validate(layout.ValidateOptions) error {
	panic("Detect must never invoke Validate")
}

type detectProjectLayout struct {
	MarkerDir layout.Dir              `conduit:"dir,marker" path:".project" scope:"primary"`
	Manifest  panicValidatingManifest `conduit:"format,marker" path:"project.json" scope:"secondary"`
	Link      layout.Link             `conduit:"any-link" path:"latest"`
}

func TestDetectExactAnyAllAndZeroValidation(t *testing.T) {
	root := t.TempDir()

	// Empty dir -> clean miss (err == nil, Matched == false).
	out, err := recipe.Detect[detectProjectLayout](root, recipe.DetectOptions{})
	if err != nil || out.Matched || out.BrokenBoundary || len(out.Signals) != 2 {
		t.Fatalf("empty dir: out=%+v err=%v", out, err)
	}

	// Write malformed JSON at project.json -> Detect never decodes or validates,
	// so physical presence matches under DetectAny.
	if err := os.WriteFile(filepath.Join(root, "project.json"), []byte("{not valid json"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Detect[detectProjectLayout](root, recipe.DetectOptions{Match: recipe.DetectAny})
	if err != nil || !out.Matched || out.Root != root || out.BrokenBoundary {
		t.Fatalf("malformed file DetectAny: out=%+v err=%v", out, err)
	}

	// Under DetectAll, missing .project dir yields clean miss.
	out, err = recipe.Detect[detectProjectLayout](root, recipe.DetectOptions{Match: recipe.DetectAll})
	if err != nil || out.Matched || out.BrokenBoundary {
		t.Fatalf("partial DetectAll: out=%+v err=%v", out, err)
	}

	// Add .project dir -> DetectAll matches.
	if err := os.Mkdir(filepath.Join(root, ".project"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Detect[detectProjectLayout](root, recipe.DetectOptions{Match: recipe.DetectAll})
	if err != nil || !out.Matched || out.Root != root {
		t.Fatalf("complete DetectAll: out=%+v err=%v", out, err)
	}
}

func TestDetectWalkUpwardAndBrokenNearerBoundary(t *testing.T) {
	outer := t.TempDir()
	if err := os.Mkdir(filepath.Join(outer, ".project"), 0o755); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(outer, "sub", "deep")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	// Clean upward walk finds outer project root.
	out, err := recipe.Detect[detectProjectLayout](nested, recipe.DetectOptions{
		Search: recipe.DetectWalkUpward,
	})
	if err != nil || !out.Matched || out.Root != outer || out.BrokenBoundary {
		t.Fatalf("walk upward clean: out=%+v err=%v", out, err)
	}

	// Place a regular file named ".project" in outer/sub (wrong kind for dir marker).
	// Upward search MUST stop at outer/sub and report ErrBrokenBoundary rather
	// than silently escaping to outer!
	brokenDir := filepath.Join(outer, "sub")
	if err := os.WriteFile(filepath.Join(brokenDir, ".project"), []byte("oops"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Detect[detectProjectLayout](nested, recipe.DetectOptions{
		Search: recipe.DetectWalkUpward,
	})
	if !errors.Is(err, recipe.ErrBrokenBoundary) || out.Matched || !out.BrokenBoundary || out.Root != brokenDir {
		t.Fatalf("broken nearer boundary: out=%+v err=%v", out, err)
	}
	if len(out.Signals) == 0 || !out.Signals[0].WrongKind {
		t.Fatalf("expected WrongKind on first signal, got %+v", out.Signals)
	}
}

func TestDetectLinkMarkerAndScopeFiltering(t *testing.T) {
	type linkLayout struct {
		Marker layout.Link `conduit:"any-link,marker" path:"marker-link"`
	}
	root := t.TempDir()
	// Dangling symlink is still a valid physical symlink marker!
	if err := os.Symlink("nonexistent-target", filepath.Join(root, "marker-link")); err != nil {
		t.Fatal(err)
	}
	out, err := recipe.Detect[linkLayout](root, recipe.DetectOptions{})
	if err != nil || !out.Matched || out.Root != root {
		t.Fatalf("dangling link marker: out=%+v err=%v", out, err)
	}

	// Scope narrows which markers participate in Detect.
	root2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(root2, "project.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Detect[detectProjectLayout](root2, recipe.DetectOptions{
		Context: layout.Context{Scope: scope.Has("primary")},
	})
	if err != nil || out.Matched || len(out.Signals) != 1 {
		t.Fatalf("scoped primary only: out=%+v err=%v", out, err)
	}
	out, err = recipe.Detect[detectProjectLayout](root2, recipe.DetectOptions{
		Context: layout.Context{Scope: scope.Has("secondary")},
	})
	if err != nil || !out.Matched || len(out.Signals) != 1 {
		t.Fatalf("scoped secondary only: out=%+v err=%v", out, err)
	}
}

func TestDetectValidationErrors(t *testing.T) {
	type noMarkerLayout struct {
		Dir layout.Dir `conduit:"dir" path:"."`
	}
	if _, err := recipe.Detect[noMarkerLayout](t.TempDir(), recipe.DetectOptions{}); err == nil || !strings.Contains(err.Error(), "no marker") {
		t.Fatalf("no markers err = %v", err)
	}
	if _, err := recipe.Detect[detectProjectLayout]("", recipe.DetectOptions{}); err == nil {
		t.Fatal("expected error for empty root")
	}
	if _, err := recipe.Detect[detectProjectLayout](t.TempDir(), recipe.DetectOptions{
		Context: layout.Context{Scope: scope.Has("bad name")},
	}); err == nil {
		t.Fatal("expected error for invalid scope")
	}
	if _, err := recipe.Detect[detectProjectLayout](t.TempDir(), recipe.DetectOptions{
		Context: layout.Context{PathSafetyPolicy: policy.PathSafety(99)},
	}); err == nil {
		t.Fatal("expected error for invalid path safety policy")
	}
}
