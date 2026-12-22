package layout

import (
	"time"

	"github.com/qlustra/conduit/internal/fingerprint"
)

// FileFingerprint is a stateful file observer for change detection bound to a File.
//
// It keeps the current and previous successful observations of a File's disk
// presence, size, modification time, and content checksum so callers can ask
// whether the file changed since the last scan.
type FileFingerprint struct {
	file    File
	tracker fingerprint.Tracker
}

func diskStateFromFingerprint(s fingerprint.State) DiskState {
	switch s {
	case fingerprint.Missing:
		return DiskMissing
	case fingerprint.Present:
		return DiskPresent
	default:
		return DiskUnknown
	}
}

func (fp FileFingerprint) File() File { return fp.file }
func (fp FileFingerprint) DiskState() DiskState {
	return diskStateFromFingerprint(fp.tracker.DiskState())
}
func (fp FileFingerprint) PreviousDiskState() DiskState {
	return diskStateFromFingerprint(fp.tracker.PreviousDiskState())
}
func (fp FileFingerprint) HasKnownDiskState() bool { return fp.tracker.HasKnownDiskState() }
func (fp FileFingerprint) HasPreviousKnownDiskState() bool {
	return fp.tracker.HasPreviousKnownDiskState()
}
func (fp FileFingerprint) WasObservedOnDisk() bool { return fp.tracker.WasObservedOnDisk() }
func (fp FileFingerprint) WasPreviouslyObservedOnDisk() bool {
	return fp.tracker.WasPreviouslyObservedOnDisk()
}
func (fp FileFingerprint) Size() int64                { return fp.tracker.Size() }
func (fp FileFingerprint) PreviousSize() int64        { return fp.tracker.PreviousSize() }
func (fp FileFingerprint) ModTime() time.Time         { return fp.tracker.ModTime() }
func (fp FileFingerprint) PreviousModTime() time.Time { return fp.tracker.PreviousModTime() }
func (fp FileFingerprint) Checksum() string           { return fp.tracker.Checksum() }
func (fp FileFingerprint) PreviousChecksum() string   { return fp.tracker.PreviousChecksum() }
func (fp FileFingerprint) Changed() bool              { return fp.tracker.Changed() }
func (fp FileFingerprint) PresenceChanged() bool      { return fp.tracker.PresenceChanged() }
func (fp FileFingerprint) ChangedMetadata() bool      { return fp.tracker.ChangedMetadata() }
func (fp FileFingerprint) ChangedContent() bool       { return fp.tracker.ChangedContent() }

// Scan refreshes both metadata and content observations.
func (fp *FileFingerprint) Scan() (DiskState, error) {
	return fp.ScanContent()
}

// ScanMetadata refreshes size and modification-time observation state.
func (fp *FileFingerprint) ScanMetadata() (DiskState, error) {
	state, err := fp.tracker.ScanMetadata(fp.file.Path())
	return diskStateFromFingerprint(state), err
}

// ScanContent refreshes metadata and SHA-256 content checksum state.
func (fp *FileFingerprint) ScanContent() (DiskState, error) {
	state, err := fp.tracker.ScanContent(fp.file.Path())
	return diskStateFromFingerprint(state), err
}
