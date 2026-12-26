package cmdtree

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbrank"
	"api-audit-explorer/internal/mcp"
)

const (
	rankFrom = "2026-12-01T11:15:00Z"
	rankTo   = "2026-12-01T12:15:00Z"
)

func opsRankedOf(t *testing.T, d map[string]any) (string, bbrank.Ranked) {
	t.Helper()
	b, _ := json.Marshal(d["ranked"])
	var r bbrank.Ranked
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	return string(b), r
}

// TestBL1012OpsRank: ranked comes only with --rank, changes nothing else in the answer, and is the same for every form and group.
func TestBL1012OpsRank(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(bl1009Recording(t))
	var first string
	for _, args := range [][]string{{"--group", "cpu", "--summary"}, {"--group", "cpu", "--summary", "--resolution", "minute"}, {"--group", "memory"}, {"--events"}} {
		plain := bbData(t, e.bbRun("blackbox", rankFrom, rankTo, args...))
		on := bbData(t, e.bbRun("blackbox", rankFrom, rankTo, append(args, "--rank")...))
		if _, has := plain["ranked"]; has {
			t.Errorf("%v: ranked without --rank", args)
		}
		raw, r := opsRankedOf(t, on)
		delete(on, "ranked")
		if !reflect.DeepEqual(plain, on) {
			t.Errorf("%v: --rank changed the rest of the answer", args)
		}
		if first == "" {
			first = raw
			for _, g := range []string{"host", "diskCpu", "redis", "tcp"} { // not only the group that was asked for
				if !slices.Contains(r.LookedAt, g) {
					t.Errorf("group %s was not looked at: %v", g, r.LookedAt)
				}
			}
			i := slices.IndexFunc(r.ChangedFirst.Items, func(it bbrank.Item) bool { return it.Key == "cpu" })
			if i < 0 || r.ChangedFirst.Items[i].At != "2026-12-01T11:30:00Z" || r.ChangedFirst.Items[i].RecordID != mcp.BlackboxRecordID("SYNTH-WEB01", "line", time.Date(2026, 12, 1, 11, 30, 0, 0, time.UTC), "cpu") {
				t.Errorf("no figure moved in the hour of the planted processor spike: %s", raw)
			}
			for _, name := range []string{"ShopPool", "sqlservr", "w3wp"} {
				if strings.Contains(raw, name) {
					t.Errorf("ranked names %s: this door prints no such name by default", name)
				}
			}
		} else if raw != first {
			t.Errorf("%v: another answer than the first form\n%s\n%s", args, raw, first)
		}
	}
}

// TestBL1012OpsRankLimits: a window that cannot be ranked and a read that a cap stopped give empty lists with the reason, never a part.
func TestBL1012OpsRankLimits(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(bl1009Recording(t))
	for name, c := range map[string]struct {
		to    string
		extra []string
		why   string
	}{
		"ten minutes": {"2026-12-01T11:25:00Z", nil, bbrank.ReasonWindowTooShort},
		"byte cap":    {rankTo, []string{"--max-bytes-read", "20000"}, bbrank.ReasonUnfinished},
	} {
		r := e.bbRun("blackbox", rankFrom, c.to, append([]string{"--group", "cpu", "--summary", "--rank"}, c.extra...)...)
		raw, got := opsRankedOf(t, bbData(t, r))
		if got.EmptyReason != c.why || got.Note == "" || len(got.ChangedFirst.Items)+len(got.ChangedMost.Items) != 0 {
			t.Errorf("%s: %s", name, raw)
		}
		if cov := decode(t, r.out)["meta"].(map[string]any)["coverage"]; (cov == "partial") != (name == "byte cap") {
			t.Errorf("%s: coverage %v", name, cov)
		}
	}
}

// TestBL1012OpsRankOutputCap: over the output cap the rows go and the ranked lists stay whole; without rank the answer is as before.
func TestBL1012OpsRankOutputCap(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(bl1009Recording(t))
	const small = "60000" // the rows of the hour are far larger, the ranked lists far smaller
	whole, _ := opsRankedOf(t, bbData(t, e.bbRun("blackbox", rankFrom, rankTo, "--group", "cpu", "--summary", "--rank")))
	r := e.bbRun("blackbox", rankFrom, rankTo, "--group", "cpu", "--group", "memory", "--rank", "--max-bytes-out", small)
	d := bbData(t, r)
	raw, _ := opsRankedOf(t, d)
	caps, _ := json.Marshal(d["caps"])
	warnings, _ := json.Marshal(d["warnings"])
	if raw != whole || len(d["rows"].([]any)) != 0 || d["truncated"] != true || !strings.Contains(string(caps), "bytesOut") || !strings.Contains(string(warnings), "output cap") {
		t.Errorf("rows %d, truncated %v, caps %s, warnings %s, same lists %t", len(d["rows"].([]any)), d["truncated"], caps, warnings, raw == whole)
	}
	if cov := decode(t, r.out)["meta"].(map[string]any)["coverage"]; cov != "partial" || len(r.out) > 60000 {
		t.Errorf("coverage %v, %d bytes", cov, len(r.out))
	}
	for name, args := range map[string][]string{
		"without rank":        {"--group", "cpu", "--group", "memory", "--max-bytes-out", small},
		"lists do not fit it": {"--group", "cpu", "--rank", "--max-bytes-out", "2000"},
	} {
		if data := decode(t, e.bbRun("blackbox", rankFrom, rankTo, args...).out)["data"]; data != nil {
			t.Errorf("%s: %.200v", name, data)
		}
	}
}

