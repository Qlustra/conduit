package layout

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qlustra/conduit/policy"
)

func TestFileOpenReadReadsExistingFile(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	handle, err := file.OpenRead(DefaultContext(), policy.OpenExisting)
	if err != nil {
		t.Fatalf("OpenRead() error = %v", err)
	}
	defer handle.Close()

	data, err := io.ReadAll(handle)
	if err != nil {
		t.Fatalf("io.ReadAll() error = %v", err)
	}
	if string(data) != "payload" {
		t.Fatalf("read content = %q, want %q", data, "payload")
	}
}

func TestFileOpenReadCanCreateMissingFile(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "nested", "payload.txt"))

	handle, err := file.OpenRead(DefaultContext(), policy.OpenOrCreate)
	if err != nil {
		t.Fatalf("OpenRead(OpenOrCreate) error = %v", err)
	}
	if err := handle.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	info, err := os.Stat(file.Path())
	if err != nil {
		t.Fatalf("os.Stat() error = %v", err)
	}
	if info.Size() != 0 {
		t.Fatalf("created file size = %d, want 0", info.Size())
	}
}

func TestFileOpenRewriteCreatesParentsAndTruncates(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "nested", "payload.txt"))
	if err := os.MkdirAll(filepath.Dir(file.Path()), 0o755); err != nil {
		t.Fatalf("os.MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(file.Path(), []byte("stale"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	handle, err := file.OpenRewrite(DefaultContext(), policy.OpenOrCreate)
	if err != nil {
		t.Fatalf("OpenRewrite() error = %v", err)
	}
	if _, err := handle.WriteString("fresh"); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}
	if err := handle.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	got, err := os.ReadFile(file.Path())
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	if string(got) != "fresh" {
		t.Fatalf("file content = %q, want %q", got, "fresh")
	}
}

func TestFileOpenExclusiveFailsWhenFileExists(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	handle, err := file.OpenWrite(DefaultContext(), policy.OpenOrCreateExclusive)
	if err == nil {
		handle.Close()
		t.Fatal("OpenWrite(policy.OpenOrCreateExclusive) error = nil, want non-nil")
	}
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("OpenWrite(policy.OpenOrCreateExclusive) error = %v, want os.ErrExist", err)
	}
}

func TestFileOpenAppendAlwaysAppends(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte("alpha"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	handle, err := file.OpenAppend(DefaultContext(), policy.OpenExisting)
	if err != nil {
		t.Fatalf("OpenAppend() error = %v", err)
	}
	if _, err := handle.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("Seek() error = %v", err)
	}
	if _, err := handle.WriteString("beta"); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}
	if err := handle.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	got, err := os.ReadFile(file.Path())
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	if string(got) != "alphabeta" {
		t.Fatalf("file content = %q, want %q", got, "alphabeta")
	}
}

func TestFileOpenRewriteAppendTruncatesThenAppends(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "app.log"))
	if err := os.WriteFile(file.Path(), []byte("stale log"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	handle, err := file.OpenRewriteAppend(DefaultContext(), policy.OpenExisting)
	if err != nil {
		t.Fatalf("OpenRewriteAppend() error = %v", err)
	}
	if _, err := handle.WriteString("alpha"); err != nil {
		t.Fatalf("WriteString(alpha) error = %v", err)
	}
	if _, err := handle.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("Seek() error = %v", err)
	}
	if _, err := handle.WriteString("beta"); err != nil {
		t.Fatalf("WriteString(beta) error = %v", err)
	}
	if err := handle.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	got, err := os.ReadFile(file.Path())
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	if string(got) != "alphabeta" {
		t.Fatalf("file content = %q, want %q", got, "alphabeta")
	}
}

