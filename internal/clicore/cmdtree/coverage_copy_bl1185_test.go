package cmdtree

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// BL-1185: unravis ops coverage reads the folder this server records to, so a pull record left in it never makes a stopped recorder look fresh.
func TestBL1185OpsCoverageIgnoresAPullRecord(t *testing.T) {
	fx := opsRecord3h(t)
	e := newOpsEnv(t)
	e.useRecording(fx.dir)
	last := opsFixT0.Add(3 * time.Hour)
	run := func(record string) map[string]any {
		t.Helper()
		p := filepath.Join(fx.dir, "pull-record.json")
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if record != "" {
			if err := os.WriteFile(p, []byte(record), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return bbData(t, e.bbRun("coverage", last.Add(-time.Hour).Format(time.RFC3339), opsFixNow.Format(time.RFC3339)))
	}
	finished := func(at time.Time) string { return `{"finished":"` + at.Format(time.RFC3339) + `"}` }
	host := func(d map[string]any) map[string]any { return d["dataTypes"].([]any)[0].(map[string]any) }

	live := run("")
	if live["copy"] != nil || live["stale"] != true || host(live)["status"] != "stopped" {
		t.Fatalf("live folder: copy %v stale %v host %v", live["copy"], live["stale"], host(live))
	}
	for _, bad := range []string{"{", finished(last.Add(2 * time.Minute)), finished(last.Add(20 * time.Minute)), finished(opsFixT0), finished(opsFixNow.Add(time.Hour))} {
		if d := run(bad); !reflect.DeepEqual(d, live) {
			t.Errorf("record %s changed the answer", bad)
		}
	}
}

func TestBL1185CoverageTablePrintsTheSentence(t *testing.T) {
	var out strings.Builder
	data := json.RawMessage(`{"now":"2026-12-01T12:00:00Z","staleAfterSeconds":300,"items":[{"id":"bb-1","name":"web-a","copy":{"pulledThrough":"2026-11-28T09:10:00Z","say":"Saved copy. Last pulled 28 Nov 09:10 UTC."},"dataTypes":[{"type":"host_metrics","recorded":true,"status":"recording"}]}]}`)
	if err := blackboxCoverageTable(&out, data); err != nil || !strings.Contains(out.String(), "web-a (bb-1):\nSaved copy. Last pulled 28 Nov 09:10 UTC.\n") {
		t.Errorf("%v\n%s", err, out.String())
	}
}
