package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/correlate"
	"api-audit-explorer/internal/mcp"
)

func TestBlackboxSuspectsRouteNamesTheBusyProcessAndNeverRulesOutWhatWasNotRecorded(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-s", nil))
	it := b.mustAdd(share, "")
	at := func(d time.Duration) string { return invT0.Add(d).Format(time.RFC3339) }
	res := b.post("/api/blackbox/"+it.ID+"/suspects", `{"start":"`+at(80*time.Minute)+`","end":"`+at(120*time.Minute)+`"}`)
	if res.Code != http.StatusOK {
		t.Fatalf("suspects = %d %s", res.Code, res.Body)
	}
	var ans bbSuspectsAnswer
	decodeBody(t, res, &ans)
	if ans.Onset == nil || !ans.CompareEnd.Equal(ans.Start) || ans.CompareEnd.Sub(ans.CompareStart) != 40*time.Minute {
		t.Fatalf("onset %v, comparison %v to %v", ans.Onset, ans.CompareStart, ans.CompareEnd)
	}
	got := map[string]correlate.Suspect{}
	for _, s := range ans.Suspects {
		got[s.ID] = s
	}
	if s := got["hostCpu"]; s.Verdict != correlate.Named || !strings.Contains(s.Key, "w3wp") {
		t.Errorf("hostCpu = %+v", s)
	}
	for _, id := range []string{"redis", "mongo", "sqlBlocking", "sqlLogin"} {
		if s := got[id]; s.Verdict != correlate.CannotTell {
			t.Errorf("%s = %s (%s), want cannot_tell", id, s.Verdict, s.Why)
		}
	}
	// The route key is written whole ("POST /api/blackbox/{id}/suspects") so the route matrix sees this test prove it.
	path := strings.TrimPrefix(fmt.Sprintf("POST /api/blackbox/%s/suspects", it.ID), "POST ")
	for name, body := range map[string]string{
		"empty": `{}`, "end before start": `{"start":"2026-12-02T00:00:00Z","end":"2026-12-01T00:00:00Z"}`,
		"over 24 hours": `{"start":"2026-12-01T00:00:00Z","end":"2026-12-03T00:00:00Z"}`,
		"overlap":       `{"start":"2026-12-01T10:00:00Z","end":"2026-12-01T11:00:00Z","compareStart":"2026-12-01T10:30:00Z","compareEnd":"2026-12-01T11:30:00Z"}`,
	} {
		if r := b.post(path, body); r.Code != http.StatusBadRequest {
			t.Errorf("%s = %d", name, r.Code)
		}
	}
}

