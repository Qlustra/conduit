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
	out, err := recipe.Detect[detectProjectLayout](root, recipe.DetectOptions{
		Context: layout.DefaultContext(),
	})
	if err != nil || out.Matched || out.BrokenBoundary || len(out.Signals) != 2 {
		t.Fatalf("empty dir: out=%+v err=%v", out, err)
	}

	// Write malformed JSON at project.json -> Detect never decodes or validates,
	// so physical presence matches under DetectAny.
	if err := os.WriteFile(filepath.Join(root, "project.json"), []byte("{not valid json"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Detect[detectProjectLayout](root, recipe.DetectOptions{
		Context: layout.DefaultContext(),
		Match:   recipe.DetectAny,
	})
	if err != nil || !out.Matched || out.Root != root || out.BrokenBoundary {
		t.Fatalf("malformed file DetectAny: out=%+v err=%v", out, err)
	}

	// Under DetectAll, missing .project dir yields clean miss.
	out, err = recipe.Detect[detectProjectLayout](root, recipe.DetectOptions{
		Context: layout.DefaultContext(),
		Match:   recipe.DetectAll,
	})
	if err != nil || out.Matched || out.BrokenBoundary {
		t.Fatalf("partial DetectAll: out=%+v err=%v", out, err)
	}

	// Add .project dir -> DetectAll matches.
	if err := os.Mkdir(filepath.Join(root, ".project"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err = recipe.Detect[detectProjectLayout](root, recipe.DetectOptions{
		Context: layout.DefaultContext(),
		Match:   recipe.DetectAll,
	})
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
		Context: layout.DefaultContext(),
		Search:  recipe.DetectWalkUpward,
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
		Context: layout.DefaultContext(),
		Search:  recipe.DetectWalkUpward,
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
	out, err := recipe.Detect[linkLayout](root, recipe.DetectOptions{
		Context: layout.DefaultContext(),
	})
	if err != nil || !out.Matched || out.Root != root {
		t.Fatalf("dangling link marker: out=%+v err=%v", out, err)
	}

	// Scope narrows which markers participate in Detect.
	root2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(root2, "project.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	primaryCtx := layout.DefaultContext()
	primaryCtx.Scope = scope.Has("primary")
	out, err = recipe.Detect[detectProjectLayout](root2, recipe.DetectOptions{
		Context: primaryCtx,
	})
	if err != nil || out.Matched || len(out.Signals) != 1 {
		t.Fatalf("scoped primary only: out=%+v err=%v", out, err)
	}
	secondaryCtx := layout.DefaultContext()
	secondaryCtx.Scope = scope.Has("secondary")
	out, err = recipe.Detect[detectProjectLayout](root2, recipe.DetectOptions{
		Context: secondaryCtx,
	})
	if err != nil || !out.Matched || len(out.Signals) != 1 {
		t.Fatalf("scoped secondary only: out=%+v err=%v", out, err)
	}
}

func TestDetectValidationErrors(t *testing.T) {
	type noMarkerLayout struct {
		Dir layout.Dir `conduit:"dir" path:"."`
	}
	if _, err := recipe.Detect[noMarkerLayout](t.TempDir(), recipe.DetectOptions{
		Context: layout.DefaultContext(),
	}); err == nil || !strings.Contains(err.Error(), "no marker") {
		t.Fatalf("no markers err = %v", err)
	}
	if _, err := recipe.Detect[detectProjectLayout]("", recipe.DetectOptions{
		Context: layout.DefaultContext(),
	}); err == nil {
		t.Fatal("expected error for empty root")
	}
	if _, err := recipe.Detect[detectProjectLayout](t.TempDir(), recipe.DetectOptions{}); err == nil {
		t.Fatal("expected error for zero PathSafetyPolicy")
	}
	badScopeCtx := layout.DefaultContext()
	badScopeCtx.Scope = scope.Has("bad name")
	if _, err := recipe.Detect[detectProjectLayout](t.TempDir(), recipe.DetectOptions{
		Context: badScopeCtx,
	}); err == nil {
		t.Fatal("expected error for invalid scope")
	}
	if _, err := recipe.Detect[detectProjectLayout](t.TempDir(), recipe.DetectOptions{
		Context: layout.Context{PathSafetyPolicy: policy.PathSafety(99)},
	}); err == nil {
		t.Fatal("expected error for invalid path safety policy")
	}
	if _, err := recipe.Detect[detectProjectLayout](t.TempDir(), recipe.DetectOptions{
		Context:     layout.DefaultContext(),
		Search:      recipe.DetectExact,
		CeilingDirs: []string{t.TempDir()},
	}); err == nil {
		t.Fatal("expected error for CeilingDirs with DetectExact")
	}
	if _, err := recipe.Detect[detectProjectLayout](t.TempDir(), recipe.DetectOptions{
		Context:                  layout.DefaultContext(),
		Search:                   recipe.DetectExact,
		DiscoverAcrossFilesystem: true,
	}); err == nil {
		t.Fatal("expected error for DiscoverAcrossFilesystem with DetectExact")
	}
}

func TestDetectCeilingDirs(t *testing.T) {
	outer := t.TempDir()
	if err := os.Mkdir(filepath.Join(outer, ".project"), 0o755); err != nil {
		t.Fatal(err)
	}
	middle := filepath.Join(outer, "middle")
	nested := filepath.Join(middle, "deep")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	// Stopping at outer prevents inspecting outer's .project marker.
	// Also include a non-existent portable deny-list entry to verify it is allowed.
	missingCeiling := filepath.Join(outer, "does-not-exist-on-this-host")
	out, err := recipe.Detect[detectProjectLayout](nested, recipe.DetectOptions{
		Context:     layout.DefaultContext(),
		Search:      recipe.DetectWalkUpward,
		CeilingDirs: []string{missingCeiling, outer},
	})
	if err != nil || out.Matched || out.BrokenBoundary {
		t.Fatalf("ceiling at outer: out=%+v err=%v, want clean miss", out, err)
	}

	// Starting root equal to a ceiling directory is rejected as contradictory.
	if _, err := recipe.Detect[detectProjectLayout](outer, recipe.DetectOptions{
		Context:     layout.DefaultContext(),
		Search:      recipe.DetectWalkUpward,
		CeilingDirs: []string{outer},
	}); err == nil {
		t.Fatal("expected error when starting root equals ceiling directory")
	}

	// Empty/whitespace ceiling entry is rejected.
	if _, err := recipe.Detect[detectProjectLayout](nested, recipe.DetectOptions{
		Context:     layout.DefaultContext(),
		Search:      recipe.DetectWalkUpward,
		CeilingDirs: []string{"   "},
	}); err == nil {
		t.Fatal("expected error for whitespace ceiling entry")
	}

	// Symlink leaf ceiling is unconditionally rejected even under FollowSymlinks.
	linkCeiling := filepath.Join(outer, "link-ceiling")
	if err := os.Symlink(middle, linkCeiling); err != nil {
		t.Fatal(err)
	}
	followCtx := layout.DefaultContext()
	followCtx.PathSafetyPolicy = policy.FollowSymlinks
	if _, err := recipe.Detect[detectProjectLayout](nested, recipe.DetectOptions{
		Context:     followCtx,
		Search:      recipe.DetectWalkUpward,
		CeilingDirs: []string{linkCeiling},
	}); err == nil {
		t.Fatal("expected error for symlink leaf ceiling even under FollowSymlinks")
	}

	// Regular file ceiling is rejected.
	fileCeiling := filepath.Join(outer, "not-a-dir")
	if err := os.WriteFile(fileCeiling, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := recipe.Detect[detectProjectLayout](nested, recipe.DetectOptions{
		Context:     layout.DefaultContext(),
		Search:      recipe.DetectWalkUpward,
		CeilingDirs: []string{fileCeiling},
	}); err == nil {
		t.Fatal("expected error for regular file ceiling")
	}

	// Ceiling with a symlink parent is rejected under RejectSymlinkParents,
	// and permitted under FollowSymlinks when the ceiling leaf is a real dir.
	ceilingThroughAlias := filepath.Join(linkCeiling, "deep")
	if _, err := recipe.Detect[detectProjectLayout](middle, recipe.DetectOptions{
		Context:     layout.DefaultContext(),
		Search:      recipe.DetectWalkUpward,
		CeilingDirs: []string{ceilingThroughAlias},
	}); err == nil {
		t.Fatal("expected error for ceiling with symlink parent under RejectSymlinkParents")
	}
	if _, err := recipe.Detect[detectProjectLayout](middle, recipe.DetectOptions{
		Context:     followCtx,
		Search:      recipe.DetectWalkUpward,
		CeilingDirs: []string{ceilingThroughAlias},
	}); err != nil {
		t.Fatalf("expected FollowSymlinks to accept real-dir ceiling with symlink parent, got %v", err)
	}
}
