package fsys

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/qlustra/conduit/policy"
)

func testWriteOptions() map[string]WriteOptions {
	direct := WriteOptions{
		DirMode:       0o755,
		FileMode:      0o644,
		Safety:        policy.RejectSymlinkParents,
		Mode:          policy.WriteDirect,
		TempPlacement: policy.TempSystem,
	}
	atomic := direct
	atomic.Mode = policy.WriteAtomicReplace
	atomic.TempPlacement = policy.TempAdjacent
	return map[string]WriteOptions{"direct": direct, "atomic": atomic}
}

func TestCreateFileOnly(t *testing.T) {
	for name, opts := range testWriteOptions() {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "child", "file")
			created, err := CreateFileOnly(path, []byte("first"), opts)
			if !created || err != nil {
				t.Fatalf("create = %v, %v", created, err)
			}
			created, err = CreateFileOnly(path, []byte("second"), opts)
			if created || err != nil {
				t.Fatalf("collision = %v, %v", created, err)
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != "first" {
				t.Fatalf("content = %q, %v", data, err)
			}
			entries, err := os.ReadDir(filepath.Dir(path))
			if err != nil || len(entries) != 1 {
				t.Fatalf("entries = %v, %v", entries, err)
			}
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != opts.FileMode.Perm() {
				t.Fatalf("mode = %v, %v", info, err)
			}
		})
	}
}

func TestCreateFileOnlyPreservesEmptyAndCleansExplicitTemp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "existing")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	opts := WriteOptions{
		DirMode:       0o755,
		FileMode:      0o644,
		Safety:        policy.RejectSymlinkParents,
		Mode:          policy.WriteAtomicReplace,
		TempPlacement: policy.TempDir,
		TempDir:       filepath.Join(dir, "temp"),
	}
	created, err := CreateFileOnly(path, []byte("not empty"), opts)
	if created || err != nil {
		t.Fatalf("collision = %v, %v", created, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) != 0 {
		t.Fatalf("content = %q, %v", data, err)
	}
	entries, err := os.ReadDir(opts.TempDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary entries = %v, %v", entries, err)
	}
}

func TestCheckCreateCollisionClassification(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "entry")
	if _, err := checkCreateCollision(path, os.ErrPermission); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("unrelated error = %v", err)
	}
	if _, err := checkCreateCollision(path, os.ErrExist); !errors.Is(err, os.ErrExist) {
		t.Fatalf("vanished collision = %v", err)
	}
	if err := os.Symlink("missing", path); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if created, err := checkCreateCollision(path, os.ErrExist); created || err == nil {
		t.Fatalf("wrong-kind collision = %v, %v", created, err)
	}
}

func TestCreateFileOnlyWrongKind(t *testing.T) {
	for name, opts := range testWriteOptions() {
		for _, kind := range []string{"directory", "dangling"} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "entry")
				var err error
				if kind == "directory" {
					err = os.Mkdir(path, 0o700)
				} else {
					err = os.Symlink("missing", path)
				}
				if err != nil {
					t.Skipf("cannot create fixture: %v", err)
				}
				created, err := CreateFileOnly(path, []byte("new"), opts)
				if created || err == nil {
					t.Fatalf("wrong kind = %v, %v", created, err)
				}
				if kind == "dangling" {
					target, err := os.Readlink(path)
					if err != nil || target != "missing" {
						t.Fatalf("link = %q, %v", target, err)
					}
				}
			})
		}
	}
}

func TestCreateFileOnlyConcurrent(t *testing.T) {
	for name, opts := range testWriteOptions() {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "file")
			type result struct {
				created bool
				err     error
			}
			results := make(chan result, 32)
			var wg sync.WaitGroup
			for i := 0; i < cap(results); i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					created, err := CreateFileOnly(path, []byte("complete"), opts)
					results <- result{created, err}
				}()
			}
			wg.Wait()
			close(results)
			wins := 0
			for r := range results {
				if r.err != nil {
					t.Fatal(r.err)
				}
				if r.created {
					wins++
				}
			}
			if wins != 1 {
				t.Fatalf("winners = %d", wins)
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != "complete" {
				t.Fatalf("content = %q, %v", data, err)
			}
			entries, err := os.ReadDir(filepath.Dir(path))
			if err != nil || len(entries) != 1 {
				t.Fatalf("entries = %v, %v", entries, err)
			}
		})
	}
}

type failingWriteCloser struct {
	n                  int
	writeErr, closeErr error
	closed             bool
}

func (w *failingWriteCloser) Write([]byte) (int, error) { return w.n, w.writeErr }
func (w *failingWriteCloser) Close() error              { w.closed = true; return w.closeErr }

