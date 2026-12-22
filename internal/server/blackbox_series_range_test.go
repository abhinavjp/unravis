package server

import (
	"encoding/json"
	"net/http"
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
	if res := b.post(path, `{"start":"1969-01-01T00:00:00Z","end":"`+at(0)+`"}`); res.Code != http.StatusBadRequest {
		t.Fatalf("before 1970 = %d", res.Code)
	}
	if res := b.post(path, `{"start":"`+at(time.Hour)+`","end":"`+at(0)+`"}`); res.Code != http.StatusBadRequest {
		t.Fatalf("end before start = %d", res.Code)
	}
}
