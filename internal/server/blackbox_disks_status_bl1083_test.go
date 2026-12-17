package server

import (
	"testing"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
)

// BL-1083: an item carries the recorder's rows of the watched drives, for the status cards of the command line and AI tools.
func TestBlackboxItemCarriesWatchedDrivesBL1083(t *testing.T) {
	disks := &blackbox.DiskStatus{Mode: "all", Rows: []blackbox.DiskRow{{Letter: "D", Recording: true, State: "ok"}}}
	b := &blackboxHub{}
	got := b.item(bbsaved.Entry{}, bbLook{Reading: &blackbox.Reading{Status: &blackbox.StatusDoc{Disks: disks}}})
	if got.Disks != disks {
		t.Fatalf("disks not carried: %+v", got.Disks)
	}
	if b.item(bbsaved.Entry{}, bbLook{}).Disks != nil {
		t.Fatal("disks without a reading")
	}
}