func TestWriteAndCloseFailure(t *testing.T) {
	writeErr, closeErr := errors.New("write"), errors.New("close")
	w := &failingWriteCloser{n: 1, writeErr: writeErr, closeErr: closeErr}
	err := writeAndClose(w, []byte("data"))
	if !w.closed || !errors.Is(err, writeErr) || !errors.Is(err, closeErr) {
		t.Fatalf("error = %v, closed = %v", err, w.closed)
	}
	w = &failingWriteCloser{n: 1}
	if err := writeAndClose(w, []byte("data")); !errors.Is(err, io.ErrShortWrite) || !w.closed {
		t.Fatalf("short write = %v", err)
	}
}

func TestCreateFileOnlyCrossDevice(t *testing.T) {
	probe, err := os.CreateTemp("/dev/shm", "conduit-create-probe-")
	if err != nil {
		t.Skipf("cross-device fixture unavailable: %v", err)
	}
	probePath := probe.Name()
	probe.Close()
	defer os.Remove(probePath)
	dir := t.TempDir()
	probeLink := filepath.Join(dir, "probe")
	err = os.Link(probePath, probeLink)
	if err == nil {
		os.Remove(probeLink)
		t.Skip("fixture is on the same filesystem")
	}
	if !errors.Is(err, syscall.EXDEV) {
		t.Skipf("cross-device fixture unsupported: %v", err)
	}
	tempDir, err := os.MkdirTemp("/dev/shm", "conduit-create-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tempDir) })
	for _, placement := range []policy.TempPlacement{policy.TempDir, policy.TempSystem} {
		opts := WriteOptions{
			DirMode:       0o755,
			FileMode:      0o644,
			Safety:        policy.RejectSymlinkParents,
			Mode:          policy.WriteAtomicReplace,
			TempPlacement: placement,
			TempDir:       tempDir,
		}
		t.Setenv("TMPDIR", tempDir)
		path := filepath.Join(dir, "out")
		created, err := CreateFileOnly(path, []byte("data"), opts)
		if created || !errors.Is(err, syscall.EXDEV) {
			t.Fatalf("cross-device = %v, %v", created, err)
		}
		if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("destination exists or stat failed: %v", err)
		}
		entries, err := os.ReadDir(tempDir)
		if err != nil || len(entries) != 0 {
			t.Fatalf("temporary entries = %v, %v", entries, err)
		}
	}
}

func TestAtomicReplaceErrorIncludesCorrectiveActions(t *testing.T) {
	err := atomicReplaceError("/workspace/out.txt", "/tmp/conduit-out", os.ErrInvalid)
	text := err.Error()
	for _, want := range []string{
		"atomic replace failed",
		"TempAdjacent",
		"TempDir",
		"WriteDirect",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("atomicReplaceError() = %q, want %q", text, want)
		}
	}
}

