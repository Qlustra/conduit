package layout

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qlustra/conduit/internal/composition"
	"github.com/qlustra/conduit/policy"
)

type testJSONFile struct {
	testMapFile
}

func TestDirPathHelpers(t *testing.T) {
	dir := NewDir(filepath.Join("workspace", "services", "api.v2"))

	if got := dir.Base(); got != "api.v2" {
		t.Fatalf("Base() = %q, want %q", got, "api.v2")
	}
	if got := dir.Stem(); got != "api" {
		t.Fatalf("Stem() = %q, want %q", got, "api")
	}
	if got := dir.ParentPath(); got != filepath.Join("workspace", "services") {
		t.Fatalf("ParentPath() = %q, want %q", got, filepath.Join("workspace", "services"))
	}
	if got := dir.ParentDir().Path(); got != filepath.Join("workspace", "services") {
		t.Fatalf("ParentDir().Path() = %q, want %q", got, filepath.Join("workspace", "services"))
	}
}

func TestFilePathHelpers(t *testing.T) {
	file := NewFile(filepath.Join("workspace", "configs", "archive.tar.gz"))

	if got := file.Base(); got != "archive.tar.gz" {
		t.Fatalf("Base() = %q, want %q", got, "archive.tar.gz")
	}
	if got := file.Ext(); got != ".gz" {
		t.Fatalf("Ext() = %q, want %q", got, ".gz")
	}
	if got := file.Stem(); got != "archive.tar" {
		t.Fatalf("Stem() = %q, want %q", got, "archive.tar")
	}
	if got := file.ParentPath(); got != filepath.Join("workspace", "configs") {
		t.Fatalf("ParentPath() = %q, want %q", got, filepath.Join("workspace", "configs"))
	}
	if got := file.ParentDir().Path(); got != filepath.Join("workspace", "configs") {
		t.Fatalf("ParentDir().Path() = %q, want %q", got, filepath.Join("workspace", "configs"))
	}
}

func TestPathHelpersPreserveDotfilesAndExtensionlessNames(t *testing.T) {
	file := NewFile(filepath.Join("workspace", ".env"))
	dir := NewDir(".config")

	if got := file.Ext(); got != "" {
		t.Fatalf("Ext() for dotfile = %q, want empty", got)
	}
	if got := file.Stem(); got != ".env" {
		t.Fatalf("Stem() for dotfile = %q, want %q", got, ".env")
	}
	if got := dir.Stem(); got != ".config" {
		t.Fatalf("Stem() for dot-dir = %q, want %q", got, ".config")
	}
}

