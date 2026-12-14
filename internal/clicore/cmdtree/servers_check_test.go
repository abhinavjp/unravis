package cmdtree

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"api-audit-explorer/internal/locator"
)

// GAP-37 (BL-834): `servers test` and `servers audit-verify` check their flags before any call, and the tables say what the answer says.

func TestServersTestAndAuditVerifyLocalChecks(t *testing.T) {
	o := newOwner(t, nil)
	_ = os.Remove(locator.FilePath(o.runDir, false))
	for name, args := range map[string][]string{
		"no id":         {"servers", "test"},
		"flag not here": {"servers", "audit-verify", "--id", "srv-0123456789abcdef01234567"},
	} {
		if r := o.run(append(args, "--json")...); r.code != 2 {
			t.Errorf("%s: %+v", name, r)
		}
	}
}

func TestServersTestAndAuditVerifyTables(t *testing.T) {
	var b bytes.Buffer
	test := `{"machine":"web-01","host":{"os":"linux","description":"Linux 5.15.0","clockOffsetSeconds":1.5},
"folders":[{"kind":"iis","ok":true,"files":12},{"kind":"blackbox","ok":false,"files":0,"failed":"The folder could not be listed."}],
"recorder":{"ok":true,"state":"recording","version":"1.2.3","samples":40,"writeOK":true,"manifestOK":true}}`
	if err := serversTestTable(&b, []byte(test)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"The server answered: linux, Linux 5.15.0", "1.5 seconds", "Machine web-01", "iis", "listed", "The folder could not be listed.", "Recorder: recording, version 1.2.3, 40 samples."} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("test table lacks %q:\n%s", want, b.String())
		}
	}
	b.Reset()
	if err := serversAuditVerifyTable(&b, []byte(`{"ok":false,"records":9,"firstBadLine":4}`)); err != nil {
		t.Fatal(err)
	}
	if s := b.String(); !strings.Contains(s, "broken") || !strings.Contains(s, "9") || !strings.Contains(s, "4") || !strings.Contains(s, "edited, cut or damaged") {
		t.Errorf("audit table:\n%s", s)
	}
	b.Reset()
	if err := serversAuditVerifyTable(&b, []byte(`{"ok":true,"records":0,"firstBadLine":0}`)); err != nil || !strings.Contains(b.String(), "intact") || !strings.Contains(b.String(), "empty") {
		t.Errorf("empty audit table: %v %q", err, b.String())
	}
}

func TestUpdateTables(t *testing.T) {
	var b bytes.Buffer
	data := `{"status":"available","current":"1.2.0","latest":"1.3.0","checkedAt":"2026-12-13T08:00:00Z","behind":true,"held":"A staged rollout.",
"install":{"state":"downloading","version":"1.3.0","doneBytes":42,"totalBytes":100},"result":{"outcome":"done","from":"1.1.0","to":"1.2.0","message":"Updated."}}`
	if err := updateTable(&b, []byte(data)); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1.2.0", "1.3.0", "available", "yes", "Held back: A staged rollout.", "downloading 1.3.0 (42 of 100 bytes)", "Last unattended update: done (1.1.0 to 1.2.0)"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("update table lacks %q:\n%s", want, b.String())
		}
	}
}

func TestUpdateCommandsTakeNoFlagsAndNameTheirCheck(t *testing.T) {
	if updateStatusSpec.fixed["check"] != false || updateCheckSpec.fixed["check"] != true {
		t.Errorf("the verbs do not name their check: %v %v", updateStatusSpec.fixed, updateCheckSpec.fixed)
	}
	o := newOwner(t, nil)
	_ = os.Remove(locator.FilePath(o.runDir, false))
	if r := o.run("update", "status", "--check", "--json"); r.code != 2 {
		t.Errorf("an unknown flag: %+v", r)
	}
}
