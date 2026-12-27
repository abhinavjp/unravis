package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbrank"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/synth"
)

// rankedOf asks the series route and gives the ranked part as it was sent, and decoded.
func (e *synthEnv) rankedOf(t *testing.T, from, to time.Time, more string) (string, bbrank.Ranked) {
	t.Helper()
	res := e.post("/api/blackbox/"+e.id+"/series", `{"start":"`+from.Format(time.RFC3339)+`","end":"`+to.Format(time.RFC3339)+`"`+more+`}`)
	if res.Code != http.StatusOK {
		t.Fatalf("series = %d %s", res.Code, res.Body)
	}
	var doc struct {
		Ranked json.RawMessage `json:"ranked"`
	}
	var r bbrank.Ranked
	decodeBody(t, res, &doc)
	if doc.Ranked != nil {
		if err := json.Unmarshal(doc.Ranked, &r); err != nil {
			t.Fatal(err)
		}
	}
	return string(doc.Ranked), r
}

func rankKeys(l bbrank.List) []string {
	out := []string{}
	for _, it := range l.Items {
		out = append(out, it.Key)
	}
	return out
}

// TestBL1012SeriesNoRankWithoutFlag: without rank the answer has no ranked part and is the same bytes as with rank false.
func TestBL1012SeriesNoRankWithoutFlag(t *testing.T) {
	t.Parallel()
	e := newSynthEnv(t, synth.Options{})
	for _, more := range []string{"", `,"resolution":"minute"`} {
		body := `{"start":"` + e.rec.Start.Format(time.RFC3339) + `","end":"` + e.rec.End.Format(time.RFC3339) + `"` + more
		plain, off := e.post("/api/blackbox/"+e.id+"/series", body+`}`), e.post("/api/blackbox/"+e.id+"/series", body+`,"rank":false}`)
		if plain.Body.String() != off.Body.String() || strings.Contains(plain.Body.String(), `"ranked"`) {
			t.Errorf("%q: an answer without rank changed", more)
		}
		// With rank, everything else in the answer stays the same bytes.
		on := e.post("/api/blackbox/"+e.id+"/series", body+`,"rank":true}`).Body.String()
		i := strings.LastIndex(on, `,"ranked":{`)
		if i < 0 || on[:i]+"}" != strings.TrimSpace(plain.Body.String()) {
			t.Errorf("%q: rank changed the rest of the answer", more)
		}
	}
}

// TestBL1012SeriesPointsIndependent: the lists do not depend on the size, the shape or the resolution of the answer (REQ-008).
func TestBL1012SeriesPointsIndependent(t *testing.T) {
	t.Parallel()
	e := newSynthEnv(t, synth.Options{})
	want, r := e.rankedOf(t, e.rec.CPUSpike.From, e.rec.End, `,"rank":true,"points":12`)
	if r.Total == 0 {
		t.Fatalf("nothing was ranked: %s", r.Note)
	}
	for _, more := range []string{`,"points":120`, `,"width":300,"shape":"m4"`, `,"resolution":"minute"`, `,"resolution":"auto"`, `,"resolution":"15"`, `,"viewLines":true`} {
		if got, _ := e.rankedOf(t, e.rec.CPUSpike.From, e.rec.End, `,"rank":true`+more); got != want {
			t.Errorf("%s changed the ranked lists\n got %s\nwant %s", more, got, want)
		}
	}
}

// TestBL1012SeriesPlantedWorkloads: over the synthetic recording, a person who looks at the window of a planted workload finds its figure
// in the list of what changed first, with the minute it began, and nothing that began later stands above it. Figures that began in the
// same minute are in order of size.
func TestBL1012SeriesPlantedWorkloads(t *testing.T) {
	t.Parallel()
	e := newSynthEnv(t, synth.Options{})
	quiet := `,"rank":true,"compareFrom":"` + e.rec.Start.Format(time.RFC3339) + `","compareTo":"` + e.rec.Start.Add(25*time.Minute).Format(time.RFC3339) + `"`
	for name, c := range map[string]struct {
		work synth.Window
		key  string
		peak float64
		more string
		is   string
	}{
		"processor spike": {e.rec.CPUSpike, "cpu", synth.CPUSpike, quiet, bbrank.NormalChosen},
		"web queue":       {e.rec.IISQueue, "http.ShopPool.currentQueueSize", synth.QueueBuilt, `,"rank":true`, bbrank.NormalBefore},
		// The time just before the spike and the stall holds another workload, so the quiet start of the recording is chosen as normal.
		"Redis stall": {e.rec.RedisStall, "redis.clients.blocked", synth.RedisBlockedStall, quiet, bbrank.NormalChosen},
	} {
		t.Run(name, func(t *testing.T) {
			_, r := e.rankedOf(t, c.work.From.Add(-10*time.Minute), c.work.To.Add(5*time.Minute), c.more)
			start := c.work.From.Format(time.RFC3339)
			i := slices.IndexFunc(r.ChangedFirst.Items, func(it bbrank.Item) bool { return it.Key == c.key })
			if i < 0 || !slices.Contains(rankKeys(r.ChangedMost), c.key) {
				t.Fatalf("%s is not in both lists: %v %v", c.key, rankKeys(r.ChangedFirst), rankKeys(r.ChangedMost))
			}
			for _, it := range r.ChangedFirst.Items[:i+1] {
				if it.At != start {
					t.Errorf("%s stands above %s and began at %s, not at %s", it.Key, c.key, it.At, start)
				}
			}
			if it := r.ChangedFirst.Items[i]; it.Peak != c.peak || it.Direction != bbrank.DirUp || it.RecordID != e.id+":line:"+it.Key {
				t.Errorf("got %+v", it)
			}
			if r.Basis.NormalIs != c.is {
				t.Errorf("normal is %q", r.Basis.NormalIs)
			}
		})
	}
}

