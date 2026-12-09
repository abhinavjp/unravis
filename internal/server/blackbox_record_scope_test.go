package server

import (
	"net/http"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-1018: the "all" process scope of the Recorder area is its own field of the record routes, never an item of the catalog, so no
// picker lists it. It is off by default, it refuses what it does not know, and an older recorder never gets the key.

func TestScopeDefaultsToTopAndIsSavedAndReadBack(t *testing.T) {
	b := recordEnv(t, true, nil)
	if code, got := recordCall(t, b, recordPath+"?area=recorder", ""); code != http.StatusOK || got["processScope"] != "top" {
		t.Fatalf("default = %d %v", code, got)
	}
	if code, got := recordCall(t, b, recordPath+"?area=sql", ""); code != http.StatusOK || got["processScope"] != nil {
		t.Fatalf("sql area has a process scope: %v", got)
	}
	// The plan changes nothing on disk and says what would change.
	code, plan := recordCall(t, b, planPath, `{"area":"recorder","processScope":"all"}`)
	if code != http.StatusOK || plan["changed"] != true || b.pc.cfg.Record.ProcessScope != "" {
		t.Fatalf("plan = %d %v saved=%q", code, plan, b.pc.cfg.Record.ProcessScope)
	}
	if after, _ := plan["after"].(map[string]any); after["processScope"] != "all" {
		t.Fatalf("after = %v", plan["after"])
	}
	if s, _ := plan["settings"].(map[string]any); s["record"].(map[string]any)["processScope"] != "all" {
		t.Fatalf("settings = %v", plan["settings"])
	}
	if code, got := recordCall(t, b, recordPath, `{"area":"recorder","processScope":"all"}`); code != http.StatusOK || got["wrote"] != true {
		t.Fatalf("save = %d %v", code, got)
	}
	if b.pc.cfg.Record.ProcessScope != blackbox.ProcessScopeAll || !b.pc.cfg.Record.Processes {
		t.Fatalf("saved record = %+v", b.pc.cfg.Record)
	}
	if _, got := recordCall(t, b, recordPath+"?area=recorder", ""); got["processScope"] != "all" {
		t.Fatalf("read back = %v", got)
	}
	// Saying the same again changes nothing; a tick elsewhere keeps it.
	if _, got := recordCall(t, b, recordPath, `{"area":"recorder","processScope":"all"}`); got["wrote"] != false {
		t.Fatalf("same again wrote: %v", got)
	}
	if code, _ := recordCall(t, b, recordPath, `{"area":"recorder","tick":["copyLogsOnSnapshot"]}`); code != http.StatusOK || b.pc.cfg.Record.ProcessScope != blackbox.ProcessScopeAll {
		t.Fatalf("a tick elsewhere lost the scope: %q", b.pc.cfg.Record.ProcessScope)
	}
	// Back to the default: the key is absent again.
	if _, got := recordCall(t, b, recordPath, `{"area":"recorder","processScope":"top"}`); got["wrote"] != true || b.pc.cfg.Record.ProcessScope != "" {
		t.Fatalf("back to top: %v saved=%q", got, b.pc.cfg.Record.ProcessScope)
	}
}

func TestScopeRefusesWhatItDoesNotKnow(t *testing.T) {
	b := recordEnv(t, true, nil)
	for name, body := range map[string]string{
		"unknown value":  `{"area":"recorder","processScope":"everything"}`,
		"other area":     `{"area":"sql","processScope":"all"}`,
		"all, no list":   `{"area":"recorder","processScope":"all","untick":["processes"]}`,
		"list off, kept": `{"area":"recorder","startingPoint":"light","processScope":"all"}`,
	} {
		for _, path := range []string{planPath, recordPath} {
			if res := b.post(path, body); res.Code != http.StatusBadRequest {
				t.Errorf("%s (%s): %d %s", name, path, res.Code, res.Body)
			}
		}
	}
	if b.pc.cfg.Record.ProcessScope != "" {
		t.Fatalf("a refused request wrote %q", b.pc.cfg.Record.ProcessScope)
	}
}

func TestScopeAllNeedsARecorderThatReadsIt(t *testing.T) {
	b := recordEnv(t, false, nil) // reports no capability: it would refuse the key and stop
	for _, path := range []string{planPath, recordPath} {
		f := bbFail(t, b.post(path, `{"area":"recorder","processScope":"all"}`), http.StatusConflict, bbReasonTooOld)
		if f.Error != recordScopeOld || !strings.Contains(f.What, "every process") {
			t.Fatalf("%s: words = %q", path, f.Error)
		}
	}
	if b.pc.cfg.Record.ProcessScope != "" {
		t.Fatal("an older recorder was given the key")
	}
	// Going back to top and ordinary ticks never need the capability.
	if code, _ := recordCall(t, b, recordPath, `{"area":"recorder","tick":["copyLogsOnSnapshot"]}`); code != http.StatusOK {
		t.Fatalf("an ordinary tick on an older recorder = %d", code)
	}
}

// A whole settings body (the Blackbox page does not know the key) that does not mention it keeps the saved "all"; an explicit "top" turns it off.
func TestApplyingWholeSettingsKeepsASavedAllScope(t *testing.T) {
	b := recordEnv(t, true, nil)
	if code, _ := recordCall(t, b, recordPath, `{"area":"recorder","processScope":"all"}`); code != http.StatusOK {
		t.Fatal(code)
	}
	cfg := b.pc.cfg
	cfg.Record.ProcessScope = ""
	cfg.IntervalSeconds = 30
	data, err := cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if res := b.post("/api/blackbox/this-pc/apply", string(data)); res.Code != http.StatusOK {
		t.Fatalf("apply = %d %s", res.Code, res.Body)
	}
	if b.pc.cfg.IntervalSeconds != 30 || b.pc.cfg.Record.ProcessScope != blackbox.ProcessScopeAll {
		t.Fatalf("interval %d scope %q", b.pc.cfg.IntervalSeconds, b.pc.cfg.Record.ProcessScope)
	}
}
