package layout

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"time"
)

// Observation is a value snapshot of facts acquired together. Coverage marks
// facts measured, not facts assumed from zero values. It is not a filesystem lock.
type Observation struct {
	path        string
	kind        expectedNodeKind
	disk        DiskState
	coverage    ObservationPolicy
	size        int64
	modTime     time.Time
	permissions os.FileMode
	checksum    string
}

func (o Observation) DiskState() DiskState        { return o.disk }
func (o Observation) Coverage() ObservationPolicy { return o.coverage }
func (o Observation) Size() int64                 { return o.size }
func (o Observation) ModTime() time.Time          { return o.modTime }
func (o Observation) Permissions() os.FileMode    { return o.permissions }
func (o Observation) Checksum() string            { return o.checksum }

// Alignment describes a relationship, not its cause or a policy response.
type Alignment uint8

const (
	Unverifiable Alignment = iota
	Aligned
	Diverged
)

// CompareObservations compares selected applicable facts. Directory checksum is
// inapplicable; directory size is filesystem metadata, not membership evidence.
func CompareObservations(a, b Observation, policy ObservationPolicy) (Alignment, error) {
	if err := policy.Validate(); err != nil {
		return Unverifiable, err
	}
	if a.disk == DiskUnknown || b.disk == DiskUnknown {
		return Unverifiable, nil
	}
	if a.kind != b.kind {
		return Unverifiable, fmt.Errorf("observation kinds differ")
	}
	if a.disk != b.disk {
		return Diverged, nil
	}
	if a.disk == DiskMissing {
		return Aligned, nil
	}
	if a.kind == expectDir {
		policy &^= ObserveChecksum
	}
	covered := a.coverage & b.coverage & policy
	if covered&ObserveSize != 0 && a.size != b.size ||
		covered&ObserveModTime != 0 && !a.modTime.Equal(b.modTime) ||
		covered&ObservePermissions != 0 && a.permissions != b.permissions ||
		covered&ObserveChecksum != 0 && a.checksum != b.checksum {
		return Diverged, nil
	}
	if covered != policy {
		return Unverifiable, nil
	}
	return Aligned, nil
}

type observationState struct{ current Observation }
type cacheState struct {
	baseline Observation
	memory   MemoryState
}

// Observation returns the latest successfully published evidence, without IO.
func (n node) Observation() Observation { return n.current }

func (n *node) observe(o Observation) { n.current = o }
func (n *node) observePresence(kind expectedNodeKind, state DiskState) {
	n.observe(Observation{path: n.Path(), kind: kind, disk: state})
}
func (c *cacheState) acceptBaseline(o Observation) { c.baseline = o }
func (c *cacheState) markSynced()                  { c.memory = MemorySynced }

// Baseline returns the independent retained protective evidence without IO.
func (f Format[T, C]) Baseline() Observation { return f.cacheState.baseline }

// Baseline returns the independent retained protective evidence without IO.
func (l Link) Baseline() Observation { return l.cacheState.baseline }

// AcceptBaseline accepts evidence for this subject, without IO or syncing memory.
func (f *Format[T, C]) AcceptBaseline(o Observation) error {
	if o.disk == DiskUnknown || o.kind != expectFile || o.path != f.Path() {
		return fmt.Errorf("baseline does not describe file %s", f.Path())
	}
	f.acceptBaseline(o)
	return nil
}

// AcceptBaseline accepts evidence for this subject, without IO or syncing memory.
func (l *Link) AcceptBaseline(o Observation) error {
	if o.disk == DiskUnknown || o.kind != expectLink || o.path != l.Path() {
		return fmt.Errorf("baseline does not describe link %s", l.Path())
	}
	l.acceptBaseline(o)
	return nil
}

func acquire(path string, kind expectedNodeKind, ctx Context) (Observation, error) {
	if err := ctx.ObservationPolicy.Validate(); err != nil {
		return Observation{}, err
	}
	if err := guardPathParents(path, ctx.PathSafetyPolicy); err != nil {
		return Observation{}, err
	}
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return Observation{path: path, kind: kind, disk: DiskMissing}, nil
	}
	if err != nil {
		return Observation{}, err
	}
	valid := kind == expectFile && info.Mode().IsRegular() ||
		kind == expectDir && info.IsDir() ||
		kind == expectLink && info.Mode()&os.ModeSymlink != 0
	if !valid {
		return Observation{}, fmt.Errorf("unexpected entry kind at %s", path)
	}
	o := Observation{
		path: path, kind: kind, disk: DiskPresent, modTime: info.ModTime(),
		permissions: info.Mode().Perm(), coverage: ObserveModTime | ObservePermissions,
	}
	if kind == expectDir {
		o.size = info.Size()
		o.coverage |= ObserveSize
	}
	if kind == expectFile {
		m, err := measureFileSubject(path, ctx.ObservationPolicy&ObserveChecksum != 0, info)
		if err != nil {
			return Observation{}, err
		}
		if m.disk != DiskPresent {
			return Observation{}, fmt.Errorf("file changed during observation: %s", path)
		}
		o.size, o.modTime, o.permissions = m.size, m.modTime, m.permissions
		o.coverage |= ObserveSize
		if m.content {
			o.checksum = m.checksum
			o.coverage |= ObserveChecksum
		}
	}
	if kind == expectLink && ctx.ObservationPolicy&(ObserveSize|ObserveChecksum) != 0 {
		target, err := os.Readlink(path)
		if err != nil {
			return Observation{}, err
		}
		o.size = int64(len(target))
		o.coverage |= ObserveSize
		if ctx.ObservationPolicy&ObserveChecksum != 0 {
			sum := sha256.Sum256([]byte(target))
			o.checksum = hex.EncodeToString(sum[:])
			o.coverage |= ObserveChecksum
		}
	}
	return o, nil
}

func (n *node) acquire(kind expectedNodeKind, ctx Context) (Observation, error) {
	o, err := acquire(n.Path(), kind, ctx)
	if err == nil {
		n.observe(o)
	}
	return o, err
}

// Observe acquires and publishes fresh file evidence.
func (f *File) Observe(ctx Context) (Observation, error) { return f.node.acquire(expectFile, ctx) }

// Observe acquires and publishes fresh directory evidence.
func (d *Dir) Observe(ctx Context) (Observation, error) { return d.node.acquire(expectDir, ctx) }

// Observe acquires and publishes fresh link-entry evidence without following the target.
func (l *Link) Observe(ctx Context) (Observation, error) { return l.node.acquire(expectLink, ctx) }

// Observe publishes fresh evidence on the slot's actual directory root.
func (s *Slot[T]) Observe(ctx Context) (Observation, error) { return s.root.Observe(ctx) }

// Observation returns the slot root's last published evidence.
func (s *Slot[T]) Observation() Observation { return s.root.Observation() }

// Observe publishes fresh evidence on the slot's actual directory root.
func (s *FileSlot[T]) Observe(ctx Context) (Observation, error) { return s.root.Observe(ctx) }

// Observation returns the slot root's last published evidence.
func (s *FileSlot[T]) Observation() Observation { return s.root.Observation() }

// Observe publishes fresh evidence on the slot's actual directory root.
func (s *LinkSlot[T]) Observe(ctx Context) (Observation, error) { return s.root.Observe(ctx) }

// Observation returns the slot root's last published evidence.
func (s *LinkSlot[T]) Observation() Observation { return s.root.Observation() }