// The MCP tool (and so the command line and Code mode) over the real route.
func TestMCPSuspectsOverTheRealRoutes(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-m", nil))
	it := b.mustAdd(share, "")
	bridge := mcp.NewLocal(b.e.h, testToken)
	args := `{"id":"` + it.ID + `","start":"` + invT0.Add(80*time.Minute).Format(time.RFC3339) + `","end":"` + invT0.Add(120*time.Minute).Format(time.RFC3339) + `"}`
	got, err := bridge.Call(context.Background(), "blackbox_get_suspects", json.RawMessage(args))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(got)
	for _, want := range []string{`"id":"hostCpu"`, `"verdict":"named"`, `"onset":"`, `"verdict":"cannot_tell"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("no %s in %s", want, raw)
		}
	}
}

// Real SQL sample lines through the real reader: the blocking chain and the query statistics are kept by the suspects read (they are
// not among the extras the reader holds back), so the head blocker's query is named and linked.
func TestBlackboxSuspectsRouteNamesTheHeadBlockerFromTheRecordedSQLFiles(t *testing.T) {
	b := newBBEnv(t, nil)
	bb := bbRec("web-q", nil)
	const head = "0x00AABBCCDDEEFF11"
	bb.sqlFiles = map[string][]byte{}
	for at := invT0; at.Before(invT0.Add(2 * time.Hour)); at = at.Add(time.Minute) {
		chain := "[]"
		if !at.Before(invT0.Add(90 * time.Minute)) {
			chain = `[{"bkSpid":60,"bkBlocker":55,"bkWaitType":"LCK_M_X","bkWaitMs":40000,"bkClass":"KEY","bkBlockerQHash":"` + head + `"}]`
		}
		query := `[{"qHash":"` + head + `","qExecs":1,"qCpuUs":10,"qElapsedUs":20,"qReads":1,"qExecsCum":1,"qCpuUsCum":10,"qElapsedUsCum":20,"qReadsCum":1,"qMaxElapsedUs":41000000}]`
		name := blackbox.SQLFileNameFor(at)
		for kind, rows := range map[string]string{"blocking": chain, "qhash": query} {
			bb.sqlFiles[name] = append(bb.sqlFiles[name], []byte(`{"v":1,"t":"`+at.Format(time.RFC3339)+`","kind":"`+kind+`","rows":`+rows+"}\n")...)
		}
	}
	// The deadlock reader is hourly: the report of a deadlock inside the incident is read after its end.
	late := invT0.Add(139 * time.Minute)
	bb.sqlFiles[blackbox.SQLFileNameFor(late)] = append(bb.sqlFiles[blackbox.SQLFileNameFor(late)],
		[]byte(`{"v":1,"t":"`+late.Format(time.RFC3339)+`","kind":"deadlocks","rows":[{"kind":"deadlock","t":"`+invT0.Add(100*time.Minute).Format(time.RFC3339)+`","ms":0}]}`+"\n")...)
	b.world.put(share, bb)
	it := b.mustAdd(share, "")
	res := b.post("/api/blackbox/"+it.ID+"/suspects", `{"start":"`+invT0.Add(80*time.Minute).Format(time.RFC3339)+`","end":"`+invT0.Add(119*time.Minute).Format(time.RFC3339)+`"}`)
	var ans bbSuspectsAnswer
	decodeBody(t, res, &ans)
	deadlock := ""
	for _, s := range ans.Suspects {
		if s.ID == "sqlDeadlock" {
			deadlock = s.Verdict
		}
	}
	if deadlock != correlate.Named {
		t.Errorf("sqlDeadlock = %q: the reading after the incident end was not used", deadlock)
	}
	for _, s := range ans.Suspects {
		if s.ID != "sqlBlocking" {
			continue
		}
		linked := false
		for _, e := range s.Evidence {
			linked = linked || e.Collection == "qhash"
		}
		if s.Verdict != correlate.Named || s.Key != head || !linked {
			t.Fatalf("sqlBlocking = %+v", s)
		}
		return
	}
	t.Fatalf("no sqlBlocking suspect: %s", res.Body)
}

// A file whose last line is cut was not read in full: the route says so and rules nothing out from it.
func TestBlackboxSuspectsRouteRulesNothingOutFromATornFile(t *testing.T) {
	ask := func(torn bool) bbSuspectsAnswer {
		b := newBBEnv(t, nil)
		bb := bbRec("web-t", nil)
		if torn {
			for name, data := range bb.files {
				bb.files[name] = data[:len(data)-10]
			}
		}
		b.world.put(share, bb)
		it := b.mustAdd(share, "")
		res := b.post("/api/blackbox/"+it.ID+"/suspects", `{"start":"`+invT0.Add(30*time.Minute).Format(time.RFC3339)+`","end":"`+invT0.Add(50*time.Minute).Format(time.RFC3339)+`"}`)
		var ans bbSuspectsAnswer
		decodeBody(t, res, &ans)
		return ans
	}
	ruledOut := func(a bbSuspectsAnswer) (n int) {
		for _, s := range a.Suspects {
			if s.Verdict == correlate.RuledOut {
				n++
			}
		}
		return n
	}
	if whole := ask(false); whole.Read.Torn != 0 || ruledOut(whole) == 0 {
		t.Fatalf("the whole recording: torn %d, ruled out %d", whole.Read.Torn, ruledOut(whole))
	}
	if cut := ask(true); cut.Read.Torn == 0 || ruledOut(cut) != 0 {
		t.Errorf("the torn recording: torn %d, ruled out %d", cut.Read.Torn, ruledOut(cut))
	}
}
