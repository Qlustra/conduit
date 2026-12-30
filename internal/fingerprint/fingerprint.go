// Package fingerprint provides stateful file change-detection history built
// strictly on internal/fsys raw measurements.
package fingerprint

import (
	"time"

	"github.com/qlustra/conduit/internal/fsys"
	"github.com/qlustra/conduit/policy"
)

// State tracks whether a scanned file was unknown, missing, or present.
type State uint8

const (
	Unknown State = iota
	Missing
	Present
)

// Tracker retains current and previous metadata and content measurements for a
// file path so callers can detect presence, metadata, or content changes.
type Tracker struct {
	disk     State
	prevDisk State

	size     int64
	prevSize int64

	modTime     time.Time
	prevModTime time.Time

	contentDisk     State
	prevContentDisk State

	checksum     string
	prevChecksum string

	hasCurrent  bool
	hasPrevious bool

	hasContentCurrent  bool
	hasContentPrevious bool
}

func (t Tracker) DiskState() State {
	if !t.hasCurrent {
		return Unknown
	}
	return t.disk
}

func (t Tracker) PreviousDiskState() State {
	if !t.hasPrevious {
		return Unknown
	}
	return t.prevDisk
}

func (t Tracker) HasKnownDiskState() bool         { return t.hasCurrent && t.disk != Unknown }
func (t Tracker) HasPreviousKnownDiskState() bool { return t.hasPrevious && t.prevDisk != Unknown }
func (t Tracker) WasObservedOnDisk() bool         { return t.DiskState() == Present }
func (t Tracker) WasPreviouslyObservedOnDisk() bool {
	return t.PreviousDiskState() == Present
}

func (t Tracker) Size() int64                { return t.size }
func (t Tracker) PreviousSize() int64        { return t.prevSize }
func (t Tracker) ModTime() time.Time         { return t.modTime }
func (t Tracker) PreviousModTime() time.Time { return t.prevModTime }
func (t Tracker) Checksum() string           { return t.checksum }
func (t Tracker) PreviousChecksum() string   { return t.prevChecksum }

func (t Tracker) Changed() bool { return t.ChangedMetadata() || t.ChangedContent() }

func (t Tracker) PresenceChanged() bool {
	if !t.hasCurrent || !t.hasPrevious {
		return false
	}
	return t.disk != t.prevDisk
}

func (t Tracker) ChangedMetadata() bool {
	if !t.hasCurrent || !t.hasPrevious {
		return false
	}
	if t.disk != Present || t.prevDisk != Present {
		return false
	}
	return t.size != t.prevSize || !t.modTime.Equal(t.prevModTime)
}

func (t Tracker) ChangedContent() bool {
	if !t.hasContentCurrent || !t.hasContentPrevious {
		return false
	}
	if t.contentDisk != t.prevContentDisk {
		return true
	}
	if t.contentDisk != Present {
		return false
	}
	return t.checksum != t.prevChecksum
}

// ScanMetadata refreshes presence, size, and modification time for path.
func (t *Tracker) ScanMetadata(path string, safety policy.PathSafety) (State, error) {
	if err := fsys.GuardParents(path, safety); err != nil {
		return t.DiskState(), err
	}
	m, err := fsys.MeasureFile(path, false, nil)
	if err != nil {
		return t.DiskState(), err
	}
	state := presenceState(m.Present)
	t.advanceMetadata(state, m.Size, m.ModTime)
	return t.disk, nil
}

// ScanContent refreshes metadata and SHA-256 content checksum for path.
func (t *Tracker) ScanContent(path string, safety policy.PathSafety) (State, error) {
	if err := fsys.GuardParents(path, safety); err != nil {
		return t.DiskState(), err
	}
	m, err := fsys.MeasureFile(path, true, nil)
	if err != nil {
		return t.DiskState(), err
	}
	state := presenceState(m.Present)
	t.advanceMetadata(state, m.Size, m.ModTime)
	t.advanceContent(state, m.Checksum)
	return state, nil
}

func presenceState(present bool) State {
	if present {
		return Present
	}
	return Missing
}

func (t *Tracker) advanceMetadata(state State, size int64, modTime time.Time) {
	if t.hasCurrent {
		t.prevDisk = t.disk
		t.prevSize = t.size
		t.prevModTime = t.modTime
		t.hasPrevious = true
	}
	t.disk = state
	t.size = size
	t.modTime = modTime
	t.hasCurrent = true
}

func (t *Tracker) advanceContent(state State, checksum string) {
	if t.hasContentCurrent {
		t.prevContentDisk = t.contentDisk
		t.prevChecksum = t.checksum
		t.hasContentPrevious = true
	}
	t.contentDisk = state
	t.checksum = checksum
	t.hasContentCurrent = true
}