func TestComposedPathsTrackComposeBaseAcrossTree(t *testing.T) {
	type service struct {
		Root   Dir  `conduit:"dir" path:"."`
		Config File `conduit:"file" path:"config.yaml"`
		Logs   Dir  `conduit:"dir" path:"logs"`
	}

	type workspace struct {
		Root     Dir                    `conduit:"dir" path:"."`
		Services Slot[service]          `conduit:"dir-slot" path:"services"`
		Configs  FileSlot[testJSONFile] `conduit:"file-slot" path:"configs"`
	}

	var ws workspace
	if err := composition.Compose("workspace", &ws); err != nil {
		t.Fatalf("Compose() error = %v", err)
	}

	base, ok := ws.Root.ComposedBaseDir()
	if !ok {
		t.Fatal("Root.ComposedBaseDir() ok = false, want true")
	}
	if got := base.Path(); got != "workspace" {
		t.Fatalf("Root.ComposedBaseDir().Path() = %q, want %q", got, "workspace")
	}

	if got, ok := ws.Root.ComposedRelativePath(); !ok || got != "." {
		t.Fatalf("Root.ComposedRelativePath() = (%q, %t), want (%q, true)", got, ok, ".")
	}
	if got, ok := ws.Root.JoinComposedPath("bin", "tool"); !ok || got != filepath.Join("bin", "tool") {
		t.Fatalf("Root.JoinComposedPath() = (%q, %t), want (%q, true)", got, ok, filepath.Join("bin", "tool"))
	}

	svc := ws.Services.MustAt("api")

	if got, ok := ws.Services.ComposedRelativePath(); !ok || got != "services" {
		t.Fatalf("Services.ComposedRelativePath() = (%q, %t), want (%q, true)", got, ok, "services")
	}
	if got, ok := ws.Services.JoinComposedPath("api"); !ok || got != filepath.Join("services", "api") {
		t.Fatalf("Services.JoinComposedPath() = (%q, %t), want (%q, true)", got, ok, filepath.Join("services", "api"))
	}
	if got, ok := ws.Configs.ComposedRelativePath(); !ok || got != "configs" {
		t.Fatalf("Configs.ComposedRelativePath() = (%q, %t), want (%q, true)", got, ok, "configs")
	}
	if got, ok := ws.Configs.JoinComposedPath("app.json"); !ok || got != filepath.Join("configs", "app.json") {
		t.Fatalf("Configs.JoinComposedPath() = (%q, %t), want (%q, true)", got, ok, filepath.Join("configs", "app.json"))
	}

	if got, ok := svc.Root.ComposedRelativePath(); !ok || got != filepath.Join("services", "api") {
		t.Fatalf("service.Root.ComposedRelativePath() = (%q, %t), want (%q, true)", got, ok, filepath.Join("services", "api"))
	}
	if got, ok := svc.Config.ComposedRelativePath(); !ok || got != filepath.Join("services", "api", "config.yaml") {
		t.Fatalf("service.Config.ComposedRelativePath() = (%q, %t), want (%q, true)", got, ok, filepath.Join("services", "api", "config.yaml"))
	}

	logs := svc.Root.Dir("logs")
	if got, ok := logs.ComposedRelativePath(); !ok || got != filepath.Join("services", "api", "logs") {
		t.Fatalf("derived logs.ComposedRelativePath() = (%q, %t), want (%q, true)", got, ok, filepath.Join("services", "api", "logs"))
	}
	parent := svc.Config.ParentDir()
	if got, ok := parent.ComposedRelativePath(); !ok || got != filepath.Join("services", "api") {
		t.Fatalf("Config.ParentDir().ComposedRelativePath() = (%q, %t), want (%q, true)", got, ok, filepath.Join("services", "api"))
	}
	if got, ok := svc.Config.JoinComposedPath("bak"); !ok || got != filepath.Join("services", "api", "config.yaml", "bak") {
		t.Fatalf("Config.JoinComposedPath() = (%q, %t), want (%q, true)", got, ok, filepath.Join("services", "api", "config.yaml", "bak"))
	}

	config := ws.Configs.MustAt("app.json")
	if got, ok := config.ComposedRelativePath(); !ok || got != filepath.Join("configs", "app.json") {
		t.Fatalf("config.ComposedRelativePath() = (%q, %t), want (%q, true)", got, ok, filepath.Join("configs", "app.json"))
	}
}

func TestComposedPathsAreUnavailableWithoutComposition(t *testing.T) {
	dir := NewDir("workspace")
	file := NewFile(filepath.Join("workspace", "config.yaml"))
	slot := NewSlot[struct{}](dir)
	fileSlot := NewFileSlot[testJSONFile](dir)

	if _, ok := dir.ComposedBaseDir(); ok {
		t.Fatal("Dir.ComposedBaseDir() ok = true, want false")
	}
	if _, ok := dir.ComposedRelativePath(); ok {
		t.Fatal("Dir.ComposedRelativePath() ok = true, want false")
	}
	if _, ok := dir.JoinComposedPath("child"); ok {
		t.Fatal("Dir.JoinComposedPath() ok = true, want false")
	}

	if _, ok := file.ComposedBaseDir(); ok {
		t.Fatal("File.ComposedBaseDir() ok = true, want false")
	}
	if _, ok := file.ComposedRelativePath(); ok {
		t.Fatal("File.ComposedRelativePath() ok = true, want false")
	}
	if _, ok := file.JoinComposedPath("child"); ok {
		t.Fatal("File.JoinComposedPath() ok = true, want false")
	}
	if _, ok := file.ParentDir().ComposedRelativePath(); ok {
		t.Fatal("File.ParentDir().ComposedRelativePath() ok = true, want false")
	}

	if _, ok := slot.ComposedBaseDir(); ok {
		t.Fatal("Slot.ComposedBaseDir() ok = true, want false")
	}
	if _, ok := slot.ComposedRelativePath(); ok {
		t.Fatal("Slot.ComposedRelativePath() ok = true, want false")
	}
	if _, ok := slot.JoinComposedPath("child"); ok {
		t.Fatal("Slot.JoinComposedPath() ok = true, want false")
	}
	if _, ok := fileSlot.ComposedBaseDir(); ok {
		t.Fatal("FileSlot.ComposedBaseDir() ok = true, want false")
	}
	if _, ok := fileSlot.ComposedRelativePath(); ok {
		t.Fatal("FileSlot.ComposedRelativePath() ok = true, want false")
	}
	if _, ok := fileSlot.JoinComposedPath("child"); ok {
		t.Fatal("FileSlot.JoinComposedPath() ok = true, want false")
	}
}

