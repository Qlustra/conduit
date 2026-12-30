package layout

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit/policy"
)

func TestLayoutFilesystemMethodsEnforcePathSafetyAndLeafKind(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(filepath.Join(realDir, "sub", "child"), 0o755); err != nil {
		t.Fatal(err)
	}
	realFile := filepath.Join(realDir, "data.txt")
	if err := os.WriteFile(realFile, []byte("hello"), 0o755); err != nil {
		t.Fatal(err)
	}
	realLink := filepath.Join(realDir, "lnk")
	if err := os.Symlink("data.txt", realLink); err != nil {
		t.Fatal(err)
	}

	parentAlias := filepath.Join(base, "alias")
	if err := os.Symlink(realDir, parentAlias); err != nil {
		t.Fatal(err)
	}

	followCtx := DefaultContext()
	followCtx.PathSafetyPolicy = policy.FollowSymlinks

	// Handles traversing a symlink parent.
	aliasDir := NewDir(filepath.Join(parentAlias, "sub"))
	aliasFile := NewFile(filepath.Join(parentAlias, "data.txt"))
	aliasExec := NewExec(filepath.Join(parentAlias, "data.txt"))
	aliasLink := NewLink(filepath.Join(parentAlias, "lnk"))
	aliasLink.SetTarget("data.txt")
	var aliasFormat Format[string, stringCodec]
	aliasFormat.ComposePath(filepath.Join(parentAlias, "data.txt"))
	var aliasSlot Slot[struct{}]
	composeTest(t, filepath.Join(parentAlias, "sub"), &aliasSlot)
	fp := aliasFile.Fingerprint()

	cases := []struct {
		name string
		run  func(Context) error
	}{
		{"Dir.Exists", func(ctx Context) error { _, err := aliasDir.Exists(ctx); return err }},
		{"Dir.Stat", func(ctx Context) error { _, err := aliasDir.Stat(ctx); return err }},
		{"Dir.List", func(ctx Context) error { _, err := aliasDir.List(ctx); return err }},
		{"Dir.FileList", func(ctx Context) error { _, err := aliasDir.FileList(ctx); return err }},
		{"Dir.DirList", func(ctx Context) error { _, err := aliasDir.DirList(ctx); return err }},
		{"File.Exists", func(ctx Context) error { _, err := aliasFile.Exists(ctx); return err }},
		{"File.Stat", func(ctx Context) error { _, err := aliasFile.Stat(ctx); return err }},
		{"File.ReadBytes", func(ctx Context) error { _, err := aliasFile.ReadBytes(ctx); return err }},
		{"File.ReadBytesIfExists", func(ctx Context) error { _, _, err := aliasFile.ReadBytesIfExists(ctx); return err }},
		{"File.IsExecutable", func(ctx Context) error { _, err := aliasFile.IsExecutable(ctx); return err }},
		{"Exec.IsExecutable", func(ctx Context) error { _, err := aliasExec.IsExecutable(ctx); return err }},
		{"Format.Read", func(ctx Context) error { _, err := aliasFormat.Read(ctx); return err }},
		{"Format.ReadIfExists", func(ctx Context) error { _, _, err := aliasFormat.ReadIfExists(ctx); return err }},
		{"Link.Exists", func(ctx Context) error { _, err := aliasLink.Exists(ctx); return err }},
		{"Link.Stat", func(ctx Context) error { _, err := aliasLink.Stat(ctx); return err }},
		{"Link.Readlink", func(ctx Context) error { _, err := aliasLink.Readlink(ctx); return err }},
		{"Link.TargetExists", func(ctx Context) error { _, err := aliasLink.TargetExists(ctx); return err }},
		{"Link.IsDangling", func(ctx Context) error { _, err := aliasLink.IsDangling(ctx); return err }},
		{"Slot.Exists", func(ctx Context) error { _, err := aliasSlot.Exists(ctx); return err }},
		{"Slot.Has", func(ctx Context) error { _, err := aliasSlot.Has("child", ctx); return err }},
		{"Slot.Require", func(ctx Context) error { _, err := aliasSlot.Require("child", ctx); return err }},
		{"FileFingerprint.Scan", func(ctx Context) error { _, err := fp.Scan(ctx); return err }},
		{"FileFingerprint.ScanMetadata", func(ctx Context) error { _, err := fp.ScanMetadata(ctx); return err }},
		{"FileFingerprint.ScanContent", func(ctx Context) error { _, err := fp.ScanContent(ctx); return err }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(Context{}); err == nil {
				t.Fatalf("%s accepted zero PathSafetyPolicy", tc.name)
			}
			if err := tc.run(DefaultContext()); err == nil {
				t.Fatalf("%s accepted symlink parent under RejectSymlinkParents", tc.name)
			}
			if err := tc.run(followCtx); err != nil {
				t.Fatalf("%s failed under FollowSymlinks: %v", tc.name, err)
			}
		})
	}

	// Dir.ChangeTo also rejects zero policy and symlink parent.
	if err := aliasDir.ChangeTo(Context{}); err == nil {
		t.Fatal("Dir.ChangeTo accepted zero PathSafetyPolicy")
	}
	if err := aliasDir.ChangeTo(DefaultContext()); err == nil {
		t.Fatal("Dir.ChangeTo accepted symlink parent under RejectSymlinkParents")
	}

	// Leaf symlinks are rejected on File/Format/Dir even under FollowSymlinks.
	leafLinkFile := NewFile(realLink)
	var leafLinkFormat Format[string, stringCodec]
	leafLinkFormat.ComposePath(realLink)
	leafLinkDir := NewDir(parentAlias)
	if _, err := leafLinkFile.ReadBytes(followCtx); err == nil {
		t.Fatal("File.ReadBytes followed symlink leaf")
	}
	if _, _, err := leafLinkFile.ReadBytesIfExists(followCtx); err == nil {
		t.Fatal("File.ReadBytesIfExists followed symlink leaf")
	}
	if _, err := leafLinkFormat.Read(followCtx); err == nil {
		t.Fatal("Format.Read followed symlink leaf")
	}
	if _, _, err := leafLinkFormat.ReadIfExists(followCtx); err == nil {
		t.Fatal("Format.ReadIfExists followed symlink leaf")
	}
	if _, err := leafLinkFile.Stat(followCtx); err == nil {
		t.Fatal("File.Stat followed symlink leaf")
	}
	if _, err := leafLinkDir.Stat(followCtx); err == nil {
		t.Fatal("Dir.Stat followed symlink leaf")
	}
	if _, err := leafLinkDir.List(followCtx); err == nil {
		t.Fatal("Dir.List followed symlink leaf")
	}
	if err := leafLinkDir.ChangeTo(followCtx); err == nil {
		t.Fatal("Dir.ChangeTo followed symlink leaf")
	}
	// Link.Stat and Link.Readlink reject non-symlink leaves.
	nonLink := NewLink(realFile)
	if _, err := nonLink.Stat(DefaultContext()); err == nil {
		t.Fatal("Link.Stat accepted regular file")
	}
	if _, err := nonLink.Readlink(DefaultContext()); err == nil {
		t.Fatal("Link.Readlink accepted regular file")
	}
}
