package layout

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/qlustra/conduit/policy"
)

func TestFormatLoadMissingUpdatesState(t *testing.T) {
	var f testMapFile
	f.ComposePath(filepath.Join(t.TempDir(), "missing.json"))
	f.Set(map[string]string{"stale": "value"})

	ctx := DefaultContext()
	ctx.LoadStalePolicy = policy.LoadStaleClear
	loaded, err := f.Load(ctx)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded != EffectApplied {
		t.Fatalf("Load() loaded = true, want false")
	}
	if f.HasContent() {
		t.Fatalf("HasContent() = true, want false")
	}
	if got := f.DiskState(); got != DiskMissing {
		t.Fatalf("DiskState() = %v, want %v", got, DiskMissing)
	}
	if got := f.MemoryState(); got != MemoryUnknown {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryUnknown)
	}
}

func TestLoadOrInitMissingHonorsStalePolicy(t *testing.T) {
	for _, stale := range []policy.LoadStale{policy.LoadStaleIgnore, policy.LoadStaleClear, policy.LoadStaleFail} {
		for _, cached := range []bool{false, true} {
			var f testMapFile
			f.ComposePath(filepath.Join(t.TempDir(), "missing"))
			if cached {
				f.Set(map[string]string{"name": "existing"})
			}
			ctx := DefaultContext()
			ctx.LoadStalePolicy = stale
			result, err := f.LoadOrInit(map[string]string{"name": "default"}, ctx)
			switch stale {
			case policy.LoadStaleFail:
				if result != EffectFailed || !errors.Is(err, ErrLoadStale) {
					t.Fatalf("fail: %v %v", result, err)
				}
				if f.HasContent() != cached {
					t.Fatal("fail changed cache")
				}
			case policy.LoadStaleIgnore:
				if result != LoadPreservedMissing || err != nil || f.HasContent() != cached {
					t.Fatalf("ignore: %v %v", result, err)
				}
				if cached && f.MustGet()["name"] != "existing" {
					t.Fatal("ignore replaced cache")
				}
			case policy.LoadStaleClear:
				if result != EffectApplied || err != nil || f.MustGet()["name"] != "default" {
					t.Fatalf("clear: %v %v", result, err)
				}
			}
		}
	}
}

func TestFormatLoadPresentUpdatesState(t *testing.T) {
	var f testMapFile
	f.ComposePath(filepath.Join(t.TempDir(), "present.json"))

	if err := os.WriteFile(f.Path(), []byte(`{"name":"value"}`), 0o644); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	loaded, err := f.Load(DefaultContext())
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if loaded != EffectApplied {
		t.Fatalf("Load() loaded = false, want true")
	}
	if got := f.DiskState(); got != DiskPresent {
		t.Fatalf("DiskState() = %v, want %v", got, DiskPresent)
	}
	if got := f.MemoryState(); got != MemoryLoaded {
		t.Fatalf("MemoryState() = %v, want %v", got, MemoryLoaded)
	}

	value, ok := f.Get()
	if !ok {
		t.Fatalf("Get() ok = false, want true")
	}
	if got := value["name"]; got != "value" {
		t.Fatalf("Get()[\"name\"] = %q, want %q", got, "value")
	}
}

