package layout

import (
	"bufio"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileInspectAndMatchRejectNilCallbacksAndInvalidOptions(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte("payload"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := file.Inspect(DefaultContext(), nil); err == nil {
		t.Fatal("Inspect(nil) = nil, want error")
	}
	if _, err := file.Match(DefaultContext(), nil); err == nil {
		t.Fatal("Match(nil) = nil, want error")
	}
	if err := file.InspectTokens(DefaultContext(), TokenOptions{}, nil); err == nil {
		t.Fatal("InspectTokens(nil) = nil, want error")
	}
	if err := file.InspectTokens(DefaultContext(), TokenOptions{MaxTokenSize: -1}, func(string) error { return nil }); err == nil {
		t.Fatal("InspectTokens(negative MaxTokenSize) = nil, want error")
	}
	if _, err := file.MatchTokens(DefaultContext(), TokenOptions{}, nil); err == nil {
		t.Fatal("MatchTokens(nil) = nil, want error")
	}
	if _, err := file.MatchTokens(DefaultContext(), TokenOptions{MaxTokenSize: -1}, func(string) (bool, error) { return false, nil }); err == nil {
		t.Fatal("MatchTokens(negative MaxTokenSize) = nil, want error")
	}
}

func TestFileInspectReadsExistingFile(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte("  \nvalue\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	var lines []string
	err := file.Inspect(DefaultContext(), func(src io.Reader) error {
		scanner := bufio.NewScanner(src)
		for scanner.Scan() {
			lines = append(lines, scanner.Text())
		}
		return scanner.Err()
	})
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if strings.Join(lines, "|") != "  |value" {
		t.Fatalf("Inspect() lines = %q, want %q", strings.Join(lines, "|"), "  |value")
	}
}

func TestFileInspectReturnsCallbackError(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	wantErr := errors.New("stop")
	err := file.Inspect(DefaultContext(), func(src io.Reader) error {
		_, _ = io.Copy(io.Discard, src)
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("Inspect() error = %v, want %v", err, wantErr)
	}
}

func TestFileMatchReadsExistingFile(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte("# note\n\nvalue\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	matched, err := file.Match(DefaultContext(), func(src io.Reader) (bool, error) {
		scanner := bufio.NewScanner(src)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			return true, nil
		}
		return false, scanner.Err()
	})
	if err != nil {
		t.Fatalf("Match() error = %v", err)
	}
	if !matched {
		t.Fatal("Match() = false, want true")
	}
}

func TestFileMatchReturnsCallbackError(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	wantErr := errors.New("boom")
	matched, err := file.Match(DefaultContext(), func(src io.Reader) (bool, error) {
		_, _ = io.Copy(io.Discard, src)
		return false, wantErr
	})
	if matched {
		t.Fatal("Match() = true, want false on error")
	}
	if !errors.Is(err, wantErr) {
		t.Fatalf("Match() error = %v, want %v", err, wantErr)
	}
}

func TestFileMatchIfExistsReturnsFalseForMissingFile(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "missing.txt"))
	called := false

	matched, err := file.MatchIfExists(DefaultContext(), func(src io.Reader) (bool, error) {
		called = true
		return true, nil
	})
	if err != nil {
		t.Fatalf("MatchIfExists() error = %v", err)
	}
	if matched {
		t.Fatal("MatchIfExists() = true, want false for missing file")
	}
	if called {
		t.Fatal("MatchIfExists() called matcher for missing file")
	}
}

func TestFileMatchIfExistsMatchesPresentFile(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte("# note\n\nvalue\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	matched, err := file.MatchIfExists(DefaultContext(), func(src io.Reader) (bool, error) {
		scanner := bufio.NewScanner(src)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			return true, nil
		}
		return false, scanner.Err()
	})
	if err != nil {
		t.Fatalf("MatchIfExists() error = %v", err)
	}
	if !matched {
		t.Fatal("MatchIfExists() = false, want true")
	}
}

