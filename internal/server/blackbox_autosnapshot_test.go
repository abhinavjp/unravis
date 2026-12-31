package server

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
)

// BL-697: an item carries the automatic snapshots of the recorder, from closed words only, and the longest list still fits the
// answer of one Blackbox (16 KB).
func TestBL697ItemCarriesAutoSnapshots(t *testing.T) {
	long := strings.Repeat("s", 64)
	in := &blackbox.AutoSnapshotStatus{On: blackbox.AutoTriggers(), SQLBlockingMinutes: 120}
	for range 40 {
		it := blackbox.AutoSnapshot{At: time.Date(2026, 12, 26, 1, 2, 3, 0, time.UTC), Result: blackbox.AutoFailed, Reason: `could not open C:\secret`, Name: "auto-20261226-010203-100", Bytes: 1 << 40, HeldBack: 1 << 30, Gone: true}
		for range 20 {
			it.Triggers = append(it.Triggers, blackbox.AutoTrigger{Kind: blackbox.AutoServiceRestart, Subject: long})
		}
		in.Items = append(in.Items, it)
	}
	got := (&blackboxHub{}).item(bbsaved.Entry{}, bbLook{Reading: &blackbox.Reading{Status: &blackbox.StatusDoc{AutoSnapshots: in}}}).AutoSnapshots
	raw, err := json.Marshal(got)
	if err != nil || got == nil || len(got.Items) == 0 || strings.Contains(string(raw), "secret") {
		t.Fatalf("%v %s", err, raw)
	}
	if len(raw) > 10<<10 {
		t.Fatalf("%d bytes for one item", len(raw))
	}
}