func TestFileOpenReadWriteSupportsReadAndWrite(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte("alpha"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	handle, err := file.OpenReadWrite(DefaultContext(), policy.OpenExisting)
	if err != nil {
		t.Fatalf("OpenReadWrite() error = %v", err)
	}
	defer handle.Close()

	buf := make([]byte, 5)
	if _, err := io.ReadFull(handle, buf); err != nil {
		t.Fatalf("ReadFull() error = %v", err)
	}
	if string(buf) != "alpha" {
		t.Fatalf("read content = %q, want %q", buf, "alpha")
	}
	if _, err := handle.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("Seek() error = %v", err)
	}
	if _, err := handle.WriteString("omega"); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}
}

func TestFileOpenRejectsUnsupportedPolicy(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))

	_, err := file.OpenRead(DefaultContext(), policy.Open(99))
	if err == nil {
		t.Fatal("OpenRead(unsupported policy) error = nil, want non-nil")
	}
	if !strings.Contains(err.Error(), "unsupported open policy") {
		t.Fatalf("OpenRead(unsupported policy) error = %v, want unsupported policy", err)
	}
}

func TestFileOpenRejectsSymlinkLeaf(t *testing.T) {
	base := t.TempDir()
	target := filepath.Join(base, "target.txt")
	link := NewFile(filepath.Join(base, "payload.txt"))

	if err := os.WriteFile(target, []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(target) error = %v", err)
	}
	if err := os.Symlink(target, link.Path()); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	if handle, err := link.OpenRead(DefaultContext(), policy.OpenExisting); err == nil {
		handle.Close()
		t.Fatal("OpenRead() error = nil, want non-nil for symlink leaf")
	}
}

func TestFileOpenRejectsSymlinkParentByDefault(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")
	file := NewFile(filepath.Join(linkParent, "payload.txt"))

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	if handle, err := file.OpenWrite(DefaultContext(), policy.OpenOrCreate); err == nil {
		handle.Close()
		t.Fatal("OpenWrite() error = nil, want non-nil for symlink parent")
	}
	if _, err := os.Stat(filepath.Join(realDir, "payload.txt")); !os.IsNotExist(err) {
		t.Fatalf("os.Stat(real payload) error = %v, want not-exist", err)
	}
}

func TestFileOpenCanFollowSymlinkParentWhenEnabled(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")
	file := NewFile(filepath.Join(linkParent, "payload.txt"))

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	ctx := DefaultContext()
	ctx.PathSafetyPolicy = policy.FollowSymlinks
	handle, err := file.OpenWrite(ctx, policy.OpenOrCreate)
	if err != nil {
		t.Fatalf("OpenWrite() error = %v", err)
	}
	if _, err := handle.WriteString("payload"); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}
	if err := handle.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	got, err := os.ReadFile(filepath.Join(realDir, "payload.txt"))
	if err != nil {
		t.Fatalf("os.ReadFile(real payload) error = %v", err)
	}
	if string(got) != "payload" {
		t.Fatalf("real payload = %q, want %q", got, "payload")
	}
}

func TestFileAppendBytesCreatesParentDirs(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "nested", "payload.txt"))

	if err := file.AppendBytes([]byte("alpha"), DefaultContext()); err != nil {
		t.Fatalf("AppendBytes() error = %v", err)
	}

	got, err := os.ReadFile(file.Path())
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	if string(got) != "alpha" {
		t.Fatalf("appended content = %q, want %q", got, "alpha")
	}
}

func TestFileAppendStringAppendsToExistingFile(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))

	if err := os.WriteFile(file.Path(), []byte("alpha"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}
	if err := file.AppendString("beta", DefaultContext()); err != nil {
		t.Fatalf("AppendString() error = %v", err)
	}

	got, err := os.ReadFile(file.Path())
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	if string(got) != "alphabeta" {
		t.Fatalf("appended content = %q, want %q", got, "alphabeta")
	}
}

