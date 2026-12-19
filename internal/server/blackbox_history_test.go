package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbhistory"
)

// These tests run the route over FIXTURE recordings (the simulated world of blackbox_demo.go), not a live recorder.

const bbHistoryPath = "/api/blackbox/history"

type historyEnv struct {
	*bbEnv
	ids []string
	log *bytes.Buffer
}

func newHistoryEnv(t *testing.T, mods ...func(*simRec)) *historyEnv {
	t.Helper()
	if runtime.GOOS != "windows" {
		t.Skip("blackbox.ParseLocation only accepts Windows folder paths")
	}
	log := &bytes.Buffer{}
	b := newBBEnvWith(t, nil, WithLogger(bufLogger(log)))
	he := &historyEnv{bbEnv: b, log: log}
	for i, name := range []string{"web-a", "sql-b"} {
		folder := filepath.Join(t.TempDir(), "rec-"+name)
		var mod func(*simRec)
		if i < len(mods) {
			mod = mods[i]
		}
		b.world.put(folder, bbRec(name, mod))
		if res := b.add(folder, ""); res.Code != http.StatusOK && res.Code != http.StatusCreated {
			t.Fatalf("add = %d %s", res.Code, res.Body)
		}
	}
	for _, it := range b.list().Items {
		he.ids = append(he.ids, it.ID)
	}
	if len(he.ids) != 2 {
		t.Fatalf("ids %v", he.ids)
	}
	return he
}

func (he *historyEnv) read(body map[string]any) (*httptest.ResponseRecorder, bbhistory.Response) {
	he.t.Helper()
	res := he.post(bbHistoryPath, jb(body))
	var out bbhistory.Response
	if res.Code == http.StatusOK {
		decodeBody(he.t, res, &out)
	}
	return res, out
}