func TestDeclaredPathsTrackLocalLayoutFragments(t *testing.T) {
	type service struct {
		Root   Dir  `conduit:"dir" path:"."`
		Config File `conduit:"file" path:"config.yaml"`
		Logs   Dir  `conduit:"dir" path:"logs"`
	}

	type workspace struct {
		Root     Dir                    `conduit:"dir" path:"."`
		Services Slot[service]          `conduit:"dir-slot" path:"services"`
		Configs  FileSlot[testJSONFile] `conduit:"file-slot" path:"configs"`
	}

	var ws workspace
	if err := composition.Compose("workspace", &ws); err != nil {
		t.Fatalf("Compose() error = %v", err)
	}

	svc := ws.Services.MustAt("api")

	if got, ok := ws.Root.DeclaredPath(); !ok || got != "." {
		t.Fatalf("Root.DeclaredPath() = (%q, %t), want (%q, true)", got, ok, ".")
	}
	if got, ok := ws.Root.JoinDeclaredPath("config.yaml"); !ok || got != "config.yaml" {
		t.Fatalf("Root.JoinDeclaredPath() = (%q, %t), want (%q, true)", got, ok, "config.yaml")
	}

	if got, ok := ws.Services.DeclaredPath(); !ok || got != "services" {
		t.Fatalf("Services.DeclaredPath() = (%q, %t), want (%q, true)", got, ok, "services")
	}
	if got, ok := ws.Services.JoinDeclaredPath("api"); !ok || got != filepath.Join("services", "api") {
		t.Fatalf("Services.JoinDeclaredPath() = (%q, %t), want (%q, true)", got, ok, filepath.Join("services", "api"))
	}
	if got, ok := ws.Configs.DeclaredPath(); !ok || got != "configs" {
		t.Fatalf("Configs.DeclaredPath() = (%q, %t), want (%q, true)", got, ok, "configs")
	}
	if got, ok := ws.Configs.JoinDeclaredPath("app.json"); !ok || got != filepath.Join("configs", "app.json") {
		t.Fatalf("Configs.JoinDeclaredPath() = (%q, %t), want (%q, true)", got, ok, filepath.Join("configs", "app.json"))
	}

	if got, ok := svc.Root.DeclaredPath(); !ok || got != "." {
		t.Fatalf("service.Root.DeclaredPath() = (%q, %t), want (%q, true)", got, ok, ".")
	}
	if got, ok := svc.Config.DeclaredPath(); !ok || got != "config.yaml" {
		t.Fatalf("service.Config.DeclaredPath() = (%q, %t), want (%q, true)", got, ok, "config.yaml")
	}
	if got, ok := svc.Config.JoinDeclaredPath("bak"); !ok || got != filepath.Join("config.yaml", "bak") {
		t.Fatalf("Config.JoinDeclaredPath() = (%q, %t), want (%q, true)", got, ok, filepath.Join("config.yaml", "bak"))
	}
	if got, ok := svc.Logs.DeclaredPath(); !ok || got != "logs" {
		t.Fatalf("service.Logs.DeclaredPath() = (%q, %t), want (%q, true)", got, ok, "logs")
	}

	derived := svc.Root.Dir("logs")
	if _, ok := derived.DeclaredPath(); ok {
		t.Fatal("derived Dir.DeclaredPath() ok = true, want false")
	}
	if _, ok := derived.JoinDeclaredPath("child"); ok {
		t.Fatal("derived Dir.JoinDeclaredPath() ok = true, want false")
	}

	config := ws.Configs.MustAt("app.json")
	if _, ok := config.DeclaredPath(); ok {
		t.Fatal("file slot item DeclaredPath() ok = true, want false")
	}
}

