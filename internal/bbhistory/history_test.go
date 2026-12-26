package bbhistory

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"api-audit-explorer/internal/bbtextgate"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clioffline"
)

// Every test here reads FIXTURE recordings written by this file, not a live recorder. They prove the engine's rules against hand-made
// folders; nothing here is a live check (docs/blackbox/HISTORY-CONTRACT.md says what is and is not proven).

func fixture(t *testing.T, name string, fn func(t *testing.T)) {
	t.Helper()
	t.Run("BL-1211 fixture: "+name, fn)
}

var (
	dec11    = time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	fixedNow = time.Date(2026, 12, 18, 18, 0, 0, 0, time.UTC)
)

type recFixture struct {
	t   *testing.T
	dir string
	m   blackbox.Manifest
}

func newRec(t *testing.T) *recFixture {
	t.Helper()
	dir := t.TempDir()
	return &recFixture{t: t, dir: dir, m: blackbox.Manifest{
		Format: blackbox.FormatVersion, Name: "fixture", Host: "FIXTURE-01", IntervalSeconds: 60,
		Created: dec11.Add(-24 * time.Hour), State: "recording",
		Runs: []blackbox.RunEntry{{ID: "r1", Start: dec11.Add(-24 * time.Hour)}},
	}}
}

func cpuSample(at time.Time, seq uint64, mod func(*blackbox.Sample)) blackbox.Sample {
	cpu, mem := float64(seq%100), uint64(8<<30)
	s := blackbox.Sample{V: 1, Run: "r1", Seq: seq, T: at, CPU: &cpu, MemAvail: &mem}
	if mod != nil {
		mod(&s)
	}
	return s
}