func TestFileAppendFileAppendsSourceContent(t *testing.T) {
	base := t.TempDir()
	dst := NewFile(filepath.Join(base, "dest.txt"))
	src := NewFile(filepath.Join(base, "source.txt"))

	if err := os.WriteFile(dst.Path(), []byte("alpha"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(dest) error = %v", err)
	}
	if err := os.WriteFile(src.Path(), []byte("beta"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(src) error = %v", err)
	}
	if err := dst.AppendFile(src, DefaultContext()); err != nil {
		t.Fatalf("AppendFile() error = %v", err)
	}

	got, err := os.ReadFile(dst.Path())
	if err != nil {
		t.Fatalf("os.ReadFile(dest) error = %v", err)
	}
	if string(got) != "alphabeta" {
		t.Fatalf("appended content = %q, want %q", got, "alphabeta")
	}
}

func TestFileAppendFilesPreservesOrder(t *testing.T) {
	base := t.TempDir()
	dst := NewFile(filepath.Join(base, "dest.txt"))
	first := NewFile(filepath.Join(base, "one.txt"))
	second := NewFile(filepath.Join(base, "two.txt"))

	if err := os.WriteFile(first.Path(), []byte("one\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(first) error = %v", err)
	}
	if err := os.WriteFile(second.Path(), []byte("two\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(second) error = %v", err)
	}
	if err := dst.AppendFiles(DefaultContext(), first, second); err != nil {
		t.Fatalf("AppendFiles() error = %v", err)
	}

	got, err := os.ReadFile(dst.Path())
	if err != nil {
		t.Fatalf("os.ReadFile(dest) error = %v", err)
	}
	if string(got) != "one\ntwo\n" {
		t.Fatalf("appended content = %q, want %q", got, "one\ntwo\n")
	}
}

func TestFileAppendFilesReturnsPartialWriteOnError(t *testing.T) {
	base := t.TempDir()
	dst := NewFile(filepath.Join(base, "dest.txt"))
	first := NewFile(filepath.Join(base, "one.txt"))
	missing := NewFile(filepath.Join(base, "missing.txt"))

	if err := os.WriteFile(first.Path(), []byte("one\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(first) error = %v", err)
	}

	err := dst.AppendFiles(DefaultContext(), first, missing)
	if err == nil {
		t.Fatal("AppendFiles() error = nil, want non-nil")
	}

	got, readErr := os.ReadFile(dst.Path())
	if readErr != nil {
		t.Fatalf("os.ReadFile(dest) error = %v", readErr)
	}
	if string(got) != "one\n" {
		t.Fatalf("partial content = %q, want %q", got, "one\n")
	}
}

func TestFileAppendFileRejectsSelfAppend(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))

	if err := os.WriteFile(file.Path(), []byte("alpha"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	err := file.AppendFile(file, DefaultContext())
	if err == nil {
		t.Fatal("AppendFile() error = nil, want non-nil")
	}
}

func TestFileAppendReaderRejectsNilSource(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))

	err := file.AppendReader(nil, DefaultContext())
	if err == nil {
		t.Fatal("AppendReader() error = nil, want non-nil")
	}
}

func TestFileAppendFilesWithNoSourcesIsNoOp(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))

	if err := file.AppendFiles(DefaultContext()); err != nil {
		t.Fatalf("AppendFiles() error = %v", err)
	}
	if exists, err := file.Exists(DefaultContext()); err != nil || exists {
		t.Fatalf("AppendFiles() Exists() = %v, %v; want false, nil", exists, err)
	}
}

func TestFileWriteBytesDirectKeepsExistingBehavior(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "direct.txt"))

	if err := file.WriteBytes([]byte("direct"), DefaultContext()); err != nil {
		t.Fatalf("WriteBytes() error = %v", err)
	}
	got, err := os.ReadFile(file.Path())
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	if string(got) != "direct" {
		t.Fatalf("content = %q, want direct", got)
	}
}

func TestFileWriteBytesAtomicReplace(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "atomic.txt"))
	if err := file.WriteBytes([]byte("old"), DefaultContext()); err != nil {
		t.Fatalf("initial WriteBytes() error = %v", err)
	}

	ctx := DefaultContext()
	ctx.WritePolicy = policy.WriteAtomicReplace
	if err := file.WriteBytes([]byte("new"), ctx); err != nil {
		t.Fatalf("atomic WriteBytes() error = %v", err)
	}

	got, err := os.ReadFile(file.Path())
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	if string(got) != "new" {
		t.Fatalf("content = %q, want new", got)
	}
}

