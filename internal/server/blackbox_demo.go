package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
)

// A Blackbox world that lives in memory: recordings, places that answer, a list of
// saved Blackboxes and a fake "this PC". The demo (--demo) uses it so the Blackbox
// pages can be shown and tried without a server, a service or a file, and the
// tests use it for the same reason. Nothing here touches the disk, the network, a
// service or the registry. The read keys in it are made-up demo text.

/* ----------------------------------------------------------- a recording */

// simBB is one Blackbox as a place answers it.
type simBB struct {
	man        blackbox.Manifest
	serverTime time.Time // what a URL says its clock is
	status     *blackbox.StatusDoc
	files      map[string][]byte
	key        string
	down       error
	// sqlFiles are the SQL service's hourly sample files (simRec.SQL); sqlLocked answers every one
	// of them as a folder this account may not read.
	sqlFiles  map[string][]byte
	sqlLocked bool
	// dropAt makes a file stop after that many bytes with a read error, the way a
	// share drops part way through a read.
	dropAt map[string]int
}

type simHandle struct {
	bb  *simBB
	url bool
}

func (s *simHandle) Manifest(ctx context.Context) (blackbox.ManifestRead, error) {
	if s.bb.down != nil {
		return blackbox.ManifestRead{}, s.bb.down
	}
	mr := blackbox.ManifestRead{Manifest: s.bb.man}
	if s.url {
		mr.ServerTime = s.bb.serverTime
	}
	return mr, nil
}

func (s *simHandle) Status(ctx context.Context) (*blackbox.StatusDoc, error) {
	if s.bb.down != nil {
		return nil, s.bb.down
	}
	if !s.url {
		return nil, nil
	}
	return s.bb.status, nil
}