func TestRelHelpersUsePatherAndStringBases(t *testing.T) {
	type workspace struct {
		Root   Dir  `conduit:"dir" path:"."`
		Config File `conduit:"file" path:"config.yaml"`
		Logs   Dir  `conduit:"dir" path:"logs"`
	}

	var ws workspace
	if err := composition.Compose(filepath.Join("workspace", "app"), &ws); err != nil {
		t.Fatalf("Compose() error = %v", err)
	}

	if got, err := ws.Config.RelTo(ws.Root); err != nil || got != "config.yaml" {
		t.Fatalf("Config.RelTo(Root) = (%q, %v), want (%q, nil)", got, err, "config.yaml")
	}
	if got, err := ws.Logs.JoinRelTo(ws.Root, "current"); err != nil || got != filepath.Join("logs", "current") {
		t.Fatalf("Logs.JoinRelTo(Root) = (%q, %v), want (%q, nil)", got, err, filepath.Join("logs", "current"))
	}
	if got, err := ws.Config.RelToPath(filepath.Join("workspace")); err != nil || got != filepath.Join("app", "config.yaml") {
		t.Fatalf("Config.RelToPath() = (%q, %v), want (%q, nil)", got, err, filepath.Join("app", "config.yaml"))
	}
	if got, err := ws.Config.JoinRelToPath(filepath.Join("workspace"), "bak"); err != nil || got != filepath.Join("app", "config.yaml", "bak") {
		t.Fatalf("Config.JoinRelToPath() = (%q, %v), want (%q, nil)", got, err, filepath.Join("app", "config.yaml", "bak"))
	}
	if got, err := ws.Root.RelPathTo(ws.Config.Path()); err != nil || got != "config.yaml" {
		t.Fatalf("Root.RelPathTo(Config.Path()) = (%q, %v), want (%q, nil)", got, err, "config.yaml")
	}
	if got, err := ws.Config.RelPathTo(filepath.Join("workspace", "app")); err != nil || got != ".." {
		t.Fatalf("Config.RelPathTo(workspace/app) = (%q, %v), want (%q, nil)", got, err, "..")
	}
	if got, err := ws.Root.JoinRelPathTo(ws.Logs.Path(), "current"); err != nil || got != filepath.Join("logs", "current") {
		t.Fatalf("Root.JoinRelPathTo(Logs.Path(), current) = (%q, %v), want (%q, nil)", got, err, filepath.Join("logs", "current"))
	}
}

func TestRelHelpersWorkWithSlotAsBase(t *testing.T) {
	type service struct {
		Root   Dir  `conduit:"dir" path:"."`
		Config File `conduit:"file" path:"config.yaml"`
	}

	type workspace struct {
		Root     Dir           `conduit:"dir" path:"."`
		Services Slot[service] `conduit:"dir-slot" path:"services"`
	}

	var ws workspace
	if err := composition.Compose("workspace", &ws); err != nil {
		t.Fatalf("Compose() error = %v", err)
	}

	svc := ws.Services.MustAt("api")
	if got, err := svc.Config.RelTo(&ws.Services); err != nil || got != filepath.Join("api", "config.yaml") {
		t.Fatalf("Config.RelTo(Services) = (%q, %v), want (%q, nil)", got, err, filepath.Join("api", "config.yaml"))
	}
}

func TestComposeRejectsAbsoluteLayoutTag(t *testing.T) {
	type workspace struct {
		Config File `conduit:"file" path:"/etc/passwd"`
	}

	var ws workspace
	err := composition.Compose("/workspace", &ws)
	if err == nil {
		t.Fatal("Compose() error = nil, want non-nil")
	}
}

