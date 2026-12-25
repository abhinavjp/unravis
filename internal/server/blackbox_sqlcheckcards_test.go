package server

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1330: the series route gives the five SQL Server cards when they are asked for, and changes nothing else in the answer.
func TestBlackboxSeriesRouteGivesTheSQLCheckCards(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-sql-c", func(r *simRec) { r.SQL, r.SQLExtras = true, true }))
	it := b.mustAdd(share, "")
	win := `"start":"` + invT0.Add(-30*time.Minute).Format(time.RFC3339) + `","end":"` + invT0.Add(3*time.Hour).Format(time.RFC3339) + `"`
	read := func(more string) (bbSeriesAnswer, string) {
		t.Helper()
		res := b.post("/api/blackbox/"+it.ID+"/series", `{`+win+more+`}`)
		if res.Code != http.StatusOK {
			t.Fatalf("series%s = %d %s", more, res.Code, res.Body)
		}
		var a bbSeriesAnswer
		raw := res.Body.String()
		decodeBody(t, res, &a)
		return a, raw
	}
	plain, raw := read("")
	if plain.SQL == nil || strings.Contains(raw, `"checks"`) || strings.Contains(raw, `"cpuPoints"`) {
		t.Fatal("the cards came without being asked for")
	}
	a, _ := read(`,"sqlChecks":true`)
	if len(a.Lines) != len(plain.Lines) || a.SQL.Samples != plain.SQL.Samples || a.SQL.Corrupt != 0 || a.SQL.Newer {
		t.Errorf("asking for the cards changed the lines (%d, %d) or the summary: %+v", len(plain.Lines), len(a.Lines), a.SQL)
	}
	want := map[string]string{"cpu": "reading/warn", "backups": "reading/warn", "checks": "reading/warn", "jobs": "reading/warn", "queryStore": "notTicked/idle"}
	if len(a.SQL.Checks) != len(want) {
		t.Fatalf("cards = %+v", a.SQL.Checks)
	}
	for _, c := range a.SQL.Checks {
		if got := c.State + "/" + c.Tone; got != want[c.ID] {
			t.Errorf("%s = %s, want %s", c.ID, got, want[c.ID])
		}
	}
	if len(a.SQL.CPUPoints) == 0 {
		t.Error("no points for the processor drawing")
	}
}

// A Blackbox on a server without SQL Server shows no card at all.
func TestBlackboxSeriesRouteWithoutSQLHasNoCards(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-nosql", nil))
	it := b.mustAdd(share, "")
	res := b.post("/api/blackbox/"+it.ID+"/series", `{"start":"`+invT0.Format(time.RFC3339)+`","end":"`+invT0.Add(time.Hour).Format(time.RFC3339)+`","sqlChecks":true}`)
	if res.Code != http.StatusOK || strings.Contains(res.Body.String(), `"checks"`) {
		t.Errorf("series = %d, cards without SQL Server", res.Code)
	}
	if cards := bbSQLCheckCards(nil, blackbox.SQLStatus{}); cards != nil {
		t.Errorf("cards = %+v", cards)
	}
}