func (s *simHandle) OpenFile(ctx context.Context, name string) (io.ReadCloser, error) {
	if s.bb.down != nil {
		return nil, s.bb.down
	}
	data, ok := s.bb.files[name]
	if !ok {
		return nil, &blackbox.ReadError{Kind: blackbox.ReadNotFound, Message: "The recording " + name + " is not there any more."}
	}
	if n, drop := s.bb.dropAt[name]; drop && n < len(data) {
		return io.NopCloser(&droppingReader{r: bytes.NewReader(data[:max(n, 0)])}), nil
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

// droppingReader reads what it has and then fails like a connection that was cut.
type droppingReader struct{ r *bytes.Reader }

func (d *droppingReader) Read(p []byte) (int, error) {
	n, err := d.r.Read(p)
	if err == io.EOF {
		return n, errors.New("the network name is no longer available")
	}
	return n, err
}

// failSource fails every read with one error.
type failSource struct{ err error }

func (f failSource) Manifest(context.Context) (blackbox.ManifestRead, error) {
	return blackbox.ManifestRead{}, f.err
}
func (f failSource) Status(context.Context) (*blackbox.StatusDoc, error) { return nil, f.err }
func (f failSource) OpenFile(context.Context, string) (io.ReadCloser, error) {
	return nil, f.err
}

// simRec describes a recording to build.
type simRec struct {
	Name     string
	Host     string
	Interval int // seconds, 15 when zero
	Start    time.Time
	End      time.Time
	// Skip lists the stretches with no sample (a gap in the recording).
	Skip [][2]time.Time
	// CPU gives the host CPU percent at a time (25 when nil).
	CPU func(time.Time) float64
	// Busy names the process that shows up on top while CPU is over 80.
	Busy string
	// Now is the recorder's own clock when it is read; ClockSkew is added to it.
	Now       time.Time
	ClockSkew time.Duration
	// Stopped writes the manifest as a stopped Blackbox.
	Stopped bool
	// FreePercent is the free space the status reports.
	FreePercent float64
	// DropBefore makes the newest file stop reading before the last this-much of
	// the recording (a share that dropped).
	DropBefore time.Duration
	Key        string
	// Dumps, WinEvents and Markers make the recording carry crash dumps, Windows events and recorder notes, so the
	// "What happened" view has something to show in the demo. Events ride on the sample whose tick holds their time;
	// dumps are listed on every sample from their time on, as the real folder scan does. None of them is a real reading.
	Dumps     []blackbox.DumpEntry
	WinEvents []blackbox.EventEntry
	Markers   []blackbox.Event
	// SQL adds the SQL service's sample files (requests, waits, schedulers, memory grants, tempdb, file stalls,
	// availability-group state). SQLLocked answers them as a folder this account may not read.
	SQL, SQLLocked bool
	// SQLExtras adds the SQL extras to those files (memory, memory grants, workers, sessions, transactions, pending I/O, latches, pools,
	// availability queues, performance counters), the Everything profile's lines. None of them is a real reading.
	SQLExtras bool
	// IIS adds the IIS request-log rows (three sites) and the http queue rows (three pools) to every sample, with one
	// stretch of each state the charts can show (see simIISRows).
	IIS bool
	// Facts, when set, gives the server facts block of a sample (called for every sample; return nil for none). The real
	// recorder reads them once an hour, so a demo returns them only on the hour.
	Facts func(time.Time) *blackbox.FactsGroup
	// Paths, when set, gives the watched-paths block of a sample, like Facts (hourly on the real recorder).
	Paths func(time.Time) *blackbox.PathsGroup
	// Stores adds made-up Redis and MongoDB readings, with a few slow rows near the end of the recording (BL-1120).
	Stores bool
}

func f64(v float64) *float64 { return &v }
func u64p(v uint64) *uint64  { return &v }

func (r simRec) build() *simBB {
	iv := r.Interval
	if iv == 0 {
		iv = blackbox.DefaultIntervalSecond
	}
	cpu := r.CPU
	if cpu == nil {
		cpu = func(time.Time) float64 { return 25 }
	}
	step := time.Duration(iv) * time.Second
	byHour := map[time.Time]*bytes.Buffer{}
	counts := map[time.Time]int{}
	firstOf, lastOf := map[time.Time]time.Time{}, map[time.Time]time.Time{}
	var hours []time.Time
	var times []time.Time
	seq := uint64(0)
	netTotal := uint64(0)
	for t := r.Start.UTC().Truncate(time.Second); !t.After(r.End); t = t.Add(step) {
		skipped := false
		for _, sk := range r.Skip {
			if !t.Before(sk[0]) && t.Before(sk[1]) {
				skipped = true
			}
		}
		if skipped {
			continue
		}
		seq++
		c := cpu(t)
		s := blackbox.Sample{V: 1, Run: "run-1", Seq: seq, T: t, CPU: f64(c)}
		// The demo also carries the base memory, disk and network figures and two detail groups, so the charts
		// view has more than one line to draw. They follow the CPU curve; none of them is a real reading.
		s.MemAvail = u64p(uint64((6.0 - c/40) * (1 << 30)))
		s.MemCommit = u64p(uint64((4.0 + c/30) * (1 << 30)))
		s.DiskQueue = f64(c / 40)
		s.DiskMs = f64(2 + c*c/400)
		s.DiskFreePct = f64(62)
		netTotal += uint64(c * 40_000 * float64(iv))
		s.NetIn, s.NetOut = u64p(netTotal), u64p(netTotal/3)
		s.DiskCPU = &blackbox.DiskCPUGroup{CPU: &blackbox.CPUSplit{QueueLength: f64(c / 20), PrivilegedPct: f64(c / 6), DPCPct: f64(0)}}
		s.TCP = &blackbox.TCPGroup{RetransmitsPerSec: f64(c / 50), States: []blackbox.TCPStateCount{{State: 5, Count: uint32(40 + c)}, {State: 11, Count: uint32(c / 4)}}}
		if r.IIS {
			s.IISLog = simIISRows(r, t, step, seq == 1)
			s.HTTP = simHTTPRows(r.Start.UTC().Truncate(time.Second), t, step)
		}
		if r.Stores {
			s.Redis, s.MongoOps = simStoreGroups(r.End, t, step)
		}
		if r.Facts != nil {
			s.Facts = r.Facts(t)
		}
		if r.Paths != nil {
			s.Paths = r.Paths(t)
		}
		top, share := "System", 1.0
		if c > 80 && r.Busy != "" {
			top, share = r.Busy, c-5
		}
		s.Procs = []blackbox.ProcRow{
			{PID: 1204, Name: top, CPUPct: f64(share), Threads: 24},
			{PID: 4, Name: "System", CPUPct: f64(1), Threads: 180},
		}
		for _, d := range r.Dumps {
			// Like the real collector, every scan lists the folder's dumps so far (not only new ones), old ones included.
			if !d.MTime.After(t) {
				if s.Dumps == nil {
					s.Dumps = &blackbox.DumpsGroup{}
				}
				s.Dumps.Dumps = append(s.Dumps.Dumps, d)
			}
		}
		for _, e := range r.WinEvents {
			if !e.T.Before(t) && e.T.Before(t.Add(step)) {
				if s.Events == nil {
					s.Events = &blackbox.EventsGroup{}
				}
				s.Events.Events = append(s.Events.Events, e)
			}
		}
		line, _ := json.Marshal(s)
		h := t.Truncate(time.Hour)
		buf := byHour[h]
		if buf == nil {
			buf = &bytes.Buffer{}
			byHour[h] = buf
			hours = append(hours, h)
		}
		buf.Write(line)
		buf.WriteByte('\n')
		counts[h]++
		if firstOf[h].IsZero() {
			firstOf[h] = t
		}
		lastOf[h] = t
		times = append(times, t)
	}
	name := r.Name
	host := r.Host
	if host == "" {
		host = strings.ToUpper(name)
	}
	bb := &simBB{files: map[string][]byte{}, key: r.Key, dropAt: map[string]int{}}
	m := blackbox.Manifest{
		Format: blackbox.FormatVersion, Name: name, Version: "0.9.0", Host: host, IntervalSeconds: iv,
		Created: r.Start.UTC(), Updated: r.End.UTC(), State: "running",
		Runs:   []blackbox.RunEntry{{ID: "run-1", Start: r.Start.UTC(), Version: "0.9.0"}},
		Gaps:   blackbox.DetectGaps(times, iv, blackbox.CauseLate),
		Events: append([]blackbox.Event{}, r.Markers...),
	}
	if r.Stopped {
		m.State = "stopped"
	}
	for _, h := range hours {
		fn := blackbox.FileNameFor(h)
		data := byHour[h].Bytes()
		bb.files[fn] = data
		m.Files = append(m.Files, blackbox.FileEntry{Name: fn, Hour: h, Bytes: int64(len(data)), Samples: counts[h], First: firstOf[h], Last: lastOf[h]})
	}
	if len(times) > 0 {
		first, last := times[0], times[len(times)-1]
		m.FirstSample, m.LastSample = &first, &last
		if r.DropBefore > 0 {
			newest := blackbox.FileNameFor(last)
			cut := 0
			for _, line := range bytes.SplitAfter(bb.files[newest], []byte("\n")) {
				var s blackbox.Sample
				if json.Unmarshal(line, &s) == nil && !s.T.Before(last.Add(-r.DropBefore)) {
					break
				}
				cut += len(line)
			}
			bb.dropAt[newest] = max(cut-3, 0)
		}
	}
	bb.man = m
	if r.SQL && len(times) > 0 {
		bb.sqlFiles = simSQLFiles(times[0], times[len(times)-1], r.CPU, r.SQLExtras)
		bb.sqlLocked = r.SQLLocked
	}
	now := r.Now
	if now.IsZero() {
		now = r.End
	}
	bb.serverTime = now.Add(r.ClockSkew)
	free := r.FreePercent
	if free == 0 {
		free = 62
	}
	var total int64
	for _, f := range m.Files {
		total += f.Bytes
	}
	st := &blackbox.StatusDoc{
		Format: 1, Time: bb.serverTime, Name: name, Version: "0.9.0", Host: host, State: m.State, Run: "run-1",
		IntervalSeconds: iv, Started: r.Start.UTC(), FirstSample: m.FirstSample, LastSample: m.LastSample,
		Samples: len(times), Files: len(m.Files), Bytes: total, Gaps: len(m.Gaps), FreePercent: f64(free),
		MinFreePercent: 10, KeepDays: 14, MaxGB: 5, ManifestOK: true, WriteOK: true,
	}
	bb.status = st
	return bb
}

// Demo numbers. Not a reading of any server.
//
// simIISRows gives one sample's IIS request-log group for the three demo sites, or nil in the stretch where the
// reading was "off". Every stretch below is counted in minutes from the recording's start, so the same states come
// back at the same place whatever the demo clock is:
//
//	 20 to  35  W3SVC2 answers mostly 503 (exact 503s)         40 to  55  W3SVC1 has requests over 5 s and 30 s
//	 61:30       restart note : every site shows "reset"       70 to  80  W3SVC2 has counts but no time-taken column
//	 85 to  95  W3SVC12 has counts, layout not confirmed       100 to 130  no iisLog group at all (reading was off)
//	130         first read after that: every site "reset"      140 to 150  W3SVC1 is behind (backlog, byte cap hit)
//	160 to 170  W3SVC12 is unreadable (no counts)              175 to 185  W3SVC12 had a real zero requests
//	210         W3SVC1 and W3SVC2 roll over to the next file
func simIISRows(r simRec, t time.Time, step time.Duration, first bool) *blackbox.IISLogGroup {
	start := r.Start.UTC().Truncate(time.Second)
	at := func(from, to float64) bool {
		d := t.Sub(start).Minutes()
		return d >= from && d < to
	}
	if at(100, 130) {
		return nil
	}
	// the first sample after the reading was off, or after a restart note, attaches the cursor: a reset with no counts
	reset := first || at(130, 130+step.Minutes())
	for _, m := range r.Markers {
		if m.Kind == blackbox.EventRestart && !t.Before(m.T) && t.Before(m.T.Add(step)) {
			reset = true
		}
	}
	k := int(t.Sub(start) / step)
	g := &blackbox.IISLogGroup{}
	if !reset {
		g.CoverSec = uint32(step / time.Second) //nolint:gosec // whole seconds of a small demo step
	}
	sites := []struct {
		name, label string
		base        int
	}{{"W3SVC1", "Default Web Site", 150}, {"W3SVC2", "Orders API", 60}, {"W3SVC12", "", 20}}
	for i, si := range sites {
		site := blackbox.IISLogSite{Name: si.name, SiteName: si.label}
		if reset {
			site.Flags = []string{blackbox.IISLogFlagReset}
			g.Sites = append(g.Sites, site)
			continue
		}
		// normal traffic: a slow wave and a small deterministic wobble, about 4% 4xx, a few 3xx, no 5xx
		req := si.base + si.base/6*((k*7+i*5)%11-5)/5
		n3, n4 := req/16, req/25
		var n5, n503 int
		timed, o1, o5, o30 := req, req/80, 0, 0
		p50, p95, p99, mx := uint32(40+8*i), uint32(250+40*i), uint32(600+90*i), uint32(900+150*i)
		switch {
		case si.name == "W3SVC2" && at(20, 35):
			n5 = req * 6 / 10
			n503 = n5
			p50, p95, p99, mx = 900, 5000, 10000, 29000
			o1, o5 = timed/3, timed/20
		case si.name == "W3SVC1" && at(40, 55):
			o1, o5, o30 = timed*3/10, timed/12, timed/50
			p50, p95, p99, mx = 800, 7000, 31000, 58000
		}
		counts := &blackbox.IISLogCounts{
			Requests: uint64(req), Status2xx: uint64(req - n3 - n4 - n5), Status3xx: uint64(n3), Status4xx: uint64(n4), //nolint:gosec // demo counts are small and not negative
			Status5xx: uint64(n5), Status503: uint64(n503),
		}
		times := &blackbox.IISLogTimes{
			Timed: uint64(timed), Over1s: uint64(o1), Over5s: uint64(o5), Over30s: uint64(o30), //nolint:gosec // demo counts are small and not negative
			P50Ms: p50, P95Ms: p95, P99Ms: p99, MaxMs: mx,
		}
		site.IISLogCounts, site.IISLogTimes = counts, times
		switch {
		case si.name == "W3SVC2" && at(70, 80):
			site.IISLogTimes = nil
			site.Flags = []string{blackbox.IISLogFlagNoTime}
		case si.name == "W3SVC12" && at(85, 95):
			site.IISLogTimes = nil
			site.Flags = []string{blackbox.IISLogFlagUnverified}
		case si.name == "W3SVC1" && at(140, 150):
			site.BehindBytes = uint64(2<<20) + uint64(k%40)*(64<<10) //nolint:gosec // demo counts are small and not negative
			site.Flags = []string{blackbox.IISLogFlagBehind}
			g.ReadCapped = true
		case si.name == "W3SVC12" && at(160, 170):
			site.IISLogCounts, site.IISLogTimes = nil, nil
			site.Flags = []string{blackbox.IISLogFlagUnreadable}
		case si.name == "W3SVC12" && at(175, 185):
			site.IISLogCounts, site.IISLogTimes = &blackbox.IISLogCounts{}, nil
		case si.name != "W3SVC12" && at(210, 210+step.Minutes()):
			site.Flags = []string{blackbox.IISLogFlagRollover}
		}
		g.Sites = append(g.Sites, site)
	}
	return g
}

// simHTTPRows gives one sample's http.sys queue rows for the three demo pools: size 0 almost always. OrdersPool queues
// 40 to 400 requests (oldest 3 to 20 seconds) from minute 20 to 35 of the recording, with a rejected burst from minute 28
// to 30. Demo numbers. Not a reading of any server.
func simHTTPRows(start, t time.Time, step time.Duration) *blackbox.HTTPGroup {
	d := t.Sub(start).Minutes()
	k := int(t.Sub(start) / step)
	q := func(pool string, arrival float64) blackbox.HTTPQueue {
		return blackbox.HTTPQueue{Pool: pool, CurrentQueueSize: f64(0), MaxQueueItemAge: f64(0), RejectedRequests: f64(0), ArrivalRate: f64(arrival)}
	}
	def := q("DefaultAppPool", float64(8+k%5))
	orders := q("OrdersPool", float64(4+k%3))
	dotted := q("api.example.com pool", float64(1+k%2))
	if d >= 20 && d < 35 {
		frac := (d - 20) / 15            // 0 to 1 over the stretch
		wave := 1 - 2*math.Abs(frac-0.5) // up to the middle, then down again
		orders.CurrentQueueSize = f64(math.Round(40 + 360*wave))
		orders.MaxQueueItemAge = f64(math.Round(3 + 17*wave))
		orders.ArrivalRate = f64(float64(40 + k%7))
		if d >= 28 && d < 30 {
			orders.RejectedRequests = f64(float64(5 + (k%5)*5))
		}
	}
	return &blackbox.HTTPGroup{Queues: []blackbox.HTTPQueue{def, orders, dotted}, ApplicationQueueRequests: f64(0), BlockedAsyncIORequests: f64(0), BlockedAsyncIORequestsPerSec: f64(0)}
}

/* ------------------------------------------------------------- the world */

// simWorld holds the places that answer, by their canonical spelling.
type simWorld struct {
	mu     sync.Mutex
	places map[string]*simBB
}

func newSimWorld() *simWorld { return &simWorld{places: map[string]*simBB{}} }

func simCanon(loc string) string {
	l, err := blackbox.ParseLocation(loc)
	if err != nil {
		return strings.ToLower(loc)
	}
	return l.Canonical()
}

func (w *simWorld) put(loc string, bb *simBB) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.places[simCanon(loc)] = bb
}

func (w *simWorld) get(loc string) *simBB {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.places[simCanon(loc)]
}

func (w *simWorld) drop(loc string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.places, simCanon(loc))
}