func TestComposeRejectsEscapingLayoutTag(t *testing.T) {
	type service struct {
		Config File `conduit:"file" path:"../../../secrets/config.yaml"`
	}

	type workspace struct {
		Services struct {
			API service `conduit:"junction" path:"api"`
		} `conduit:"junction" path:"services"`
	}

	var ws workspace
	err := composition.Compose("/workspace", &ws)
	if err == nil {
		t.Fatal("Compose() error = nil, want non-nil")
	}
}

func TestComposeAllowsBacktrackingThatStaysWithinComposeRoot(t *testing.T) {
	type tooling struct {
		Bin struct {
			Hooks Dir `conduit:"dir" path:"../hooks"`
		} `conduit:"junction" path:"bin"`
	}

	var layout tooling
	if err := composition.Compose("/workspace", &layout); err != nil {
		t.Fatalf("Compose() error = %v", err)
	}

	if got := layout.Bin.Hooks.Path(); got != filepath.Join("/workspace", "hooks") {
		t.Fatalf("Hooks.Path() = %q, want %q", got, filepath.Join("/workspace", "hooks"))
	}
}

func TestZeroValueFileAndDirKindDispatch(t *testing.T) {
	base := t.TempDir()
	filePath := filepath.Join(base, "file")
	if err := os.WriteFile(filePath, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	var file File
	var dir Dir
	file.ComposePath(filePath)
	dir.ComposePath(base)
	if err := file.Validate(ValidateOptions{PathSafetyPolicy: policy.RejectSymlinkParents}); err != nil {
		t.Fatalf("File.Validate() on file: %v", err)
	}
	if err := dir.Validate(ValidateOptions{PathSafetyPolicy: policy.RejectSymlinkParents}); err != nil {
		t.Fatalf("Dir.Validate() on directory: %v", err)
	}

	file.ComposePath(base)
	dir.ComposePath(filePath)
	for _, tc := range []struct {
		name     string
		want     string
		validate func() error
		chown    func() error
	}{
		{"file on directory", "is not a file", func() error { return file.Validate(ValidateOptions{PathSafetyPolicy: policy.RejectSymlinkParents}) }, func() error { return file.Chown(-1, -1, DefaultContext()) }},
		{"dir on file", "is not a directory", func() error { return dir.Validate(ValidateOptions{PathSafetyPolicy: policy.RejectSymlinkParents}) }, func() error { return dir.Chown(-1, -1, DefaultContext()) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for name, operation := range map[string]func() error{"Validate": tc.validate, "Chown": tc.chown} {
				if err := operation(); err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Errorf("%s() error = %v, want %q", name, err, tc.want)
				}
			}
		})
	}
}

