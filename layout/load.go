package layout

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
)

// Load errors distinguish policy conflicts from underlying IO or codec failures.
var (
	ErrLoadStale       = errors.New("load source missing")
	ErrLoadConflict    = errors.New("load would replace divergent unsaved content")
	ErrLoadUnaccounted = errors.New("load found unaccounted member")
	// ErrLoadPreflight marks a failure before the content application pass.
	ErrLoadPreflight = errors.New("load preflight failed")
)

func loadMissing(ctx Context, path string, clear func()) (ResultCode, error) {
	switch ctx.LoadStalePolicy {
	case LoadStaleFail:
		return EffectFailed, fmt.Errorf("%s: %w", path, ErrLoadStale)
	case LoadStaleIgnore:
		return EffectPreservedPolicy, nil
	case LoadStaleClear:
		clear()
		return EffectApplied, nil
	default:
		return EffectFailed, ctx.LoadStalePolicy.Validate()
	}
}

func loadConflict(ctx Context, path string) (ResultCode, error) {
	switch ctx.ConflictPolicy {
	case ConflictFail:
		return EffectFailed, fmt.Errorf("%s: %w", path, ErrLoadConflict)
	case ConflictPreferMemoryState:
		return EffectPreservedConflict, nil
	default:
		return EffectApplied, nil
	}
}

func validateLocalLoad(ctx Context) error {
	if err := ctx.ObservationPolicy.Validate(); err != nil {
		return err
	}
	if err := ctx.LoadStalePolicy.Validate(); err != nil {
		return err
	}
	return ctx.ConflictPolicy.Validate()
}

func checkLoadEvidence(before, after Observation, ctx Context) error {
	alignment, err := CompareObservations(before, after, ctx.ObservationPolicy)
	if err != nil {
		return err
	}
	if alignment != Aligned {
		return fmt.Errorf("subject changed or evidence incomplete during load")
	}
	return nil
}

// readFileCandidate returns the bytes and evidence from the opened subject,
// never a checksum from an earlier observation.
func readFileCandidate(path string, ctx Context) ([]byte, Observation, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, Observation{}, err
	}
	if !info.Mode().IsRegular() {
		return nil, Observation{}, fmt.Errorf("unexpected entry kind at %s", path)
	}
	h, err := os.Open(path)
	if err != nil {
		return nil, Observation{}, err
	}
	opened, err := h.Stat()
	if err != nil {
		_ = h.Close()
		return nil, Observation{}, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		_ = h.Close()
		return nil, Observation{}, fmt.Errorf("file changed during load: %s", path)
	}
	data, readErr := io.ReadAll(h)
	end, statErr := h.Stat()
	closeErr := h.Close()
	if readErr != nil {
		return nil, Observation{}, readErr
	}
	if statErr != nil {
		return nil, Observation{}, statErr
	}
	if closeErr != nil {
		return nil, Observation{}, closeErr
	}
	if opened.Size() != end.Size() || !opened.ModTime().Equal(end.ModTime()) {
		return nil, Observation{}, fmt.Errorf("file changed during load: %s", path)
	}
	o := Observation{
		path:        path,
		kind:        expectFile,
		disk:        DiskPresent,
		size:        int64(len(data)),
		modTime:     end.ModTime(),
		permissions: end.Mode().Perm(),
		coverage:    ObserveSize | ObserveModTime | ObservePermissions,
	}
	if ctx.ObservationPolicy&ObserveChecksum != 0 {
		sum := sha256.Sum256(data)
		o.checksum = hex.EncodeToString(sum[:])
		o.coverage |= ObserveChecksum
	}
	return data, o, nil
}

// Load observes and loads disk content according to ctx without accepting a baseline.
func (f *Format[T, C]) Load(ctx Context) (ResultCode, error) {
	if err := validateLocalLoad(ctx); err != nil {
		return EffectFailed, err
	}
	o, err := f.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	if o.disk == DiskMissing {
		return loadMissing(ctx, f.Path(), f.ClearContents)
	}
	data, evidence, err := readFileCandidate(f.Path(), ctx)
	if err != nil {
		return EffectFailed, fmt.Errorf("load %s: %w", f.Path(), err)
	}
	f.observe(evidence)
	if err := checkLoadEvidence(o, evidence, ctx); err != nil {
		return EffectFailed, fmt.Errorf("load %s: %w", f.Path(), err)
	}
	if f.memory == MemoryDirty && f.content != nil {
		intended, err := f.codec().Marshal(*f.content)
		if err != nil {
			return EffectFailed, fmt.Errorf("encode intent %s: %w", f.Path(), err)
		}
		if !bytes.Equal(intended, data) {
			result, err := loadConflict(ctx, f.Path())
			if err != nil || result != EffectApplied {
				return result, err
			}
		}
	}
	value, err := f.codec().Unmarshal(data)
	if err != nil {
		return EffectFailed, fmt.Errorf("decode %s: %w", f.Path(), err)
	}
	f.content = &value
	f.memory = MemoryLoaded
	return EffectApplied, nil
}

// Load reads a link's raw target, including dangling links, under ctx.
func (l *Link) Load(ctx Context) (ResultCode, error) {
	if err := validateLocalLoad(ctx); err != nil {
		return EffectFailed, err
	}
	o, err := l.Observe(ctx)
	if err != nil {
		return EffectFailed, err
	}
	if o.disk == DiskMissing {
		return loadMissing(ctx, l.Path(), l.ClearContents)
	}
	info, err := os.Lstat(l.Path())
	if err != nil {
		return EffectFailed, err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return EffectFailed, fmt.Errorf("unexpected entry kind at %s", l.Path())
	}
	target, err := os.Readlink(l.Path())
	if err != nil {
		return EffectFailed, fmt.Errorf("read link %s: %w", l.Path(), err)
	}
	end, err := os.Lstat(l.Path())
	if err != nil {
		return EffectFailed, err
	}
	if !os.SameFile(info, end) || !info.ModTime().Equal(end.ModTime()) {
		return EffectFailed, fmt.Errorf("link changed during load: %s", l.Path())
	}
	evidence := Observation{
		path:        l.Path(),
		kind:        expectLink,
		disk:        DiskPresent,
		size:        int64(len(target)),
		modTime:     end.ModTime(),
		permissions: end.Mode().Perm(),
		coverage:    ObserveSize | ObserveModTime | ObservePermissions,
	}
	if ctx.ObservationPolicy&ObserveChecksum != 0 {
		sum := sha256.Sum256([]byte(target))
		evidence.checksum = hex.EncodeToString(sum[:])
		evidence.coverage |= ObserveChecksum
	}
	l.observe(evidence)
	if err := checkLoadEvidence(o, evidence, ctx); err != nil {
		return EffectFailed, fmt.Errorf("load %s: %w", l.Path(), err)
	}
	if l.memory == MemoryDirty && l.target != nil && *l.target != target {
		result, err := loadConflict(ctx, l.Path())
		if err != nil || result != EffectApplied {
			return result, err
		}
	}
	l.target = &target
	l.memory = MemoryLoaded
	return EffectApplied, nil
}