// Open is BlackboxDeps.Open: the reader of one place.
func (w *simWorld) Open(loc blackbox.Location, key string) blackbox.Source {
	w.mu.Lock()
	bb := w.places[loc.Canonical()]
	w.mu.Unlock()
	if bb == nil {
		if loc.Kind == blackbox.LocURL {
			return failSource{&blackbox.ReadError{Kind: blackbox.ReadUnreachable, Message: "Nothing answered at " + loc.Display() + "."}}
		}
		return failSource{&blackbox.ReadError{Kind: blackbox.ReadNotFound, Message: "There is no Blackbox at " + loc.Display() + "."}}
	}
	if loc.Kind == blackbox.LocURL && key != bb.key {
		return failSource{&blackbox.ReadError{Kind: blackbox.ReadKeyRefused, Message: "The Blackbox at " + loc.Display() + " did not accept the read key."}}
	}
	return &simHandle{bb: bb, url: loc.Kind == blackbox.LocURL}
}

/* ------------------------------------------------------ the saved list */

// memBBStore is the saved list in memory, with the same rules as bbsaved. The
// read keys are held here and only Key gives one back.
type memBBStore struct {
	mu   sync.Mutex
	n    int
	now  func() time.Time
	list []bbsaved.Entry
	keys map[string]string
}

