package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestBL1009StoredOnlyIsTheQuickFirstAnswer (BL-1009 P-18): "storedOnly" (the charts' first ask on a long window) answers the same lines
// as the plain summary read when the recorder kept summaries, and on a recorder that kept none it works out only the two
// newest hours and says from when the answer is complete, instead of folding every hour beside the full read.
func TestBL1009StoredOnlyIsTheQuickFirstAnswer(t *testing.T) {
	end := invT0.Add(3 * time.Hour)
	ask := func(extra map[string]any) map[string]any {
		out := map[string]any{"start": invT0, "end": end, "resolution": "auto", "width": 600}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}
	t.Run("with stored summaries it is the summary answer", func(t *testing.T) {
		dir, _ := bl1009Folder(t, true)
		b, path := bl1009Env(t, dir)
		plain, _ := bl1009Read(t, b, path, ask(nil))
		quick, _ := bl1009Read(t, b, path, ask(map[string]any{"storedOnly": true}))
		if quick.Summary == nil || !quick.Summary.StoredOnly || quick.Summary.Limited || quick.Summary.Source != "mixed" || quick.Summary.SummaryHours != 2 {
			t.Fatalf("summary = %+v", quick.Summary)
		}
		if plain.Summary.StoredOnly {
			t.Fatal("a call that did not ask for it says storedOnly")
		}
		if quick.CoveredFrom == nil || quick.CoveredFrom.After(invT0) {
			t.Fatalf("coveredFrom = %v, want the whole window", quick.CoveredFrom)
		}
		a, _ := json.Marshal(plain.Lines)
		c, _ := json.Marshal(quick.Lines)
		if len(quick.Lines) == 0 || string(a) != string(c) {
			t.Fatalf("the stored-only lines differ from the summary lines (%d and %d lines)", len(quick.Lines), len(plain.Lines))
		}
		if quick.Summary.Say != plain.Summary.Say {
			t.Fatalf("say = %q", quick.Summary.Say)
		}
	})
	t.Run("with no stored summary it reads two hours and says from when", func(t *testing.T) {
		dir, _ := bl1009Folder(t, false)
		b, path := bl1009Env(t, dir)
		plain, _ := bl1009Read(t, b, path, ask(nil))
		if plain.Summary.Limited || len(plain.Summary.RawHours) != 3 {
			t.Fatalf("the plain summary read = %+v", plain.Summary)
		}
		quick, _ := bl1009Read(t, b, path, ask(map[string]any{"storedOnly": true}))
		s := quick.Summary
		if s == nil || !s.StoredOnly || !s.Limited || s.Source != "raw" || s.SummaryHours != 0 || len(s.RawHours) != bbStoredOnlyRawHours {
			t.Fatalf("summary = %+v", s)
		}
		want := invT0.Add(time.Hour)
		if quick.CoveredFrom == nil || !quick.CoveredFrom.Equal(want) {
			t.Fatalf("coveredFrom = %v, want %v (the two newest hours)", quick.CoveredFrom, want)
		}
		if !strings.Contains(s.Say, "none could be used") || !strings.Contains(s.Say, "coveredFrom") {
			t.Fatalf("say = %q", s.Say)
		}
		for _, l := range quick.Lines {
			for _, p := range l.Points {
				if p[0] < float64(want.UnixMilli()) {
					t.Fatalf("line %s has a point before coveredFrom", l.Key)
				}
			}
		}
		// A hole in an hour that was not read is not reported as a gap of the recording.
		for _, g := range quick.Gaps {
			if g.From.Before(want) {
				t.Fatalf("gap %v to %v lies in the part that was not read", g.From, g.To)
			}
		}
	})
	t.Run("it goes only with a summary answer", func(t *testing.T) {
		dir, _ := bl1009Folder(t, true)
		b, path := bl1009Env(t, dir)
		for name, body := range map[string]map[string]any{
			"no resolution":           {"start": invT0, "end": end, "storedOnly": true},
			"raw":                     {"start": invT0, "end": end, "storedOnly": true, "resolution": "raw"},
			"auto on a short window":  {"start": end.Add(-time.Hour), "end": end, "storedOnly": true, "resolution": "auto"},
			"auto with the m4 shape":  {"start": invT0, "end": end, "storedOnly": true, "resolution": "auto", "shape": "m4"},
			"auto with the SQL cards": {"start": invT0, "end": end, "storedOnly": true, "resolution": "auto", "sqlChecks": true},
		} {
			res := b.post(path, jb(body))
			if res.Code != http.StatusBadRequest || !strings.Contains(res.Body.String(), "storedOnly goes with a per-minute summary answer") {
				t.Fatalf("%s = %d %s", name, res.Code, res.Body.String())
			}
		}
	})
}
