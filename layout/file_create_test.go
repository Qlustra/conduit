package layout

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
)

func createContexts() map[string]Context {
	direct := DefaultContext
	atomic := DefaultContext
	atomic.WritePolicy = WriteAtomicReplace
	atomic.TempFilePlacement = TempFileAdjacent
	return map[string]Context{"direct": direct, "atomic": atomic}
}

func TestCreateFileOnly(t *testing.T) {
	for name, ctx := range createContexts() {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "child", "file")
			created, err := createFileOnly(path, []byte("first"), ctx)
			if !created || err != nil {
				t.Fatalf("create = %v, %v", created, err)
			}
			created, err = createFileOnly(path, []byte("second"), ctx)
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
			if err != nil || info.Mode().Perm() != ctx.FileMode.Perm() {
				t.Fatalf("mode = %v, %v", info, err)
			}
		})
	}
}

func TestCreateFileOnlyPreservesEmptyAndCleansExplicitTemp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "existing")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	ctx := DefaultContext
	ctx.WritePolicy = WriteAtomicReplace
	ctx.TempFilePlacement = TempFileDir
	ctx.TempDir = NewDir(filepath.Join(dir, "temp"))
	created, err := createFileOnly(path, []byte("not empty"), ctx)
	if created || err != nil {
		t.Fatalf("collision = %v, %v", created, err)
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) != 0 {
		t.Fatalf("content = %q, %v", data, err)
	}
	entries, err := os.ReadDir(ctx.TempDir.Path())
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary entries = %v, %v", entries, err)
	}
}

func TestCreateFileCollisionClassification(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "entry")
	if _, err := createFileCollision(path, os.ErrPermission); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("unrelated error = %v", err)
	}
	if _, err := createFileCollision(path, os.ErrExist); !errors.Is(err, os.ErrExist) {
		t.Fatalf("vanished collision = %v", err)
	}
	if err := os.Symlink("missing", path); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if created, err := createFileCollision(path, os.ErrExist); created || err == nil {
		t.Fatalf("wrong-kind collision = %v, %v", created, err)
	}
}

func TestCreateFileOnlyWrongKind(t *testing.T) {
	for name, ctx := range createContexts() {
		for _, kind := range []string{"directory", "dangling"} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				path := filepath.Join(t.TempDir(), "entry")
				var err error
				if kind == "directory" {
					err = os.Mkdir(path, 0700)
				} else {
					err = os.Symlink("missing", path)
				}
				if err != nil {
					t.Skipf("cannot create fixture: %v", err)
				}
				created, err := createFileOnly(path, []byte("new"), ctx)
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
	for name, ctx := range createContexts() {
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
					created, err := createFileOnly(path, []byte("complete"), ctx)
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

type failingCreateWriter struct {
	n                  int
	writeErr, closeErr error
	closed             bool
}

func (w *failingCreateWriter) Write([]byte) (int, error) { return w.n, w.writeErr }
func (w *failingCreateWriter) Close() error              { w.closed = true; return w.closeErr }

func TestWriteAndCloseFailure(t *testing.T) {
	writeErr, closeErr := errors.New("write"), errors.New("close")
	w := &failingCreateWriter{n: 1, writeErr: writeErr, closeErr: closeErr}
	err := writeAndClose(w, []byte("data"))
	if !w.closed || !errors.Is(err, writeErr) || !errors.Is(err, closeErr) {
		t.Fatalf("error = %v, closed = %v", err, w.closed)
	}
	w = &failingCreateWriter{n: 1}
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
	for _, placement := range []TempFilePlacement{TempFileDir, TempFileSystem} {
		ctx := DefaultContext
		ctx.WritePolicy = WriteAtomicReplace
		ctx.TempFilePlacement = placement
		ctx.TempDir = NewDir(tempDir)
		t.Setenv("TMPDIR", tempDir)
		path := filepath.Join(dir, "out")
		created, err := createFileOnly(path, []byte("data"), ctx)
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
