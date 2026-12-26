package cmdtree

import (
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/synth"
)

// bl1009Recording is three hours of the synthetic whole-stack recording from 10:00, with the per-minute summaries a recorder keeps.
func bl1009Recording(t *testing.T) string {
	t.Helper()
	rec, err := synth.Write(t.TempDir(), synth.Options{Start: opsFixT0, Duration: 3 * time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	now := rec.End.Add(10 * time.Minute)
	st, err := blackbox.OpenStore(rec.Dir, blackbox.StoreOptions{Name: synth.Name, Version: "test", Host: synth.Host, IntervalSeconds: rec.IntervalSeconds, RunID: "summaries", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	res := st.SummarizePass(now, blackbox.SummaryOptions{NoRest: true})
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	if res.Built != 3 || res.Marked != 0 {
		t.Fatalf("summaries: %+v", res)
	}
	return rec.Dir
}

func bl1009Figures(d map[string]any) map[string]any {
	out := map[string]any{}
	for _, s := range d["summary"].([]any) {
		for _, f := range s.(map[string]any)["figures"].([]any) {
			f := maps.Clone(f.(map[string]any))
			f["avg"] = float32(f["avg"].(float64)) // adding up by minute rounds in another order
			out[f["name"].(string)] = f
		}
	}
	return out
}

// BL-1009: a summary from the per-minute summaries has the figures of every reading and opens no hourly file.
func TestBL1009OpsResolution(t *testing.T) {
	e := newOpsEnv(t)
	opened := e.useRecording(bl1009Recording(t))
	base := []string{"--group", "cpu", "--group", "memory", "--summary"}
	raw := bbData(t, e.blackbox(base...))
	rawFiles := len(opened())
	auto := bbData(t, e.blackbox(append(base, "--resolution", "auto")...))
	for _, name := range opened()[rawFiles:] {
		if strings.HasSuffix(name, ".ndjson") {
			t.Errorf("a file of readings was opened: %s", name)
		}
	}
	if !reflect.DeepEqual(bl1009Figures(raw), bl1009Figures(auto)) {
		t.Errorf("auto %v, want %v", bl1009Figures(auto), bl1009Figures(raw))
	}
	ms, _ := auto["minuteSummary"].(map[string]any)
	if raws, ok := ms["rawHours"].([]any); !ok || len(raws) != 0 {
		t.Errorf("rawHours %v, want an empty list", ms["rawHours"])
	}
	if auto["resolution"] != "minute" || auto["resolutionMinutes"] != 1.0 || ms["source"] != "summary" || ms["summaryHours"] != 3.0 || ms["coveredFrom"] != bbFrom {
		t.Errorf("resolution %v %v, minuteSummary %v", auto["resolution"], auto["resolutionMinutes"], ms)
	}
	if _, has := raw["resolution"]; has || raw["minuteSummary"] != nil {
		t.Error("a call that did not ask has the new fields")
	}

	short := bbData(t, e.bbRun("blackbox", bbFrom, "2026-12-01T12:00:00Z", append(base, "--resolution", "auto")...))
	if short["resolution"] != "raw" || short["minuteSummary"] != nil {
		t.Errorf("a window of 2 hours: %v", short["resolution"])
	}
	rows := bbData(t, e.blackbox("--group", "cpu", "--resolution", "auto"))
	if rows["resolution"] != "raw" || len(bbRows(rows)) == 0 {
		t.Errorf("rows with auto: %v, %d rows", rows["resolution"], len(bbRows(rows)))
	}
	if five := bbData(t, e.blackbox(append(base, "--resolution", "5")...)); five["resolutionMinutes"] != 5.0 || !reflect.DeepEqual(bl1009Figures(raw), bl1009Figures(five)) {
		t.Errorf("5 minutes: %v", five["resolutionMinutes"])
	}
	// The window is widened to whole minutes, and the answer says so.
	wide := bbData(t, e.bbRun("blackbox", "2026-12-01T10:00:30Z", "2026-12-01T10:09:10Z", append(base, "--resolution", "minute")...))
	if w := wide["window"].(map[string]any); w["from"] != "2026-12-01T10:00:00Z" || w["to"] != "2026-12-01T10:10:00Z" {
		t.Errorf("window %v", w)
	}
}

func TestBL1009OpsResolutionRefused(t *testing.T) {
	e := newOpsEnv(t)
	opened := e.useRecording(opsRecord3h(t).dir)
	for name, args := range map[string][]string{
		"zero": {"--summary", "--resolution", "0"}, "61": {"--summary", "--resolution", "61"}, "word": {"--summary", "--resolution", "5m"},
		"rows": {"--resolution", "minute"}, "events": {"--events", "--resolution", "minute"},
		"sql": {"--group", "cpu", "--group", "sqlDmv", "--summary", "--resolution", "5"},
	} {
		if r := e.blackbox(args...); r.code == 0 || !strings.Contains(r.out+r.err, "INVALID_ARGUMENT") {
			t.Errorf("%s: exit %d, %s%s", name, r.code, r.out, r.err)
		}
	}
	if o := opened(); len(o) != 0 {
		t.Errorf("a refused call opened %v", o)
	}
}

// The recording with a hole from 11:20 to 11:40: a gap is told in whole minutes, also where no summary is stored.
func TestBL1009OpsResolutionGaps(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(opsRecord3h(t).dir)
	d := bbData(t, e.blackbox("--group", "cpu", "--summary", "--resolution", "auto"))
	gaps := d["gaps"].([]any)
	if len(gaps) != 1 || gaps[0].(map[string]any)["from"] != "2026-12-01T11:21:00Z" || gaps[0].(map[string]any)["to"] != "2026-12-01T11:40:00Z" {
		t.Errorf("gaps %v", gaps)
	}
	if ms := d["minuteSummary"].(map[string]any); ms["source"] != "raw" || len(ms["rawHours"].([]any)) != 3 {
		t.Errorf("minuteSummary %v", ms)
	}
}

// A read cap decides how far back the answer reaches, and the answer says from when it is complete.
func TestBL1009OpsResolutionCut(t *testing.T) {
	e := newOpsEnv(t)
	e.useRecording(opsRecord3h(t).dir)
	r := e.bbRun("blackbox", bbFrom, "2026-12-01T14:00:00Z", "--group", "cpu", "--summary", "--resolution", "minute", "--max-bytes-read", "20000")
	d := decode(t, r.out)["data"].(map[string]any)
	if gaps := d["gaps"].([]any); len(gaps) != 1 || gaps[0].(map[string]any)["to"] != "2026-12-01T14:00:00Z" {
		t.Errorf("the hour after the recording was covered, so its gap is told: %v", gaps)
	}
	if d["truncated"] != true || d["minuteSummary"].(map[string]any)["coveredFrom"] == bbFrom {
		t.Errorf("truncated %v, %v", d["truncated"], d["minuteSummary"])
	}
}
