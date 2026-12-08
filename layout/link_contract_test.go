package layout

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLinkTypedConversionsAndTargets(t *testing.T) {
	base := t.TempDir()
	targetFile := filepath.Join(base, "target.txt")
	if err := os.WriteFile(targetFile, []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	targetDir := filepath.Join(base, "directory")
	if err := os.Mkdir(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name       string
		target     string
		wantTarget string
		wantFile   bool
	}{
		{name: "matching file", target: "target.txt", wantTarget: targetFile, wantFile: true},
		{name: "matching directory", target: "directory", wantTarget: targetDir},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			link := NewLink(filepath.Join(base, "link"))
			link.SetTarget(tc.target)
			if tc.wantFile {
				typed, err := link.AsFileLink(PathSafetyRejectSymlinkParents)
				if err != nil {
					t.Fatalf("AsFileLink() error = %v", err)
				}
				got, err := typed.TargetFile(PathSafetyRejectSymlinkParents)
				if err != nil {
					t.Fatalf("TargetFile() error = %v", err)
				}
				if got.Path() != tc.wantTarget {
					t.Errorf("TargetFile().Path() = %q, want %q", got.Path(), tc.wantTarget)
				}
				return
			}
			typed, err := link.AsDirLink(PathSafetyRejectSymlinkParents)
			if err != nil {
				t.Fatalf("AsDirLink() error = %v", err)
			}
			got, err := typed.TargetDir(PathSafetyRejectSymlinkParents)
			if err != nil {
				t.Fatalf("TargetDir() error = %v", err)
			}
			if got.Path() != tc.wantTarget {
				t.Errorf("TargetDir().Path() = %q, want %q", got.Path(), tc.wantTarget)
			}
		})
	}
}

func TestLinkTypedConversionsRejectMismatchedTargets(t *testing.T) {
	base := t.TempDir()
	filePath := filepath.Join(base, "file")
	if err := os.WriteFile(filePath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	dirPath := filepath.Join(base, "dir")
	if err := os.Mkdir(dirPath, 0o755); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name    string
		target  string
		convert func(Link) error
	}{
		{name: "directory as file", target: "dir", convert: func(link Link) error { _, err := link.AsFileLink(PathSafetyRejectSymlinkParents); return err }},
		{name: "file as directory", target: "file", convert: func(link Link) error { _, err := link.AsDirLink(PathSafetyRejectSymlinkParents); return err }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			link := NewLink(filepath.Join(base, "link"))
			link.SetTarget(tc.target)
			if err := tc.convert(link); err == nil {
				t.Fatal("conversion error = nil, want kind mismatch")
			}
		})
	}
}

func TestLinkTypedTargetMissingTargetErrorsAndPreservesCache(t *testing.T) {
	linkPath := filepath.Join(t.TempDir(), "link")
	link := NewLink(linkPath)
	typed, err := link.AsFileLink(PathSafetyRejectSymlinkParents)
	if err != nil {
		t.Fatalf("AsFileLink() without cached target error = %v", err)
	}
	if link.HasTarget() {
		t.Fatal("conversion without target changed cache")
	}
	if _, err := typed.TargetFile(PathSafetyRejectSymlinkParents); err == nil {
		t.Fatal("TargetFile() without cached target error = nil, want error")
	}

	link.SetTarget("missing.txt")
	before, _ := link.Target()
	typed, err = link.AsFileLink(PathSafetyRejectSymlinkParents)
	if err != nil {
		t.Fatalf("AsFileLink() for missing filesystem target error = %v", err)
	}
	got, targetErr := typed.TargetFile(PathSafetyRejectSymlinkParents)
	if targetErr != nil {
		t.Fatalf("TargetFile() for missing filesystem target error = %v", targetErr)
	}
	if want := filepath.Join(filepath.Dir(linkPath), "missing.txt"); got.Path() != want {
		t.Errorf("TargetFile().Path() = %q, want %q", got.Path(), want)
	}
	if after, ok := link.Target(); !ok || after != before {
		t.Errorf("target cache after typed lookup = (%q, %t), want (%q, true)", after, ok, before)
	}
	if link.MemoryState() != MemoryDirty {
		t.Errorf("MemoryState() after lookup = %v, want MemoryDirty", link.MemoryState())
	}
}

func TestLinkConversionAllowsMissingLinkWithoutCachedTarget(t *testing.T) {
	link := NewLink(filepath.Join(t.TempDir(), "missing-link"))
	if _, err := link.AsFileLink(PathSafetyRejectSymlinkParents); err != nil {
		t.Fatalf("AsFileLink() for missing link without cached target error = %v", err)
	}
	if link.Exists() {
		t.Fatal("conversion unexpectedly created the link path")
	}
}

func TestLinkValidationRequiresPathPolicyEvenWithoutTarget(t *testing.T) {
	for _, link := range []Link{{}, NewLink(filepath.Join(t.TempDir(), "missing"))} {
		for _, policy := range []PathSafetyPolicy{0, 99} {
			if err := link.Validate(ValidateOptions{PathSafetyPolicy: policy}); err == nil {
				t.Errorf("Validate accepted policy %d", policy)
			}
			if _, err := link.AsFileLink(policy); err == nil {
				t.Errorf("AsFileLink accepted policy %d", policy)
			}
			if _, err := link.AsDirLink(policy); err == nil {
				t.Errorf("AsDirLink accepted policy %d", policy)
			}
		}
		for _, policy := range []PathSafetyPolicy{PathSafetyRejectSymlinkParents, PathSafetyFollowSymlinks} {
			if err := link.Validate(ValidateOptions{PathSafetyPolicy: policy}); err != nil {
				t.Errorf("Validate(%d): %v", policy, err)
			}
			if _, err := link.AsFileLink(policy); err != nil {
				t.Errorf("AsFileLink(%d): %v", policy, err)
			}
			if _, err := link.AsDirLink(policy); err != nil {
				t.Errorf("AsDirLink(%d): %v", policy, err)
			}
		}
	}
}