func TestFileWriteBytesAtomicRequiresTempDirWhenConfigured(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "atomic.txt"))
	ctx := DefaultContext()
	ctx.WritePolicy = policy.WriteAtomicReplace
	ctx.TempFilePlacement = policy.TempDir

	err := file.WriteBytes([]byte("new"), ctx)
	if err == nil {
		t.Fatal("WriteBytes() error = nil, want missing temp dir error")
	}
	if !strings.Contains(err.Error(), "TempDir") {
		t.Fatalf("WriteBytes() error = %v, want TempDir guidance", err)
	}
}

func TestFileWriteBytesAtomicCustomTempDir(t *testing.T) {
	base := t.TempDir()
	file := NewFile(filepath.Join(base, "out", "atomic.txt"))
	tempDir := NewDir(filepath.Join(base, "tmp"))
	ctx := DefaultContext()
	ctx.WritePolicy = policy.WriteAtomicReplace
	ctx.TempFilePlacement = policy.TempDir
	ctx.TempDir = tempDir

	if err := file.WriteBytes([]byte("custom-temp"), ctx); err != nil {
		t.Fatalf("WriteBytes() error = %v", err)
	}
	got, err := os.ReadFile(file.Path())
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	if string(got) != "custom-temp" {
		t.Fatalf("content = %q, want custom-temp", got)
	}
	entries, err := os.ReadDir(tempDir.Path())
	if err != nil {
		t.Fatalf("os.ReadDir(tempDir) error = %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("temp dir entries = %d, want cleanup", len(entries))
	}
}

func TestFileWriteBytesAtomicAdjacentPlacementCleansTemp(t *testing.T) {
	base := t.TempDir()
	file := NewFile(filepath.Join(base, "atomic.txt"))
	ctx := DefaultContext()
	ctx.WritePolicy = policy.WriteAtomicReplace
	ctx.TempFilePlacement = policy.TempAdjacent

	if err := file.WriteBytes([]byte("adjacent"), ctx); err != nil {
		t.Fatalf("WriteBytes() error = %v", err)
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		t.Fatalf("os.ReadDir(base) error = %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "atomic.txt" {
		t.Fatalf("entries = %+v, want only destination", entries)
	}
}

func TestFileWriteBytesRejectsUnsupportedAtomicOptions(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "atomic.txt"))
	ctx := DefaultContext()
	ctx.WritePolicy = policy.Write(99)
	err := file.WriteBytes([]byte("data"), ctx)
	if err == nil || !strings.Contains(err.Error(), "unsupported write policy") {
		t.Fatalf("WriteBytes() error = %v, want unsupported write policy", err)
	}

	ctx = DefaultContext()
	ctx.WritePolicy = policy.WriteAtomicReplace
	ctx.TempFilePlacement = policy.TempPlacement(99)
	err = file.WriteBytes([]byte("data"), ctx)
	if err == nil || !strings.Contains(err.Error(), "unsupported temp file placement") {
		t.Fatalf("WriteBytes() error = %v, want unsupported temp file placement", err)
	}
}

func TestFileAppendFileRejectsSourceSymlinkParentByDefault(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "src.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink(realDir, alias); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	dst := NewFile(filepath.Join(base, "dst.txt"))
	src := NewFile(filepath.Join(alias, "src.txt"))
	if err := dst.AppendFile(src, DefaultContext()); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("AppendFile(symlink parent src) = %v, want symlink-parent error", err)
	}

	ctx := DefaultContext()
	ctx.PathSafetyPolicy = policy.FollowSymlinks
	if err := dst.AppendFile(src, ctx); err != nil {
		t.Fatalf("AppendFile(FollowSymlinks) error = %v", err)
	}
}