func TestExecValidateRejectsNonExecutableFile(t *testing.T) {
	var run Exec
	base := t.TempDir()
	run.ComposePath(filepath.Join(base, "bin", "run"))
	if err := os.MkdirAll(filepath.Dir(run.Path()), 0o755); err != nil {
		t.Fatalf("os.MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(run.Path(), []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	err := run.Validate(ValidateOptions{PathSafetyPolicy: policy.RejectSymlinkParents})
	if err == nil {
		t.Fatal("Validate() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "not an executable regular file") {
		t.Fatalf("Validate() error = %v, want executable validation error", err)
	}
}

func TestFileLinkValidateRejectsDirectoryTarget(t *testing.T) {
	var link FileLink
	base := t.TempDir()
	link.ComposePath(filepath.Join(base, "config.link"))

	targetDir := filepath.Join(base, "target")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll() error = %v", err)
	}
	link.SetTarget("target")

	err := link.Validate(ValidateOptions{PathSafetyPolicy: policy.RejectSymlinkParents})
	if err == nil {
		t.Fatal("Validate() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "is not a file") {
		t.Fatalf("Validate() error = %v, want file-link validation error", err)
	}
}

func TestFileValidateRejectsSymlinkParentByDefault(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkBase := filepath.Join(base, "alias")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.Symlink(realDir, linkBase); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	var config File
	config.ComposePath(filepath.Join(linkBase, "config.json"))
	err := config.Validate(ValidateOptions{PathSafetyPolicy: policy.RejectSymlinkParents})
	if err == nil {
		t.Fatal("Validate() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "is a symlink") {
		t.Fatalf("Validate() error = %v, want parent-symlink error", err)
	}
}

func TestFileValidateCanFollowSymlinkParentWhenEnabled(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkBase := filepath.Join(base, "alias")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.Symlink(realDir, linkBase); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	var config File
	config.ComposePath(filepath.Join(linkBase, "config.json"))

	opts := ValidateOptions{PathSafetyPolicy: policy.FollowSymlinks}
	if err := config.Validate(opts); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}

func TestExecValidateRejectsSymlinkLeaf(t *testing.T) {
	base := t.TempDir()
	targetPath := filepath.Join(base, "target.sh")

	if err := os.WriteFile(targetPath, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("os.WriteFile(target) error = %v", err)
	}

	var run Exec
	run.ComposePath(filepath.Join(base, "run.sh"))
	if err := os.Symlink(targetPath, run.Path()); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	err := run.Validate(ValidateOptions{PathSafetyPolicy: policy.RejectSymlinkParents})
	if err == nil {
		t.Fatal("Validate() error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "is a symlink, not a file") {
		t.Fatalf("Validate() error = %v, want symlink-leaf error", err)
	}
}

func TestDefaultContextUsesSafePathPolicy(t *testing.T) {
	if got := DefaultContext().PathSafetyPolicy; got != policy.RejectSymlinkParents {
		t.Fatalf("DefaultContext.PathSafetyPolicy = %v, want %v", got, policy.RejectSymlinkParents)
	}
}

func TestFileWriteBytesRejectsSymlinkLeaf(t *testing.T) {
	base := t.TempDir()
	targetPath := filepath.Join(base, "target.txt")
	linkPath := filepath.Join(base, "payload.txt")

	if err := os.WriteFile(targetPath, []byte("original"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(target) error = %v", err)
	}
	if err := os.Symlink(targetPath, linkPath); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	file := NewFile(linkPath)
	if err := file.WriteBytes([]byte("updated"), DefaultContext()); err == nil {
		t.Fatal("WriteBytes() error = nil, want non-nil for symlink leaf")
	}

	got, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("os.ReadFile(target) error = %v", err)
	}
	if string(got) != "original" {
		t.Fatalf("target content = %q, want %q", got, "original")
	}
}

func TestDirDeleteIfExistsRejectsSymlinkLeaf(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkPath := filepath.Join(base, "cache")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.Symlink(realDir, linkPath); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	dir := NewDir(linkPath)
	if err := dir.DeleteIfExists(DefaultContext()); err == nil {
		t.Fatal("DeleteIfExists() error = nil, want non-nil for symlink leaf")
	}

	if _, err := os.Stat(realDir); err != nil {
		t.Fatalf("os.Stat(real) error = %v", err)
	}
}

func TestFileWriteBytesRejectsSymlinkParentByDefault(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	file := NewFile(filepath.Join(linkParent, "payload.txt"))
	if err := file.WriteBytes([]byte("blocked"), DefaultContext()); err == nil {
		t.Fatal("WriteBytes() error = nil, want non-nil for symlink parent")
	}

	if _, err := os.Stat(filepath.Join(realDir, "payload.txt")); !os.IsNotExist(err) {
		t.Fatalf("os.Stat(real payload) error = %v, want not-exist", err)
	}
}

func TestFileWriteBytesCanFollowSymlinkParentWhenEnabled(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	ctx := DefaultContext()
	ctx.PathSafetyPolicy = policy.FollowSymlinks

	file := NewFile(filepath.Join(linkParent, "payload.txt"))
	if err := file.WriteBytes([]byte("allowed"), ctx); err != nil {
		t.Fatalf("WriteBytes() error = %v", err)
	}

	got, err := os.ReadFile(filepath.Join(realDir, "payload.txt"))
	if err != nil {
		t.Fatalf("os.ReadFile(real payload) error = %v", err)
	}
	if string(got) != "allowed" {
		t.Fatalf("real payload content = %q, want %q", got, "allowed")
	}
}

func TestFileInspectRejectsSymlinkParentByDefault(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "payload.txt"), []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(real payload) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	file := NewFile(filepath.Join(linkParent, "payload.txt"))
	if err := file.Inspect(DefaultContext(), func(src io.Reader) error { return nil }); err == nil {
		t.Fatal("Inspect() error = nil, want non-nil for symlink parent")
	}
}

func TestFileInspectCanFollowSymlinkParentWhenEnabled(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "payload.txt"), []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(real payload) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	ctx := DefaultContext()
	ctx.PathSafetyPolicy = policy.FollowSymlinks

	file := NewFile(filepath.Join(linkParent, "payload.txt"))
	var got string
	err := file.Inspect(ctx, func(src io.Reader) error {
		data, err := io.ReadAll(src)
		if err != nil {
			return err
		}
		got = string(data)
		return nil
	})
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if got != "payload" {
		t.Fatalf("Inspect() content = %q, want %q", got, "payload")
	}
}

func TestFileMatchRejectsSymlinkParentByDefault(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "payload.txt"), []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(real payload) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	file := NewFile(filepath.Join(linkParent, "payload.txt"))
	if _, err := file.Match(DefaultContext(), func(src io.Reader) (bool, error) { return false, nil }); err == nil {
		t.Fatal("Match() error = nil, want non-nil for symlink parent")
	}
}

func TestFileMatchCanFollowSymlinkParentWhenEnabled(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "payload.txt"), []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(real payload) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	ctx := DefaultContext()
	ctx.PathSafetyPolicy = policy.FollowSymlinks

	file := NewFile(filepath.Join(linkParent, "payload.txt"))
	matched, err := file.Match(ctx, func(src io.Reader) (bool, error) {
		data, err := io.ReadAll(src)
		if err != nil {
			return false, err
		}
		return string(data) == "payload", nil
	})
	if err != nil {
		t.Fatalf("Match() error = %v", err)
	}
	if !matched {
		t.Fatal("Match() = false, want true")
	}
}

func TestFileMatchIfExistsRejectsSymlinkParentByDefault(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "payload.txt"), []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(real payload) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	file := NewFile(filepath.Join(linkParent, "payload.txt"))
	if _, err := file.MatchIfExists(DefaultContext(), func(src io.Reader) (bool, error) { return false, nil }); err == nil {
		t.Fatal("MatchIfExists() error = nil, want non-nil for symlink parent")
	}
}

