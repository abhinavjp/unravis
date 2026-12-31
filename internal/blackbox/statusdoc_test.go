package blackbox

import (
	"encoding/json"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"
)

// The /status document is read by Unravis and by other tools: its field names must not drift when the builder is shared
// with the offline `unravis-blackbox status`.
func TestBuildStatusDocJSONFieldNames(t *testing.T) {
	now := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	first, last := now.Add(-time.Hour), now.Add(-5*time.Second)
	m := Manifest{Version: "v1", Host: "h", FirstSample: &first, LastSample: &last}
	cfg := Default()
	cfg.Name = "box"
	cfg.Folder = t.TempDir()
	doc := BuildStatusDoc(now, cfg, m, RecorderStatus{State: StateRunning, RunID: "r1", FreePercent: 42, FreeKnown: true, WriteOK: true}, true)
	doc.Update = &UpdateStatus{}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range got {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := "bytes,capabilities,files,firstSample,format,freePercent,gaps,host,intervalSeconds,keepDays,lastSample,manifestOK,maxGB,minFreePercent,name,probe,run,samples,sql,started,state,time,update,version,writeOK"
	if strings.Join(keys, ",") != want {
		t.Fatalf("status fields changed:\n got %s\nwant %s", strings.Join(keys, ","), want)
	}
	var sql map[string]json.RawMessage
	if err := json.Unmarshal(got["sql"], &sql); err != nil {
		t.Fatal(err)
	}
	if _, leaked := sql["reason"]; leaked {
		t.Fatal("the SQL reason must stay out of the plain-HTTP status")
	}
	if doc.FreePercent == nil || *doc.FreePercent != 42 || doc.Samples != 0 {
		t.Fatalf("doc = %+v", doc)
	}
}

// The whole /status body, through the real handler, byte for byte. Every value follows from the fixed inputs.
func TestHandleStatusGoldenBody(t *testing.T) {
	g := newRig(t, func(c *Config) { c.MinFreePercent = 10; c.KeepDays = 7; c.MaxGB = 2 })
	g.r.Tick(g.clk.t)
	g.tick(15 * time.Second)
	srv := NewServer(ServerOptions{Store: g.s, Recorder: g.r, Config: g.r.o.Config, Now: g.clk.now})
	w := httptest.NewRecorder()
	srv.handleStatus(w, httptest.NewRequest("GET", "/status", nil))
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/json; charset=utf-8" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if got := w.Body.String(); got != statusGolden {
		t.Fatalf("/status body changed:\n got %s\nwant %s", got, statusGolden)
	}
}

const statusGolden = `{"format":1,"time":"2026-10-27T10:00:15Z","name":"box","version":"test","host":"H","state":"running","run":"run1","intervalSeconds":15,"started":"2026-10-27T10:00:00Z","firstSample":"2026-10-27T10:00:00Z","lastSample":"2026-10-27T10:00:15Z","samples":2,"files":1,"bytes":164,"gaps":0,"freePercent":80,"minFreePercent":10,"keepDays":7,"maxGB":2,"manifestOK":true,"writeOK":true,"probe":{"enabled":false},"sql":{"enabled":false,"state":"off","failures":0},"capabilities":["sql.perItemChecks","sql.signInFacts","sql.textAnyBase","sql.textPurge","disk.drives","record.processScope","auto.snapshot","summaries.minute","privacy.showNames","sql.autoStart"]}
`
