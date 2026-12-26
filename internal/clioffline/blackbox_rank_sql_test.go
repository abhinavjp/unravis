package clioffline

import (
	"bytes"
	"context"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbrank"
	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/figures"
	"api-audit-explorer/internal/blackbox/synth"
)

// blockingWindow is the half hour around the planted blocking of the synthetic recording. Twenty quiet minutes are recorded before it.
func blockingWindow(rec *synth.Recording, groups ...string) RankOptions {
	opt := rankOpt(rec.Blocking.From.Add(-10*time.Minute), rec.End)
	opt.To, opt.SQLGroups = opt.From.Add(30*time.Minute), groups
	return opt
}

func rankItem(l bbrank.List, key string) *bbrank.Item {
	for i := range l.Items {
		if l.Items[i].Key == key {
			return &l.Items[i]
		}
	}
	return nil
}

// TestBL1012SQLNotAskedAsBefore: without an asked SQL group the answer is the one made before SQL figures could be ranked, saved then.
// Only the text that they are not looked at changed: it says that they were not asked for.
func TestBL1012SQLNotAskedAsBefore(t *testing.T) {
	saved, err := os.ReadFile(filepath.Join("testdata", "rank_sql_not_asked.golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	const was = "the SQL Server service's own figures (sqlDmv and its parts)"
	want := strings.Replace(strings.TrimSpace(string(saved)), `"`+was+`"`, `"`+rankSQLNotAsked+`"`, 1)
	rec, src, m := synthMinute(t, 4*time.Hour, false)
	opt := rankOpt(rec.CPUSpike.From.Add(-10*time.Minute), rec.End)
	for _, groups := range [][]string{nil, {"cpu"}} {
		opt.SQLGroups = groups
		watch := &sqlOpens{Source: src}
		r, _ := RankWindow(context.Background(), watch, m, opt)
		if got := rankJSON(t, r); got != want || want == strings.TrimSpace(string(saved)) {
			t.Errorf("%v: the ranked answer changed\n got %s\nwant %s", groups, got, want)
		}
		if watch.n != 0 {
			t.Errorf("%v: %d files of the SQL service were opened", groups, watch.n)
		}
	}
}

// sqlOpens counts the SQL files that are opened; open, when set, stands in for the opening.
type sqlOpens struct {
	blackbox.Source
	n    int
	open func(name string, rc io.ReadCloser, err error) (io.ReadCloser, error)
}

func (s *sqlOpens) OpenSQLFile(ctx context.Context, name string) (io.ReadCloser, error) {
	s.n++
	rc, err := s.Source.(blackbox.SQLSource).OpenSQLFile(ctx, name)
	if s.open != nil {
		return s.open(name, rc, err)
	}
	return rc, err
}

// TestBL1012SQLBlocking: the planted blocking is ranked at the minute it began, for figures read every 15 seconds and once a minute.
func TestBL1012SQLBlocking(t *testing.T) {
	rec, src, m := synthMinute(t, 2*time.Hour, false)
	plain, _ := RankWindow(context.Background(), src, m, blockingWindow(rec))
	for _, l := range []bbrank.List{plain.ChangedFirst, plain.ChangedMost} {
		for _, it := range l.Items {
			if it.Group == SQLGroup {
				t.Errorf("a SQL figure without asking: %+v", it)
			}
		}
	}
	r, _ := RankWindow(context.Background(), src, m, blockingWindow(rec, "cpu", SQLGroup))
	at := rec.Blocking.From.Format(time.RFC3339)
	for key, peak := range map[string]float64{"sqlDmv.requests.blocked": synth.BlockedTasks, "sqlDmv.waits.LCK_M_X.deltaMs": 360000} {
		it := rankItem(r.ChangedFirst, key)
		if it == nil {
			it = rankItem(r.ChangedMost, key)
		}
		if it == nil || it.At != at || it.Peak != peak || it.Direction != bbrank.DirUp || it.Group != SQLGroup {
			t.Errorf("%s: %+v, want from %s\n%s", key, it, at, rankJSON(t, r))
		}
	}
	if r.ChangedFirst.Items[0].At != at || r.Total <= plain.Total || !slices.Contains(r.LookedAt, SQLGroup) || slices.Contains(r.NotLookedAt, rankSQLNotAsked) {
		t.Errorf("%s", rankJSON(t, r))
	}
	for _, text := range []string{rankSQLNamed, rankSQLEvents, rankSQLOtherParts} {
		if !slices.Contains(r.NotLookedAt, text) {
			t.Errorf("the answer does not say %q: %v", text, r.NotLookedAt)
		}
	}
	// A part of the service's figures is asked for by its own name, and only that part joins.
	r, _ = RankWindow(context.Background(), src, m, blockingWindow(rec, "sqlDmv.pressure"))
	if it := rankItem(r.ChangedMost, "sqlDmv.trans.oldestSec"); it == nil || it.At != at || strings.Contains(rankJSON(t, r), "sqlDmv.requests") {
		t.Errorf("only sqlDmv.pressure: %s", rankJSON(t, r))
	}
}

// TestBL1012SQLListsAtZero: a wait type that a whole list of the moment does not name was at 0 then, so its start is found; the waits list
// holds the busiest only, so there a missing one stays unknown.
func TestBL1012SQLListsAtZero(t *testing.T) {
	q := newSQLRank([]string{SQLGroup})
	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	lock := []bbsql.Waiting{{WaitType: "LCK_M_X", Tasks: 3}}
	for i, s := range []blackbox.SQLSample{{Kind: "waiting"}, {Kind: "waiting"}, {Kind: "waiting", Waiting: lock}, {Kind: "waiting", Truncated: true}, {Kind: "waiting"},
		{Kind: "waits", Waits: []bbsql.Waits{{WaitType: "WRITELOG", DeltaMs: 5}}}, {Kind: "waits", Waits: []bbsql.Waits{{WaitType: "LCK_M_X", DeltaMs: 9}}}} {
		s.T = t0.Add(time.Duration(i) * time.Minute)
		q.add(&s, false)
	}
	minutesOf := func(key string) (out []float64) {
		for _, x := range q.figs[key].minutes {
			out = append(out, x.T.Sub(t0).Minutes(), x.Sum)
		}
		return out
	}
	if got := minutesOf("waitingByType.LCK_M_X.tasks"); !slices.Equal(got, []float64{0, 0, 1, 0, 2, 3, 4, 0}) {
		t.Errorf("waiting now: %v", got)
	}
	if got := minutesOf("waits.LCK_M_X.deltaMs"); !slices.Equal(got, []float64{6, 9}) {
		t.Errorf("wait time: %v", got)
	}
}

// TestBL1012SQLKeepsTheBusiest: over the limit of its kind the busiest wait types over the whole window stay, and the answer says so.
func TestBL1012SQLKeepsTheBusiest(t *testing.T) {
	q := newSQLRank([]string{SQLGroup})
	var rows []bbsql.Waits
	for i := range sqlMaxWaitLines + 5 {
		rows = append(rows, bbsql.Waits{WaitType: "W_" + strings.Repeat("A", i+1), DeltaMs: uint64(i)})
	}
	q.add(&blackbox.SQLSample{Kind: "waits", T: synth.Epoch, Waits: rows}, false)
	q.keepBusiest()
	if n := len(q.figs); n != 2*sqlMaxWaitLines || q.figs["waits.W_AAAAA.deltaMs"] != nil || q.figs["waits.W_AAAAAA.deltaMs"] == nil || !slices.Contains(q.say(rankNotLookedAt), rankSQLFewer) {
		t.Errorf("%d figures kept", n)
	}
}

// TestBL1012SQLKinds: every figure of the SQL service in the synthetic recording, which holds every kind of sample, is either about one
// query, session, database or job, or has a kind of its own in figures.KindOf and, when it can be ranked, a plain name. A new one that has
// none fails here.
func TestBL1012SQLKinds(t *testing.T) {
	rec, src, _ := synthMinute(t, 2*time.Hour, false)
	extras := SQLExtraKinds(SQLGroupNames())
	seen, named := map[string]bool{}, map[string]bool{}
	_, e := ReadSQLWindow(context.Background(), src, SQLWindowOptions{From: rec.Start, To: rec.End, Extras: extras}, func(samples []blackbox.SQLSample) bool {
		for i := range samples {
			for k := range sqlFigures(&samples[i], everyName) {
				seen[k] = true
			}
			for _, f := range blackbox.SQLExtraFigures(&samples[i]) {
				seen[f.Key] = true
			}
		}
		return true
	})
	if e != nil || len(seen) < 150 {
		t.Fatalf("%v, %d figures", e, len(seen))
	}
	ofOne := regexp.MustCompile(`^(fileStats|locksByDb|perfDatabases|agDetail|factsDb|backups|checkdb)\.db\d+\.|^(blockingByHead|headBlocker)\.s\d+|^blockingByHeadQuery\.0x|^jobs\.j|^traceFlags\.tf\d+\.|^queryStore\.`)
	for k := range seen {
		family, rest, _ := strings.Cut(k, ".")
		if _, ranked := sqlRankItems[family]; strings.Contains(rest, ".") && !ranked {
			if named[family] = true; !ofOne.MatchString(k) {
				t.Errorf("%s: say in sqlRankItems that it is ranked, or here that it is about one query, session, database or job", k)
			}
			continue
		}
		kind, said := figures.KindSaid(SQLGroup + "." + k)
		if !said {
			t.Errorf("sqlDmv.%s: say in figures.kinds whether it is a level (Gauge), a Total, a Setting or a Reading", k)
		}
		if name := figures.Short(SQLGroup+"."+k, false); kind == figures.Gauge && strings.Contains(name, "sqlDmv") {
			t.Errorf("sqlDmv.%s has no plain name: %q", k, name)
		}
	}
	if len(named) < 8 {
		t.Errorf("figures about one thing: only %v", named)
	}
}

// TestBL1012SQLNoNames: with every SQL group asked for, no statement text, fingerprint, session, database or job is in the answer.
func TestBL1012SQLNoNames(t *testing.T) {
	rec, src, m := synthMinute(t, 2*time.Hour, false)
	private := regexp.MustCompile(`(?i)` + strings.Join([]string{synth.StatementSentinel, `WHERE k`, `SELECT `, `0x[0-9A-F]{4}`, `sqlDmv\.[A-Za-z]+\.(db\d|s\d|j[0-9a-f]{8}|tf\d)`, "4d5e6f70", "0a1b2c3d"}, "|"))
	for _, from := range []time.Time{rec.Blocking.From, rec.CPUSpike.From} {
		opt := blockingWindow(rec, SQLGroupNames()...)
		opt.From, opt.To = from.Add(-10*time.Minute), from.Add(20*time.Minute)
		r, _ := RankWindow(context.Background(), src, m, opt)
		if hit := private.FindString(rankJSON(t, r)); hit != "" || r.Total == 0 {
			t.Errorf("the ranked answer holds %q: %s", hit, rankJSON(t, r))
		}
		for _, text := range r.NotLookedAt {
			if len(text) > 200 {
				t.Errorf("the MCP tools cut a text at 200 characters: %q", text)
			}
		}
	}
}

// TestBL1012SQLUnreadable: when the files of the SQL service cannot be opened the machine's figures are ranked as without asking, and the
// answer says that the SQL figures could not be read.
func TestBL1012SQLUnreadable(t *testing.T) {
	rec, src, m := synthMinute(t, 2*time.Hour, false)
	opt := blockingWindow(rec)
	opt.From, opt.To = rec.CPUSpike.From.Add(-10*time.Minute), rec.CPUSpike.To
	plain, _ := RankWindow(context.Background(), src, m, opt)
	opt.SQLGroups = []string{SQLGroup}
	for name, s := range map[string]blackbox.Source{
		"locked":      &sqlOpens{Source: src, open: func(string, io.ReadCloser, error) (io.ReadCloser, error) { return nil, fs.ErrPermission }},
		"damaged":     &sqlOpens{Source: src, open: func(string, io.ReadCloser, error) (io.ReadCloser, error) { return nil, io.ErrUnexpectedEOF }},
		"no such way": struct{ blackbox.Source }{src},
	} {
		r, wr := RankWindow(context.Background(), s, m, opt)
		if !slices.Contains(r.NotLookedAt, rankSQLNotRead) || !strings.Contains(r.Note, "could not be read") || wr.Interrupted || wr.BytesCut {
			t.Errorf("%s: not said: %s", name, rankJSON(t, r))
		}
		r.NotLookedAt, r.Note = plain.NotLookedAt, plain.Note
		if got, want := rankJSON(t, r), rankJSON(t, plain); got != want || r.Total == 0 {
			t.Errorf("%s: the machine's figures\n got %s\nwant %s", name, got, want)
		}
	}
	// The service was off: no file at all is said apart from files that cannot be read.
	r, _ := RankWindow(context.Background(), &sqlOpens{Source: src, open: func(name string, _ io.ReadCloser, _ error) (io.ReadCloser, error) {
		return src.(blackbox.SQLSource).OpenSQLFile(context.Background(), "bb-sql-20200101-00.ndjson")
	}}, m, opt)
	if !slices.Contains(r.NotLookedAt, rankSQLNone) || r.Note != plain.Note || r.Total != plain.Total {
		t.Errorf("no files: %s", rankJSON(t, r))
	}
}

// TestBL1012SQLNeverRanksAPart: a cap, a stopped call or a full memory budget in the SQL files gives empty lists, as in any other read.
func TestBL1012SQLNeverRanksAPart(t *testing.T) {
	rec, src, m := synthMinute(t, 2*time.Hour, false)
	opt := blockingWindow(rec)
	var host, all int64
	opt.AddRead = func(n int64) bool { host += n; return true }
	RankWindow(context.Background(), src, m, opt)
	opt.SQLGroups, opt.AddRead = []string{SQLGroup}, func(n int64) bool { all += n; return true }
	if r, _ := RankWindow(context.Background(), src, m, opt); r.Total == 0 || all <= host {
		t.Fatalf("uncapped: %d and %d bytes, %s", host, all, rankJSON(t, r))
	}
	empty := func(what string, r bbrank.Ranked) {
		t.Helper()
		if r.EmptyReason != bbrank.ReasonUnfinished || r.Total != 0 || len(r.LookedAt) != 0 {
			t.Errorf("%s: %s", what, rankJSON(t, r))
		}
	}
	for _, limit := range []int64{host + 1000, all - 1000} { // in the SQL files of the window, and of the time before it
		var n int64
		opt.AddRead = func(k int64) bool { n += k; return n <= limit }
		r, wr := RankWindow(context.Background(), src, m, opt)
		if empty("byte cap", r); !wr.BytesCut {
			t.Errorf("the door is not told of the cap at %d", limit)
		}
	}
	opt.AddRead = nil
	ctx, cancel := context.WithCancel(context.Background())
	r, wr := RankWindow(ctx, &sqlOpens{Source: src, open: func(_ string, rc io.ReadCloser, err error) (io.ReadCloser, error) { cancel(); return rc, err }}, m, opt)
	if empty("stopped", r); !wr.Interrupted {
		t.Error("the door is not told that the call was stopped")
	}
	// An hour of one machine figure and the hour before it fit this budget exactly; with the SQL figures they do not.
	src, m, opt = rankStore(t, func(s *blackbox.Sample, i int, _ bool) { v := float64(i % 2); s.CPU = &v })
	src = &sqlOpens{Source: src, open: func(name string, _ io.ReadCloser, _ error) (io.ReadCloser, error) {
		h, _ := blackbox.SQLHourOfName(name)
		return io.NopCloser(strings.NewReader(`{"v":1,"t":"` + h.Add(30*time.Minute).Format(time.RFC3339) + `","kind":"requests","truncated":false,"rows":[]}` + "\n")), nil
	}}
	defer func(was int64) { rankBudget = was }(rankBudget)
	rankBudget = 120 * rankMinuteBytes
	if r, _ = RankWindow(context.Background(), src, m, opt); r.EmptyReason == bbrank.ReasonUnfinished {
		t.Errorf("without SQL figures: %s", rankJSON(t, r))
	}
	opt.SQLGroups = []string{SQLGroup}
	r, _ = RankWindow(context.Background(), src, m, opt)
	empty("memory budget", r)
}

// TestBL1012SQLAbsentIsNotZero: minutes in which the service took no reading start no change, and a figure that is read too rarely is said
// to have too few minutes instead of passing for quiet.
func TestBL1012SQLAbsentIsNotZero(t *testing.T) {
	rec, src, m := synthMinute(t, 2*time.Hour, false)
	quiet := synth.Window{From: rec.CPUSpike.From.Add(-12 * time.Minute), To: rec.CPUSpike.From.Add(-7 * time.Minute)}
	hole := &sqlOpens{Source: src, open: func(_ string, rc io.ReadCloser, err error) (io.ReadCloser, error) {
		if err != nil {
			return rc, err
		}
		defer rc.Close()
		data, err := io.ReadAll(rc)
		var kept [][]byte
		for _, line := range bytes.SplitAfter(data, []byte("\n")) {
			i := bytes.Index(line, []byte(`"t":"`))
			if i >= 0 {
				if at, perr := time.Parse(time.RFC3339, string(line[i+5:i+25])); perr != nil || quiet.Has(at) {
					continue
				}
			}
			kept = append(kept, line)
		}
		return io.NopCloser(bytes.NewReader(bytes.Join(kept, nil))), err
	}}
	opt := blockingWindow(rec, SQLGroup, "sqlDmv.jobs", "sqlDmv.upkeep")
	opt.From, opt.To = quiet.From.Add(-3*time.Minute), rec.CPUSpike.To
	r, _ := RankWindow(context.Background(), hole, m, opt)
	n := 0
	for _, it := range r.ChangedFirst.Items {
		if it.Group != SQLGroup {
			continue
		}
		n++
		if at, _ := time.Parse(time.RFC3339, it.At); at.Before(rec.CPUSpike.From) {
			t.Errorf("a stretch without readings started a change: %+v", it)
		}
	}
	if n == 0 {
		t.Errorf("no SQL figure moved in the spike: %s", rankJSON(t, r))
	}
	// A longer window has 5 readings of the 5-minute checks before it, and never 3 minutes in a row inside it.
	opt.From, opt.To, opt.SQLGroups = rec.Start.Add(time.Hour), rec.End, []string{"sqlDmv.jobs", "sqlDmv.upkeep"}
	r, _ = RankWindow(context.Background(), src, m, opt)
	why := map[string]string{}
	for _, u := range r.Unranked {
		why[u.Key] = u.Reason
	}
	if why["sqlDmv.jobs.newFailures"] != bbrank.ReasonTooFewMinutes || why["sqlDmv.suspect.damagedPages"] != bbrank.ReasonTooFewMinutes || why["sqlDmv.backups.noFullBackup"] != bbrank.ReasonNoBaseline {
		t.Errorf("figures read every 5 minutes and every hour: %v (%d more)", why, r.UnrankedOmitted)
	}
	if !strings.Contains(strings.Join(r.LookedAt, " "), SQLGroup) {
		t.Errorf("looked at: %v", r.LookedAt)
	}
}