func TestExecEnsureRejectsSymlinkLeaf(t *testing.T) {
	base := t.TempDir()
	targetPath := filepath.Join(base, "target.sh")
	linkPath := filepath.Join(base, "tool.sh")

	if err := os.WriteFile(targetPath, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(target) error = %v", err)
	}
	if err := os.Symlink(targetPath, linkPath); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	execFile := NewExec(linkPath)
	if err := execFile.Ensure(DefaultContext()); err == nil {
		t.Fatal("Ensure() error = nil, want non-nil for symlink leaf")
	}
}

func TestLinkSyncRejectsSymlinkParentByDefault(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	var link Link
	link.ComposePath(filepath.Join(linkParent, "config.link"))
	link.SetTarget("configs/app.yaml")

	result, err := link.Save(DefaultContext())
	if err == nil {
		t.Fatal("Sync() error = nil, want non-nil for symlink parent")
	}
	if result != EffectFailed {
		t.Fatalf("Save() result = %v, want %v", result, EffectFailed)
	}
}

func TestFileCopyToPathRejectsSymlinkSourceLeaf(t *testing.T) {
	base := t.TempDir()
	targetPath := filepath.Join(base, "real-source.txt")
	linkPath := filepath.Join(base, "source.txt")
	dstPath := filepath.Join(base, "dest.txt")

	if err := os.WriteFile(targetPath, []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(target) error = %v", err)
	}
	if err := os.Symlink(targetPath, linkPath); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	src := NewFile(linkPath)
	if err := src.CopyToPath(dstPath, DefaultCopyOptions()); err == nil {
		t.Fatal("CopyToPath() error = nil, want non-nil for symlink source leaf")
	}
}

