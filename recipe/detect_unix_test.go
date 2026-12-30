//go:build unix

package recipe

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit/layout"
)

type fsBoundaryLayout struct {
	Marker layout.Dir `conduit:"dir,marker" path:".project"`
}

func TestDetectWalkUpwardDiscoverAcrossFilesystemBoundary(t *testing.T) {
	outer := t.TempDir()
	if err := os.Mkdir(filepath.Join(outer, ".project"), 0o755); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(outer, "mount", "sub")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	mountDir := filepath.Join(outer, "mount")

	orig := pathDevice
	t.Cleanup(func() { pathDevice = orig })
	pathDevice = func(path string) (uint64, bool, error) {
		switch path {
		case nested, mountDir:
			return 200, true, nil
		default:
			return 100, true, nil
		}
	}

	// Default DiscoverAcrossFilesystem=false stops cleanly before climbing from mountDir (dev 200) to outer (dev 100).
	out, err := Detect[fsBoundaryLayout](nested, DetectOptions{
		Context: layout.DefaultContext(),
		Search:  DetectWalkUpward,
	})
	if err != nil || out.Matched || out.BrokenBoundary {
		t.Fatalf("DiscoverAcrossFilesystem=false: out=%+v err=%v, want clean miss", out, err)
	}

	// Opting into DiscoverAcrossFilesystem=true crosses into outer and finds .project.
	out, err = Detect[fsBoundaryLayout](nested, DetectOptions{
		Context:                  layout.DefaultContext(),
		Search:                   DetectWalkUpward,
		DiscoverAcrossFilesystem: true,
	})
	if err != nil || !out.Matched || out.Root != outer {
		t.Fatalf("DiscoverAcrossFilesystem=true: out=%+v err=%v, want match at %s", out, err, outer)
	}
}
