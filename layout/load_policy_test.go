package layout

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

var errCodec = errors.New("codec failed")

type decodeFailure struct{}

func (decodeFailure) Marshal(v string) ([]byte, error) { return []byte(v), nil }
func (decodeFailure) Unmarshal([]byte) (string, error) { return "", errCodec }

type encodeFailure struct{}

func (encodeFailure) Marshal(string) ([]byte, error)     { return nil, errCodec }
func (encodeFailure) Unmarshal(b []byte) (string, error) { return string(b), nil }

func TestLoadCodecFailuresRetainCacheAndIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("disk"), 0600); err != nil {
		t.Fatal(err)
	}
	var decode Format[string, decodeFailure]
	decode.ComposePath(path)
	decode.Set("memory")
	ctx := DefaultContext
	ctx.ConflictPolicy = ConflictPreferDiskState
	if _, err := decode.Load(ctx); !errors.Is(err, errCodec) {
		t.Fatalf("decode: %v", err)
	}
	if decode.MustGet() != "memory" {
		t.Fatal("decode failure changed content")
	}
	var encode Format[string, encodeFailure]
	encode.ComposePath(path)
	encode.Set("memory")
	if _, err := encode.Load(ctx); !errors.Is(err, errCodec) {
		t.Fatalf("encode: %v", err)
	}
	if encode.MustGet() != "memory" {
		t.Fatal("encode failure changed content")
	}
}

func TestLinkLoadPoliciesAndReadEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink("missing-target", path); err != nil {
		t.Fatal(err)
	}
	l := NewLink(path)
	l.SetTarget("memory")
	if _, err := l.Load(DefaultContext); !errors.Is(err, ErrLoadConflict) || l.MustTarget() != "memory" {
		t.Fatalf("conflict: %v", err)
	}
	ctx := DefaultContext
	ctx.ConflictPolicy = ConflictPreferMemoryState
	if result, err := l.Load(ctx); err != nil || result != EffectPreservedConflict || l.MustTarget() != "memory" {
		t.Fatalf("preserve: %v %v", result, err)
	}
	ctx.ConflictPolicy = ConflictPreferDiskState
	if result, err := l.Load(ctx); err != nil || result != EffectApplied || l.MustTarget() != "missing-target" {
		t.Fatalf("disk: %v %v", result, err)
	}
	sum := sha256.Sum256([]byte("missing-target"))
	if l.Observation().Checksum() != hex.EncodeToString(sum[:]) {
		t.Fatal("checksum is not target read")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	l.SetTarget("dirty")
	ctx.LoadStalePolicy = LoadStaleClear
	ctx.ConflictPolicy = ConflictPreferMemoryState
	if _, err := l.Load(ctx); err != nil || l.HasTarget() || l.Observation().DiskState() != DiskMissing {
		t.Fatalf("clear: %v", err)
	}
}

func TestLoadFileEvidenceAndWrongKind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("disk"), 0600); err != nil {
		t.Fatal(err)
	}
	var f Format[string, encodeFailure]
	f.ComposePath(path)
	if _, err := f.Load(DefaultContext); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("disk"))
	if f.Observation().Checksum() != hex.EncodeToString(sum[:]) {
		t.Fatal("checksum is not bytes read")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Load(DefaultContext); err == nil || f.MustGet() != "disk" {
		t.Fatalf("wrong kind: %v", err)
	}
}