func TestMeasureFileIsIndependentAndDemandDriven(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	metadata, err := MeasureFile(path, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !metadata.Present || metadata.Size != 4 || metadata.ContentMeasured || metadata.Checksum != "" {
		t.Fatalf("unexpected metadata measurement: %+v", metadata)
	}
	if metadata.Permissions != 0o600 {
		t.Fatalf("permissions = %v, want 0600", metadata.Permissions)
	}
	content, err := MeasureFile(path, true, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !content.ContentMeasured || content.Checksum == "" || content.Permissions != metadata.Permissions {
		t.Fatalf("unexpected content measurement: %+v", content)
	}
	if metadata.ContentMeasured || metadata.Checksum != "" {
		t.Fatal("later acquisition changed earlier value")
	}
	missing, err := MeasureFile(path+"-missing", true, nil)
	if err != nil || missing.Present || !missing.ContentMeasured {
		t.Fatalf("missing measurement = %+v, %v", missing, err)
	}
}

func TestInspectAndEnumerateDir(t *testing.T) {
	dir := t.TempDir()
	filePath := filepath.Join(dir, "a.txt")
	subDir := filepath.Join(dir, "sub")
	linkPath := filepath.Join(dir, "ln")
	if err := os.WriteFile(filePath, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("a.txt", linkPath); err != nil {
		t.Fatal(err)
	}

	if entry, err := Inspect(filePath, KindFile, policy.RejectSymlinkParents); err != nil || !entry.Present {
		t.Fatalf("Inspect file = %+v, %v", entry, err)
	}
	if _, err := Inspect(linkPath, KindFile, policy.RejectSymlinkParents); err == nil {
		t.Fatal("Inspect link as file succeeded, want error")
	}
	if entry, err := Inspect(filepath.Join(dir, "missing"), KindFile, policy.RejectSymlinkParents); err != nil || entry.Present {
		t.Fatalf("Inspect missing = %+v, %v", entry, err)
	}
	if target, err := ReadLink(linkPath, policy.RejectSymlinkParents); err != nil || target != "a.txt" {
		t.Fatalf("ReadLink = %q, %v", target, err)
	}
	entries, present, err := EnumerateDir(dir, policy.RejectSymlinkParents)
	if err != nil || !present || len(entries) != 3 {
		t.Fatalf("EnumerateDir = %+v, %v, %v", entries, present, err)
	}
	if !KindFile.Matches(entries["a.txt"]) || !KindDir.Matches(entries["sub"]) || !KindLink.Matches(entries["ln"]) {
		t.Fatalf("unexpected enumerated kinds: %+v", entries)
	}
}

func TestEnumerateDirEntriesDiscardsPartialAcquisition(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a", "b"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dirEntries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "b")); err != nil {
		t.Fatal(err)
	}
	facts, err := enumerateDirEntries(root, dirEntries)
	if !errors.Is(err, os.ErrNotExist) || facts != nil {
		t.Fatalf("partial facts %#v error %v", facts, err)
	}
}

func TestStageAtomicTempUsesPrivateStageDir(t *testing.T) {
	for _, tc := range []struct {
		name      string
		placement policy.TempPlacement
	}{
		{"system", policy.TempSystem},
		{"tempdir", policy.TempDir},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tempBase := filepath.Join(root, "tmp")
			if err := os.Mkdir(tempBase, 0o755); err != nil {
				t.Fatal(err)
			}
			if tc.placement == policy.TempSystem {
				t.Setenv("TMPDIR", tempBase)
			}
			opts := WriteOptions{
				DirMode:       0o755,
				FileMode:      0o644,
				Safety:        policy.RejectSymlinkParents,
				Mode:          policy.WriteAtomicReplace,
				TempPlacement: tc.placement,
				TempDir:       tempBase,
			}
			dest := filepath.Join(root, "secret.env")
			staged, err := stageAtomicTemp(dest, []byte("SECRET=1\n"), opts)
			if err != nil {
				t.Fatalf("stageAtomicTemp() error = %v", err)
			}
			defer func() { _ = staged.cleanup() }()

			if staged.stageDir == "" {
				t.Fatal("expected non-empty private staging directory")
			}
			if filepath.Dir(staged.path) != staged.stageDir {
				t.Fatalf("staged file %q not inside stageDir %q", staged.path, staged.stageDir)
			}
			if strings.Contains(staged.path, "secret.env") {
				t.Fatalf("staged path %q leaked destination basename", staged.path)
			}
			dirInfo, err := os.Lstat(staged.stageDir)
			if err != nil {
				t.Fatal(err)
			}
			if got := dirInfo.Mode().Perm(); got != 0o700 {
				t.Fatalf("stageDir mode = %#o, want 0700", got)
			}
			fileInfo, err := os.Lstat(staged.path)
			if err != nil {
				t.Fatal(err)
			}
			if got := fileInfo.Mode().Perm(); got != 0o644 {
				t.Fatalf("staged file mode = %#o, want 0644", got)
			}
			if err := staged.cleanupStrict(); err != nil {
				t.Fatalf("cleanupStrict() error = %v", err)
			}
			entries, err := os.ReadDir(tempBase)
			if err != nil || len(entries) != 0 {
				t.Fatalf("leftover entries in tempBase: %v, %v", entries, err)
			}
		})
	}
}

func TestWriteFileAtomicCleansPrivateStageDir(t *testing.T) {
	root := t.TempDir()
	tempBase := filepath.Join(root, "tmp")
	if err := os.Mkdir(tempBase, 0o755); err != nil {
		t.Fatal(err)
	}
	opts := WriteOptions{
		DirMode:       0o755,
		FileMode:      0o644,
		Safety:        policy.RejectSymlinkParents,
		Mode:          policy.WriteAtomicReplace,
		TempPlacement: policy.TempDir,
		TempDir:       tempBase,
	}
	dest := filepath.Join(root, "out.txt")
	if err := WriteFile(dest, []byte("hello"), opts); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	entries, err := os.ReadDir(tempBase)
	if err != nil || len(entries) != 0 {
		t.Fatalf("leftover staging entries after WriteFile: %v, %v", entries, err)
	}
}

