package server

import (
	"api-audit-explorer/internal/blackbox"
	"net/http"
	"strings"
	"testing"
)

// BL-1018: the process scope levels of the Recorder area are their own field of the record routes, never an item of the catalog, so no
// picker lists them. The default is top10, it refuses what it does not know, and an older recorder never gets the key.

func TestScopeLevels(t *testing.T) {
	b := recordEnv(t, true, nil)
	// Test each level
	for _, scope := range []string{"top5", "top10", "top20", "top50", "top100", "all"} {
		code, plan := recordCall(t, b, planPath, `{"area":"recorder","processScope":"`+scope+`"}`)
		if code != http.StatusOK {
			t.Fatalf("plan %s = %d", scope, code)
		}
		if after, _ := plan["after"].(map[string]any); after["processScope"] != scope {
			t.Fatalf("plan %s after = %v", scope, plan["after"])
		}
		// Save it
		code, got := recordCall(t, b, recordPath, `{"area":"recorder","processScope":"`+scope+`"}`)
		if code != http.StatusOK || got["wrote"] != true {
			t.Fatalf("save %s = %d %v", scope, code, got)
		}
		// Read it back
		if _, got := recordCall(t, b, recordPath+"?area=recorder", ""); got["processScope"] != scope {
			t.Fatalf("read back %s = %v", scope, got)
		}
	}
	// top10 clears the key
	if _, got := recordCall(t, b, recordPath, `{"area":"recorder","processScope":"top10"}`); got["wrote"] != true || b.pc.cfg.Record.ProcessScope != "" {
		t.Fatalf("top10: %v saved=%q", got, b.pc.cfg.Record.ProcessScope)
	}
}

func TestScopeDefaultsToTop10AndIsSavedAndReadBack(t *testing.T) {
	b := recordEnv(t, true, nil)
	if code, got := recordCall(t, b, recordPath+"?area=recorder", ""); code != http.StatusOK || got["processScope"] != "top10" {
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
	if b.pc.cfg.Record.ProcessScope != "all" || !b.pc.cfg.Record.Processes {
		t.Fatalf("saved record = %+v", b.pc.cfg.Record)
	}
	if _, got := recordCall(t, b, recordPath+"?area=recorder", ""); got["processScope"] != "all" {
		t.Fatalf("read back = %v", got)
	}
	// Saying the same again changes nothing; a tick elsewhere keeps it.
	if _, got := recordCall(t, b, recordPath, `{"area":"recorder","processScope":"all"}`); got["wrote"] != false {
		t.Fatalf("same again wrote: %v", got)
	}
	if code, _ := recordCall(t, b, recordPath, `{"area":"recorder","tick":["copyLogsOnSnapshot"]}`); code != http.StatusOK || b.pc.cfg.Record.ProcessScope != "all" {
		t.Fatalf("a tick elsewhere lost the scope: %q", b.pc.cfg.Record.ProcessScope)
	}
	// Back to the default: the key is absent again.
	if _, got := recordCall(t, b, recordPath, `{"area":"recorder","processScope":"top10"}`); got["wrote"] != true || b.pc.cfg.Record.ProcessScope != "" {
		t.Fatalf("back to top10: %v saved=%q", got, b.pc.cfg.Record.ProcessScope)
	}
}

func TestScopeRefusesWhatItDoesNotKnow(t *testing.T) {
	b := recordEnv(t, true, nil)
	for name, body := range map[string]string{
		"unknown value":  `{"area":"recorder","processScope":"everything"}`,
		"number only":    `{"area":"recorder","processScope":"10"}`,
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
	for _, level := range []string{"all", "top20"} {
		for _, path := range []string{planPath, recordPath} {
			f := bbFail(t, b.post(path, `{"area":"recorder","processScope":"`+level+`"}`), http.StatusConflict, bbReasonTooOld)
			if f.Error != recordScopeOld || !strings.Contains(f.What, "every process") {
				t.Fatalf("%s %s: words = %q", level, path, f.Error)
			}
		}
	}
	if b.pc.cfg.Record.ProcessScope != "" {
		t.Fatal("an older recorder was given the key")
	}
	// Going back to top10 and ordinary ticks never need the capability.
	if code, _ := recordCall(t, b, recordPath, `{"area":"recorder","tick":["copyLogsOnSnapshot"]}`); code != http.StatusOK {
		t.Fatalf("an ordinary tick on an older recorder = %d", code)
	}
}

// A whole settings body (the Blackbox page does not know the key) that does not mention it keeps the saved "all"; an explicit "top10" turns it off.
func TestApplyingWholeSettingsKeepsASavedAllScope(t *testing.T) {
	for _, level := range []string{"all", "top5", "top20", "top100"} {
		b := recordEnv(t, true, nil)
		if code, _ := recordCall(t, b, recordPath, `{"area":"recorder","processScope":"`+level+`"}`); code != http.StatusOK {
			t.Fatal(level, code)
		}
		cfg := b.pc.cfg
		cfg.Record.ProcessScope = ""
		cfg.IntervalSeconds = 30
		data, err := cfg.Marshal()
		if err != nil {
			t.Fatal(err)
		}
		if res := b.post("/api/blackbox/this-pc/apply", string(data)); res.Code != http.StatusOK {
			t.Fatalf("%s: apply = %d %s", level, res.Code, res.Body)
		}
		if b.pc.cfg.IntervalSeconds != 30 || b.pc.cfg.Record.ProcessScope != level {
			t.Fatalf("%s: interval %d scope %q", level, b.pc.cfg.IntervalSeconds, b.pc.cfg.Record.ProcessScope)
		}
	}
}

// BL-1219: a recorder older than rc.81 refuses a file that names "web.iislog" and stops, so it is never given one.
func TestIISLogOffNeedsARecorderThatKnowsIt(t *testing.T) {
	const body = `{"area":"recorder","untick":["iisLog"]}`
	b := recordEnv(t, false, nil)
	status := b.world.get(b.pc.loopback()).status
	status.Version = "0.1.0-rc.80"
	for _, path := range []string{planPath, recordPath} {
		if f := bbFail(t, b.post(path, body), http.StatusConflict, bbReasonTooOld); f.Error != recordIISLogOld {
			t.Fatalf("%s: words = %q", path, f.Error)
		}
	}
	if _, named := b.pc.cfg.Collectors[iisLogCollector]; named {
		t.Fatal("an older recorder was given the key")
	}
	// The whole-settings Apply route (used when the log folder or counters change too) refuses it the same way.
	cfg := b.pc.cfg
	cfg.Collectors = map[string]blackbox.CollectorSetting{iisLogCollector: {}}
	for name, c := range b.pc.cfg.Collectors {
		cfg.Collectors[name] = c
	}
	data, err := cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if f := bbFail(t, b.post("/api/blackbox/this-pc/apply", string(data)), http.StatusConflict, bbReasonTooOld); f.Error != recordIISLogOld {
		t.Fatalf("apply: words = %q", f.Error)
	}
	if _, named := b.pc.cfg.Collectors[iisLogCollector]; named {
		t.Fatal("apply gave an older recorder the key")
	}
	status.Version = "0.1.0-rc.81"
	if code, out := recordCall(t, b, recordPath, body); code != http.StatusOK {
		t.Fatalf("rc.81 = %d %v", code, out)
	}
}