func TestFileInspectAndMatchTokensAndLines(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte("alpha beta\ngamma\n"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	var tokens []string
	if err := file.InspectTokens(DefaultContext(), TokenOptions{Split: bufio.ScanWords}, func(token string) error {
		tokens = append(tokens, token)
		return nil
	}); err != nil {
		t.Fatalf("InspectTokens() error = %v", err)
	}
	if strings.Join(tokens, ",") != "alpha,beta,gamma" {
		t.Fatalf("InspectTokens() tokens = %q, want %q", strings.Join(tokens, ","), "alpha,beta,gamma")
	}

	matched, err := file.MatchTokens(DefaultContext(), TokenOptions{Split: bufio.ScanWords}, func(token string) (bool, error) {
		return token == "gamma", nil
	})
	if err != nil || !matched {
		t.Fatalf("MatchTokens() = %v, %v, want true", matched, err)
	}

	var lines []string
	if err := file.InspectLines(DefaultContext(), func(line string) error {
		lines = append(lines, line)
		return nil
	}); err != nil {
		t.Fatalf("InspectLines() error = %v", err)
	}
	if strings.Join(lines, "|") != "alpha beta|gamma" {
		t.Fatalf("InspectLines() = %q, want %q", strings.Join(lines, "|"), "alpha beta|gamma")
	}

	matched, err = file.MatchLines(DefaultContext(), func(line string) (bool, error) {
		return line == "gamma", nil
	})
	if err != nil || !matched {
		t.Fatalf("MatchLines() = %v, %v, want true", matched, err)
	}

	long := strings.Repeat("a", bufio.MaxScanTokenSize+1)
	if err := os.WriteFile(file.Path(), []byte(long), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotLong string
	if err := file.InspectTokens(DefaultContext(), TokenOptions{MaxTokenSize: len(long) + 1}, func(token string) error {
		gotLong = token
		return nil
	}); err != nil || gotLong != long {
		t.Fatalf("InspectTokens(large) len = %d, err = %v", len(gotLong), err)
	}
}

func TestFileMatchLinesIfExistsReturnsFalseForMissingFile(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "missing.txt"))
	called := false

	matched, err := file.MatchLinesIfExists(DefaultContext(), func(line string) (bool, error) {
		called = true
		return true, nil
	})
	if err != nil {
		t.Fatalf("MatchLinesIfExists() error = %v", err)
	}
	if matched {
		t.Fatal("MatchLinesIfExists() = true, want false for missing file")
	}
	if called {
		t.Fatal("MatchLinesIfExists() called matcher for missing file")
	}
}

func TestFileMatchLinesIfExistsRejectsNilCallbackForMissingFile(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "missing.txt"))

	if _, err := file.MatchLinesIfExists(DefaultContext(), nil); err == nil {
		t.Fatal("MatchLinesIfExists() error = nil, want non-nil for nil callback")
	}
}

func TestFileConcatStringsUsesOptions(t *testing.T) {
	dst := NewFile(filepath.Join(t.TempDir(), "bundle.txt"))
	opts := ConcatOptions{
		Header:         []byte("begin\n"),
		Footer:         []byte("end\n"),
		Separator:      []byte("\n"),
		FinalSeparator: true,
		EntryPrefix:    []byte("["),
		EntrySuffix:    []byte("]"),
	}
	if err := dst.ConcatStrings(DefaultContext(), opts, "one", "two"); err != nil {
		t.Fatalf("ConcatStrings() error = %v", err)
	}
	got, err := os.ReadFile(dst.Path())
	if err != nil {
		t.Fatal(err)
	}
	want := "begin\n[one]\n[two]\nend\n"
	if string(got) != want {
		t.Fatalf("ConcatStrings() = %q, want %q", got, want)
	}
}