func newMemBBStore(now func() time.Time) *memBBStore {
	return &memBBStore{now: now, keys: map[string]string{}}
}

func (s *memBBStore) List() ([]bbsaved.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]bbsaved.Entry{}, s.list...), nil
}

func (s *memBBStore) Get(id string) (bbsaved.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.list {
		if e.ID == id {
			return e, nil
		}
	}
	return bbsaved.Entry{}, bbsaved.ErrNotFound
}

func memSame(a bbsaved.Entry, canon, host, name string) bool {
	return a.Canon == canon || (host != "" && name != "" && strings.EqualFold(a.RecorderHost, host) && strings.EqualFold(a.RecorderName, name))
}

func (s *memBBStore) Find(canon, host, name string) (bbsaved.Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.list {
		if memSame(e, canon, strings.TrimSpace(host), strings.TrimSpace(name)) {
			return e, true
		}
	}
	return bbsaved.Entry{}, false
}

func (s *memBBStore) Add(in bbsaved.AddInput) (bbsaved.Entry, error) {
	name, key := strings.TrimSpace(in.Name), strings.TrimSpace(in.Key)
	if name == "" || in.Location.Canonical() == "" || (in.Location.NeedsKey() && key == "") {
		return bbsaved.Entry{}, bbsaved.ErrInvalid
	}
	if !in.Location.NeedsKey() {
		key = ""
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.list {
		if memSame(e, in.Location.Canonical(), in.RecorderHost, in.RecorderName) {
			return e, bbsaved.ErrDuplicate
		}
	}
	if len(s.list) >= bbsaved.MaxEntries {
		return bbsaved.Entry{}, bbsaved.ErrTooMany
	}
	s.n++
	e := bbsaved.Entry{
		ID: fmt.Sprintf("bb-%024x", s.n), Name: name, Kind: in.Location.Kind, Location: in.Location.Display(),
		Canon: in.Location.Canonical(), ThisPC: in.ThisPC, RecorderHost: strings.TrimSpace(in.RecorderHost),
		RecorderName: strings.TrimSpace(in.RecorderName), HasKey: key != "", AddedAt: s.now().UTC(),
	}
	s.list = append(s.list, e)
	if key != "" {
		s.keys[e.ID] = key
	}
	return e, nil
}

func (s *memBBStore) update(id string, f func(*bbsaved.Entry)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.list {
		if s.list[i].ID == id {
			f(&s.list[i])
			return nil
		}
	}
	return bbsaved.ErrNotFound
}

func (s *memBBStore) SetThisPC(id string, v bool) error {
	return s.update(id, func(e *bbsaved.Entry) { e.ThisPC = v })
}

func (s *memBBStore) SetKey(id, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return bbsaved.ErrInvalid
	}
	err := s.update(id, func(e *bbsaved.Entry) {
		if e.Kind == blackbox.LocURL {
			e.HasKey = true
		}
	})
	if err == nil {
		s.mu.Lock()
		s.keys[id] = key
		s.mu.Unlock()
	}
	return err
}

func (s *memBBStore) SetRecorder(id, host, name string) error {
	host, name = strings.TrimSpace(host), strings.TrimSpace(name)
	if host == "" || name == "" {
		return bbsaved.ErrInvalid
	}
	return s.update(id, func(e *bbsaved.Entry) {
		if e.RecorderHost == "" && e.RecorderName == "" {
			e.RecorderHost, e.RecorderName = host, name
		}
	})
}

func (s *memBBStore) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, e := range s.list {
		if e.ID == id {
			s.list = append(s.list[:i], s.list[i+1:]...)
			delete(s.keys, id)
			return nil
		}
	}
	return bbsaved.ErrNotFound
}

func (s *memBBStore) Key(id string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.list {
		if e.ID == id {
			return s.keys[id], nil
		}
	}
	return "", bbsaved.ErrNotFound
}

/* --------------------------------------------------------- this PC, fake */

// simPC is the Blackbox on "this PC" in memory. It answers the same calls as
// blackbox.ThisPC and the scan, and installs into the world.
type simPC struct {
	mu        sync.Mutex
	world     *simWorld
	now       time.Time
	installed bool
	running   bool
	// sqlInstalled: the pretend SQL service was set up by a setup-sql call.
	sqlInstalled bool
	sqlRunning   bool
	// loginFileOK: the last setup call was handed a login file whose hash matched (tests).
	loginFileOK bool
	cfg         blackbox.Config
	keys        int

	// failNext is returned by the next change, then cleared (tests).
	failNext error
	// entered gets a value when a change starts and hold, when set, keeps it there
	// until it is closed (tests of two presses at once).
	entered chan struct{}
	hold    chan struct{}

	calls []string
}

func newSimPC(w *simWorld, now time.Time) *simPC { return &simPC{world: w, now: now} }

// ConfigHistory and ConfigRollback answer the Settings changes tab (BL-1073) with made-up changes.
func (p *simPC) ConfigHistory(ctx context.Context) (blackbox.ConfigHistory, error) {
	if err := p.enter(ctx, "config-history"); err != nil {
		return blackbox.ConfigHistory{}, err
	}
	line := func(seq int, ago time.Duration, detail string) blackbox.AuditLine {
		return blackbox.AuditLine{Seq: seq, At: p.now.Add(-ago), Who: "local-admin", Detail: detail, Result: "applied"}
	}
	return blackbox.ConfigHistory{Verified: true, Undo: 3, Lines: []blackbox.AuditLine{
		line(2, 48*time.Hour, "collector iis off"), line(3, 24*time.Hour, "collector processes every 30 s"),
	}}, nil
}

func (p *simPC) ConfigRollback(ctx context.Context, seq int, confirmQueryText bool) (blackbox.RollbackOutcome, error) {
	return blackbox.RollbackOutcome{}, p.enter(ctx, "config-rollback")
}