func TestMeasureFileRejectsNonRegularEntries(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(regular, []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(regular, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	for _, withChecksum := range []bool{false, true} {
		if _, err := MeasureFile(sub, withChecksum, nil); err == nil {
			t.Fatalf("MeasureFile(dir, checksum=%v) succeeded, want error", withChecksum)
		}
		if _, err := MeasureFile(link, withChecksum, nil); err == nil {
			t.Fatalf("MeasureFile(symlink, checksum=%v) succeeded, want error", withChecksum)
		}
	}
}

func TestValidateChildNameAndDeclaredRelativePath(t *testing.T) {
	for _, bad := range []string{"", ".", "..", "a/b", `a\b`, "/abs", "a\x00b"} {
		if err := ValidateChildName("member", bad); err == nil {
			t.Errorf("ValidateChildName(%q) = nil, want error", bad)
		}
	}
	if err := ValidateChildName("member", "valid-name.txt"); err != nil {
		t.Fatalf("ValidateChildName(valid) = %v", err)
	}
	if err := ValidateDeclaredRelativePath("sub/file\x00.txt"); err == nil {
		t.Fatal("ValidateDeclaredRelativePath accepted NUL byte")
	}
	if err := ValidateDeclaredRelativePath("/etc/passwd"); err == nil {
		t.Fatal("ValidateDeclaredRelativePath accepted absolute path")
	}
	if err := ValidateDeclaredRelativePath("sub/file.txt"); err != nil {
		t.Fatalf("ValidateDeclaredRelativePath(valid) = %v", err)
	}
}

func TestReplaceSymlinkDirectAndAtomic(t *testing.T) {
	for _, tc := range []struct {
		name      string
		mode      policy.Write
		placement policy.TempPlacement
	}{
		{"direct", policy.WriteDirect, policy.TempSystem},
		{"atomic-adjacent", policy.WriteAtomicReplace, policy.TempAdjacent},
		{"atomic-tempdir", policy.WriteAtomicReplace, policy.TempDir},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			tempDir := filepath.Join(root, "tmp")
			if err := os.Mkdir(tempDir, 0o755); err != nil {
				t.Fatal(err)
			}
			linkPath := filepath.Join(root, "nested", "current")
			opts := WriteOptions{
				DirMode:       0o755,
				FileMode:      0o644,
				Safety:        policy.RejectSymlinkParents,
				Mode:          tc.mode,
				TempPlacement: tc.placement,
				TempDir:       tempDir,
			}

			// Create new symlink.
			if err := ReplaceSymlink(linkPath, "v1", opts); err != nil {
				t.Fatalf("ReplaceSymlink(create) error = %v", err)
			}
			if got, err := os.Readlink(linkPath); err != nil || got != "v1" {
				t.Fatalf("Readlink after create = %q, %v", got, err)
			}

			// Replace existing symlink.
			if err := ReplaceSymlink(linkPath, "v2", opts); err != nil {
				t.Fatalf("ReplaceSymlink(replace) error = %v", err)
			}
			if got, err := os.Readlink(linkPath); err != nil || got != "v2" {
				t.Fatalf("Readlink after replace = %q, %v", got, err)
			}

			// No leftover staging entries in parent dir or tempDir.
			entries, err := os.ReadDir(filepath.Dir(linkPath))
			if err != nil || len(entries) != 1 {
				t.Fatalf("parent entries = %v, %v; want only link", entries, err)
			}
			tmpEntries, err := os.ReadDir(tempDir)
			if err != nil || len(tmpEntries) != 0 {
				t.Fatalf("tempDir entries = %v, %v; want empty", tmpEntries, err)
			}
		})
	}
}

func TestReplaceSymlinkAtomicCrossDevicePreservesExisting(t *testing.T) {
	probe, err := os.CreateTemp("/dev/shm", "conduit-link-probe-")
	if err != nil {
		t.Skipf("cross-device fixture unavailable: %v", err)
	}
	probePath := probe.Name()
	probe.Close()
	defer os.Remove(probePath)

	dir := t.TempDir()
	probeLink := filepath.Join(dir, "probe")
	if err := os.Link(probePath, probeLink); err == nil {
		os.Remove(probeLink)
		t.Skip("fixture is on the same filesystem")
	} else if !errors.Is(err, syscall.EXDEV) {
		t.Skipf("cross-device fixture unsupported: %v", err)
	}

	tempDir, err := os.MkdirTemp("/dev/shm", "conduit-link-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tempDir) })

	linkPath := filepath.Join(dir, "current")
	if err := os.Symlink("v1", linkPath); err != nil {
		t.Fatal(err)
	}
	opts := WriteOptions{
		DirMode:       0o755,
		FileMode:      0o644,
		Safety:        policy.RejectSymlinkParents,
		Mode:          policy.WriteAtomicReplace,
		TempPlacement: policy.TempDir,
		TempDir:       tempDir,
	}
	if err := ReplaceSymlink(linkPath, "v2", opts); !errors.Is(err, syscall.EXDEV) {
		t.Fatalf("ReplaceSymlink(EXDEV) = %v, want EXDEV", err)
	}
	if got, err := os.Readlink(linkPath); err != nil || got != "v1" {
		t.Fatalf("existing symlink lost after EXDEV: %q, %v", got, err)
	}
	entries, err := os.ReadDir(tempDir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("leftover staging entries after EXDEV: %v, %v", entries, err)
	}
}