func hbody(ids []string, from, to time.Time, extra map[string]any) map[string]any {
	m := map[string]any{"contract": "history.v1", "servers": ids, "range": map[string]any{"from": from, "to": to}}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestBL1211HistoryRouteFixtures(t *testing.T) {
	from, to := invT0, invT0.Add(2*time.Hour) // [09:00, 11:00)
	t.Run("BL-1211 fixture: two servers over a two hour range, boundaries, unique record ids, closed status words", func(t *testing.T) {
		he := newHistoryEnv(t)
		res, out := he.read(hbody(he.ids, from, to, map[string]any{"collectors": []string{"cpu", "sqlDmv.qtext"}, "page": map[string]any{"limit": 5000}}))
		if res.Code != http.StatusOK {
			t.Fatalf("%d %s", res.Code, res.Body)
		}
		if out.Contract != "history.v1" || out.Range.Bounds != "[)" || out.Range.TimeZone != "UTC" || len(out.Servers) != 2 {
			t.Fatalf("answer %+v", out.Range)
		}
		// 15 s samples: 240 an hour a server. 09:00:00 is in, 11:00:00 is not.
		if len(out.Timeline) != 2*480 {
			t.Fatalf("rows %d", len(out.Timeline))
		}
		first, last := out.Timeline[0], out.Timeline[len(out.Timeline)-1]
		if !first.T.Equal(from) || !last.T.Equal(to.Add(-15*time.Second)) {
			t.Errorf("first %v last %v: from is included, to is not", first.T, last.T)
		}
		ids := map[string]bool{}
		for i, r := range out.Timeline {
			if r.Collector != "cpu" {
				t.Fatalf("row of %s asked for cpu only", r.Collector)
			}
			if ids[r.RecordID] || r.RecordID == "" {
				t.Fatalf("record id %q repeated or empty", r.RecordID)
			}
			ids[r.RecordID] = true
			if i > 0 && r.T.Before(out.Timeline[i-1].T) {
				t.Fatal("timeline out of order")
			}
		}
		valid := map[string]bool{}
		for _, s := range bbhistory.Statuses() {
			valid[s] = true
		}
		for _, s := range out.Servers {
			if s.Status != bbhistory.StatusData || !valid[s.Status] {
				t.Errorf("server %+v", s.Status)
			}
			for _, c := range s.Coverage {
				if !valid[c.Status] {
					t.Errorf("status %q", c.Status)
				}
				if c.Collector == "cpu" && (c.Status != bbhistory.StatusData || !c.Complete) {
					t.Errorf("cpu %+v", c)
				}
				if c.Collector == "sqlDmv.qtext" && c.Status != bbhistory.StatusRestricted {
					t.Errorf("a restricted collector says restricted: %+v", c)
				}
			}
		}
		text := res.Body.String()
		for _, secret := range []string{"rec-web-a", "rec-sql-b", bbKeyB, "w3wp"} {
			if strings.Contains(text, secret) {
				t.Errorf("the answer holds %q", secret)
			}
		}
		// the audit line: counts and the range, no id, host or path
		line := he.log.String()
		if !strings.Contains(line, "blackbox history read") || !strings.Contains(line, "servers=2") || strings.Contains(line, he.ids[0]) || strings.Contains(line, "web-a") {
			t.Errorf("audit line: %s", line)
		}
	})
	t.Run("BL-1211 fixture: a missing hour is a failed collection for that server only, and a server that is not listed is isolated", func(t *testing.T) {
		he := newHistoryEnv(t, func(r *simRec) { r.Skip = [][2]time.Time{{invT0.Add(time.Hour), invT0.Add(2 * time.Hour)}} })
		ids := append(append([]string(nil), he.ids...), "bb-000000000000000000000000")
		_, out := he.read(hbody(ids, from, to, map[string]any{"collectors": []string{"cpu"}, "view": []string{"coverage"}}))
		if len(out.Servers) != 3 {
			t.Fatalf("servers %d", len(out.Servers))
		}
		var partial, whole, missing int
		for _, s := range out.Servers {
			switch {
			case s.Status == bbhistory.StatusCollectionFailed && s.Reason == "not-listed":
				missing++
			case len(s.Coverage) == 1 && !s.Coverage[0].Complete:
				partial++
				sp := s.Coverage[0].Spans
				if sp[len(sp)-1].Status != bbhistory.StatusCollectionFailed || !sp[len(sp)-1].From.Equal(invT0.Add(time.Hour)) {
					t.Errorf("spans %+v", sp)
				}
			case len(s.Coverage) == 1 && s.Coverage[0].Complete:
				whole++
			}
		}
		// both recordings share the Skip only when the second mod is given: the first has the gap, the second is whole
		if missing != 1 || partial != 1 || whole != 1 {
			t.Fatalf("partial %d whole %d not-listed %d", partial, whole, missing)
		}
		if len(out.Timeline) != 0 {
			t.Error("a coverage-only view carries no rows")
		}
	})
	t.Run("BL-1211 fixture: paging across a cursor joins to the whole", func(t *testing.T) {
		he := newHistoryEnv(t)
		whole := func() []bbhistory.Row {
			_, o := he.read(hbody(he.ids, from, from.Add(10*time.Minute), map[string]any{"collectors": []string{"cpu"}, "view": []string{"timeline"}, "page": map[string]any{"limit": 5000}}))
			return o.Timeline
		}()
		var joined []bbhistory.Row
		cursor := ""
		for i := 0; i < 50; i++ {
			_, o := he.read(hbody(he.ids, from, from.Add(10*time.Minute), map[string]any{"collectors": []string{"cpu"}, "view": []string{"timeline"}, "page": map[string]any{"limit": 130, "cursor": cursor}}))
			joined = append(joined, o.Timeline...)
			if cursor = o.Page.NextCursor; cursor == "" {
				break
			}
		}
		if len(whole) == 0 || !reflect.DeepEqual(joined, whole) {
			t.Fatalf("paged %d rows, whole %d", len(joined), len(whole))
		}
	})
}

func TestBL1211HistoryRouteAccessAndLimits(t *testing.T) {
	from, to := invT0, invT0.Add(time.Hour)
	he := newHistoryEnv(t)
	good := jb(hbody(he.ids, from, to, map[string]any{"collectors": []string{"cpu"}}))
	t.Run("BL-1211 fixture: no token, a foreign origin and a foreign host are refused, and only POST is allowed", func(t *testing.T) {
		for name, mod := range map[string]func(*http.Request){
			"no token":       func(r *http.Request) { r.Header.Del("X-Audit-Token") },
			"wrong token":    func(r *http.Request) { r.Header.Set("X-Audit-Token", "not-the-token") },
			"foreign origin": func(r *http.Request) { r.Header.Set("Origin", "http://evil.example") },
			"foreign host":   func(r *http.Request) { r.Host = "evil.example" },
		} {
			req := httptest.NewRequest(http.MethodPost, bbHistoryPath, strings.NewReader(good))
			req.Header.Set("X-Audit-Token", testToken)
			req.Header.Set("Content-Type", "application/json")
			req.Host = "127.0.0.1:8765"
			mod(req)
			rec := httptest.NewRecorder()
			he.e.h.ServeHTTP(rec, req)
			if rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "timeline") {
				t.Errorf("%s: answered %d", name, rec.Code)
			}
		}
		for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
			if res := he.e.json(method, bbHistoryPath, good); res.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s = %d", method, res.Code)
			}
		}
		plain := New(&fakeRepository{}, nil, testToken, false)
		req := httptest.NewRequest(http.MethodPost, bbHistoryPath, strings.NewReader(good))
		req.Header.Set("X-Audit-Token", testToken)
		req.Header.Set("Content-Type", "application/json")
		req.Host = "127.0.0.1:8765"
		rec := httptest.NewRecorder()
		plain.ServeHTTP(rec, req)
		if rec.Code == http.StatusOK {
			t.Errorf("a build without Blackbox answered %d", rec.Code)
		}
	})
	t.Run("BL-1211 fixture: a malformed or oversized request is refused before any read", func(t *testing.T) {
		cases := map[string]struct {
			body string
			want int
		}{
			"no servers":        {jb(hbody(nil, from, to, nil)), http.StatusBadRequest},
			"17 servers":        {jb(hbody(make([]string, 17), from, to, nil)), http.StatusBadRequest},
			"not a saved id":    {jb(hbody([]string{"../x"}, from, to, nil)), http.StatusBadRequest},
			"empty range":       {jb(hbody(he.ids, from, from, nil)), http.StatusBadRequest},
			"over a year":       {jb(hbody(he.ids, from.Add(-400*24*time.Hour), from, nil)), http.StatusBadRequest},
			"future":            {jb(hbody(he.ids, he.now().Add(time.Hour), he.now().Add(2*time.Hour), nil)), http.StatusBadRequest},
			"unknown collector": {jb(hbody(he.ids, from, to, map[string]any{"collectors": []string{"nope"}})), http.StatusBadRequest},
			"page too big":      {jb(hbody(he.ids, from, to, map[string]any{"page": map[string]any{"limit": 100000}})), http.StatusBadRequest},
			"foreign cursor":    {jb(hbody(he.ids, from, to, map[string]any{"page": map[string]any{"cursor": "AAAA"}})), http.StatusBadRequest},
			"unknown field":     {`{"contract":"history.v1","servers":["bb-1"],"extra":1}`, http.StatusBadRequest},
			"wrong contract":    {jb(map[string]any{"contract": "history.v9", "servers": he.ids, "range": map[string]any{"from": from, "to": to}}), http.StatusBadRequest},
			"body over 1 MiB":   {`{"contract":"history.v1","pad":"` + strings.Repeat("x", 2<<20) + `"}`, http.StatusRequestEntityTooLarge},
		}
		for name, c := range cases {
			if res := he.post(bbHistoryPath, c.body); res.Code != c.want {
				t.Errorf("%s = %d %s", name, res.Code, res.Body)
			}
		}
		// a wrong media type
		req := httptest.NewRequest(http.MethodPost, bbHistoryPath, strings.NewReader(good))
		req.Header.Set("X-Audit-Token", testToken)
		req.Header.Set("Content-Type", "text/plain")
		req.Host = "127.0.0.1:8765"
		rec := httptest.NewRecorder()
		he.e.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnsupportedMediaType {
			t.Errorf("text/plain = %d", rec.Code)
		}
	})
	t.Run("BL-1211 fixture: the seventh read in a minute is refused", func(t *testing.T) {
		he2 := newHistoryEnv(t)
		body := jb(hbody(he2.ids, from, to, map[string]any{"collectors": []string{"cpu"}, "page": map[string]any{"limit": 5}}))
		for i := 0; i < 6; i++ {
			if res := he2.post(bbHistoryPath, body); res.Code != http.StatusOK {
				t.Fatalf("read %d = %d %s", i+1, res.Code, res.Body)
			}
		}
		res := he2.post(bbHistoryPath, body)
		bbFail(t, res, http.StatusTooManyRequests, "rate")
		// time moves on: the budget comes back
		he2.setNow(he2.now().Add(2 * time.Minute))
		if res := he2.post(bbHistoryPath, body); res.Code != http.StatusOK {
			t.Errorf("after a minute = %d %s", res.Code, res.Body)
		}
	})
}