// hour writes the hourly file of hs with n samples every step from hs+offset. torn cuts the last line.
func (r *recFixture) hour(hs time.Time, offset, step time.Duration, n int, mod func(i int, s *blackbox.Sample)) blackbox.FileEntry {
	r.t.Helper()
	var b strings.Builder
	for i := 0; i < n; i++ {
		at := hs.Add(offset + time.Duration(i)*step)
		s := cpuSample(at, uint64(i+1), func(s *blackbox.Sample) { //nolint:gosec // small test values
			if mod != nil {
				mod(i, s)
			}
		})
		line, err := json.Marshal(s)
		if err != nil {
			r.t.Fatal(err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	name := blackbox.FileNameFor(hs)
	if err := os.WriteFile(filepath.Join(r.dir, name), []byte(b.String()), 0o600); err != nil {
		r.t.Fatal(err)
	}
	fe := blackbox.FileEntry{Name: name, Hour: hs, Bytes: int64(b.Len()), Samples: n, First: hs.Add(offset), Last: hs.Add(offset + time.Duration(n-1)*step)}
	r.m.Files = append(r.m.Files, fe)
	return fe
}

// rawHour writes an hourly file with the given text as is (for a torn file).
func (r *recFixture) rawHour(hs time.Time, text string) {
	r.t.Helper()
	name := blackbox.FileNameFor(hs)
	if err := os.WriteFile(filepath.Join(r.dir, name), []byte(text), 0o600); err != nil {
		r.t.Fatal(err)
	}
	r.m.Files = append(r.m.Files, blackbox.FileEntry{Name: name, Hour: hs, Bytes: int64(len(text))})
}

func (r *recFixture) sqlHour(hs time.Time, lines ...string) {
	r.t.Helper()
	dir := filepath.Join(r.dir, blackbox.SQLDataSubdir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, blackbox.SQLFileNameFor(hs)), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func sqlLine(at time.Time, kind string) string {
	return fmt.Sprintf(`{"v":1,"t":%q,"kind":%q}`, at.UTC().Format(time.RFC3339Nano), kind)
}

// untilDeadline opens no file before the read's deadline has passed, so a test of the wall cap does not depend on how fast the machine reads.
type untilDeadline struct{ blackbox.Source }

func (s untilDeadline) OpenFile(ctx context.Context, _ string) (io.ReadCloser, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (r *recFixture) server() Server {
	r.t.Helper()
	b, err := json.Marshal(r.m)
	if err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.dir, blackbox.ManifestName), b, 0o600); err != nil {
		r.t.Fatal(err)
	}
	src := blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: r.dir})
	mr, err := src.Manifest(context.Background())
	if err != nil {
		r.t.Fatal(err)
	}
	return Server{Host: "FIXTURE-01", ID: "bb-fixture", Source: src, Manifest: mr.Manifest}
}

func req(from, to time.Time, collectors ...string) Request {
	return Request{Contract: Contract, Range: Range{From: from, To: to}, Collectors: collectors}
}

func opts() Options { return Options{Now: func() time.Time { return fixedNow }} }

func run(t *testing.T, srv Server, r Request, o Options) *Response {
	t.Helper()
	resp, err := Run(context.Background(), srv, r, o)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return resp
}

func cov(t *testing.T, resp *Response, c string) Coverage {
	t.Helper()
	for _, cv := range resp.Servers[0].Coverage {
		if cv.Collector == c {
			return cv
		}
	}
	t.Fatalf("no coverage for %s", c)
	return Coverage{}
}

func at(h, m, s int) time.Time { return time.Date(2026, 12, 11, h, m, s, 0, time.UTC) }

// twoHours is the owner's example: 11 Dec 2026 15:00 to 17:00 UTC, one sample a minute, CPU and memory always, procs in the 16:00 hour only.
func twoHours(t *testing.T) *recFixture {
	r := newRec(t)
	r.hour(at(15, 0, 0), 0, time.Minute, 60, nil)
	r.hour(at(16, 0, 0), 0, time.Minute, 60, func(i int, s *blackbox.Sample) {
		s.Procs = []blackbox.ProcRow{{PID: 4, Name: "w3wp.exe"}}
		s.Events = &blackbox.EventsGroup{}
	})
	return r
}

func TestBL1211ContractWords(t *testing.T) {
	fixture(t, "the closed vocabulary is the seven words and nothing else", func(t *testing.T) {
		want := []string{"data", "no_events", "never_recorded", "collector_off", "collection_failed", "expired", "restricted"}
		if !reflect.DeepEqual(Statuses(), want) {
			t.Fatalf("statuses %v", Statuses())
		}
	})
	fixture(t, "every collector name is one the existing reader accepts", func(t *testing.T) {
		for _, c := range mainCollectors {
			if !clioffline.ValidGroup(c) {
				t.Errorf("%s is not a group the reader knows", c)
			}
		}
		all := AllCollectors()
		for _, c := range all {
			if !validCollector(c) {
				t.Errorf("%s listed but not valid", c)
			}
		}
		if !strings.Contains(strings.Join(all, ","), qtextCollector) {
			t.Error("the statement text collector must be listed so the answer can say restricted")
		}
	})
	fixture(t, "statement text hook is closed", func(t *testing.T) {
		if textServed(Options{}) || textServed(Options{TextDoors: bbtextgate.Doors, TextAudit: func(context.Context, TextAudit) error { return nil }}) {
			t.Fatal("statement text is served by no door as shipped (BL-1211 H10)")
		}
	})
	fixture(t, "request parsing is strict", func(t *testing.T) {
		if _, err := ParseRequest([]byte(`{"contract":"history.v1","range":{"from":"2026-12-11T15:00:00Z","to":"2026-12-11T17:00:00Z"},"surprise":1}`)); err == nil {
			t.Error("an unknown field must be refused")
		}
		if _, err := ParseRequest([]byte(`{"contract":"history.v2"}`)); err == nil {
			t.Error("a wrong contract word must be refused")
		}
		r, err := ParseRequest([]byte(`{"contract":"history.v1","range":{"from":"2026-12-11T16:00:00+01:00","to":"2026-12-11T18:00:00+01:00"}}`))
		if err != nil || !r.Range.From.Equal(at(15, 0, 0)) {
			t.Errorf("an offset must name the same instant: %v %v", r.Range.From, err)
		}
	})
	fixture(t, "bad ranges are refused", func(t *testing.T) {
		rec := twoHours(t)
		srv := rec.server()
		for name, r := range map[string]Request{
			"empty":       req(at(16, 0, 0), at(16, 0, 0)),
			"reversed":    req(at(17, 0, 0), at(15, 0, 0)),
			"future":      req(fixedNow.Add(time.Hour), fixedNow.Add(2*time.Hour)),
			"too long":    req(at(0, 0, 0).Add(-400*24*time.Hour), at(0, 0, 0)),
			"unknown":     req(at(15, 0, 0), at(17, 0, 0), "nonsense"),
			"star+others": req(at(15, 0, 0), at(17, 0, 0), "*", "cpu"),
		} {
			if _, err := Run(context.Background(), srv, r, opts()); err == nil || err.Code != CodeBadRequest {
				t.Errorf("%s: want bad_request, got %v", name, err)
			}
		}
	})
}

func TestBL1211Example11Dec(t *testing.T) {
	fixture(t, "11 Dec 2026 15:00 to 17:00 UTC, every collector", func(t *testing.T) {
		rec := twoHours(t)
		rec.sqlHour(at(15, 0, 0), sqlLine(at(15, 0, 30), "tempdb"))
		rec.sqlHour(at(16, 0, 0), sqlLine(at(16, 0, 30), "tempdb"), sqlLine(at(16, 1, 0), "qtext"))
		resp := run(t, rec.server(), req(at(15, 0, 0), at(17, 0, 0)), opts())
		if resp.Contract != "history.v1" || resp.Range.Bounds != "[)" || resp.Range.TimeZone != "UTC" || resp.Range.ClippedTo {
			t.Fatalf("range %+v", resp.Range)
		}
		srv := resp.Servers[0]
		if len(srv.Coverage) != len(AllCollectors()) {
			t.Fatalf("every collector must be answered even when empty: %d of %d", len(srv.Coverage), len(AllCollectors()))
		}
		valid := map[string]bool{}
		for _, s := range Statuses() {
			valid[s] = true
		}
		for _, c := range srv.Coverage {
			for _, s := range c.Spans {
				if !valid[s.Status] {
					t.Errorf("%s: status %q is not in the closed vocabulary", c.Collector, s.Status)
				}
				if s.Status != StatusData && s.Reason == "" {
					t.Errorf("%s: a missing span carries a reason: %+v", c.Collector, s)
				}
			}
		}
		if c := cov(t, resp, "cpu"); c.Status != StatusData || !c.Complete || len(c.Spans) != 1 || !c.Spans[0].From.Equal(at(15, 0, 0)) || !c.Spans[0].To.Equal(at(17, 0, 0)) {
			t.Errorf("cpu %+v", c)
		}
		// procs only in the 16:00 hour: the 15:00 hour is a collector that was not in the samples, never zero.
		p := cov(t, resp, "procs")
		if p.Status != StatusData || p.Complete || len(p.Spans) != 2 || p.Spans[0].Status != StatusCollectorOff || p.Spans[1].Status != StatusData {
			t.Errorf("procs %+v", p)
		}
		if e := cov(t, resp, "events"); e.Spans[len(e.Spans)-1].Status != StatusNoEvents {
			t.Errorf("an event collector that recorded nothing is no_events: %+v", e)
		}
		if q := cov(t, resp, "sqlDmv.qtext"); q.Status != StatusRestricted || q.Spans[0].Evidence != EvidencePolicy {
			t.Errorf("qtext %+v", q)
		}
		if s := cov(t, resp, "sqlDmv.tempdb"); s.Status != StatusData || !s.Complete {
			t.Errorf("tempdb %+v", s)
		}
		if srv.Read.SQL.NotServed != 1 {
			t.Errorf("the qtext line must be skipped and counted, got %d", srv.Read.SQL.NotServed)
		}
		for _, row := range resp.Timeline {
			if row.Collector == qtextCollector || strings.Contains(strings.ToLower(row.Collector), "text") {
				t.Fatalf("statement text collector in the timeline: %+v", row)
			}
			if !row.T.Equal(row.T.UTC()) || row.T.Location() != time.UTC {
				t.Errorf("a row time must be UTC: %v", row.T)
			}
		}
		for i := 1; i < len(resp.Timeline); i++ {
			a, b := resp.Timeline[i-1], resp.Timeline[i]
			if b.T.Before(a.T) || (b.T.Equal(a.T) && b.Collector < a.Collector) {
				t.Fatalf("timeline out of order at %d: %v %s then %v %s", i, a.T, a.Collector, b.T, b.Collector)
			}
		}
		if !srv.Read.Complete || srv.Read.Stopped != "" {
			t.Errorf("read %+v", srv.Read)
		}
	})
}

func TestBL1211Boundaries(t *testing.T) {
	fixture(t, "an event exactly at from is in, exactly at to is out", func(t *testing.T) {
		rec := newRec(t)
		// samples at 14:59:59, 15:00:00, 16:59:59, 17:00:00
		w := func(h int, secs ...int) {
			var b strings.Builder
			for i, s := range secs {
				line, _ := json.Marshal(cpuSample(at(h, 0, 0).Add(time.Duration(s)*time.Second), uint64(i+1), nil))
				b.Write(line)
				b.WriteByte('\n')
			}
			rec.rawHour(at(h, 0, 0), b.String())
		}
		w(14, 3599)    // 14:59:59
		w(15, 0, 1800) // 15:00:00
		w(16, 3599)    // 16:59:59
		w(17, 0)       // 17:00:00
		resp := run(t, rec.server(), req(at(15, 0, 0), at(17, 0, 0), "cpu"), opts())
		var got []string
		for _, r := range resp.Timeline {
			got = append(got, r.T.Format("15:04:05"))
		}
		want := []string{"15:00:00", "15:30:00", "16:59:59"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("rows %v, want %v (from is included, to is not)", got, want)
		}
		if resp.Range.Bounds != "[)" {
			t.Fatal("the answer must state the bound")
		}
		// the 17:00 hour file is not asked for at all, and the 14:00 file is not read
		if resp.Servers[0].Read.Files != 2 {
			t.Errorf("files read %d, want only the 15:00 and 16:00 hours", resp.Servers[0].Read.Files)
		}
	})
}

func TestBL1211MissingExpiredNeverRecorded(t *testing.T) {
	fixture(t, "a missing hour is a named gap, never healthy and never zero", func(t *testing.T) {
		rec := newRec(t)
		rec.hour(at(15, 0, 0), 0, time.Minute, 60, nil)
		rec.hour(at(17, 0, 0), 0, time.Minute, 60, nil)
		resp := run(t, rec.server(), req(at(15, 0, 0), at(18, 0, 0), "cpu"), opts())
		c := cov(t, resp, "cpu")
		if c.Complete || len(c.Spans) != 3 || c.Spans[1].Status != StatusCollectionFailed || c.Spans[1].Reason != "no-file-for-hour" ||
			!c.Spans[1].From.Equal(at(16, 0, 0)) || !c.Spans[1].To.Equal(at(17, 0, 0)) {
			t.Fatalf("cpu %+v", c)
		}
		for _, r := range resp.Timeline {
			if r.T.After(at(16, 0, 0).Add(-time.Second)) && r.T.Before(at(17, 0, 0)) {
				t.Fatalf("a row exists for the missing hour: %+v", r)
			}
		}
	})
	fixture(t, "a recorder gap in the manifest names the cause", func(t *testing.T) {
		rec := newRec(t)
		rec.hour(at(15, 0, 0), 0, time.Minute, 60, nil)
		rec.hour(at(17, 0, 0), 0, time.Minute, 60, nil)
		rec.m.Gaps = []blackbox.Gap{{From: at(16, 0, 0), To: at(17, 0, 0), Seconds: 3600, Cause: blackbox.CauseCrash}}
		c := cov(t, run(t, rec.server(), req(at(15, 0, 0), at(18, 0, 0), "cpu"), opts()), "cpu")
		if c.Spans[1].Status != StatusCollectionFailed || c.Spans[1].Reason != "recorder-gap-crash" || c.Spans[1].Evidence != EvidenceManifest {
			t.Fatalf("%+v", c.Spans)
		}
	})
	fixture(t, "an hour that housekeeping removed is expired with the removal as evidence", func(t *testing.T) {
		rec := newRec(t)
		rec.hour(at(17, 0, 0), 0, time.Minute, 60, nil)
		rec.m.Events = []blackbox.Event{{T: at(17, 30, 0), Kind: blackbox.EventHousekeeping,
			Detail: "removed 2 file(s), oldest first: " + blackbox.FileNameFor(at(15, 0, 0)) + " to " + blackbox.FileNameFor(at(16, 0, 0))}}
		resp := run(t, rec.server(), req(at(15, 0, 0), at(18, 0, 0), "cpu"), opts())
		c := cov(t, resp, "cpu")
		if len(c.Spans) != 2 || c.Spans[0].Status != StatusExpired || c.Spans[0].Evidence != EvidenceHousekeeping || !c.Spans[0].To.Equal(at(17, 0, 0)) || c.Complete {
			t.Fatalf("%+v", c)
		}
		if ret := resp.Servers[0].RetainedFrom; ret == nil || !ret.Equal(at(17, 0, 0)) {
			t.Errorf("retainedFrom %v", ret)
		}
	})
	fixture(t, "an old hour with no removal record is expired by inference and says so", func(t *testing.T) {
		rec := newRec(t)
		rec.hour(at(17, 0, 0), 0, time.Minute, 60, nil)
		c := cov(t, run(t, rec.server(), req(at(15, 0, 0), at(18, 0, 0), "cpu"), opts()), "cpu")
		if c.Spans[0].Status != StatusExpired || c.Spans[0].Evidence != EvidenceInferred {
			t.Fatalf("%+v", c.Spans)
		}
	})
	fixture(t, "an hour before the recording began is never_recorded, not expired", func(t *testing.T) {
		rec := newRec(t)
		rec.m.Created = at(16, 0, 0)
		rec.m.Runs = []blackbox.RunEntry{{ID: "r1", Start: at(16, 0, 0)}}
		rec.hour(at(16, 0, 0), 0, time.Minute, 60, nil)
		c := cov(t, run(t, rec.server(), req(at(15, 0, 0), at(17, 0, 0), "cpu"), opts()), "cpu")
		if c.Spans[0].Status != StatusNeverRecorded || c.Spans[1].Status != StatusData {
			t.Fatalf("%+v", c.Spans)
		}
	})
	fixture(t, "a collector the samples never held is collector_off, and a Missing word is a failed collection", func(t *testing.T) {
		rec := newRec(t)
		rec.hour(at(15, 0, 0), 0, time.Minute, 60, nil)
		rec.hour(at(16, 0, 0), 0, time.Minute, 60, func(i int, s *blackbox.Sample) {
			if i%2 == 0 {
				s.CPU = nil
				s.Missing = []string{"cpu"}
			}
		})
		resp := run(t, rec.server(), req(at(15, 0, 0), at(17, 0, 0), "cpu", "redis"), opts())
		if r := cov(t, resp, "redis"); r.Status != StatusCollectorOff || r.Spans[0].Evidence != EvidenceSample {
			t.Errorf("redis %+v", r)
		}
		// cpu is present in half of the 16:00 samples, so the hour is data; the other half are rows that do not exist, never 0.
		for _, row := range resp.Timeline {
			if row.Collector == "cpu" && row.T.After(at(16, 0, 0).Add(-time.Second)) {
				if _, ok := row.Values["cpu"]; !ok {
					t.Errorf("row without a cpu figure %+v", row)
				}
			}
		}
		off := newRec(t)
		off.hour(at(15, 0, 0), 0, time.Minute, 4, func(i int, s *blackbox.Sample) {
			s.CPU = nil
			s.Missing = []string{"cpu"}
		})
		c := cov(t, run(t, off.server(), req(at(15, 0, 0), at(16, 0, 0), "cpu"), opts()), "cpu")
		if c.Status != StatusCollectionFailed || c.Spans[0].Evidence != EvidenceSampleMiss {
			t.Errorf("cpu %+v", c)
		}
	})
	fixture(t, "the caller can name a collector off today, which never hides a reading", func(t *testing.T) {
		rec := twoHours(t)
		o := opts()
		o.Off = map[string]string{"procs": "not-ticked", "cpu": "not-ticked"}
		resp := run(t, rec.server(), req(at(15, 0, 0), at(17, 0, 0), "cpu", "procs"), o)
		if c := cov(t, resp, "cpu"); c.Status != StatusData || !c.Complete {
			t.Errorf("a collector with readings stays data: %+v", c)
		}
		if p := cov(t, resp, "procs"); p.Spans[0].Status != StatusCollectorOff || p.Spans[0].Reason != "not-ticked" || p.Spans[0].Evidence != EvidenceConfig {
			t.Errorf("procs %+v", p.Spans)
		}
	})
}

func TestBL1211TornAndCorrupt(t *testing.T) {
	fixture(t, "a torn file keeps what was read and says the read is incomplete", func(t *testing.T) {
		rec := newRec(t)
		var b strings.Builder
		for i := 0; i < 3; i++ {
			line, _ := json.Marshal(cpuSample(at(15, i, 0), uint64(i+1), nil))
			b.Write(line)
			b.WriteByte('\n')
		}
		b.WriteString(`{"v":1,"run":"r1","seq":4,"t":"2026-12-11T15:03:00Z","cpu":4`) // cut mid line
		rec.rawHour(at(15, 0, 0), b.String())
		resp := run(t, rec.server(), req(at(15, 0, 0), at(16, 0, 0), "cpu"), opts())
		rd := resp.Servers[0].Read
		if len(rd.Torn) != 1 || rd.Complete {
			t.Fatalf("read %+v", rd)
		}
		if len(resp.Timeline) != 3 {
			t.Fatalf("rows %d, want the 3 whole lines", len(resp.Timeline))
		}
	})
	fixture(t, "a file the manifest lists but the store lost is a failed collection", func(t *testing.T) {
		rec := newRec(t)
		rec.hour(at(15, 0, 0), 0, time.Minute, 5, nil)
		if err := os.Remove(filepath.Join(rec.dir, blackbox.FileNameFor(at(15, 0, 0)))); err != nil {
			t.Fatal(err)
		}
		resp := run(t, rec.server(), req(at(15, 0, 0), at(16, 0, 0), "cpu"), opts())
		c := cov(t, resp, "cpu")
		if c.Spans[0].Status != StatusCollectionFailed || c.Spans[0].Reason != "file-missing-from-store" || resp.Servers[0].Read.Complete {
			t.Fatalf("%+v %+v", c, resp.Servers[0].Read)
		}
	})
}

func TestBL1211SQLAndRestricted(t *testing.T) {
	fixture(t, "SQL off: no SQL file in a recorded hour is collector_off, never data", func(t *testing.T) {
		rec := twoHours(t)
		resp := run(t, rec.server(), req(at(15, 0, 0), at(17, 0, 0), "cpu", "sqlDmv.requests", "sqlDmv.health"), opts())
		for _, c := range []string{"sqlDmv.requests", "sqlDmv.health"} {
			cv := cov(t, resp, c)
			if cv.Status != StatusCollectorOff || cv.Complete || cv.Spans[0].Reason != "no-sql-file-for-hour" {
				t.Errorf("%s %+v", c, cv)
			}
		}
	})
	fixture(t, "an event kind with a SQL file and no event is no_events, a plain kind is collector_off", func(t *testing.T) {
		rec := twoHours(t)
		rec.sqlHour(at(15, 0, 0), sqlLine(at(15, 0, 30), "tempdb"))
		rec.sqlHour(at(16, 0, 0), sqlLine(at(16, 0, 30), "tempdb"))
		resp := run(t, rec.server(), req(at(15, 0, 0), at(17, 0, 0), "sqlDmv.deadlocks", "sqlDmv.requests", "sqlDmv.tempdb"), opts())
		if c := cov(t, resp, "sqlDmv.deadlocks"); c.Status != StatusNoEvents {
			t.Errorf("deadlocks %+v", c)
		}
		if c := cov(t, resp, "sqlDmv.requests"); c.Status != StatusCollectorOff || c.Spans[0].Reason != "kind-not-recorded-in-hour" {
			t.Errorf("requests %+v", c)
		}
		if c := cov(t, resp, "sqlDmv.tempdb"); c.Status != StatusData {
			t.Errorf("tempdb %+v", c)
		}
	})
	fixture(t, "a source with no SQL folder access is reported, not hidden", func(t *testing.T) {
		rec := twoHours(t)
		srv := rec.server()
		srv.Source = noSQLSource{srv.Source}
		resp := run(t, srv, req(at(15, 0, 0), at(17, 0, 0), "sqlDmv.tempdb"), opts())
		if c := cov(t, resp, "sqlDmv.tempdb"); c.Spans[0].Reason != "source-has-no-sql" || !resp.Servers[0].Read.SQL.Unsupported {
			t.Errorf("%+v", c)
		}
	})
	fixture(t, "a restricted collector is neither read nor listed, and says restricted", func(t *testing.T) {
		rec := twoHours(t)
		o := opts()
		o.Restricted = map[string]string{"procs": "owner-policy"}
		resp := run(t, rec.server(), req(at(15, 0, 0), at(17, 0, 0)), o)
		c := cov(t, resp, "procs")
		if c.Status != StatusRestricted || c.Complete || c.Spans[0].Reason != "owner-policy" || c.Spans[0].Evidence != EvidencePolicy {
			t.Fatalf("%+v", c)
		}
		for _, r := range resp.Timeline {
			if r.Collector == "procs" {
				t.Fatalf("a restricted collector appeared on the timeline: %+v", r)
			}
		}
	})
	fixture(t, "statement text is not served even when the SQL file holds a qtext line", func(t *testing.T) {
		rec := twoHours(t)
		rec.sqlHour(at(16, 0, 0), `{"v":1,"t":"2026-12-11T16:00:10Z","kind":"qtext","rows":[{"hash":"0xAB","text":"SELECT secret FROM t"}]}`)
		resp := run(t, rec.server(), req(at(16, 0, 0), at(17, 0, 0)), opts())
		b, _ := json.Marshal(resp)
		if strings.Contains(string(b), "SELECT secret") || strings.Contains(string(b), "0xAB") {
			t.Fatal("statement text reached the answer")
		}
		if resp.Servers[0].Read.SQL.NotServed != 1 {
			t.Errorf("the line is counted as not served: %+v", resp.Servers[0].Read.SQL)
		}
	})
}

type noSQLSource struct{ blackbox.Source }

func TestBL1211Paging(t *testing.T) {
	build := func(t *testing.T) *recFixture {
		rec := newRec(t)
		for h := 15; h < 18; h++ {
			rec.hour(at(h, 0, 0), 0, time.Minute, 10, func(i int, s *blackbox.Sample) {
				s.Procs = []blackbox.ProcRow{{PID: 1, Name: "a.exe"}}
			})
		}
		return rec
	}
	fixture(t, "pages joined equal the one big read, with no row twice and none lost", func(t *testing.T) {
		srv := build(t).server()
		big := run(t, srv, req(at(15, 0, 0), at(18, 0, 0), "cpu", "procs", "memory"), opts())
		if big.Page.NextCursor != "" || len(big.Timeline) != 3*10*3 {
			t.Fatalf("big page %d rows, cursor %q", len(big.Timeline), big.Page.NextCursor)
		}
		var joined []Row
		r := req(at(15, 0, 0), at(18, 0, 0), "cpu", "procs", "memory")
		r.Page.Limit = 7
		pages := 0
		for {
			resp := run(t, srv, r, opts())
			pages++
			if pages == 1 {
				if len(resp.Servers[0].Coverage) != 3 {
					t.Fatal("the first page carries coverage")
				}
			} else if len(resp.Servers[0].Coverage) != 0 {
				t.Fatal("a later page is the timeline alone")
			}
			if len(resp.Timeline) > 7 {
				t.Fatalf("page of %d rows over the limit", len(resp.Timeline))
			}
			joined = append(joined, resp.Timeline...)
			if resp.Page.NextCursor == "" {
				break
			}
			r.Page.Cursor = resp.Page.NextCursor
			if pages > 30 {
				t.Fatal("paging does not end")
			}
		}
		if !reflect.DeepEqual(joined, big.Timeline) {
			t.Fatalf("paged rows differ from the whole read: %d vs %d rows", len(joined), len(big.Timeline))
		}
		if pages != 13 { // 90 rows / 7
			t.Errorf("pages %d", pages)
		}
	})
	fixture(t, "a cursor across an hour boundary and a timeline-only page stop early", func(t *testing.T) {
		srv := build(t).server()
		r := req(at(15, 0, 0), at(18, 0, 0), "cpu")
		r.View = []string{"timeline"}
		r.Page.Limit = 10
		first := run(t, srv, r, opts())
		if len(first.Timeline) != 10 || first.Page.NextCursor == "" || first.Servers[0].Read.Stopped != "page-full" {
			t.Fatalf("first %d rows, stopped %q", len(first.Timeline), first.Servers[0].Read.Stopped)
		}
		if first.Servers[0].Read.Files > 2 { // the page ends at the first row past it, which is in the next hour
			t.Errorf("a timeline page reads only what it needs (3 hours exist): %d files", first.Servers[0].Read.Files)
		}
		r.Page.Cursor = first.Page.NextCursor
		second := run(t, srv, r, opts())
		if len(second.Timeline) != 10 || !second.Timeline[0].T.Equal(at(16, 0, 0)) {
			t.Fatalf("second page starts at %v with %d rows", second.Timeline[0].T, len(second.Timeline))
		}
	})
	fixture(t, "a cursor from another query or a made-up cursor is refused", func(t *testing.T) {
		srv := build(t).server()
		r := req(at(15, 0, 0), at(18, 0, 0), "cpu")
		r.Page.Limit = 5
		first := run(t, srv, r, opts())
		other := req(at(15, 0, 0), at(17, 0, 0), "cpu")
		other.Page.Cursor = first.Page.NextCursor
		if _, err := Run(context.Background(), srv, other, opts()); err == nil || err.Code != CodeBadRequest {
			t.Errorf("a cursor of another range must be refused: %v", err)
		}
		other.Page.Cursor = "not-a-cursor"
		if _, err := Run(context.Background(), srv, other, opts()); err == nil {
			t.Error("garbage cursor must be refused")
		}
	})
	fixture(t, "the page byte budget ends a page early and still makes progress", func(t *testing.T) {
		srv := build(t).server()
		o := opts()
		o.MaxPageBytes = 300
		r := req(at(15, 0, 0), at(18, 0, 0), "cpu")
		resp := run(t, srv, r, o)
		if len(resp.Timeline) == 0 || len(resp.Timeline) >= 30 || resp.Page.NextCursor == "" || resp.Page.Bytes > 300+200 {
			t.Fatalf("rows %d bytes %d cursor %q", len(resp.Timeline), resp.Page.Bytes, resp.Page.NextCursor)
		}
	})
}

func TestBL1211Budgets(t *testing.T) {
	fixture(t, "a spent byte budget stops the read; the unread hours are not claimed, coverageTo says where to ask again, and asking again covers them", func(t *testing.T) {
		rec := newRec(t)
		for h := 15; h < 19; h++ {
			rec.hour(at(h, 0, 0), 0, time.Second, 600, nil)
		}
		o := opts()
		o.MaxReadBytes = 70 << 10 // about one and a half of the files
		resp := run(t, rec.server(), req(at(15, 0, 0), at(19, 0, 0), "cpu"), o)
		s := resp.Servers[0]
		rd := s.Read
		if rd.Stopped != "byte-budget" || rd.Complete || rd.BytesRead <= 0 || s.Complete || s.Status != StatusData {
			t.Fatalf("server %+v", s)
		}
		if s.CoverageTo == nil || !s.CoverageTo.Equal(at(16, 0, 0)) {
			t.Fatalf("coverageTo %v, want the start of the hour the budget cut (16:00)", s.CoverageTo)
		}
		c := cov(t, resp, "cpu")
		last := c.Spans[len(c.Spans)-1]
		if c.Complete || !last.To.Equal(*s.CoverageTo) {
			t.Fatalf("coverage must stop at coverageTo and say incomplete: %+v", c)
		}
		for _, sp := range c.Spans {
			if sp.Status == StatusCollectionFailed || strings.HasPrefix(sp.Reason, "read-stopped-") {
				t.Fatalf("an hour the read never reached must not be claimed as a recording failure: %+v", sp)
			}
		}
		// Asking again from coverageTo, twice, covers the rest: every hour of the range ends up with a word from a full read.
		from := *s.CoverageTo
		for i := 0; i < 4 && from.Before(at(19, 0, 0)); i++ {
			r2 := run(t, rec.server(), req(from, at(19, 0, 0), "cpu"), o)
			s2 := r2.Servers[0]
			c2 := cov(t, r2, "cpu")
			if len(c2.Spans) == 0 || !c2.Spans[0].From.Equal(from) || c2.Spans[0].Status != StatusData {
				t.Fatalf("continuation from %v: %+v", from, c2)
			}
			if s2.CoverageTo == nil {
				if !c2.Complete || !c2.Spans[len(c2.Spans)-1].To.Equal(at(19, 0, 0)) {
					t.Fatalf("last continuation must reach the end: %+v", c2)
				}
				from = at(19, 0, 0)
				break
			}
			if !s2.CoverageTo.After(from) {
				t.Fatalf("a continuation must make progress: %v after %v", s2.CoverageTo, from)
			}
			from = *s2.CoverageTo
		}
		if !from.Equal(at(19, 0, 0)) {
			t.Fatalf("continuations did not reach the end, stopped at %v", from)
		}
	})
	fixture(t, "the wall cap ends the read and says time-cap; with no hour read there is no coverage and the server is not called healthy", func(t *testing.T) {
		rec := twoHours(t)
		o := opts()
		o.WallCap = time.Millisecond
		srv := rec.server()
		srv.Source = untilDeadline{srv.Source} // a coarse clock (Windows) can read a whole small hour before a tiny cap passes
		resp := run(t, srv, req(at(15, 0, 0), at(17, 0, 0), "cpu"), o)
		s := resp.Servers[0]
		if s.Read.Stopped != "time-cap" {
			t.Fatalf("stopped %q", s.Read.Stopped)
		}
		if s.Complete || s.Status != StatusCollectionFailed || s.Reason != "read-stopped-time-cap" || len(s.Coverage) != 0 ||
			s.CoverageTo == nil || !s.CoverageTo.Equal(at(15, 0, 0)) {
			t.Fatalf("an unread range must not look healthy: %+v", s)
		}
	})
	fixture(t, "a range reaching into the future is clipped to now and says so", func(t *testing.T) {
		rec := newRec(t)
		rec.hour(fixedNow.Truncate(time.Hour), 0, time.Minute, 5, nil)
		resp := run(t, rec.server(), req(fixedNow.Add(-time.Hour), fixedNow.Add(5*time.Hour), "cpu"), opts())
		if !resp.Range.ClippedTo || !resp.Range.To.Equal(fixedNow) {
			t.Fatalf("range %+v", resp.Range)
		}
	})
}

func TestBL1211SevenDaysStaysInsideMemoryBound(t *testing.T) {
	fixture(t, "a 7 day range is read an hour at a time inside a stated memory bound", func(t *testing.T) {
		const (
			days       = 7
			perHour    = 60
			heapBound  = 48 << 20 // the stated bound: one hour of samples, the page, the coverage table
			peakSample = perHour  // the most samples the engine may hold at once: one hourly file
		)
		rec := newRec(t)
		start := at(0, 0, 0)
		for h := 0; h < days*24; h++ {
			rec.hour(start.Add(time.Duration(h)*time.Hour), 0, time.Minute, perHour, func(i int, s *blackbox.Sample) {
				s.Procs = []blackbox.ProcRow{{PID: 1, Name: "w3wp.exe"}, {PID: 2, Name: "sqlservr.exe"}, {PID: 3, Name: "svchost.exe"}}
			})
		}
		srv := rec.server()
		runtime.GC()
		var base runtime.MemStats
		runtime.ReadMemStats(&base)
		var peak atomic.Uint64
		stop := make(chan struct{})
		done := make(chan struct{})
		go func() {
			defer close(done)
			var ms runtime.MemStats
			for {
				select {
				case <-stop:
					return
				default:
					runtime.ReadMemStats(&ms)
					if ms.HeapAlloc > peak.Load() {
						peak.Store(ms.HeapAlloc)
					}
					time.Sleep(2 * time.Millisecond)
				}
			}
		}()
		r := req(start, start.Add(days*24*time.Hour), "cpu", "procs")
		r.Page.Limit = 1000
		resp := run(t, srv, r, opts())
		close(stop)
		<-done
		rd := resp.Servers[0].Read
		if rd.PeakSamplesHeld > peakSample || rd.PeakSamplesHeld == 0 {
			t.Fatalf("held %d samples at once, bound %d", rd.PeakSamplesHeld, peakSample)
		}
		if rd.Files != days*24 || rd.Samples != days*24*perHour || !rd.Complete {
			t.Fatalf("read %+v", rd)
		}
		if grew := int64(peak.Load()) - int64(base.HeapAlloc); grew > heapBound { //nolint:gosec // small test values
			t.Errorf("heap grew by %d bytes, bound %d", grew, heapBound)
		}
		if len(resp.Timeline) != 1000 || resp.Page.NextCursor == "" {
			t.Errorf("first page %d rows", len(resp.Timeline))
		}
		for _, c := range []string{"cpu", "procs"} {
			if cv := cov(t, resp, c); cv.Status != StatusData || !cv.Complete || len(cv.Spans) != 1 {
				t.Errorf("%s %+v", c, cv)
			}
		}
	})
}

func TestBL1211ExpiredProof(t *testing.T) {
	fixture(t, "the removed-hours ledger proves expired, and tells it from never_recorded and collector_off", func(t *testing.T) {
		rec := newRec(t)
		rec.m.Created = at(14, 0, 0)
		rec.m.Runs = []blackbox.RunEntry{{ID: "r1", Start: at(14, 0, 0)}}
		// 12:00 never recorded; 15:00 and 16:00 recorded then removed (ledger only, the 200 events are empty); 17:00 kept without procs.
		rec.m.Removed = []blackbox.RemovedSpan{{From: at(15, 0, 0), To: at(17, 0, 0)}}
		rec.m.RemovedSince = at(14, 0, 0)
		rec.hour(at(17, 0, 0), 0, time.Minute, 5, nil)
		resp := run(t, rec.server(), req(at(12, 0, 0), at(18, 0, 0), "cpu", "procs"), opts())
		c := cov(t, resp, "cpu")
		if len(c.Spans) != 4 {
			t.Fatalf("%+v", c.Spans)
		}
		if c.Spans[0].Status != StatusNeverRecorded || c.Spans[0].Evidence != EvidenceManifest || !c.Spans[0].To.Equal(at(14, 0, 0)) {
			t.Errorf("before the recording began: %+v", c.Spans[0])
		}
		if s := c.Spans[1]; s.Status != StatusCollectionFailed {
			t.Errorf("14:00 had no file and no removal record (a failure, not expiry): %+v", s)
		}
		if s := c.Spans[2]; s.Status != StatusExpired || s.Evidence != EvidenceLedger || !s.From.Equal(at(15, 0, 0)) || !s.To.Equal(at(17, 0, 0)) {
			t.Errorf("removed hours: %+v", s)
		}
		p := cov(t, resp, "procs")
		if last := p.Spans[len(p.Spans)-1]; last.Status != StatusCollectorOff {
			t.Errorf("a kept hour whose samples never held procs is collector_off, not expired: %+v", last)
		}
	})
}

func TestBL1211ServerCompleteFlag(t *testing.T) {
	fixture(t, "a server with a lost hour is not complete, a whole one is, and off or restricted collectors do not count as loss", func(t *testing.T) {
		whole := twoHours(t)
		resp := run(t, whole.server(), req(at(15, 0, 0), at(17, 0, 0)), opts())
		if !resp.Servers[0].Complete {
			t.Errorf("a whole recording is complete even with collectors that are off or restricted: %+v", resp.Servers[0].Read)
		}
		lost := newRec(t)
		lost.hour(at(15, 0, 0), 0, time.Minute, 60, nil)
		lost.hour(at(17, 0, 0), 0, time.Minute, 60, nil)
		resp = run(t, lost.server(), req(at(15, 0, 0), at(18, 0, 0), "cpu"), opts())
		if resp.Servers[0].Complete {
			t.Error("a missing hour makes the server partial")
		}
		servers := twoServers(t)
		servers = append(servers, Server{ID: "bb-dead", Err: &Error{Code: "unreachable"}})
		many, _ := RunMany(context.Background(), servers, req(at(15, 0, 0), at(17, 0, 0), "cpu"), opts())
		if !many.Servers[0].Complete || many.Servers[1].Complete || many.Servers[2].Complete {
			t.Errorf("complete flags %v %v %v", many.Servers[0].Complete, many.Servers[1].Complete, many.Servers[2].Complete)
		}
	})
}
