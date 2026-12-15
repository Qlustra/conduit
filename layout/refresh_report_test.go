package layout

import "testing"

func TestRefreshReportEvidenceIsValueSnapshot(t *testing.T) {
	r := &Report{}
	entry := Entry{Op: OpRefresh, HasMemberEvidence: true, MemberEvidence: MemberEvidence{State: DiskMissing}}
	r.Record(entry)
	entry.MemberEvidence.State = DiskPresent
	entries := r.Entries()
	entries[0].MemberEvidence.State = DiskPresent
	filtered := r.Filter(func(e Entry) bool { return e.HasMemberEvidence })
	filtered[0].MemberEvidence.State = DiskUnknown
	got := r.Entries()[0]
	if !got.HasMemberEvidence || got.MemberEvidence.State != DiskMissing {
		t.Fatalf("evidence changed through copied entry: %#v", got)
	}
}
