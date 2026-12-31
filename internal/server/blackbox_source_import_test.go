package server

// A Blackbox recording imported through the real import route: the file is filed under the
// computer the person picked, and its events land in the case. The file is written by the recorder's own Sample type, so a
// format drift between the recorder and the reader fails here.

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/importer/all"
)

func bbRecording(t *testing.T) string {
	t.Helper()
	cpu, q := 12.5, 0.5
	mem := uint64(4 << 30)
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	var b strings.Builder
	for i := 0; i < 5; i++ {
		raw, err := json.Marshal(blackbox.Sample{V: blackbox.FormatVersion, Run: "run-1", Seq: uint64(i + 1), T: t0.Add(time.Duration(i) * 15 * time.Second),
			CPU: &cpu, MemAvail: &mem, DiskQueue: &q})
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
		b.WriteString("\n")
	}
	return b.String()
}

func TestBlackboxRecordingImportsThroughTheRealRoute(t *testing.T) {
	e := newCaseEnv(t, envConfig{importers: all.Importers()})
	cid := e.newCase("Blackbox recording")
	res := e.upload("/api/cases/"+cid+"/imports?importer=blackbox-source&host=web-a", ackFields, &upload{"bb-20010909-01.ndjson", bbRecording(t)})
	if res.Code != http.StatusCreated {
		t.Fatalf("import = %d %s", res.Code, res.Body)
	}
	imports := e.importsOf(cid)
	if len(imports) != 1 || imports[0].Importer != "blackbox-source" || imports[0].HostLabel != "web-a" || imports[0].Rows != 5 || imports[0].Rejected != 0 {
		t.Fatalf("imports = %+v", imports)
	}
	events, _ := e.eventsOf(cid, "")
	var cpuEvents, starts int
	for _, ev := range events {
		if ev.Source != "blackbox-source" || ev.Host != "web-a" {
			t.Fatalf("event %+v", ev)
		}
		switch {
		case ev.Kind == "counter" && ev.Attrs["counter"] == "% Processor Time":
			cpuEvents++
		case ev.Kind == "recorder-start":
			starts++
		}
	}
	if cpuEvents != 5 || starts != 1 {
		t.Errorf("%d cpu events and %d recorder starts from 5 samples of one run", cpuEvents, starts)
	}
	// Without a picked computer the recording is refused: it holds no machine name.
	cid2 := e.newCase("Blackbox recording, no computer")
	res = e.upload("/api/cases/"+cid2+"/imports?importer=blackbox-source", ackFields, &upload{"bb-20010909-01.ndjson", bbRecording(t)})
	if res.Code == http.StatusCreated {
		t.Errorf("a recording with no computer was stored: %s", res.Body)
	}
}

// BL-700: the figures of a watched program arrive through the real route under the case's keyed label, and the program's
// app pool name is nowhere in what the case gives back (its events, its series answer).
func TestBlackboxProgramFiguresImportWithNoName(t *testing.T) {
	const sentinel = "ZZSENTINELqx7"
	e := newCaseEnv(t, envConfig{importers: all.Importers()})
	cid := e.newCase("Blackbox programs")
	cpu := 12.5
	t0 := time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC)
	var b strings.Builder
	for i := 0; i < 3; i++ {
		pc := 40.0 + float64(i)
		raw, err := json.Marshal(blackbox.Sample{V: blackbox.FormatVersion, Run: "run-1", Seq: uint64(i + 1), T: t0.Add(time.Duration(i) * 15 * time.Second),
			CPU:    &cpu,
			Proc10: &blackbox.Proc10Group{Targets: []blackbox.Proc10Target{{Target: "pool:" + sentinel + "Payroll", CPUPct: &pc}}}})
		if err != nil {
			t.Fatal(err)
		}
		b.Write(raw)
		b.WriteString("\n")
	}
	res := e.upload("/api/cases/"+cid+"/imports?importer=blackbox-source&host=web-a", ackFields, &upload{"bb-20010909-01.ndjson", b.String()})
	if res.Code != http.StatusCreated {
		t.Fatalf("import = %d %s", res.Code, res.Body)
	}
	events, _ := e.eventsOf(cid, "")
	label := ""
	for _, ev := range events {
		if ev.Attrs["object"] != "Blackbox Programs" {
			continue
		}
		if label != "" && ev.Attrs["instance"] != label {
			t.Fatalf("one program under two labels: %q and %q", label, ev.Attrs["instance"])
		}
		label = ev.Attrs["instance"]
	}
	if len(label) != len("pool-")+8 || !strings.HasPrefix(label, "pool-") || strings.Trim(label[5:], "0123456789abcdef") != "" {
		t.Fatalf("label %q, want pool- and the case's 8 hex", label)
	}
	all, _ := json.Marshal(events)
	if strings.Contains(string(all), sentinel) || strings.Contains(string(all), "Payroll") {
		t.Fatal("the app pool name reached the case's events")
	}
	sel := "kind=counter;source=blackbox-source;attr.object=Blackbox Programs;attr.counter=% Processor Time;attr.instance=" + label
	sr := e.get(seriesURL(cid, "2001-09-09T01:46:00Z", "2001-09-09T01:49:00Z", "60000", sel))
	if sr.Code != http.StatusOK {
		t.Fatalf("series = %d %s", sr.Code, sr.Body)
	}
	var ans seriesAnswer
	if err := json.Unmarshal(sr.Body.Bytes(), &ans); err != nil || len(ans.Series) != 1 || ans.Series[0].Count != 3 || ans.Series[0].Unit != "percent-one-core" {
		t.Fatalf("series answer %s (%v)", sr.Body, err)
	}
	if strings.Contains(sr.Body.String(), sentinel) {
		t.Fatal("the app pool name reached the series answer")
	}
}

// BL-700: an extra counter and the server facts arrive through the real route as numbers, with no name from the server.
func TestBlackboxExtraCountersAndFactsImportWithNoName(t *testing.T) {
	const sentinel = "ZZSENTINELqx7"
	e := newCaseEnv(t, envConfig{importers: all.Importers()})
	cid := e.newCase("Blackbox extras")
	cpu := 12.5
	raw, err := json.Marshal(blackbox.Sample{V: blackbox.FormatVersion, Run: "run-1", Seq: 1, T: time.Date(2001, 9, 9, 1, 47, 0, 0, time.UTC), CPU: &cpu,
		ExtraCounters: &blackbox.ExtraCountersGroup{Values: map[string]float64{`\Process(` + sentinel + `)\Working Set`: 4096}},
		Facts:         &blackbox.FactsGroup{OS: sentinel, Services: []blackbox.ServiceFact{{Name: sentinel, State: "stopped"}}}})
	if err != nil {
		t.Fatal(err)
	}
	res := e.upload("/api/cases/"+cid+"/imports?importer=blackbox-source&host=web-a", ackFields, &upload{"bb-20010909-01.ndjson", string(raw) + "\n"})
	if res.Code != http.StatusCreated {
		t.Fatalf("import = %d %s", res.Code, res.Body)
	}
	events, _ := e.eventsOf(cid, "")
	label, stopped := "", -1.0
	for _, ev := range events {
		switch {
		case ev.Attrs["object"] == "Blackbox Extra Process":
			label = ev.Attrs["instance"]
		case ev.Attrs["counter"] == "Services Stopped":
			stopped = *ev.Value
		}
	}
	all, _ := json.Marshal(events)
	if !strings.HasPrefix(label, "instance-") || stopped != 1 || strings.Contains(string(all), sentinel) {
		t.Fatalf("label %q, stopped %v, events %s", label, stopped, all)
	}
}