func TestBL1012OpsRankRefusals(t *testing.T) {
	e := newOpsEnv(t)
	opened := e.useRecording(bl1009Recording(t))
	for name, c := range map[string]struct {
		extra []string
		want  string
	}{
		"compare without rank": {[]string{"--compare-from", bbFrom, "--compare-to", rankFrom}, "for --rank only"},
		"one end":              {[]string{"--rank", "--compare-from", bbFrom}, "both"},
		"not a time":           {[]string{"--rank", "--compare-from", "C:\\planted", "--compare-to", rankFrom}, "comparison time"},
		"inside the window":    {[]string{"--rank", "--compare-from", rankFrom, "--compare-to", rankTo}, ""},
	} {
		r := e.bbRun("blackbox", rankFrom, rankTo, append([]string{"--group", "cpu", "--summary"}, c.extra...)...)
		if r.code == 0 || !strings.Contains(r.out+r.err, c.want) || strings.Contains(r.out+r.err, "planted") {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if n := len(opened()); n != 0 {
		t.Errorf("a refused call opened %d files", n)
	}
}

// TestBL1012CLISeriesRank: the flags reach the app, and the table shows both lists, or the reason for none, before the lines.
func TestBL1012CLISeriesRank(t *testing.T) {
	const seriesKey = "POST /api/blackbox/" + bbCLIID + "/series"
	args := []string{"blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", "host"}
	d := newBBDash()
	o := newBBOwner(t, d)
	if r := o.run(args...); r.code != 0 || strings.Contains(d.body[seriesKey], "rank") || strings.Contains(r.out, "changed first") {
		t.Fatalf("default: %+v, body %s", r, d.body[seriesKey])
	}
	// An app of an older version answers without ranked: said, not printed as "nothing changed".
	if r := o.run(append(args, "--rank")...); r.code == 0 {
		t.Errorf("an app that does not rank: %+v", r)
	}
	item := map[string]any{"key": "cpu", "group": "host", "label": "Processor busy", "unit": "%", "direction": "up", "at": "2026-12-01T10:30:00Z", "peakAt": "2026-12-01T10:31:00Z", "normal": 20.5, "peak": 95, "says": "Processor busy went up."}
	list := map[string]any{"items": []any{item}, "omitted": 2}
	d.serie["ranked"] = map[string]any{"basis": map[string]any{"normalIs": "chosen-window", "rule": "r"}, "changedFirst": list, "changedMost": map[string]any{"items": []any{}}, "lookedAt": []string{"host"},
		"notLookedAt": []string{"single processes"}, "notTestable": 1, "note": "This is order and size, not cause.", "unranked": []any{map[string]any{"key": "memCommitPct", "reason": "not-testable-high-normal"}}}
	r := o.run(append(args, "--rank", "--compare-from", "2026-12-01T08:00:00Z", "--compare-to", "2026-12-01T09:00:00Z")...)
	for _, want := range []string{"changed first", "SINCE", "FURTHEST", "Processor busy went up.", "20.5", "2 more figures changed", "Not looked at: single processes.", "Changed, but could not be judged by this rule: 1 (memCommitPct).", "This is order and size, not cause."} {
		if !strings.Contains(r.out, want) {
			t.Errorf("the table lacks %q:\n%s", want, r.out)
		}
	}
	if b := d.body[seriesKey]; !strings.Contains(b, `"rank":true`) || !strings.Contains(b, `"compareFrom":"2026-12-01T08:00:00Z"`) || !strings.Contains(b, `"compareTo":"2026-12-01T09:00:00Z"`) {
		t.Errorf("the app was asked %s", b)
	}
	if r := o.run(append(args, "--compare-from", "2026-12-01T08:00:00Z", "--compare-to", "2026-12-01T09:00:00Z")...); r.code != 2 {
		t.Errorf("a comparison time without --rank: %+v", r)
	}
}