func TestFileCopyToPathRejectsSymlinkDestinationParentByDefault(t *testing.T) {
	base := t.TempDir()
	srcPath := filepath.Join(base, "source.txt")
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")

	if err := os.WriteFile(srcPath, []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(source) error = %v", err)
	}
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	src := NewFile(srcPath)
	dstPath := filepath.Join(linkParent, "dest.txt")
	if err := src.CopyToPath(dstPath, DefaultCopyOptions()); err == nil {
		t.Fatal("CopyToPath() error = nil, want non-nil for symlink destination parent")
	}
}

func TestFileCopyToPathCanFollowSymlinkDestinationParentWhenEnabled(t *testing.T) {
	base := t.TempDir()
	srcPath := filepath.Join(base, "source.txt")
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")

	if err := os.WriteFile(srcPath, []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(source) error = %v", err)
	}
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	src := NewFile(srcPath)
	dstPath := filepath.Join(linkParent, "dest.txt")
	opts := DefaultCopyOptions()
	opts.PathSafetyPolicy = policy.FollowSymlinks

	if err := src.CopyToPath(dstPath, opts); err != nil {
		t.Fatalf("CopyToPath() error = %v", err)
	}

	got, err := os.ReadFile(filepath.Join(realDir, "dest.txt"))
	if err != nil {
		t.Fatalf("os.ReadFile(real dest) error = %v", err)
	}
	if string(got) != "payload" {
		t.Fatalf("real dest content = %q, want %q", got, "payload")
	}
}

func TestEmptyPathPreservedAndRejectedByOperations(t *testing.T) {
	dir := NewDir("")
	file := NewFile("")
	exec := NewExec("")
	link := NewLink("")

	if dir.Path() != "" || file.Path() != "" || exec.Path() != "" || link.Path() != "" {
		t.Fatalf("empty constructors normalized to non-empty paths: dir=%q file=%q exec=%q link=%q", dir.Path(), file.Path(), exec.Path(), link.Path())
	}

	boundDir := NewDir(filepath.Join(t.TempDir(), "x"))
	boundDir.ComposePath("")
	if boundDir.Path() != "" {
		t.Fatalf("ComposePath(\"\") = %q, want empty", boundDir.Path())
	}

	// Validate checks PathSafetyPolicy before rejecting empty paths across all handlers.
	for name, v := range map[string]Validator{
		"dir":  dir,
		"file": file,
		"exec": exec,
		"link": link,
	} {
		if err := v.Validate(ValidateOptions{}); err == nil || !strings.Contains(err.Error(), "PathSafetyPolicy") {
			t.Errorf("%s.Validate(zero policy) = %v, want PathSafetyPolicy error", name, err)
		}
		if err := v.Validate(ValidateOptions{PathSafetyPolicy: policy.RejectSymlinkParents}); err == nil || !strings.Contains(err.Error(), "empty") {
			t.Errorf("%s.Validate(empty path) = %v, want empty-path error", name, err)
		}
	}

	// Empty Dir must never touch CWD on destructive or mutating operations.
	cwd := t.TempDir()
	sentinel := filepath.Join(cwd, "keep.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(cwd); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	if exists, err := dir.Exists(DefaultContext()); err == nil || exists {
		t.Fatalf("NewDir(\"\").Exists() = %v, %v; want false, error", exists, err)
	}
	if err := dir.DeleteIfExists(DefaultContext()); err == nil {
		t.Fatal("NewDir(\"\").DeleteIfExists() succeeded, want error")
	}
	if err := dir.Empty(DefaultContext()); err == nil {
		t.Fatal("NewDir(\"\").Empty() succeeded, want error")
	}
	if err := file.WriteBytes([]byte("x"), DefaultContext()); err == nil {
		t.Fatal("NewFile(\"\").WriteBytes() succeeded, want error")
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("sentinel in CWD was affected: %v", err)
	}
}
