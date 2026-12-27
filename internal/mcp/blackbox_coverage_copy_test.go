package mcp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// A copy pulled three days ago, with samples until two minutes before the pull.
func bbCopyFake(t *testing.T, pulled any) *bbFake {
	f := newBBFake(t)
	f.saved = true
	f.facts = map[string]any{"firstSample": "2026-11-27T00:00:00Z", "lastSample": "2026-11-28T09:08:00Z", "pulledThrough": pulled}
	f.seriesFn = func(req map[string]any) map[string]any {
		s := f.series()
		s["first"], s["last"] = nil, nil
		last := time.Date(2026, 11, 28, 9, 8, 0, 0, time.UTC)
		end, _ := time.Parse(time.RFC3339, req["end"].(string))
		start, _ := time.Parse(time.RFC3339, req["start"].(string))
		s["processes"], s["lines"] = []any{}, []any{}
		if start.Before(last) && !end.Before(last) {
			s["first"], s["last"] = "2026-11-28T00:00:00Z", "2026-11-28T09:08:00Z"
			s["processes"] = []any{map[string]any{"name": "w3wp", "cpu": [][]float64{{float64(last.Add(-time.Minute).UnixMilli()), 1, 0, 2}}}}
		}
		return s
	}
	return f
}

func bbCopyItem(t *testing.T, f *bbFake, args string) (item, host, all map[string]any) {
	t.Helper()
	out := bbCallMap(t, bbCoverageBridge(f), "blackbox_get_coverage", json.RawMessage(args))
	item = out["items"].([]any)[0].(map[string]any)
	return item, item["dataTypes"].([]any)[0].(map[string]any), out
}

// BL-1185: an old copy is judged as of its pull, in the overview and in the detail by id and by host, and still shows its true age.
func TestBL1185SavedCopyIsJudgedAsOfThePull(t *testing.T) {
	const lag = 3*24*3600 + (2*60+52)*60 // 28 Nov 09:08 to 1 Dec 12:00
	for args, reads := range map[string]int{`{}`: 0, `{"id":"` + bbTestID + `"}`: 3, `{"host":"Recorder A"}`: 2} {
		f := bbCopyFake(t, "2026-11-28T09:10:00Z")
		item, host, out := bbCopyItem(t, f, args)
		c, _ := item["copy"].(map[string]any)
		if c["pulledThrough"] != "2026-11-28T09:10:00Z" || c["say"] != "Saved copy. Last pulled 28 Nov 09:10 UTC." {
			t.Errorf("%s copy %v", args, item["copy"])
		}
		if item["stale"] != false || host["stale"] != false || host["status"] != "recording" || item["lagSeconds"] != float64(lag) || host["lagSeconds"] != float64(lag) {
			t.Errorf("%s item stale %v lag %v host %v", args, item["stale"], item["lagSeconds"], host)
		}
		if !strings.Contains(out["note"].(string), "saved copy") {
			t.Errorf("%s: the note does not explain copy", args)
		}
		if n := strings.Count(f.hitList(), "/series"); n != reads {
			t.Errorf("%s: %d recording reads, want %d", args, n, reads)
		}
		if reads > 0 {
			procs := item["dataTypes"].([]any)[1].(map[string]any)
			if item["windowEnd"] != "2026-11-28T09:10:00Z" || procs["recorded"] != true || procs["status"] != "recording" || host["state"] != "observed" {
				t.Errorf("%s window end %v processes %v host %v", args, item["windowEnd"], procs, host)
			}
		}
	}
}

func TestBL1185SavedCopyOfAStoppedRecorderIsStopped(t *testing.T) {
	item, host, _ := bbCopyItem(t, bbCopyFake(t, "2026-11-28T09:28:00Z"), `{}`)
	if host["status"] != "stopped" || item["stale"] != true || item["copy"].(map[string]any)["say"] != "Saved copy. Last pulled 28 Nov 09:28 UTC. The recorder had stopped." {
		t.Errorf("%v %v", item["copy"], host)
	}
}

// A pull time that cannot be right, and any pull time on the recorder of this PC, changes nothing.
func TestBL1185UnbelievablePullTimeIsIgnored(t *testing.T) {
	plain, _, _ := bbCopyItem(t, bbCopyFake(t, nil), `{}`)
	want, _ := json.Marshal(plain)
	for _, pulled := range []string{"2026-11-27T00:00:00Z", "1970-01-01T00:00:00Z", "2026-12-02T00:00:00Z"} {
		item, host, _ := bbCopyItem(t, bbCopyFake(t, pulled), `{}`)
		got, _ := json.Marshal(item)
		if string(got) != string(want) || host["status"] != "stopped" {
			t.Errorf("%s changed the answer: %s", pulled, got)
		}
	}
	f := bbCopyFake(t, "2026-11-28T09:10:00Z")
	f.saved = false
	if item, host, out := bbCopyItem(t, f, `{}`); item["copy"] != nil || host["status"] != "stopped" || strings.Contains(out["note"].(string), "saved copy") {
		t.Errorf("the recorder on this PC became a copy: %v", item)
	}
}