func TestFileConcatFilesAllowsDestinationAsSource(t *testing.T) {
	base := t.TempDir()
	dst := NewFile(filepath.Join(base, "bundle.txt"))
	src := NewFile(filepath.Join(base, "extra.txt"))

	if err := os.WriteFile(dst.Path(), []byte("old"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(dst) error = %v", err)
	}
	if err := os.WriteFile(src.Path(), []byte("new"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(src) error = %v", err)
	}

	opts := ConcatOptions{Separator: []byte("+"), EntryPrefix: []byte("<"), EntrySuffix: []byte(">")}
	if err := dst.ConcatFiles(DefaultContext(), opts, dst, src); err != nil {
		t.Fatalf("ConcatFiles() error = %v", err)
	}

	got, err := os.ReadFile(dst.Path())
	if err != nil {
		t.Fatalf("os.ReadFile(dst) error = %v", err)
	}
	if string(got) != "<old>+<new>" {
		t.Fatalf("ConcatFiles() content = %q, want %q", got, "<old>+<new>")
	}
}

func TestFileConcatFilesLeavesDestinationOnReadError(t *testing.T) {
	base := t.TempDir()
	dst := NewFile(filepath.Join(base, "bundle.txt"))
	src := NewFile(filepath.Join(base, "one.txt"))
	missing := NewFile(filepath.Join(base, "missing.txt"))

	if err := os.WriteFile(dst.Path(), []byte("original"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(dst) error = %v", err)
	}
	if err := os.WriteFile(src.Path(), []byte("one"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(src) error = %v", err)
	}

	err := dst.ConcatFiles(DefaultContext(), ConcatOptions{}, src, missing)
	if err == nil {
		t.Fatal("ConcatFiles() error = nil, want non-nil")
	}

	got, readErr := os.ReadFile(dst.Path())
	if readErr != nil {
		t.Fatalf("os.ReadFile(dst) error = %v", readErr)
	}
	if string(got) != "original" {
		t.Fatalf("destination after failed ConcatFiles = %q, want %q", got, "original")
	}
}

func TestFileConcatReadersRejectsNilSourceAndLeavesDestination(t *testing.T) {
	dst := NewFile(filepath.Join(t.TempDir(), "bundle.txt"))
	if err := os.WriteFile(dst.Path(), []byte("original"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(dst) error = %v", err)
	}

	err := dst.ConcatReaders(DefaultContext(), ConcatOptions{}, strings.NewReader("one"), nil)
	if err == nil {
		t.Fatal("ConcatReaders() error = nil, want non-nil")
	}

	got, readErr := os.ReadFile(dst.Path())
	if readErr != nil {
		t.Fatalf("os.ReadFile(dst) error = %v", readErr)
	}
	if string(got) != "original" {
		t.Fatalf("destination after failed ConcatReaders = %q, want %q", got, "original")
	}
}

func TestFileHashAndHashHex(t *testing.T) {
	data := "payload"
	wantBytes := sha256.Sum256([]byte(data))
	wantHex := "239f59ed55e737c77147cf55ad0c1b030b6d7ee748a7426952f9b852d5a935e5"

	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte(data), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}
	gotBytes, err := file.Hash(DefaultContext(), sha256.New())
	if err != nil || string(gotBytes) != string(wantBytes[:]) {
		t.Fatalf("Hash() = %x, %v, want %x", gotBytes, err, wantBytes)
	}
	fileHex, err := file.HashHex(DefaultContext(), sha256.New())
	if err != nil {
		t.Fatalf("HashHex() error = %v", err)
	}
	if fileHex != wantHex {
		t.Fatalf("HashHex() = %q, want %q", fileHex, wantHex)
	}
}

func TestFileTransformFileWritesAfterSuccess(t *testing.T) {
	base := t.TempDir()
	dst := NewFile(filepath.Join(base, "out.txt"))
	src := NewFile(filepath.Join(base, "in.txt"))

	if err := os.WriteFile(dst.Path(), []byte("original"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(dst) error = %v", err)
	}
	if err := os.WriteFile(src.Path(), []byte("alpha"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(src) error = %v", err)
	}

	if err := dst.TransformFile(DefaultContext(), src, upperTransform); err != nil {
		t.Fatalf("TransformFile() error = %v", err)
	}

	got, err := os.ReadFile(dst.Path())
	if err != nil {
		t.Fatalf("os.ReadFile(dst) error = %v", err)
	}
	if string(got) != "ALPHA" {
		t.Fatalf("TransformFile() content = %q, want %q", got, "ALPHA")
	}
}

func TestFileTransformFailureLeavesDestination(t *testing.T) {
	dst := NewFile(filepath.Join(t.TempDir(), "out.txt"))
	if err := os.WriteFile(dst.Path(), []byte("original"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(dst) error = %v", err)
	}

	wantErr := errors.New("boom")
	err := dst.TransformString(DefaultContext(), "alpha", func(dst io.Writer, src io.Reader) error {
		if _, err := dst.Write([]byte("partial")); err != nil {
			return err
		}
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("TransformString() error = %v, want %v", err, wantErr)
	}

	got, readErr := os.ReadFile(dst.Path())
	if readErr != nil {
		t.Fatalf("os.ReadFile(dst) error = %v", readErr)
	}
	if string(got) != "original" {
		t.Fatalf("destination after failed transform = %q, want %q", got, "original")
	}
}

func TestFileTransformSelfBuffersBeforeRewrite(t *testing.T) {
	file := NewFile(filepath.Join(t.TempDir(), "payload.txt"))
	if err := os.WriteFile(file.Path(), []byte("alpha"), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	if err := file.Transform(DefaultContext(), upperTransform); err != nil {
		t.Fatalf("Transform() error = %v", err)
	}

	got, err := os.ReadFile(file.Path())
	if err != nil {
		t.Fatalf("os.ReadFile() error = %v", err)
	}
	if string(got) != "ALPHA" {
		t.Fatalf("Transform() content = %q, want %q", got, "ALPHA")
	}
}

func TestProcessingFileSourceRejectsSymlinkParentByDefault(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	linkParent := filepath.Join(base, "alias")
	dst := NewFile(filepath.Join(base, "out.txt"))
	src := NewFile(filepath.Join(linkParent, "payload.txt"))

	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(real) error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(realDir, "payload.txt"), []byte("payload"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(real payload) error = %v", err)
	}
	if err := os.WriteFile(dst.Path(), []byte("original"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(dst) error = %v", err)
	}
	if err := os.Symlink(realDir, linkParent); err != nil {
		t.Fatalf("os.Symlink() error = %v", err)
	}

	if err := dst.TransformFile(DefaultContext(), src, upperTransform); err == nil {
		t.Fatal("TransformFile() error = nil, want non-nil for symlink parent")
	}
	if err := dst.ConcatFiles(DefaultContext(), ConcatOptions{}, src); err == nil {
		t.Fatal("ConcatFiles() error = nil, want non-nil for symlink parent")
	}
	if _, err := src.Hash(DefaultContext(), sha256.New()); err == nil {
		t.Fatal("Hash() error = nil, want non-nil for symlink parent")
	}
}

func upperTransform(dst io.Writer, src io.Reader) error {
	data, err := io.ReadAll(src)
	if err != nil {
		return err
	}
	_, err = dst.Write([]byte(strings.ToUpper(string(data))))
	return err
}