// TestBL1012SeriesAllGroups: every group of the answer is looked at (decision D-3), and what is not is said.
func TestBL1012SeriesAllGroups(t *testing.T) {
	t.Parallel()
	e := newSynthEnv(t, synth.Options{})
	raw, r := e.rankedOf(t, e.rec.IISQueue.From.Add(-10*time.Minute), e.rec.IISQueue.To.Add(10*time.Minute), `,"rank":true`)
	for _, g := range []string{"host", "http", "iisLog", "sqlHost", "redis"} {
		if !slices.Contains(r.LookedAt, g) {
			t.Errorf("group %s was not looked at: %v", g, r.LookedAt)
		}
	}
	if len(r.NotLookedAt) < 4 {
		t.Errorf("the answer does not say what was left out: %v", r.NotLookedAt)
	}
	for _, private := range []string{synth.StatementSentinel, synth.WatchedPath, "inetpub", `\\System`, "Queue Length" + `"`} {
		if strings.Contains(raw, private) {
			t.Errorf("the ranked part holds %q", private)
		}
	}
}

// TestBL1012SeriesSQLAsked: the SQL groups a call with rank names join the lists, no line of the answer changes for it, and no statement
// text or fingerprint is in the ranked part. Without rank the three always-drawn groups stay refused, as before.
func TestBL1012SeriesSQLAsked(t *testing.T) {
	t.Parallel()
	e := newSynthEnv(t, synth.Options{})
	from, to := e.rec.Blocking.From.Add(-10*time.Minute), e.rec.Blocking.To.Add(10*time.Minute)
	raw, r := e.rankedOf(t, from, to, `,"rank":true,"sqlGroups":["sqlDmv","sqlDmv.qhash","sqlDmv.health","sqlDmv.blocking","sqlDmv.queryStore"]`)
	if it := r.ChangedFirst.Items[0]; it.Group != "sqlDmv" || it.At != e.rec.Blocking.From.Format(time.RFC3339) || it.RecordID != e.id+":line:"+it.Key {
		t.Errorf("changed first: %+v", it)
	}
	for _, private := range []string{synth.StatementSentinel, "WHERE k", synth.HeadQuery, synth.PlanQuery, synth.PlanBefore, ".s55", ".db5"} {
		if strings.Contains(raw, private) {
			t.Errorf("the ranked part holds %q", private)
		}
	}
	body := `{"start":"` + from.Format(time.RFC3339) + `","end":"` + to.Format(time.RFC3339) + `"`
	plain := strings.TrimSpace(e.post("/api/blackbox/"+e.id+"/series", body+`}`).Body.String())
	on := e.post("/api/blackbox/"+e.id+"/series", body+`,"rank":true,"sqlGroups":["sqlDmv"]}`).Body.String()
	if i := strings.LastIndex(on, `,"ranked":{`); i < 0 || on[:i]+"}" != plain {
		t.Error("asking to rank sqlDmv changed the rest of the answer")
	}
	for _, more := range []string{`,"sqlGroups":["sqlDmv"]`, `,"rank":true,"sqlGroups":["sqlDmv","sqlDmv"]`, `,"rank":true,"sqlGroups":["cpu"]`} {
		if res := e.post("/api/blackbox/"+e.id+"/series", body+more+`}`); res.Code != http.StatusBadRequest {
			t.Errorf("%s = %d", more, res.Code)
		}
	}
}

