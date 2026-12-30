package layout

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit/policy"
)

func TestLinkComposeAndTypedTargets(t *testing.T) {
	type project struct {
		Root   Dir      `conduit:"dir" path:"."`
		Readme FileLink `conduit:"file-link" path:"README.link"`
		Assets DirLink  `conduit:"dir-link" path:"assets.link"`
	}

	var layout project
	base := t.TempDir()

	composeTest(t, base, &layout)

	layout.Readme.SetTarget("docs/README.md")
	layout.Assets.SetTarget("../shared/assets")

	if got := layout.Readme.Path(); got != filepath.Join(base, "README.link") {
		t.Fatalf("Readme.Path() = %q", got)
	}
	if got, ok := layout.Readme.DeclaredPath(); !ok || got != "README.link" {
		t.Fatalf("Readme.DeclaredPath() = (%q, %t), want (%q, true)", got, ok, "README.link")
	}
	if got, ok := layout.Assets.ComposedRelativePath(); !ok || got != "assets.link" {
		t.Fatalf("Assets.ComposedRelativePath() = (%q, %t), want (%q, true)", got, ok, "assets.link")
	}

	readmeTarget, err := layout.Readme.TargetFile(policy.RejectSymlinkParents)
	if err != nil {
		t.Fatalf("Readme.TargetFile() error = %v", err)
	}
	if got := readmeTarget.Path(); got != filepath.Join(base, "docs", "README.md") {
		t.Fatalf("Readme.TargetFile().Path() = %q, want %q", got, filepath.Join(base, "docs", "README.md"))
	}

	assetsTarget, err := layout.Assets.TargetDir(policy.RejectSymlinkParents)
	if err != nil {
		t.Fatalf("Assets.TargetDir() error = %v", err)
	}
	if got := assetsTarget.Path(); got != filepath.Join(filepath.Dir(base), "shared", "assets") {
		t.Fatalf("Assets.TargetDir().Path() = %q, want %q", got, filepath.Join(filepath.Dir(base), "shared", "assets"))
	}
}

func TestLinkLoadMissingUpdatesState(t *testing.T) {
	var link Link
	link.ComposePath(filepath.Join(t.TempDir(), "missing.link"))
	link.SetTarget("stale.txt")

	ctx := DefaultContext()
	ctx.LoadStalePolicy = policy.LoadStaleClear
	loaded, err := link.Load(ctx)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded != EffectApplied {
		t.Fatalf("Load() loaded = true, want false")
	}
	if link.HasTarget() {
		t.Fatal("HasTarget() = true, want false")
	}
	if got := link.DiskState(); got != DiskMissing {
		t.Fatalf("DiskState() = %v, want %v", got, DiskMissing)
	}
	if got := link.MemoryState(); got != MemoryUnknown {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryUnknown)
	}
}

func TestLinkLoadDanglingSymlink(t *testing.T) {
	var link Link
	link.ComposePath(filepath.Join(t.TempDir(), "config.link"))

	if err := os.MkdirAll(filepath.Dir(link.Path()), 0o755); err != nil {
		t.Fatalf("os.MkdirAll() error = %v", err)
	}
	if err := os.Symlink("missing/config.yaml", link.Path()); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	loaded, err := link.Load(DefaultContext())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded != EffectApplied {
		t.Fatal("Load() loaded = false, want true")
	}
	if exists, err := link.Exists(DefaultContext()); err != nil || !exists {
		t.Fatalf("Exists() = %v, %v; want true, nil", exists, err)
	}
	if got := link.MustTarget(); got != "missing/config.yaml" {
		t.Fatalf("MustTarget() = %q, want %q", got, "missing/config.yaml")
	}
	exists, err := link.TargetExists(DefaultContext())
	if err != nil {
		t.Fatalf("TargetExists() error = %v", err)
	}
	if exists {
		t.Fatal("TargetExists() = true, want false")
	}
	dangling, err := link.IsDangling(DefaultContext())
	if err != nil {
		t.Fatalf("IsDangling() error = %v", err)
	}
	if !dangling {
		t.Fatal("IsDangling() = false, want true")
	}
	if got := link.DiskState(); got != DiskPresent {
		t.Fatalf("DiskState() = %v, want %v", got, DiskPresent)
	}
	if got := link.MemoryState(); got != MemoryLoaded {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryLoaded)
	}
}