func TestLinkTypedConversionAllowsMissingCachedTarget(t *testing.T) {
	link := NewLink(filepath.Join(t.TempDir(), "link"))
	link.SetTarget("missing.txt")
	if _, err := link.AsFileLink(PathSafetyRejectSymlinkParents); err != nil {
		t.Fatalf("AsFileLink() for cached missing target error = %v", err)
	}
	if got, ok := link.Target(); !ok || got != "missing.txt" {
		t.Errorf("cached target after failed conversion = (%q, %t), want (%q, true)", got, ok, "missing.txt")
	}
}

func TestLinkTypedConversionRejectsWrongLinkEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-a-link")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	link := NewLink(path)
	link.SetTarget("target")
	if _, err := link.AsFileLink(PathSafetyRejectSymlinkParents); err == nil {
		t.Fatal("AsFileLink() for existing non-link entry error = nil, want error")
	}
}

func TestTypedLinkRejectsSymlinkTargetLeaf(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(file, alias); err != nil {
		t.Fatal(err)
	}
	link := NewLink(filepath.Join(base, "link"))
	link.SetTarget("alias")
	if _, err := link.AsFileLink(PathSafetyRejectSymlinkParents); err == nil {
		t.Fatal("AsFileLink() for symlink target leaf error = nil, want error")
	}
}

func TestTypedLinkOptionsRejectSymlinkParentsByDefault(t *testing.T) {
	base := t.TempDir()
	real := filepath.Join(base, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(real, "target")
	if err := os.WriteFile(filePath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	link := NewLink(filepath.Join(base, "link"))
	link.SetTarget(filepath.Join("alias", "target"))

	if _, err := link.AsFileLink(PathSafetyRejectSymlinkParents); err == nil {
		t.Fatal("AsFileLink() with symlink parent under default policy error = nil, want error")
	}
	opts := PathSafetyFollowSymlinks
	if _, err := link.AsFileLink(opts); err != nil {
		t.Fatalf("AsFileLink() with follow-symlinks policy error = %v", err)
	}

	dirTarget := filepath.Join(real, "subdir")
	if err := os.Mkdir(dirTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	dirLink := NewLink(filepath.Join(base, "dir-link"))
	dirLink.SetTarget(filepath.Join("alias", "subdir"))
	if _, err := dirLink.AsDirLink(PathSafetyRejectSymlinkParents); err == nil {
		t.Fatal("AsDirLink() with symlink parent under default policy error = nil, want error")
	}
	if _, err := dirLink.AsDirLink(opts); err != nil {
		t.Fatalf("AsDirLink() with follow-symlinks policy error = %v", err)
	}
}

func TestLinkStatUsesBoundPath(t *testing.T) {
	base := t.TempDir()
	linkPath := filepath.Join(base, "link")
	if err := os.Symlink(filepath.Join(base, "dangling"), linkPath); err != nil {
		t.Fatal(err)
	}
	link := NewLink(linkPath)
	link.SetTarget("cached-but-different")

	info, err := link.Stat()
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	want, err := os.Lstat(linkPath)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(info, want) {
		t.Fatal("Stat() did not describe the filesystem entry at the bound link path")
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("Stat() mode = %v, want symlink entry (including dangling symlink)", info.Mode())
	}
	if cached, ok := link.Target(); !ok || cached != "cached-but-different" {
		t.Errorf("cached target after Stat() = (%q, %t), want unchanged", cached, ok)
	}
	if link.MemoryState() != MemoryDirty {
		t.Errorf("MemoryState() after Stat() = %v, want MemoryDirty", link.MemoryState())
	}
}

func TestTypedLinkStatUsesBoundLinkPath(t *testing.T) {
	base := t.TempDir()
	for _, tc := range []struct {
		name  string
		typed func(Link) (interface{ Stat() (os.FileInfo, error) }, error)
	}{
		{name: "file", typed: func(link Link) (interface{ Stat() (os.FileInfo, error) }, error) {
			return link.AsFileLink(PathSafetyRejectSymlinkParents)
		}},
		{name: "directory", typed: func(link Link) (interface{ Stat() (os.FileInfo, error) }, error) {
			return link.AsDirLink(PathSafetyRejectSymlinkParents)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(base, tc.name+"-link")
			link := NewLink(path)
			link.SetTarget("missing-target")
			typed, err := tc.typed(link)
			if err != nil {
				t.Fatalf("typed conversion error = %v", err)
			}
			if err := os.Symlink(filepath.Join(base, "dangling"), path); err != nil {
				t.Fatal(err)
			}
			info, err := typed.Stat()
			if err != nil {
				t.Fatalf("Stat() error = %v", err)
			}
			want, err := os.Lstat(path)
			if err != nil {
				t.Fatal(err)
			}
			if !os.SameFile(info, want) || info.Mode()&os.ModeSymlink == 0 {
				t.Errorf("Stat() info = %v, want Lstat info for symlink at %s", info, path)
			}
		})
	}
}
