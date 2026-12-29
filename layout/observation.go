package layout

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"time"

	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

// Observation is a value record of facts from an acquisition. Facts may require
// separate filesystem calls and need not describe one atomic state. Coverage marks
// facts measured, not facts assumed from zero values. It is not a filesystem lock.
type Observation struct {
	path        string
	kind        expectedNodeKind
	disk        DiskState
	coverage    policy.Observation
	size        int64
	modTime     time.Time
	permissions os.FileMode
	checksum    string
}

func (o Observation) DiskState() DiskState         { return o.disk }
func (o Observation) Coverage() policy.Observation { return o.coverage }
func (o Observation) Size() int64                  { return o.size }
func (o Observation) ModTime() time.Time           { return o.modTime }
func (o Observation) Permissions() os.FileMode     { return o.permissions }
func (o Observation) Checksum() string             { return o.checksum }

// Alignment describes a relationship, not its cause or a policy response.
type Alignment uint8

const (
	Unverifiable Alignment = iota
	Aligned
	Diverged
)

// CompareObservations compares selected applicable facts. Directory checksum is
// inapplicable; directory size is filesystem metadata, not membership evidence.
func CompareObservations(a, b Observation, criteria policy.Observation) (Alignment, error) {
	if err := criteria.Validate(); err != nil {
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
		criteria &^= policy.ObserveChecksum
	}
	covered := a.coverage & b.coverage & criteria
	if covered&policy.ObserveSize != 0 && a.size != b.size ||
		covered&policy.ObserveModTime != 0 && !a.modTime.Equal(b.modTime) ||
		covered&policy.ObservePermissions != 0 && a.permissions != b.permissions ||
		covered&policy.ObserveChecksum != 0 && a.checksum != b.checksum {
		return Diverged, nil
	}
	if covered != criteria {
		return Unverifiable, nil
	}
	return Aligned, nil
}

func acquireObservation(path string, kind expectedNodeKind, ctx Context) (Observation, error) {
	if err := ctx.ObservationPolicy.Validate(); err != nil {
		return Observation{}, err
	}
	entry, err := fsys.Inspect(path, kind, ctx.PathSafetyPolicy)
	if err != nil {
		return Observation{}, err
	}
	if !entry.Present {
		return Observation{path: path, kind: kind, disk: DiskMissing}, nil
	}
	info := entry.Info
	o := Observation{
		path: path, kind: kind, disk: DiskPresent, modTime: info.ModTime(),
		permissions: info.Mode().Perm(), coverage: policy.ObserveModTime | policy.ObservePermissions,
	}
	switch kind {
	case expectDir:
		o.size = info.Size()
		o.coverage |= policy.ObserveSize
	case expectFile:
		m, err := fsys.MeasureFile(path, ctx.ObservationPolicy&policy.ObserveChecksum != 0, info)
		if err != nil {
			return Observation{}, err
		}
		if !m.Present {
			return Observation{}, fmt.Errorf("file changed during observation: %s", path)
		}
		o.size, o.modTime, o.permissions = m.Size, m.ModTime, m.Permissions
		o.coverage |= policy.ObserveSize
		if m.ContentMeasured {
			o.checksum = m.Checksum
			o.coverage |= policy.ObserveChecksum
		}
	case expectLink:
		if ctx.ObservationPolicy&(policy.ObserveSize|policy.ObserveChecksum) != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return Observation{}, err
			}
			o.size = int64(len(target))
			o.coverage |= policy.ObserveSize
			if ctx.ObservationPolicy&policy.ObserveChecksum != 0 {
				sum := sha256.Sum256([]byte(target))
				o.checksum = hex.EncodeToString(sum[:])
				o.coverage |= policy.ObserveChecksum
			}
		}
	}
	return o, nil
}