// TestBL1012SeriesGapNoChange: minutes without a reading are counted and never start a change (REQ-007).
func TestBL1012SeriesGapNoChange(t *testing.T) {
	t.Parallel()
	e := newSynthEnv(t, synth.Options{})
	_, r := e.rankedOf(t, e.rec.Gap.From.Add(-5*time.Minute), e.rec.Gap.To.Add(15*time.Minute), `,"rank":true`)
	if r.Basis.MinutesWithoutReadings < 4 {
		t.Errorf("the gap is not counted: %+v", r.Basis)
	}
	for _, it := range r.ChangedFirst.Items {
		if at, _ := time.Parse(time.RFC3339, it.At); e.rec.Gap.Has(at) {
			t.Errorf("a change starts inside the gap: %+v", it)
		}
	}
}

// TestBL1012SeriesComparison: a time the caller chose is the normal level; a time that cannot be used is refused.
func TestBL1012SeriesComparison(t *testing.T) {
	t.Parallel()
	e := newSynthEnv(t, synth.Options{})
	spike := e.rec.CPUSpike
	cmp := func(from, to time.Time) string {
		return `,"rank":true,"compareFrom":"` + from.Format(time.RFC3339) + `","compareTo":"` + to.Format(time.RFC3339) + `"`
	}
	// The hour before holds another workload, so the caller names the quiet first half hour.
	_, r := e.rankedOf(t, spike.From, spike.From.Add(20*time.Minute), cmp(e.rec.Start, e.rec.Start.Add(30*time.Minute)))
	if r.Basis.NormalIs != bbrank.NormalChosen || !strings.Contains(r.Note, "the comparison time you chose") || !slices.Contains(rankKeys(r.ChangedFirst), "cpu") {
		t.Errorf("chosen comparison: %v %s", rankKeys(r.ChangedFirst), r.Note)
	}
	// Nothing was recorded before the start of the recording: the first quarter is normal, and the note says so.
	if _, r = e.rankedOf(t, e.rec.Start, e.rec.Start.Add(time.Hour), `,"rank":true`); r.Basis.NormalIs != bbrank.NormalStart || !strings.Contains(r.Note, "just before this window") && r.Total > 0 {
		t.Errorf("no time before: %+v %s", r.Basis, r.Note)
	}
	for _, more := range []string{cmp(spike.From, spike.To), strings.Replace(cmp(e.rec.Start, e.rec.Start.Add(time.Hour)), `"rank":true,`, "", 1), `,"rank":true,"compareFrom":"` + e.rec.Start.Format(time.RFC3339) + `"`} {
		res := e.post("/api/blackbox/"+e.id+"/series", `{"start":"`+spike.From.Format(time.RFC3339)+`","end":"`+spike.To.Format(time.RFC3339)+`"`+more+`}`)
		if res.Code != http.StatusBadRequest || strings.Contains(res.Body.String(), "ranked") {
			t.Errorf("%s = %d %s", more, res.Code, res.Body)
		}
	}
}

// TestBL1012SeriesWindowSize: a window that is too short or too long gets empty lists with the fixed reason.
func TestBL1012SeriesWindowSize(t *testing.T) {
	t.Parallel()
	e := newSynthEnv(t, synth.Options{})
	for want, d := range map[string]time.Duration{bbrank.ReasonWindowTooShort: 19 * time.Minute, bbrank.ReasonWindowTooLong: 25 * time.Hour} {
		if _, r := e.rankedOf(t, e.rec.End.Add(-d), e.rec.End, `,"rank":true`); r.EmptyReason != want || r.Note == "" {
			t.Errorf("%s: got %q %q", d, r.EmptyReason, r.Note)
		}
	}
}

// TestBL1012SeriesErrorNoRanked: a recording that cannot be read answers the error of the route and no ranked part (REQ-019).
func TestBL1012SeriesErrorNoRanked(t *testing.T) {
	t.Parallel()
	dir, broken := t.TempDir(), false
	if _, err := synth.Write(dir, synth.Options{Duration: time.Hour}); err != nil {
		t.Fatal(err)
	}
	b := newBBEnvWith(t, func(d *BlackboxDeps) {
		d.Open = func(blackbox.Location, string) blackbox.Source {
			if broken {
				return rankBrokenSource{}
			}
			return blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir})
		}
	})
	b.add(share, "")
	id := b.list().Items[0].ID
	broken = true
	for _, more := range []string{"", `,"resolution":"minute"`} {
		res := b.post("/api/blackbox/"+id+"/series", `{"start":"2026-11-03T06:00:00Z","end":"2026-11-03T08:00:00Z","rank":true`+more+`}`)
		if res.Code == http.StatusOK || strings.Contains(res.Body.String(), "ranked") {
			t.Errorf("%q = %d %s", more, res.Code, res.Body)
		}
	}
}

// rankBrokenSource is a recording whose manifest cannot be read.
type rankBrokenSource struct{ blackbox.Source }

func (rankBrokenSource) Manifest(context.Context) (blackbox.ManifestRead, error) {
	return blackbox.ManifestRead{}, errors.New("the share is gone")
}
