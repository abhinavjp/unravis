package cmdtree

import (
	"strings"
	"testing"
)

// GAP-31: `unravis blackbox status` says what the recorder service on this PC is and runs with, and -o json carries the same recorder object
// the AI tool does. The folder is cut to its last name and drive letter; nothing is said when no recorder is installed.

func TestGAP31BlackboxStatusShowsTheRecorderServiceLine(t *testing.T) {
	d := newBBDash()
	d.pcExtra = map[string]any{"installed": true, "running": true, "folder": `D:\Data\Blackbox`, "port": 7788, "bind": "127.0.0.1"} // winok: planted text compared as a string, never opened as a path
	o := newBBOwner(t, d)
	r := o.run("blackbox", "status")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	want := "Recorder A: recorder service UnravisBlackbox is running, listens on port 7788 at 127.0.0.1, records into the folder Blackbox on drive D."
	if !strings.Contains(r.out, want) {
		t.Errorf("missing %q in:\n%s", want, r.out)
	}
	if strings.Contains(r.out, "Data") {
		t.Errorf("the full folder path leaked:\n%s", r.out)
	}
	rec, _ := data(t, o.run("blackbox", "status", "-o", "json"))["items"].([]any)[0].(map[string]any)["recorder"].(map[string]any)
	if rec["serviceName"] != "UnravisBlackbox" || rec["folderName"] != "Blackbox" || rec["folderDrive"] != "D" || rec["port"] != float64(7788) || rec["bind"] != "127.0.0.1" {
		t.Fatalf("json recorder = %v", rec)
	}
}

func TestGAP31BlackboxStatusWithNoRecorderInstalledHasNoServiceLine(t *testing.T) {
	o := newBBOwner(t, newBBDash())
	if r := o.run("blackbox", "status"); r.code != 0 || strings.Contains(r.out, "recorder service") {
		t.Fatalf("%+v", r)
	}
}