func TestFormatLoadOrInitUsesDefaultOnlyWhenMissing(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		var f testMapFile
		f.ComposePath(filepath.Join(t.TempDir(), "missing.json"))

		ctx := DefaultContext()
		ctx.LoadStalePolicy = policy.LoadStaleClear
		if _, err := f.LoadOrInit(map[string]string{"name": "default"}, ctx); err != nil {
			t.Fatalf("LoadOrInit() error = %v", err)
		}

		value, ok := f.Get()
		if !ok {
			t.Fatalf("Get() ok = false, want true")
		}
		if got := value["name"]; got != "default" {
			t.Fatalf("Get()[\"name\"] = %q, want %q", got, "default")
		}
		if got := f.MemoryState(); got != MemoryDirty {
			t.Fatalf("MemoryState() = %v, want %v", got, MemoryDirty)
		}
	})

	t.Run("present", func(t *testing.T) {
		var f testMapFile
		f.ComposePath(filepath.Join(t.TempDir(), "present.json"))
		if err := os.WriteFile(f.Path(), []byte(`{"name":"disk"}`), 0o644); err != nil {
			t.Fatalf("os.WriteFile() error = %v", err)
		}

		if _, err := f.LoadOrInit(map[string]string{"name": "default"}, DefaultContext()); err != nil {
			t.Fatalf("LoadOrInit() error = %v", err)
		}

		value, ok := f.Get()
		if !ok {
			t.Fatalf("Get() ok = false, want true")
		}
		if got := value["name"]; got != "disk" {
			t.Fatalf("Get()[\"name\"] = %q, want %q", got, "disk")
		}
		if got := f.MemoryState(); got != MemoryLoaded {
			t.Fatalf("MemoryState() = %v, want %v", got, MemoryLoaded)
		}
	})
}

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
	ctx := DefaultContext()
	ctx.ConflictPolicy = policy.ConflictPreferDiskState
	if _, err := decode.Load(ctx); !errors.Is(err, errCodec) {
		t.Fatalf("decode: %v", err)
	}
	if decode.MustGet() != "memory" {
		t.Fatal("decode failure changed content")
	}
	if decode.Observation().DiskState() != DiskPresent || decode.Baseline().DiskState() != DiskUnknown {
		t.Fatal("decode failure lost observation or changed baseline")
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
	if encode.Observation().DiskState() != DiskPresent || encode.Baseline().DiskState() != DiskUnknown {
		t.Fatal("encode failure lost observation or changed baseline")
	}
}

func TestLinkLoadPoliciesAndObservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink("missing-target", path); err != nil {
		t.Fatal(err)
	}
	l := NewLink(path)
	l.SetTarget("memory")
	if _, err := l.Load(DefaultContext()); !errors.Is(err, ErrLoadConflict) || l.MustTarget() != "memory" {
		t.Fatalf("conflict: %v", err)
	}
	ctx := DefaultContext()
	ctx.ConflictPolicy = policy.ConflictPreferMemoryState
	if result, err := l.Load(ctx); err != nil || result != EffectPreservedConflict || l.MustTarget() != "memory" {
		t.Fatalf("preserve: %v %v", result, err)
	}
	ctx.ConflictPolicy = policy.ConflictPreferDiskState
	if result, err := l.Load(ctx); err != nil || result != EffectApplied || l.MustTarget() != "missing-target" {
		t.Fatalf("disk: %v %v", result, err)
	}
	sum := sha256.Sum256([]byte("missing-target"))
	if l.Observation().Checksum() != hex.EncodeToString(sum[:]) {
		t.Fatal("observation checksum does not describe the stable link")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	l.SetTarget("dirty")
	ctx.LoadStalePolicy = policy.LoadStaleClear
	ctx.ConflictPolicy = policy.ConflictPreferMemoryState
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
	if _, err := f.Load(DefaultContext()); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("disk"))
	if f.Observation().Checksum() != hex.EncodeToString(sum[:]) {
		t.Fatal("observation checksum does not describe the stable file")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Load(DefaultContext()); err == nil || f.MustGet() != "disk" {
		t.Fatalf("wrong kind: %v", err)
	}
}

func TestObservationAndFileContentAreIndependentAcquisitions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	var f Format[string, encodeFailure]
	f.ComposePath(path)
	f.Set("memory")
	observed, err := f.Observe(DefaultContext())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptBaseline(observed); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("after"), 0600); err != nil {
		t.Fatal(err)
	}
	data, err := readFileContent(path, policy.RejectSymlinkParents)
	if err != nil || string(data) != "after" {
		t.Fatalf("read: %q, %v", data, err)
	}
	sum := sha256.Sum256([]byte("before"))
	if f.Observation() != observed || observed.Checksum() != hex.EncodeToString(sum[:]) {
		t.Fatal("content read changed the earlier observation")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := readFileContent(path, policy.RejectSymlinkParents); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("read after removal: %v", err)
	}
	if f.Observation() != observed || f.Baseline() != observed || f.MustGet() != "memory" || f.MemoryState() != MemoryDirty {
		t.Fatal("failed content read changed retained state")
	}
}
