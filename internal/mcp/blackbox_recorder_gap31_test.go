package mcp

import (
	"encoding/json"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox/statuscards"
)

// GAP-31: blackbox_get_status (and so `unravis blackbox status` and Code Mode) says what the recorder service on this PC is and runs with:
// the service name, whether it runs, the port and listen address, and the folder by its last name and drive letter, never the full path.

func TestGAP31StatusCarriesTheRecorderServiceOfThisPC(t *testing.T) {
	f := newBBFake(t)
	f.pcExtra = map[string]any{"installed": true, "running": true}
	out := bl1049Status(t, f)
	items, _ := out["items"].([]any)
	item, _ := items[0].(map[string]any)
	rec, _ := item["recorder"].(map[string]any)
	if rec["serviceName"] != "UnravisBlackbox" || rec["running"] != true || rec["port"] != float64(7788) || rec["bind"] != "0.0.0.0" {
		t.Fatalf("recorder = %v", item["recorder"])
	}
	if rec["folderName"] != "Rec" || rec["folderDrive"] != "C" {
		t.Fatalf("folder = %v on %v, want Rec on C", rec["folderName"], rec["folderDrive"])
	}
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "ProgramData") {
		t.Fatalf("the full recorder folder path is in the answer: %s", raw)
	}
}

func TestGAP31StatusLeavesTheRecorderOutWhenNoneIsInstalledOrItIsAnotherServer(t *testing.T) {
	out := bl1049Status(t, newBBFake(t)) // the this-PC block says nothing is installed
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), `"recorder":{`) || strings.Contains(string(raw), "serviceName") {
		t.Fatalf("an answer with no recorder installed has recorder facts: %s", raw)
	}
	f := newBBFake(t)
	f.pcExtra = map[string]any{"installed": true}
	f.extra = []map[string]any{{"id": "bb-aaaaaaaaaaaaaaaaaaaaaaaa", "name": "Other", "kind": "url", "thisPc": false, "state": map[string]any{"state": "running", "label": "Running"}}}
	items, _ := bl1049Status(t, f)["items"].([]any)
	other, _ := items[1].(map[string]any)
	if _, has := other["recorder"]; has {
		t.Fatalf("a remote Blackbox carries the recorder of this PC: %v", other)
	}
}

func TestGAP31RecorderFoldersAreCutToTheirLastName(t *testing.T) {
	cases := []struct{ in, name, drive string }{
		{`C:\ProgramData\Unravis Blackbox\`, "Unravis Blackbox", "C"},
		{`d:/data/rec`, "rec", "D"},
		{`E:\`, "", "E"},
		{`\\srv\share\rec`, "rec", ""},
		{``, "", ""},
	}
	for _, c := range cases {
		r := bbRecorderOf(statuscards.ThisPC{Installed: true, Folder: c.in})
		if r == nil || r.FolderName != c.name || r.FolderDrive != c.drive {
			t.Errorf("folder %q: got %+v, want %q on %q", c.in, r, c.name, c.drive)
		}
	}
}

// FID-24 parity: the recorder block says how the recorder's SQL service signs in and the login it uses, from a closed set; a word
// outside the set says nothing, and "none" carries no login.
func TestFID24RecorderSaysTheSQLSignIn(t *testing.T) {
	for _, c := range []struct{ signIn, login, wantSignIn, wantLogin string }{
		{"sql", "blackbox_reader", "sql", "blackbox_reader"},
		{"windows", `NT SERVICE\UnravisBlackboxSQL`, "windows", `NT SERVICE\UnravisBlackboxSQL`},
		{"none", "x", "none", ""},
		{"made-up", "x", "", ""},
		{"", "", "", ""},
	} {
		r := bbRecorderOf(statuscards.ThisPC{Installed: true, SQLSignIn: c.signIn, SQLLogin: c.login})
		if r.SQLSignIn != c.wantSignIn || r.SQLLogin != c.wantLogin {
			t.Errorf("%q %q: %q %q", c.signIn, c.login, r.SQLSignIn, r.SQLLogin)
		}
	}
}