func TestLinkObserveRejectsNonSymlinkEntry(t *testing.T) {
	var link Link
	link.ComposePath(filepath.Join(t.TempDir(), "config.link"))

	if err := os.WriteFile(link.Path(), []byte("not a symlink"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	_, err := link.Observe(DefaultContext())
	if err == nil {
		t.Fatal("Observe() error = nil, want non-nil")
	}
	if got := link.DiskState(); got != DiskUnknown {
		t.Fatalf("DiskState() = %v, want %v", got, DiskUnknown)
	}
}

func TestLinkSyncCreatesSymlinkAndMarksSynced(t *testing.T) {
	var link Link
	link.ComposePath(filepath.Join(t.TempDir(), "config.link"))
	link.SetTarget("configs/app.yaml")

	result, err := link.Save(DefaultContext())
	if err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	if result != EffectApplied {
		t.Fatalf("Save() result = %v, want %v", result, EffectApplied)
	}

	target, err := os.Readlink(link.Path())
	if err != nil {
		t.Fatalf("os.Readlink() error = %v", err)
	}
	if target != "configs/app.yaml" {
		t.Fatalf("os.Readlink() = %q, want %q", target, "configs/app.yaml")
	}
	if got := link.DiskState(); got != DiskPresent {
		t.Fatalf("DiskState() = %v, want %v", got, DiskPresent)
	}
	if got := link.MemoryState(); got != MemorySynced {
		t.Fatalf("MemoryState() = %v, want %v", got, MemorySynced)
	}
}

func TestLinkSyncWithoutTargetIsNoop(t *testing.T) {
	var link Link
	link.ComposePath(filepath.Join(t.TempDir(), "config.link"))

	result, err := link.Save(DefaultContext())
	if err != ErrSaveNoTarget || result != EffectFailed {
		t.Fatalf("Save() = %v, %v, want missing target error", result, err)
	}
	if _, err := os.Lstat(link.Path()); !os.IsNotExist(err) {
		t.Fatalf("os.Lstat() error = %v, want not-exist", err)
	}
}

func TestLinkSyncRejectsNonSymlinkEntry(t *testing.T) {
	var link Link
	link.ComposePath(filepath.Join(t.TempDir(), "config.link"))
	link.SetTarget("configs/app.yaml")

	if err := os.WriteFile(link.Path(), []byte("not a symlink"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	result, err := link.Save(DefaultContext())
	if err == nil {
		t.Fatal("Sync() error = nil, want non-nil")
	}
	if result != EffectFailed {
		t.Fatalf("Save() result = %v, want %v", result, EffectFailed)
	}
}

func TestLinkDeleteRemovesSymlinkAndKeepsTargetKindChecksLocal(t *testing.T) {
	var link Link
	link.ComposePath(filepath.Join(t.TempDir(), "config.link"))
	link.SetTarget("configs/app.yaml")

	if _, err := link.Save(DefaultContext()); err != nil {
		t.Fatalf("Sync() error = %v", err)
	}
	if err := link.Delete(DefaultContext()); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := os.Lstat(link.Path()); !os.IsNotExist(err) {
		t.Fatalf("os.Lstat() error = %v, want not-exist", err)
	}
	if link.HasTarget() {
		t.Fatal("HasTarget() = true, want false")
	}
	if got := link.DiskState(); got != DiskMissing {
		t.Fatalf("DiskState() = %v, want %v", got, DiskMissing)
	}
}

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
				typed, err := link.AsFileLink(policy.RejectSymlinkParents)
				if err != nil {
					t.Fatalf("AsFileLink() error = %v", err)
				}
				got, err := typed.TargetFile(policy.RejectSymlinkParents)
				if err != nil {
					t.Fatalf("TargetFile() error = %v", err)
				}
				if got.Path() != tc.wantTarget {
					t.Errorf("TargetFile().Path() = %q, want %q", got.Path(), tc.wantTarget)
				}
				return
			}
			typed, err := link.AsDirLink(policy.RejectSymlinkParents)
			if err != nil {
				t.Fatalf("AsDirLink() error = %v", err)
			}
			got, err := typed.TargetDir(policy.RejectSymlinkParents)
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
		{name: "directory as file", target: "dir", convert: func(link Link) error { _, err := link.AsFileLink(policy.RejectSymlinkParents); return err }},
		{name: "file as directory", target: "file", convert: func(link Link) error { _, err := link.AsDirLink(policy.RejectSymlinkParents); return err }},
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
	typed, err := link.AsFileLink(policy.RejectSymlinkParents)
	if err != nil {
		t.Fatalf("AsFileLink() without cached target error = %v", err)
	}
	if link.HasTarget() {
		t.Fatal("conversion without target changed cache")
	}
	if _, err := typed.TargetFile(policy.RejectSymlinkParents); err == nil {
		t.Fatal("TargetFile() without cached target error = nil, want error")
	}

	link.SetTarget("missing.txt")
	before, _ := link.Target()
	typed, err = link.AsFileLink(policy.RejectSymlinkParents)
	if err != nil {
		t.Fatalf("AsFileLink() for missing filesystem target error = %v", err)
	}
	got, targetErr := typed.TargetFile(policy.RejectSymlinkParents)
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
	if _, err := link.AsFileLink(policy.RejectSymlinkParents); err != nil {
		t.Fatalf("AsFileLink() for missing link without cached target error = %v", err)
	}
	if exists, err := link.Exists(DefaultContext()); err != nil || exists {
		t.Fatalf("conversion Exists() = %v, %v; want false, nil", exists, err)
	}
}

func TestLinkValidationRequiresPathPolicyEvenWithoutTarget(t *testing.T) {
	unbound := Link{}
	for _, safety := range []policy.PathSafety{0, 99} {
		if err := unbound.Validate(ValidateOptions{PathSafetyPolicy: safety}); err == nil {
			t.Errorf("unbound Validate accepted policy %d", safety)
		}
		if _, err := unbound.AsFileLink(safety); err == nil {
			t.Errorf("unbound AsFileLink accepted policy %d", safety)
		}
		if _, err := unbound.AsDirLink(safety); err == nil {
			t.Errorf("unbound AsDirLink accepted policy %d", safety)
		}
	}
	for _, safety := range []policy.PathSafety{policy.RejectSymlinkParents, policy.FollowSymlinks} {
		if err := unbound.Validate(ValidateOptions{PathSafetyPolicy: safety}); err == nil {
			t.Errorf("unbound Validate(%d) succeeded, want empty-path error", safety)
		}
		if _, err := unbound.AsFileLink(safety); err == nil {
			t.Errorf("unbound AsFileLink(%d) succeeded, want empty-path error", safety)
		}
		if _, err := unbound.AsDirLink(safety); err == nil {
			t.Errorf("unbound AsDirLink(%d) succeeded, want empty-path error", safety)
		}
	}

	bound := NewLink(filepath.Join(t.TempDir(), "missing"))
	for _, safety := range []policy.PathSafety{0, 99} {
		if err := bound.Validate(ValidateOptions{PathSafetyPolicy: safety}); err == nil {
			t.Errorf("bound Validate accepted policy %d", safety)
		}
		if _, err := bound.AsFileLink(safety); err == nil {
			t.Errorf("bound AsFileLink accepted policy %d", safety)
		}
		if _, err := bound.AsDirLink(safety); err == nil {
			t.Errorf("bound AsDirLink accepted policy %d", safety)
		}
	}
	for _, safety := range []policy.PathSafety{policy.RejectSymlinkParents, policy.FollowSymlinks} {
		if err := bound.Validate(ValidateOptions{PathSafetyPolicy: safety}); err != nil {
			t.Errorf("bound Validate(%d): %v", safety, err)
		}
		if _, err := bound.AsFileLink(safety); err != nil {
			t.Errorf("bound AsFileLink(%d): %v", safety, err)
		}
		if _, err := bound.AsDirLink(safety); err != nil {
			t.Errorf("bound AsDirLink(%d): %v", safety, err)
		}
	}
}

func TestLinkTypedConversionAllowsMissingCachedTarget(t *testing.T) {
	link := NewLink(filepath.Join(t.TempDir(), "link"))
	link.SetTarget("missing.txt")
	if _, err := link.AsFileLink(policy.RejectSymlinkParents); err != nil {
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
	if _, err := link.AsFileLink(policy.RejectSymlinkParents); err == nil {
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
	if _, err := link.AsFileLink(policy.RejectSymlinkParents); err == nil {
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

	if _, err := link.AsFileLink(policy.RejectSymlinkParents); err == nil {
		t.Fatal("AsFileLink() with symlink parent under default policy error = nil, want error")
	}
	opts := policy.FollowSymlinks
	if _, err := link.AsFileLink(opts); err != nil {
		t.Fatalf("AsFileLink() with follow-symlinks policy error = %v", err)
	}

	dirTarget := filepath.Join(real, "subdir")
	if err := os.Mkdir(dirTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	dirLink := NewLink(filepath.Join(base, "dir-link"))
	dirLink.SetTarget(filepath.Join("alias", "subdir"))
	if _, err := dirLink.AsDirLink(policy.RejectSymlinkParents); err == nil {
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

	info, err := link.Stat(DefaultContext())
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
		typed func(Link) (interface{ Stat(Context) (os.FileInfo, error) }, error)
	}{
		{name: "file", typed: func(link Link) (interface{ Stat(Context) (os.FileInfo, error) }, error) {
			return link.AsFileLink(policy.RejectSymlinkParents)
		}},
		{name: "directory", typed: func(link Link) (interface{ Stat(Context) (os.FileInfo, error) }, error) {
			return link.AsDirLink(policy.RejectSymlinkParents)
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
			info, err := typed.Stat(DefaultContext())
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

func TestLinkSaveInvalidTargetPreservesExistingSymlink(t *testing.T) {
	base := t.TempDir()
	linkPath := filepath.Join(base, "current")
	if err := os.Symlink("v1", linkPath); err != nil {
		t.Fatal(err)
	}

	link := NewLink(linkPath)
	for _, bad := range []string{"", "v2\x00bad"} {
		link.SetTarget(bad)
		result, err := link.Save(DefaultContext())
		if result != EffectFailed || err == nil {
			t.Fatalf("Save(%q) = %v, %v; want EffectFailed, error", bad, result, err)
		}
		got, readErr := os.Readlink(linkPath)
		if readErr != nil || got != "v1" {
			t.Fatalf("existing symlink destroyed after Save(%q): readlink=%q err=%v", bad, got, readErr)
		}
	}

	// Ensure also rejects empty/NUL targets before creating parent directories.
	missing := NewLink(filepath.Join(base, "newdir", "link"))
	missing.SetTarget("")
	if result, err := missing.EnsureWithResult(DefaultContext()); result != EnsureFailed || err == nil {
		t.Fatalf("EnsureWithResult(\"\") = %v, %v; want EnsureFailed, error", result, err)
	}
	if _, err := os.Lstat(filepath.Join(base, "newdir")); !os.IsNotExist(err) {
		t.Fatalf("EnsureWithResult(\"\") created parent dir: %v", err)
	}
}

func TestLinkSaveHonorsAtomicWritePolicy(t *testing.T) {
	base := t.TempDir()
	tempDir := filepath.Join(base, "staging")
	if err := os.Mkdir(tempDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(base, "current")
	if err := os.Symlink("v1", linkPath); err != nil {
		t.Fatal(err)
	}

	link := NewLink(linkPath)
	obs, err := link.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := link.AcceptBaseline(obs); err != nil {
		t.Fatal(err)
	}
	link.SetTarget("v2")

	ctx := DefaultContext()
	ctx.WritePolicy = policy.WriteAtomicReplace
	ctx.TempFilePlacement = policy.TempDir
	ctx.TempDir = NewDir(tempDir)

	if result, err := link.Save(ctx); err != nil || result != EffectApplied {
		t.Fatalf("Save(WriteAtomicReplace) = %v, %v; want EffectApplied, nil", result, err)
	}
	if got, err := os.Readlink(linkPath); err != nil || got != "v2" {
		t.Fatalf("Readlink() = %q, %v; want v2", got, err)
	}
	if entries, err := os.ReadDir(tempDir); err != nil || len(entries) != 0 {
		t.Fatalf("staging dir leftover entries = %v, %v", entries, err)
	}

	// Invalid WritePolicy fails on Save.
	link.SetTarget("v3")
	bad := DefaultContext()
	bad.WritePolicy = 0
	if result, err := link.Save(bad); result != EffectFailed || err == nil {
		t.Fatalf("Save(WritePolicy=0) = %v, %v; want EffectFailed, error", result, err)
	}
}
