package server

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"
)

// The series read takes any From before To: the answer says from when it is complete, the oldest saved reading, and it refuses a
// range that ends before it starts.
func TestBlackboxSeriesTakesAnyRange(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-b", nil))
	it := b.mustAdd(share, "")
	path := "/api/blackbox/" + it.ID + "/series"
	at := func(d time.Duration) string { return invT0.Add(d).Format(time.RFC3339) }
	res := b.post(path, `{"start":"`+at(-60*24*time.Hour)+`","end":"`+at(3*time.Hour)+`","points":100}`)
	if res.Code != http.StatusOK {
		t.Fatalf("a 60 day range = %d %s", res.Code, res.Body)
	}
	var ans struct {
		CoveredFrom, OldestSaved *time.Time
	}
	if err := json.Unmarshal(res.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if ans.CoveredFrom == nil || !ans.CoveredFrom.Equal(invT0.Add(-60*24*time.Hour)) || ans.OldestSaved == nil {
		t.Fatalf("coveredFrom %v, oldestSaved %v", ans.CoveredFrom, ans.OldestSaved)
	}
	res = b.post(path, `{"start":"`+at(0)+`","end":"2099-01-01T00:00:00Z"}`)
	var cut struct{ End time.Time }
	if err := json.Unmarshal(res.Body.Bytes(), &cut); err != nil || res.Code != http.StatusOK || cut.End.Year() == 2099 {
		t.Fatalf("a future To is read up to now: %d end %v err %v", res.Code, cut.End, err)
	}
	// The server's clock and newest reading can both be before the whole window (the demo, a stopped recording): empty, not refused.
	if res := b.post(path, `{"start":"2098-01-01T00:00:00Z","end":"2098-01-02T00:00:00Z"}`); res.Code != http.StatusOK {
		t.Fatalf("a window after the newest reading = %d %s", res.Code, res.Body)
	}
	if res := b.post(path, `{"start":"1969-01-01T00:00:00Z","end":"`+at(0)+`"}`); res.Code != http.StatusBadRequest {
		t.Fatalf("before 1970 = %d", res.Code)
	}
	if res := b.post(path, `{"start":"`+at(time.Hour)+`","end":"`+at(0)+`"}`); res.Code != http.StatusBadRequest {
		t.Fatalf("end before start = %d", res.Code)
	}
}

// A long range is read as adjacent parts on one grid. This records one read and the same range in three parts (with a hole that
// swallows the middle part and crosses both edges) and keeps the answers as the web merge test's input. Regenerate with
// UNRAVIS_WRITE_FIXTURES=1.
func TestBlackboxSeriesPartsFixture(t *testing.T) {
	b := newBBEnv(t, nil)
	b.world.put(share, bbRec("web-b", func(r *simRec) {
		r.Start, r.End, r.Now = invT0.Add(7*time.Second), invT0.Add(3*time.Hour), invT0.Add(3*time.Hour+10*time.Second)
		r.Skip = [][2]time.Time{{invT0.Add(55 * time.Minute), invT0.Add(2*time.Hour + 5*time.Minute)}}
	}))
	it := b.mustAdd(share, "")
	read := func(from, to time.Duration, points int) json.RawMessage {
		res := b.post("/api/blackbox/"+it.ID+"/series", jb(map[string]any{"start": invT0.Add(from), "end": invT0.Add(to), "points": points}))
		if res.Code != http.StatusOK {
			t.Fatalf("read %v to %v = %d %s", from, to, res.Code, res.Body)
		}
		return json.RawMessage(res.Body.Bytes())
	}
	type part struct {
		StartMs int64           `json:"startMs"`
		EndMs   int64           `json:"endMs"`
		Points  int             `json:"points"`
		Answer  json.RawMessage `json:"answer"`
	}
	out := struct {
		Single json.RawMessage `json:"single"`
		Parts  []part          `json:"parts"`
	}{Single: read(0, 3*time.Hour, 150)}
	for _, h := range []time.Duration{2, 1, 0} {
		from, to := h*time.Hour, (h+1)*time.Hour
		out.Parts = append(out.Parts, part{invT0.Add(from).UnixMilli(), invT0.Add(to).UnixMilli(), 50, read(from, to, 50)})
	}
	if os.Getenv("UNRAVIS_WRITE_FIXTURES") == "1" {
		data, err := json.Marshal(out)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile("../../web/tests/fixtures/blackbox-range-parts.json", append(data, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