func (p *simPC) enter(ctx context.Context, what string) error {
	p.mu.Lock()
	p.calls = append(p.calls, what)
	fail := p.failNext
	p.failNext = nil
	entered, hold := p.entered, p.hold
	p.mu.Unlock()
	if entered != nil {
		select {
		case entered <- struct{}{}:
		default:
		}
	}
	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return fail
}

func (p *simPC) loopback() string { return fmt.Sprintf("http://127.0.0.1:%d", p.cfg.Port) }

func (p *simPC) record(key string) {
	p.world.put(p.loopback(), simRec{
		Name: p.cfg.Name, Host: strings.ToUpper(p.cfg.Name), Start: p.now.Add(-2 * time.Minute), End: p.now.Add(-5 * time.Second),
		Now: p.now, Key: key, Interval: p.cfg.IntervalSeconds,
	}.build())
}

// seed marks a Blackbox as already installed here (the demo's starting point).
func (p *simPC) seed(cfg blackbox.Config, bb *simBB) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.installed, p.running, p.cfg = true, true, cfg
	p.world.put(p.loopback(), bb)
}

func (p *simPC) Install(ctx context.Context, cfg blackbox.Config) (blackbox.InstallOutcome, error) {
	if err := p.enter(ctx, "install"); err != nil {
		return blackbox.InstallOutcome{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.installed {
		return blackbox.InstallOutcome{}, &blackbox.ThisPCError{Reason: string(blackbox.ReasonExists), Message: "A service named UnravisBlackbox already exists."}
	}
	if cfg.Name == "" {
		cfg.Name = "this-pc"
	}
	p.keys++
	key := fmt.Sprintf("ubk-demo-%02d-NOT-A-REAL-KEY", p.keys)
	p.installed, p.running, p.cfg = true, true, cfg
	p.record(key)
	return blackbox.InstallOutcome{ReadKey: key, Name: cfg.Name, Folder: cfg.Folder, Port: cfg.Port}, nil
}

func (p *simPC) Start(ctx context.Context) error {
	if err := p.enter(ctx, "start"); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.installed {
		return &blackbox.ThisPCError{Reason: blackbox.ReasonNotInstall, Message: "No Blackbox is installed on this PC."}
	}
	p.running = true
	if bb := p.world.get(p.loopback()); bb != nil {
		bb.down = nil
	}
	return nil
}

func (p *simPC) Stop(ctx context.Context) error {
	if err := p.enter(ctx, "stop"); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.installed {
		return &blackbox.ThisPCError{Reason: blackbox.ReasonNotInstall, Message: "No Blackbox is installed on this PC."}
	}
	p.running = false
	if bb := p.world.get(p.loopback()); bb != nil {
		bb.down = &blackbox.ReadError{Kind: blackbox.ReadUnreachable, Message: "Nothing answered at " + p.loopback() + "."}
	}
	return nil
}

// ApplyKeep pretends to save the same settings again; the pretend PC has nothing that can change under it.
func (p *simPC) ApplyKeep(ctx context.Context, cfg blackbox.Config) (blackbox.ApplyOutcome, error) {
	return p.Apply(ctx, cfg)
}

func (p *simPC) Apply(ctx context.Context, cfg blackbox.Config) (blackbox.ApplyOutcome, error) {
	if err := p.enter(ctx, "apply"); err != nil {
		return blackbox.ApplyOutcome{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.installed {
		return blackbox.ApplyOutcome{}, &blackbox.ThisPCError{Reason: blackbox.ReasonNotInstall, Message: "No Blackbox is installed on this PC."}
	}
	restart := cfg.Port != p.cfg.Port || cfg.IntervalSeconds != p.cfg.IntervalSeconds || cfg.Bind != p.cfg.Bind
	cfg.Name = p.cfg.Name
	p.cfg = cfg
	return blackbox.ApplyOutcome{Restarted: restart}, nil
}

func (p *simPC) Remove(ctx context.Context, name string, deleteRecordings bool, confirmName string) (blackbox.RemoveOutcome, error) {
	if err := p.enter(ctx, "remove"); err != nil {
		return blackbox.RemoveOutcome{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.installed {
		return blackbox.RemoveOutcome{}, &blackbox.ThisPCError{Reason: blackbox.ReasonNotInstall, Message: "No Blackbox is installed on this PC."}
	}
	if deleteRecordings && confirmName != name {
		return blackbox.RemoveOutcome{}, &blackbox.ThisPCError{Reason: blackbox.ReasonConfirm, Message: "The name typed is not the Blackbox name."}
	}
	out := blackbox.RemoveOutcome{ServiceRemoved: true}
	if deleteRecordings {
		out.RecordingsDeleted, out.FilesDeleted = true, 4
	}
	p.world.drop(p.loopback())
	p.installed, p.running = false, false
	return out, nil
}

// Bundle pretends to save the support bundle: the demo never runs the recorder, so the zip it names does not exist.
func (p *simPC) Bundle(ctx context.Context) (blackbox.BundleOutcome, error) {
	if err := p.enter(ctx, "bundle"); err != nil {
		return blackbox.BundleOutcome{}, err
	}
	return blackbox.BundleOutcome{Path: `D:\UnravisBlackbox\snapshots\WEB-A-bundle-2026-10-20-0900.zip`, ZipBytes: 1_204_567, Files: 6}, nil
}

func (p *simPC) Snapshot(ctx context.Context) (blackbox.SnapshotOutcome, error) {
	if err := p.enter(ctx, "snapshot"); err != nil {
		return blackbox.SnapshotOutcome{}, err
	}
	return blackbox.SnapshotOutcome{
		Dir: `D:\UnravisBlackbox\snapshots\2026-10-20-0900`, Bytes: 2_412_345, Recordings: 4, Logs: 2,
	}, nil
}

func (p *simPC) Update(ctx context.Context) (blackbox.UpdateOutcome, error) {
	if err := p.enter(ctx, "update"); err != nil {
		return blackbox.UpdateOutcome{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.installed {
		return blackbox.UpdateOutcome{}, &blackbox.ThisPCError{Reason: blackbox.ReasonNotInstall, Message: "No Blackbox is installed on this PC."}
	}
	// The pretend recorder is always the shipped one.
	return blackbox.UpdateOutcome{}, nil
}

// EnableSQL pretends to start the installed SQL reader service. Nothing is read or changed.
func (p *simPC) EnableSQL(ctx context.Context) (blackbox.SQLSetupOutcome, error) {
	if err := p.enter(ctx, "enable-sql"); err != nil {
		return blackbox.SQLSetupOutcome{}, err
	}
	return blackbox.SQLSetupOutcome{Started: true}, nil
}

// RepairService pretends to set the service to start by itself. Nothing is changed.
func (p *simPC) RepairService(ctx context.Context) (blackbox.RepairOutcome, error) {
	if err := p.enter(ctx, "repair-service"); err != nil {
		return blackbox.RepairOutcome{}, err
	}
	return blackbox.RepairOutcome{}, nil
}

// RepairSQLService pretends to set the service to start by itself. Nothing is changed.
func (p *simPC) RepairSQLService(ctx context.Context) (blackbox.RepairOutcome, error) {
	if err := p.enter(ctx, "repair-sql-service"); err != nil {
		return blackbox.RepairOutcome{}, err
	}
	return blackbox.RepairOutcome{}, nil
}

// SetupSQL pretends to turn SQL collection on. Nothing is installed and no file is read.
func (p *simPC) SetupSQL(ctx context.Context, loginFile, loginSHA string, windows, enable bool) (blackbox.SQLSetupOutcome, error) {
	if err := p.enter(ctx, "setup-sql"); err != nil {
		return blackbox.SQLSetupOutcome{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if loginFile != "" {
		// The pretend helper checks what the real one checks: the file is there and is the bytes the app hashed.
		if b, err := os.ReadFile(loginFile); err != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != loginSHA { //nolint:gosec // G304: the demo helper reads the path the app just made
			return blackbox.SQLSetupOutcome{}, &blackbox.ThisPCError{Reason: blackbox.ReasonInvalid, Message: "The SQL login settings are not valid."}
		}
		p.loginFileOK = true
	}
	out := blackbox.SQLSetupOutcome{Installed: !p.sqlInstalled, LoginSaved: !windows, Started: enable}
	if windows {
		out.GrantScript = blackbox.SQLGrantScript + "\n"
	}
	p.sqlInstalled = true
	p.sqlRunning = enable
	return out, nil
}

// SetupSQLHandover pretends to turn SQL collection on with a login the pretend keeper holds. Nothing is installed.
func (p *simPC) SetupSQLHandover(ctx context.Context, handoverID, keeperPipe string, enable bool) (blackbox.SQLSetupOutcome, error) {
	if err := p.enter(ctx, "setup-sql"); err != nil {
		return blackbox.SQLSetupOutcome{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if handoverID == "" {
		return blackbox.SQLSetupOutcome{}, &blackbox.ThisPCError{Reason: blackbox.ReasonInvalid, Message: "The SQL login settings are not valid."}
	}
	p.loginFileOK = true
	out := blackbox.SQLSetupOutcome{Installed: !p.sqlInstalled, LoginSaved: true, Started: enable}
	p.sqlInstalled = true
	p.sqlRunning = enable
	return out, nil
}

// ClearSQLLogin pretends to delete the saved login.
func (p *simPC) ClearSQLLogin(ctx context.Context) error {
	if err := p.enter(ctx, "clear-sql-login"); err != nil {
		return err
	}
	p.mu.Lock()
	p.sqlRunning = false
	p.mu.Unlock()
	return nil
}

// SetRedisPassword pretends to save the Redis password the pretend keeper holds. The id is all it gets, and it keeps nothing.
func (p *simPC) SetRedisPassword(ctx context.Context, handoverID, keeperPipe string, _ blackbox.RedisTLS) error {
	if err := p.enter(ctx, "set-redis-password"); err != nil {
		return err
	}
	if handoverID == "" {
		return &blackbox.ThisPCError{Reason: blackbox.ReasonInvalid, Message: "There is no Redis password to hand to the Blackbox."}
	}
	return nil
}

// ClearRedisPassword pretends to delete the saved Redis password.
func (p *simPC) ClearRedisPassword(ctx context.Context) error {
	return p.enter(ctx, "clear-redis-password")
}

// RunMongoCredential simulates the helper without keeping the login.
func (p *simPC) RunMongoCredential(ctx context.Context, req blackbox.HelperRequest) (blackbox.HelperAnswer, error) {
	if err := p.enter(ctx, "set-mongo-credentials"); err != nil {
		return blackbox.HelperAnswer{}, err
	}
	if req.AppLogin == nil && req.MongoHandoverID == "" {
		return blackbox.HelperAnswer{}, &blackbox.ThisPCError{Reason: blackbox.ReasonInvalid, Message: "There is no Mongo login to hand to the Blackbox."}
	}
	return blackbox.HelperAnswer{Databases: 3, Delivered: req.AppLogin != nil}, nil
}

// ClearMongoCredentials pretends to delete the saved Mongo login.
func (p *simPC) ClearMongoCredentials(ctx context.Context) error {
	return p.enter(ctx, "clear-mongo-credentials")
}

// cloneCfg copies the settings the simulated service runs with. The caller holds p.mu.
func (p *simPC) cloneCfg() *blackbox.Config {
	c := p.cfg
	c.LogPaths = append([]string{}, p.cfg.LogPaths...)
	return &c
}

// Scan is BlackboxDeps.Scan.
func (p *simPC) Scan() (blackbox.LocalFound, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.installed {
		return blackbox.LocalFound{}, nil
	}
	return blackbox.LocalFound{
		Installed: true, Running: p.running, SQLInstalled: p.sqlInstalled, SQLRunning: p.sqlRunning, Name: p.cfg.Name, Folder: p.cfg.Folder, Port: p.cfg.Port, Bind: p.cfg.Bind, Settings: p.cloneCfg(),
	}, nil
}

func (p *simPC) callLog() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string{}, p.calls...)
}

/* -------------------------------------------------------------- program */

// bytesProgram is a recorder program held in memory (the pack builder reads it).
type bytesProgram []byte

func (b bytesProgram) Open() (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(b)), nil
}

/* ----------------------------------------------------------------- demo */

// demoBlackboxes builds the demo world around the demo clock now: one Blackbox in
// each state the page can show.
// demoOnTheHour is true for the first sample of an hour (at the default interval), when the demo writes its hourly blocks.
// simStoreGroups is the Redis and MongoDB part of one demo reading. Command and event words only, never a key or a query.
func simStoreGroups(end, t time.Time, step time.Duration) (*blackbox.RedisGroup, *blackbox.MongoOpsGroup) {
	red := &blackbox.RedisGroup{State: "ok", Numbers: map[string]float64{"connected_clients": 12}}
	mon := &blackbox.MongoOpsGroup{State: "ok"}
	at := func(back time.Duration) bool { x := end.Add(-back); return !t.Before(x) && t.Before(x.Add(step)) }
	switch {
	case at(30 * time.Minute):
		red.Slow = []bbredis.SlowEntry{{ID: 1, Unix: t.Unix(), Usec: 1_840_000, Cmd: "keys"}, {ID: 2, Unix: t.Unix(), Usec: 42_500, Cmd: "hgetall"}}
		red.Latency = []bbredis.LatencyEntry{{Event: "command", Unix: t.Unix(), Last: 1840, Max: 2100}}
	case at(20 * time.Minute):
		mon.List = []bbmongo.Op{{OpID: 71, Op: "query", Plan: "COLLSCAN", Secs: 14, Waiting: true, Yields: 220}}
	}
	return red, mon
}

func demoOnTheHour(t time.Time) bool {
	return t.Sub(t.Truncate(time.Hour)) < time.Duration(blackbox.DefaultIntervalSecond)*time.Second
}

// demoFacts is a made-up server facts reading, on the hour like the real recorder's. None of it is a real reading.
func demoFacts(t time.Time) *blackbox.FactsGroup {
	if !demoOnTheHour(t) {
		return nil
	}
	return &blackbox.FactsGroup{OS: "Windows Server 2022 Standard 20348.2700", IIS: "10.0", DotNetRelease: 533320, TimeZone: "GMT Standard Time",
		SQL: map[string]string{"MSSQLSERVER": "16.0.4175.1"}, Hotfixes: []string{}}
}

// demoPaths is a made-up watched-paths reading on the hour: five paths found (one added in the settings), a link and an
// unreadable one, and three not found. None of it is a real reading.
func demoPaths(now time.Time) func(time.Time) *blackbox.PathsGroup {
	at := func(d time.Duration) int64 { return now.Add(-d).Unix() }
	fixed := blackbox.FixedPaths()
	facts := map[string]blackbox.PathFact{
		fixed[0]: {Exists: true, Dir: true, ModT: at(19 * time.Hour)},
		fixed[2]: {Exists: true, Size: 61 << 10, ModT: at(13 * 24 * time.Hour)},
		fixed[3]: {Exists: true, Dir: true, ModT: at(52 * 24 * time.Hour)},
		fixed[6]: {Err: "link"},
		fixed[7]: {Exists: true, Size: 2202009, ModT: at(18 * time.Hour)},
		fixed[8]: {Err: "access denied"},
	}
	list := make([]blackbox.PathFact, 0, len(fixed)+1)
	for _, p := range fixed {
		f := facts[p]
		f.Path = p
		list = append(list, f)
	}
	list = append(list, blackbox.PathFact{Path: `D:\Apps\orders\logs\orders.log`, Exists: true, Size: 50541363, ModT: at(18*time.Hour + time.Minute)})
	return func(t time.Time) *blackbox.PathsGroup {
		if !demoOnTheHour(t) {
			return nil
		}
		return &blackbox.PathsGroup{Paths: append([]blackbox.PathFact{}, list...)}
	}
}

func demoBlackboxes(now time.Time) (*memBBStore, *simWorld, *simPC) {
	world := newSimWorld()
	store := newMemBBStore(func() time.Time { return now })
	pc := newSimPC(world, now)

	// A busy stretch the host lane can find: web-a is at 94% from 80 to 65 minutes
	// before the clock, with the web worker on top.
	spike := func(t time.Time) float64 {
		if !t.Before(now.Add(-80*time.Minute)) && t.Before(now.Add(-65*time.Minute)) {
			return 94
		}
		return 24
	}
	four := now.Add(-4 * time.Hour)

	type seedBox struct {
		name, loc string
		rec       simRec
		thisPC    bool
	}
	cfg := blackbox.Default()
	cfg.Name = "web-a"
	cfg.Folder = `D:\UnravisBlackbox`
	boxes := []seedBox{
		{name: "web-a", loc: "http://127.0.0.1:7788", thisPC: true, rec: simRec{
			Name: "web-a", Start: four, End: now.Add(-5 * time.Second), Now: now, CPU: spike, Busy: "w3wp",
			Key: "ubk-demo-a-NOT-A-REAL-KEY", SQL: true, SQLExtras: true, IIS: true,
			// A short hiccup (90 seconds) well before the busy stretch.
			Skip: [][2]time.Time{{now.Add(-3 * time.Hour), now.Add(-3*time.Hour + 90*time.Second)}},
			// Things that happened, for the "What happened" view: two crash dumps, a restart and some Windows events.
			Dumps: []blackbox.DumpEntry{
				{Name: "old-crash-from-last-month.dmp", Size: 77 << 20, MTime: now.Add(-30 * 24 * time.Hour).Truncate(time.Second), Target: "w3wp.exe"},
				{Name: "w3wp.exe.4412.dmp", Size: 412 << 20, MTime: now.Add(-100 * time.Minute).Truncate(time.Second), Target: "w3wp.exe"},
				{Name: "<img src=x onerror=alert(1)>.dmp", Size: 9 << 20, MTime: now.Add(-40 * time.Minute).Truncate(time.Second)},
			},
			WinEvents: []blackbox.EventEntry{
				{Channel: 1, Provider: blackbox.EventProviderCode("Microsoft-Windows-Kernel-Power"), EventID: 41, Level: 1, Count: 1, T: now.Add(-3*time.Hour + 2*time.Minute).Truncate(time.Second)},
				{Channel: 1, Provider: blackbox.EventProviderCode("Service Control Manager"), EventID: 7034, Level: 2, Count: 3, T: now.Add(-100 * time.Minute).Truncate(time.Second)},
				{Channel: 2, Provider: blackbox.EventProviderCode("Application Error"), EventID: 1000, Level: 2, Count: 2, T: now.Add(-100 * time.Minute).Truncate(time.Second)},
				{Channel: 2, Provider: blackbox.EventProviderCode("Application Hang"), EventID: 1002, Level: 3, Count: 1, T: now.Add(-70 * time.Minute).Truncate(time.Second)},
				// A storage stall: the Hyper-V disk driver reset the disk (event 129 under the miniport's name), then the disk retried.
				{Channel: 1, Provider: blackbox.EventProviderCode("storvsc"), EventID: 129, Level: 3, Count: 4, T: now.Add(-50 * time.Minute).Truncate(time.Second)},
				{Channel: 1, Provider: blackbox.EventProviderCode("disk"), EventID: 153, Level: 3, Count: 2, T: now.Add(-50 * time.Minute).Truncate(time.Second)},
				{Channel: 1, Provider: blackbox.EventProviderCode("disk"), EventID: 153, Level: 3, Count: 1, T: now.Add(-41 * time.Minute).Truncate(time.Second)},
				// The same event number from another source: the clock service's 129 is a different event (BL-1141).
				{Channel: 1, Provider: blackbox.EventProviderCode("Microsoft-Windows-Time-Service"), EventID: 129, Level: 3, Count: 1, T: now.Add(-45 * time.Minute).Truncate(time.Second)},
				// A website worker event and one whose source the recorder could not read.
				{Channel: 1, Provider: blackbox.EventProviderCode("Microsoft-Windows-WAS"), EventID: 5011, Level: 3, Count: 1, T: now.Add(-99 * time.Minute).Truncate(time.Second)},
				{Channel: 1, Provider: blackbox.EventProviderUnread, EventID: 129, Level: 3, Count: 1, T: now.Add(-48 * time.Minute).Truncate(time.Second)},
			},
			Markers: []blackbox.Event{
				{T: now.Add(-3*time.Hour + 90*time.Second), Kind: blackbox.EventRestart, Detail: "after-crash"},
			},
		}},
		{name: "web-b", loc: `\\web-b\UnravisBlackbox`, rec: simRec{
			Name: "web-b", Start: four, End: now.Add(-2 * time.Minute), Now: now, CPU: spike, Busy: "w3wp",
			// A 3-minute gap: too long to test those minutes.
			Skip: [][2]time.Time{{now.Add(-2 * time.Hour), now.Add(-2*time.Hour + 3*time.Minute)}},
			// A recording from before the recorder kept the source of an event (no provider code, BL-1141).
			WinEvents: []blackbox.EventEntry{
				{Channel: 2, EventID: 1000, Level: 2, Count: 1, T: now.Add(-90 * time.Minute).Truncate(time.Second)},
				{Channel: 1, EventID: 7031, Level: 2, Count: 1, T: now.Add(-88 * time.Minute).Truncate(time.Second)},
				{Channel: 1, EventID: 129, Level: 3, Count: 2, T: now.Add(-95 * time.Minute).Truncate(time.Second)},
				{Channel: 1, EventID: 129, Level: 3, Count: 1, T: now.Add(-60 * time.Minute).Truncate(time.Second)},
			},
		}},
		{name: "web-old", loc: `D:\Boxes\web-old`, rec: simRec{
			Name: "web-old", Start: four, End: now.Add(-6 * time.Hour), Now: now, Stopped: true,
		}},
		{name: "web-c", loc: "http://web-c:7788", rec: simRec{
			Name: "web-c", Start: four, End: now.Add(-5 * time.Second), Now: now, FreePercent: 6, Key: "ubk-demo-c-NOT-A-REAL-KEY",
			// Server facts and the watched paths (found, not found, could not be read), for Server details (BL-1178).
			Facts: demoFacts, Paths: demoPaths(now),
		}},
		{name: "web-d", loc: "http://web-d:7788", rec: simRec{
			Name: "web-d", Start: four, End: now.Add(-5 * time.Second), Now: now, ClockSkew: 3400 * time.Millisecond,
			Key: "ubk-demo-d-NOT-A-REAL-KEY",
			// Server facts with no watched paths: the paths collector is off, or the recorder is older (BL-1178).
			Facts: demoFacts, Stores: true,
		}},
		{name: "web-e", loc: "http://web-e:7788", rec: simRec{
			Name: "web-e", Start: four, End: now.Add(-5 * time.Second), Now: now, Key: "ubk-demo-e-NOT-A-REAL-KEY",
		}},
		{name: "web-f", loc: `\\web-f\Blackbox`, rec: simRec{
			Name: "web-f", Start: four, End: now.Add(-20 * time.Second), Now: now, DropBefore: 5 * time.Minute,
		}},
	}
	for _, b := range boxes {
		bb := b.rec.build()
		if b.name == "web-e" {
			bb.down = &blackbox.ReadError{Kind: blackbox.ReadUnreachable, Message: "Nothing answered at http://web-e:7788. The server may be off, or the port is blocked."}
		}
		if b.thisPC {
			pc.seed(cfg, bb)
		} else {
			world.put(b.loc, bb)
		}
		loc, err := blackbox.ParseLocation(b.loc)
		if err != nil {
			continue
		}
		e, err := store.Add(bbsaved.AddInput{
			Name: b.name, Location: loc, Key: b.rec.Key, ThisPC: b.thisPC,
			RecorderHost: bb.man.Host, RecorderName: bb.man.Name,
		})
		_ = e
		_ = err
	}
	// Not placed: an entry for a Blackbox on this PC whose service is gone (the service
	// now running here has another name).
	if loc, err := blackbox.ParseLocation(`D:\UnravisBlackboxOld`); err == nil {
		_, _ = store.Add(bbsaved.AddInput{Name: "web-g", Location: loc, ThisPC: true, RecorderName: "web-g"})
	}
	// Not found: the folder is in the list but nothing is there.
	if loc, err := blackbox.ParseLocation(`E:\OldBox`); err == nil {
		_, _ = store.Add(bbsaved.AddInput{Name: "old-box", Location: loc})
	}
	return store, world, pc
}

// WithBlackboxDemo attaches the Blackbox pages with the demo world: nine
// Blackboxes, one in each state, and a fake this PC that installs, starts, stops
// and removes in memory only.
func WithBlackboxDemo(now time.Time) Option {
	store, world, pc := demoBlackboxes(now)
	return WithBlackbox(BlackboxDeps{
		Store: store, ThisPC: pc, Scan: pc.Scan, Program: bytesProgram("MZ demo recorder program"),
		Open: world.Open, Now: func() time.Time { return now },
		RedisStatus: demoRedisStatus(now), MongoStatus: demoMongoStatus(now),
	})
}

// demoMongoStatus answers like the recorder's mongo-status for a demo PC: MongoDB is being recorded with a saved login. Made up, like
// the rest of the demo world: no program is run and no Mongo is asked.
func demoMongoStatus(now time.Time) func(context.Context) ([]byte, error) {
	return func(context.Context) ([]byte, error) {
		return jsonBytes(map[string]any{"ok": true, "mongo": map[string]any{
			"state": blackbox.MongoOK, "showScript": false, "version": 7, "replicaSet": false, "hasCredential": true, "wide": false,
			"lastOK": now.Add(-5 * time.Second).UTC().Format(time.RFC3339),
		}}), nil
	}
}

// demoRedisStatus answers like the recorder's redis-status for a demo PC: Redis is being recorded with a saved password. Made up, like
// the rest of the demo world: no program is run and no Redis is asked.
func demoRedisStatus(now time.Time) func(context.Context) ([]byte, error) {
	return func(context.Context) ([]byte, error) {
		return jsonBytes(map[string]any{"ok": true, "redis": map[string]any{
			"state": blackbox.RedisOK, "showScript": false, "version": 7, "aclPossible": true, "hasCredential": true,
			"lastOK": now.Add(-5 * time.Second).UTC().Format(time.RFC3339),
		}}), nil
	}
}

func jsonBytes(v any) []byte {
	raw, _ := json.Marshal(v)
	return raw
}

// SetRedisPasswordPipe pretends to hand the typed Redis password to the helper over the one-time pipe. It reads and keeps nothing.
func (p *simPC) SetRedisPasswordPipe(ctx context.Context, user, password string, _ blackbox.RedisTLS) (bool, error) {
	if err := p.enter(ctx, "set-redis-password"); err != nil {
		return false, err
	}
	return true, nil
}
