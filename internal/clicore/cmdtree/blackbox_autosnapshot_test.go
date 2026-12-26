package cmdtree

import (
	"encoding/json"
	"strings"
	"testing"
)

// BL-697: the status and the doctor of the command line print the automatic snapshots in plain words.
func TestBL697StatusAndDoctorPrintAutoSnapshots(t *testing.T) {
	var b strings.Builder
	err := blackboxStatusTable(&b, json.RawMessage(`{"items":[{"id":"x","name":"UK-WEB-01","kind":"url","state":{"label":"Running"},"autoSnapshots":{"on":["crash-dump","sql-blocking"],"sqlBlockingMinutes":5,"notWatched":["sql-blocking"],"items":[
		{"at":"2026-12-26T01:02:03Z","triggers":[{"kind":"crash-dump","subject":"w3wp"}],"result":"made","name":"auto-20261226-010203","bytes":2097152,"heldBack":3},
		{"at":"2026-12-25T01:02:03Z","triggers":[{"kind":"crash-dump"}],"result":"skipped","reason":"drive-full"}]}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"UK-WEB-01: Automatic snapshots: on for a new crash dump, long SQL blocking (5 minutes)",
		"Cannot fire: long SQL blocking. The collector it reads (sql.host)",
		"2026-12-26 01:02:03Z  made  a new crash dump (w3wp)  auto-20261226-010203.zip, 2 MB  (3 more in the quiet time after it)",
		"skipped  a new crash dump  because the recordings drive is short of space",
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("no %q in\n%s", want, b.String())
		}
	}
	b.Reset()
	if err := blackboxDoctorTable(&b, json.RawMessage(`{"supported":true,"verdict":"healthy","checks":[],"autoSnapshots":{"state":"ok","reason":"ready","say":"Fine."}}`)); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(b.String()); got != "Automatic snapshots (not counted in the verdict): Fine.\nVerdict: healthy" {
		t.Errorf("%s", got)
	}
}
