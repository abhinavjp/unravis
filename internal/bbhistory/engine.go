package bbhistory

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/clioffline"
)

// Server is one server's recording: where to read it and its manifest (read with Source.Manifest by the caller, so the engine
// never decides which manifest generation is current).
type Server struct {
	// Err is set by a caller that could not even get this server's manifest (unreachable, key refused). The server is then answered as
	// collection_failed and the others are read as usual.
	Err      *Error
	Host     string
	ID       string
	Source   blackbox.Source
	Manifest blackbox.Manifest
}

// Run answers one history.v1 request over one server's recording.
//
// Memory: one hourly file's samples at a time (ReadInfo.PeakSamplesHeld), the page's rows (at most Options.MaxPageBytes), and for the
// coverage view one small code per collector per hour of the range (at most MaxRange, 8,784 hours). The window is never loaded whole.
// Time: the existing read slot (blackbox.ReadSamples acquires it for every hour read) and Options.WallCap (40 s by default).
// Input: Options.MaxReadBytes over the whole read.
func Run(ctx context.Context, srv Server, req Request, opt Options) (*Response, *Error) {
	return runMany(ctx, []Server{srv}, req, opt, true)
}

func normalize(opt Options) Options {
	if opt.Now == nil {
		opt.Now = time.Now
	}
	if opt.MaxReadBytes <= 0 {
		opt.MaxReadBytes = DefaultReadBytes
	}
	if opt.MaxPageBytes <= 0 {
		opt.MaxPageBytes = DefaultPageBytes
	}
	if opt.WallCap <= 0 {
		opt.WallCap = DefaultWallCap
	}
	if opt.RequestWall <= 0 {
		opt.RequestWall = DefaultRequestWall
	}
	if opt.RequestBytes <= 0 {
		opt.RequestBytes = DefaultRequestBytes
	}
	return opt
}

// serverKey names a server in cursors and rows: its id, else its host.
func serverKey(s Server) string {
	if s.ID != "" {
		return s.ID
	}
	return s.Host
}

// query is a request after it was checked and resolved.
type query struct {
	from, to      time.Time // to is already clipped to now
	reqTo         time.Time
	clipped       bool
	collectors    []string
	restricted    map[string]string
	main          []string // main groups to read
	sqlKinds      []string // SQL collector names to read
	needCov       bool
	needRows      bool
	limit         int
	cur           *cursor
	readFrom      time.Time
	hash          string
	sqlExtras     map[string]bool
	wantMain      map[string]bool
	wantSQL       map[string]bool
	hasMainWanted bool
	hasSQLWanted  bool
	text          bool // statement text was asked for and every door of this answer is open
}

func bad(msg string) *Error { return &Error{Code: CodeBadRequest, Message: msg} }

func plan(key string, req Request, opt Options, now time.Time) (*query, *Error) {
	if req.Contract != Contract {
		return nil, bad(`The request must say "contract":"history.v1".`)
	}
	if req.Range.From.IsZero() || req.Range.To.IsZero() {
		return nil, bad("The range needs both from and to, as RFC 3339 times with Z or an offset.")
	}
	q := &query{from: req.Range.From.UTC(), reqTo: req.Range.To.UTC()}
	if !q.reqTo.After(q.from) {
		return nil, bad("The range is empty: to must be after from (from is included, to is not).")
	}
	if q.reqTo.Sub(q.from) > MaxRange {
		return nil, bad("The range is longer than 366 days.")
	}
	if !q.from.Before(now) {
		return nil, bad("The range starts in the future.")
	}
	q.to = q.reqTo
	if q.to.After(now) {
		q.to, q.clipped = now.UTC(), true
	}

	// collectors
	names := req.Collectors
	if len(names) == 0 || (len(names) == 1 && names[0] == "*") {
		names = AllCollectors()
	}
	seen := map[string]bool{}
	add := func(c string) {
		if !seen[c] {
			seen[c] = true
			q.collectors = append(q.collectors, c)
		}
	}
	for _, c := range names {
		if c == "*" {
			return nil, bad(`"*" must be the only collector.`)
		}
		if c == sqlAll {
			// "sqlDmv" is the documented name of the whole SQL service: every SQL kind the reader serves. The statement text collector is
			// not part of it: it is asked for by its own name and answered restricted.
			for k := range bbsql.SampleKinds {
				add(sqlPrefix + k)
			}
			continue
		}
		if !validCollector(c) {
			return nil, bad("Unknown collector: " + c)
		}
		add(c)
	}
	sort.Strings(q.collectors)

	q.restricted = map[string]string{}
	for c, why := range opt.Restricted {
		if seen[c] {
			q.restricted[c] = why
		}
	}
	// Only a request that names the collector gets text: "all collectors" never does.
	q.text = slices.Contains(req.Collectors, qtextCollector) && textServed(opt) && q.restricted[qtextCollector] == ""
	if seen[qtextCollector] && !q.text && q.restricted[qtextCollector] == "" {
		q.restricted[qtextCollector] = "statement-text-not-served"
	}
	q.wantMain, q.wantSQL, q.sqlExtras = map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, c := range q.collectors {
		if _, no := q.restricted[c]; no || c == qtextCollector {
			continue
		}
		if isSQL(c) {
			q.sqlKinds = append(q.sqlKinds, c)
			q.wantSQL[c] = true
			q.sqlExtras[strings.TrimPrefix(c, sqlPrefix)] = true
		} else {
			q.main = append(q.main, c)
			q.wantMain[c] = true
		}
	}
	q.hasMainWanted, q.hasSQLWanted = len(q.main) > 0, len(q.sqlKinds) > 0

	// view
	views := req.View
	if len(views) == 0 {
		views = []string{"coverage", "timeline"}
	}
	for _, v := range views {
		switch v {
		case "coverage":
			q.needCov = true
		case "timeline":
			q.needRows = true
		default:
			return nil, bad(`The view is "coverage", "timeline" or both.`)
		}
	}

	// page
	q.limit = req.Page.Limit
	if q.limit <= 0 {
		q.limit = DefaultPageLimit
	}
	if q.limit > MaxPageLimit {
		return nil, bad("The page limit is at most 5000 rows.")
	}
	h := sha256.New()
	_, _ = h.Write([]byte(key + "|" + q.from.Format(time.RFC3339Nano) + "|" + q.reqTo.Format(time.RFC3339Nano) + "|" + strings.Join(q.collectors, ",")))
	q.hash = hex.EncodeToString(h.Sum(nil))[:16]
	q.readFrom = q.from
	if req.Page.Cursor != "" {
		c, err := decodeCursor(req.Page.Cursor)
		if err != nil || c.Q != q.hash || c.T.Before(q.from) || !c.T.Before(q.to) {
			return nil, bad("The cursor is not one this query gave. Start again without a cursor.")
		}
		q.cur = &c
		q.readFrom = c.T.UTC()
		q.needCov = false // coverage is the first page only
	}
	if !q.needCov && !q.needRows {
		return nil, bad("Nothing to return: a later page is the timeline alone.")
	}
	return q, nil
}

type engine struct {
	ctx context.Context
	srv Server
	key string
	q   *query
	opt Options

	files     map[time.Time][]blackbox.FileEntry
	hkRanges  []hourSpan
	recStart  time.Time
	oldest    time.Time
	info      ReadInfo
	bytesRead int64
	stopped   string
	rows      []Row
	rowBytes  int
	hasMore   bool
	full      bool
	last      *cursor
	// lost: something of this server could not be read, so rows of this page range may be missing.
	lost   bool
	base   time.Time
	nHours int
	cells  map[string][]uint16
	table  []cellInfo
	codes  map[cellInfo]uint16
	// cutHour is the start of the first hour a stopped read (budget, wall cap, cancel, reader limit) did not read in full; zero when the read
	// reached the end. Coverage is given for the hours before it only: an hour the read never reached is not claimed with any status word.
	cutHour time.Time
}

type hourSpan struct{ from, to time.Time } // hour starts, both included

type cellInfo struct{ status, reason, evidence string }

func (e *engine) intern(status, reason, evidence string) uint16 {
	ci := cellInfo{status, reason, evidence}
	if c, ok := e.codes[ci]; ok {
		return c
	}
	e.table = append(e.table, ci)
	c := uint16(len(e.table)) //nolint:gosec // distinct triples of fixed words (plus one caller off-reason per collector), far under 65535; 0 is "not set"
	e.codes[ci] = c
	return c
}

func (e *engine) addRead(n int64) bool {
	e.bytesRead += n
	if e.opt.OnRead != nil && !e.opt.OnRead(n) {
		return false
	}
	return e.bytesRead <= e.opt.MaxReadBytes
}

func (e *engine) prepare() {
	m := e.srv.Manifest
	e.files = map[time.Time][]blackbox.FileEntry{}
	seen := map[string]bool{}
	for _, f := range m.Files {
		if !blackbox.ValidFileName(f.Name) || seen[f.Name] {
			continue
		}
		seen[f.Name] = true
		h := f.Hour.UTC().Truncate(time.Hour)
		f.Hour = h
		e.files[h] = append(e.files[h], f)
		if e.oldest.IsZero() || h.Before(e.oldest) {
			e.oldest = h
		}
	}
	// Recording start: the manifest's creation, else the first run. Hours that end before it were never recorded.
	e.recStart = m.Created.UTC()
	for _, r := range m.Runs {
		if e.recStart.IsZero() || (!r.Start.IsZero() && r.Start.Before(e.recStart)) {
			e.recStart = r.Start.UTC()
		}
	}
	// Housekeeping removals the manifest still remembers (its event list holds at most 200): "removed N file(s), oldest first: A to B".
	for _, ev := range m.Events {
		if ev.Kind != blackbox.EventHousekeeping {
			continue
		}
		i := strings.LastIndex(ev.Detail, ": ")
		if i < 0 {
			continue
		}
		a, b, ok := strings.Cut(ev.Detail[i+2:], " to ")
		if !ok {
			continue
		}
		ha, ok1 := blackbox.HourOfName(strings.TrimSpace(a))
		hb, ok2 := blackbox.HourOfName(strings.TrimSpace(b))
		if ok1 && ok2 && !hb.Before(ha) {
			e.hkRanges = append(e.hkRanges, hourSpan{ha.UTC(), hb.UTC()})
		}
	}
	e.base = e.q.from.Truncate(time.Hour)
	e.nHours = int(e.q.to.Sub(e.base)/time.Hour) + 1
	if e.q.to.Equal(e.base.Add(time.Duration(e.nHours-1) * time.Hour)) {
		e.nHours--
	}
	e.codes = map[cellInfo]uint16{}
	if e.q.needCov {
		e.cells = map[string][]uint16{}
		for _, c := range e.q.collectors {
			e.cells[c] = make([]uint16, e.nHours)
		}
	}
	e.info.ByteBudget = e.opt.MaxReadBytes
}

// absentClass says why an hour with no recording file has none. The first record that proves it wins; with none the hour is reported
// as expired by inference when it is older than the oldest kept file, else as a collection failure. It is never reported as data.
func (e *engine) absentClass(hs time.Time) (status, reason, evidence string) {
	he := hs.Add(time.Hour)
	if !e.recStart.IsZero() && !he.After(e.recStart) {
		return StatusNeverRecorded, "before-recording-started", EvidenceManifest
	}
	for _, r := range e.srv.Manifest.Removed {
		if !hs.Before(r.From) && hs.Before(r.To) {
			return StatusExpired, "removed-by-housekeeping", EvidenceLedger
		}
	}
	for _, r := range e.hkRanges {
		if !hs.Before(r.from) && !hs.After(r.to) {
			return StatusExpired, "removed-by-housekeeping", EvidenceHousekeeping
		}
	}
	for _, g := range e.srv.Manifest.Gaps {
		if g.From.Before(he) && g.To.After(hs) {
			return StatusCollectionFailed, "recorder-gap-" + gapCause(g.Cause), EvidenceManifest
		}
	}
	// The ledger was already kept when this hour could first have been removed (it ends after the ledger began) and it is not in it: it was
	// not removed by this recorder, so it is a failure to record, not an expiry.
	ledgerCovers := !e.srv.Manifest.RemovedSince.IsZero() && !e.srv.Manifest.RemovedSince.After(he)
	if !ledgerCovers && !e.oldest.IsZero() && hs.Before(e.oldest) {
		return StatusExpired, "older-than-oldest-kept-file-no-removal-record", EvidenceInferred
	}
	return StatusCollectionFailed, "no-file-for-hour", EvidenceManifest
}

// gapCause limits a manifest's gap cause to a closed word: the manifest is recorded content and never reaches a reason as it is.
func gapCause(c string) string {
	switch c {
	case blackbox.CauseLate, blackbox.CauseRestart, blackbox.CauseCrash, blackbox.CauseDiskLow:
		return c
	}
	return "other"
}

// hourState is what one hour's reads proved.
type hourState struct {
	listed   bool   // the manifest lists a recording file for the hour
	samples  int    // main samples read in the hour
	fileBad  string // reason word when the listed file could not be read
	cut      bool   // the read stopped inside this hour
	sqlRead  bool   // a SQL read was made
	sqlFiles int
	sqlMiss  int
	sqlDrop  int
	sqlLock  bool
	sqlUnsup bool
	sqlErr   bool
}

type tally struct{ present, content, missing, absent int }

type ref struct {
	t    time.Time
	c    string
	seq  uint64
	run  string
	main int // index in the hour's samples, or -1
	sql  int // index in the hour's SQL samples, or -1
}

// eventLike says whether a collector records occurrences rather than readings: an hour with none of them is "no events", not a gap.
func eventLike(c string) bool {
	if isSQL(c) {
		return bbsql.EventKinds[strings.TrimPrefix(c, sqlPrefix)]
	}
	return hasContent[c] != nil
}

var hostWords = map[string]bool{blackbox.MissingHostSlow: true, blackbox.MissingHostBusy: true, blackbox.MissingHostError: true}
var hostCollectors = map[string]bool{"cpu": true, "memory": true, "disk": true, "network": true, "procs": true}

// absentCollector says whether a sample's Absent list names the collector: the recorder said it does not apply on this PC (BL-1230).
// An old file has no list, so this is false for it and the hour is read as before.
func absentCollector(s *blackbox.Sample, c string) bool {
	for _, w := range s.Absent {
		if w == c {
			return true
		}
	}
	return false
}

// missesCollector says whether a sample's Missing words name the collector.
func missesCollector(s *blackbox.Sample, c string) bool {
	for _, w := range s.Missing {
		switch {
		case w == c:
			return true
		case w == "diskQueue" || w == "diskMs":
			if c == "disk" {
				return true
			}
		case w == "processes":
			if c == "procs" {
				return true
			}
		case hostWords[w]:
			if hostCollectors[c] {
				return true
			}
		}
	}
	return false
}

// hasContent holds, for each event collector of a main sample, whether a sample carries an occurrence of it.
var hasContent = map[string]func(s *blackbox.Sample) bool{
	"events": func(s *blackbox.Sample) bool {
		return s.Events != nil && (len(s.Events.Events) > 0 || s.Events.Lost > 0 || s.Events.Unreadable > 0)
	},
	"dumps": func(s *blackbox.Sample) bool { return s.Dumps != nil && len(s.Dumps.Dumps) > 0 },
}

// contentful says whether a sample that holds the collector also holds something of it.
func contentful(s *blackbox.Sample, c string) bool {
	has := hasContent[c]
	return has == nil || has(s)
}

func (e *engine) run() *Error {
	e.prepare()
	gate := &refusal{}
	e.srv.Source = gate.guard(e.srv.Source)
	defer func() { e.lost = e.lost || gate.err != nil }()
	q := e.q
	startHour := q.readFrom.Truncate(time.Hour)
	for hs := startHour; hs.Before(q.to); hs = hs.Add(time.Hour) {
		if e.stopped != "" {
			break
		}
		if err := e.ctx.Err(); err != nil {
			e.stopped, e.cutHour = ctxStop(err), hs
			break
		}
		if perr := e.hour(hs); perr != nil {
			return perr
		}
		if e.stopped != "" && e.stopped != "page-full" && e.cutHour.IsZero() {
			e.cutHour = hs // this hour was read only in part (or not at all): coverage ends before it
		}
		if e.full && !q.needCov {
			e.stopped = "page-full"
		}
	}
	return nil
}

func ctxStop(err error) string {
	if errors.Is(err, context.DeadlineExceeded) {
		return "time-cap"
	}
	return "cancelled"
}

func (e *engine) hour(hs time.Time) *Error {
	q := e.q
	lo, hi := hs, hs.Add(time.Hour)
	if lo.Before(q.readFrom) {
		lo = q.readFrom
	}
	if hi.After(q.to) {
		hi = q.to
	}
	st := hourState{}
	var samples []blackbox.Sample
	files := e.files[hs]
	st.listed = len(files) > 0
	if q.hasMainWanted && st.listed {
		wr, cerr := clioffline.ReadWindow(e.ctx, e.srv.Source, blackbox.Manifest{Files: files}, clioffline.WindowOptions{
			From: lo, To: hi, AddRead: e.addRead,
			Each: func(s []blackbox.Sample) bool { samples = append(samples, s...); return true },
		})
		if cerr != nil {
			return &Error{Code: CodeBusy, Message: cerr.Message}
		}
		r := wr.Report
		e.info.Files += r.Files
		e.info.Samples += r.Samples
		e.info.Torn = append(e.info.Torn, r.Torn...)
		e.info.Dropped = append(e.info.Dropped, r.Dropped...)
		e.info.Missing = append(e.info.Missing, r.Missing...)
		e.info.Corrupt = append(e.info.Corrupt, r.Corrupt...)
		e.info.Newer = e.info.Newer || r.Newer
		switch {
		case len(r.Missing) > 0:
			st.fileBad = "file-missing-from-store"
		case len(r.Dropped) > 0:
			st.fileBad = "file-unreadable"
		}
		switch {
		case wr.BytesCut || r.Limited:
			e.stopped, st.cut = "byte-budget", true
			if !wr.BytesCut {
				e.stopped = "reader-limit"
			}
		case wr.Interrupted:
			e.stopped, st.cut = ctxStop(e.ctx.Err()), true
		}
		if len(samples) > e.info.PeakSamplesHeld {
			e.info.PeakSamplesHeld = len(samples)
		}
	}
	st.samples = len(samples)

	var sqlSamples []blackbox.SQLSample
	// An hour with no listed file has nothing to open: asking anyway costs a request per hour on a remote Blackbox and spends the time cap.
	if q.hasSQLWanted && st.listed && e.stopped == "" {
		var rep blackbox.SQLReadReport
		var err error
		left := e.opt.MaxReadBytes - e.bytesRead
		if left < 1 {
			left = 1
		}
		sqlSamples, rep, err = blackbox.ReadSQLSamplesLimited(e.ctx, e.srv.Source, lo, hi, q.sqlExtras, left)
		st.sqlRead = true
		// The SQL files count in the same read budgets as the host files (the engine's and the caller's OnRead): a read the budget stopped is
		// told as a byte-budget stop, never as a quiet hour.
		if !e.addRead(rep.BytesRead) || (rep.Limited && rep.BytesRead >= left) {
			e.stopped, st.cut = "byte-budget", true
		}
		switch {
		case err != nil && blackbox.KindOf(err) == blackbox.ReadBusy:
			return &Error{Code: CodeBusy, Message: "Too many Blackbox reads are running at once. Try again in a moment."}
		case err != nil && e.ctx.Err() != nil:
			e.stopped, st.cut = ctxStop(e.ctx.Err()), true
		case err != nil:
			st.sqlErr = true
		}
		s := &e.info.SQL
		s.Files += rep.Files
		s.Samples += rep.Samples
		s.Missing += rep.Missing
		s.Dropped += rep.Dropped
		s.Corrupt += rep.Corrupt
		s.Torn += rep.Torn
		s.NotServed += rep.NotServed
		s.Locked = s.Locked || rep.Locked
		s.Unsupported = s.Unsupported || rep.Unsupported
		s.Limited = s.Limited || rep.Limited
		e.info.Newer = e.info.Newer || rep.Newer
		st.sqlFiles, st.sqlMiss, st.sqlDrop, st.sqlLock, st.sqlUnsup = rep.Files, rep.Missing, rep.Dropped, rep.Locked, rep.Unsupported
	}

	e.lost = e.lost || st.fileBad != "" || st.sqlErr || st.sqlDrop > 0

	// One pass over the hour's readings: tallies for coverage, references for the timeline.
	tal := map[string]*tally{}
	get := func(c string) *tally {
		t := tal[c]
		if t == nil {
			t = &tally{}
			tal[c] = t
		}
		return t
	}
	var refs []ref
	for i := range samples {
		s := &samples[i]
		for _, c := range q.main {
			if missesCollector(s, c) {
				get(c).missing++
			} else if absentCollector(s, c) {
				get(c).absent++
			}
		}
		for _, c := range clioffline.GroupsPresent(s) {
			if !q.wantMain[c] {
				continue
			}
			t := get(c)
			t.present++
			if contentful(s, c) {
				t.content++
				if q.needRows {
					refs = append(refs, ref{t: s.T, c: c, seq: s.Seq, run: s.Run, main: i, sql: -1})
				}
			}
		}
	}
	for i := range sqlSamples {
		c := sqlPrefix + sqlSamples[i].Kind
		if !q.wantSQL[c] {
			continue
		}
		t := get(c)
		t.present++
		t.content++
		if q.needRows {
			refs = append(refs, ref{t: sqlSamples[i].T, c: c, main: -1, sql: i})
		}
	}
	if q.needRows && !e.full {
		e.emit(refs, samples, sqlSamples)
	}
	if e.cells != nil {
		e.record(hs, st, tal)
	}
	return nil
}

// emit puts the hour's references, in order, on the page. Values are built only for rows that are kept.
func (e *engine) emit(refs []ref, samples []blackbox.Sample, sqlSamples []blackbox.SQLSample) {
	sort.SliceStable(refs, func(i, j int) bool {
		a, b := refs[i], refs[j]
		switch {
		case !a.t.Equal(b.t):
			return a.t.Before(b.t)
		case a.c != b.c:
			return a.c < b.c
		case a.seq != b.seq:
			return a.seq < b.seq
		default:
			return a.run < b.run
		}
	})
	for _, r := range refs {
		if e.q.cur != nil && !e.q.cur.rowAfter(r.t.UTC(), e.key, r.c, r.seq, r.run) {
			continue
		}
		if e.full {
			e.hasMore = true
			return
		}
		row := Row{T: r.t.UTC(), Server: e.key, Collector: r.c, Run: r.run, Seq: r.seq}
		mk := e.opt.RecordID
		if mk == nil {
			mk = defaultRecordID
		}
		row.RecordID = mk(e.key, r.c, row.T, r.c+"|"+r.run+"|"+strconv.FormatUint(r.seq, 10))
		if r.main >= 0 {
			row.Values = clioffline.GroupValues(&samples[r.main], r.c)
			maskRowValues(r.c, row.Values)
		} else {
			row.Values = sqlValues(&sqlSamples[r.sql])
		}
		b, _ := json.Marshal(row)
		if len(e.rows) >= e.q.limit || (len(e.rows) > 0 && e.rowBytes+len(b) > e.opt.MaxPageBytes) {
			e.full, e.hasMore = true, true
			return
		}
		e.rows = append(e.rows, row)
		e.rowBytes += len(b)
		e.last = &cursor{Q: e.q.hash, T: row.T, Srv: e.key, C: row.Collector, S: row.Seq, Run: row.Run}
	}
}

// sqlValues is the payload of one SQL sample as a plain map: the figures and enum states the reader decoded (statement text is never in a
// SQLSample: the reader skips that kind).
func sqlValues(s *blackbox.SQLSample) map[string]any {
	out := map[string]any{}
	raw, err := json.Marshal(s)
	if err != nil {
		return out
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.UseNumber()
	var doc map[string]any
	if dec.Decode(&doc) != nil {
		return out
	}
	for k, v := range doc {
		switch k {
		case "T", "Kind":
			continue
		}
		if v == nil {
			continue
		}
		out[k] = v
	}
	return out
}

// record sets every collector's cell for the hour.
func (e *engine) record(hs time.Time, st hourState, tal map[string]*tally) {
	idx := int(hs.Sub(e.base) / time.Hour)
	if idx < 0 || idx >= e.nHours {
		return
	}
	for _, c := range e.q.collectors {
		var status, reason, evidence string
		switch {
		case e.q.restricted[c] != "":
			status, reason, evidence = StatusRestricted, e.q.restricted[c], EvidencePolicy
		case c == qtextCollector:
			status, reason, evidence = StatusRestricted, "statement-text-not-served", EvidencePolicy
		case isSQL(c):
			status, reason, evidence = e.sqlCell(hs, c, st, tal[c])
		default:
			status, reason, evidence = e.mainCell(hs, c, st, tal[c])
		}
		if status == StatusCollectorOff {
			if why, ok := e.opt.Off[c]; ok && why != "" {
				reason, evidence = why, EvidenceConfig
			}
		}
		e.cells[c][idx] = e.intern(status, reason, evidence)
	}
}

func (e *engine) mainCell(hs time.Time, c string, st hourState, t *tally) (string, string, string) {
	if t == nil {
		t = &tally{}
	}
	switch {
	case t.content > 0:
		return StatusData, "", EvidenceSample
	case t.present > 0:
		return StatusNoEvents, "recorded-no-events", EvidenceSample
	case st.samples > 0:
		switch {
		case t.missing > 0:
			return StatusCollectionFailed, "collector-reported-missing", EvidenceSampleMiss
		case st.cut:
			return StatusCollectionFailed, "read-stopped-" + e.stopped, EvidenceReader
		case t.absent > 0:
			return StatusCollectorOff, ReasonNotApplicable, EvidenceSample
		}
		return StatusCollectorOff, "not-in-recorded-samples", EvidenceSample
	case st.listed:
		switch {
		case st.fileBad != "":
			return StatusCollectionFailed, st.fileBad, EvidenceReader
		case st.cut:
			return StatusCollectionFailed, "read-stopped-" + e.stopped, EvidenceReader
		}
		return StatusCollectionFailed, "no-sample-in-hour", EvidenceManifest
	}
	return e.absentClass(hs)
}

func (e *engine) sqlCell(hs time.Time, c string, st hourState, t *tally) (string, string, string) {
	if t != nil && t.content > 0 {
		return StatusData, "", EvidenceSample
	}
	if !st.listed {
		return e.absentClass(hs)
	}
	switch {
	case !st.sqlRead:
		return StatusCollectionFailed, "read-stopped-" + e.stopped, EvidenceReader
	case st.sqlErr:
		return StatusCollectionFailed, "sql-read-failed", EvidenceReader
	case st.sqlLock:
		return StatusRestricted, "sql-folder-locked", EvidenceReader
	case st.sqlUnsup:
		return StatusCollectorOff, "source-has-no-sql", EvidenceReader
	case st.sqlDrop > 0 && st.sqlFiles == 0:
		return StatusCollectionFailed, "sql-file-unreadable", EvidenceReader
	case st.sqlFiles == 0:
		return StatusCollectorOff, "no-sql-file-for-hour", EvidenceReader
	case eventLike(c):
		return StatusNoEvents, "recorded-no-events", EvidenceReader
	}
	return StatusCollectorOff, "kind-not-recorded-in-hour", EvidenceReader
}

// precedence orders the missing words when a collector has no data anywhere in the range: the one that most limits trust comes first.
var precedence = []string{StatusRestricted, StatusCollectionFailed, StatusExpired, StatusNeverRecorded, StatusCollectorOff, StatusNoEvents}

func (e *engine) result() ServerResult {
	info := e.info
	info.BytesRead = e.bytesRead
	info.Stopped = e.stopped
	info.Complete = len(info.Torn) == 0 && len(info.Dropped) == 0 && len(info.Missing) == 0 && len(info.Corrupt) == 0 && !info.Newer &&
		(e.stopped == "" || e.stopped == "page-full") &&
		!e.lost && info.SQL.Dropped == 0 && info.SQL.Corrupt == 0 && info.SQL.Torn == 0 && !info.SQL.Limited && !info.SQL.Locked
	res := ServerResult{Host: e.srv.Host, ID: e.srv.ID, Status: StatusData, Read: info}
	if !e.oldest.IsZero() {
		t := e.oldest
		res.RetainedFrom = &t
	}
	if e.q.needCov && !e.cutHour.IsZero() {
		// The read stopped before the end of the range: coverage reaches coverageTo only. The rest was not read, which says nothing about the
		// recording, so it is not claimed with any status word; asking again from coverageTo gives it.
		t := e.cutHour
		if t.Before(e.q.from) {
			t = e.q.from
		}
		res.CoverageTo = &t
		if !t.After(e.q.from) {
			// Not even the first hour could be read in full: there is no coverage to give, and the server could not be read this time.
			res.Status, res.Reason, res.Evidence = StatusCollectionFailed, "read-stopped-"+e.stopped, EvidenceReader
		}
	}
	if e.q.needCov && res.Status == StatusData {
		for _, c := range e.q.collectors {
			res.Coverage = append(res.Coverage, e.coverageOf(c))
		}
	}
	res.Complete = info.Complete
	for _, cv := range res.Coverage {
		for _, sp := range cv.Spans {
			if sp.Status == StatusCollectionFailed || sp.Status == StatusExpired || sp.Status == StatusNeverRecorded {
				res.Complete = false
			}
		}
	}
	return res
}

func (e *engine) coverageOf(c string) Coverage {
	cells := e.cells[c]
	stopReason := "read-stopped-" + e.stopped
	var spans []HistorySpan
	for i := 0; i < e.nHours; i++ {
		hs := e.base.Add(time.Duration(i) * time.Hour)
		if !e.cutHour.IsZero() && !hs.Before(e.cutHour) {
			break // not read in full: see ServerResult.CoverageTo
		}
		from, to := hs, hs.Add(time.Hour)
		if from.Before(e.q.from) {
			from = e.q.from
		}
		if to.After(e.q.to) {
			to = e.q.to
		}
		if !to.After(from) {
			continue
		}
		var ci cellInfo
		if cells[i] == 0 {
			ci = cellInfo{StatusCollectionFailed, stopReason, EvidenceReader}
		} else {
			ci = e.table[cells[i]-1]
		}
		if n := len(spans); n > 0 && spans[n-1].Status == ci.status && spans[n-1].Reason == ci.reason && spans[n-1].Evidence == ci.evidence && spans[n-1].To.Equal(from) {
			spans[n-1].To = to
			continue
		}
		spans = append(spans, HistorySpan{From: from, To: to, Status: ci.status, Reason: ci.reason, Evidence: ci.evidence})
	}
	cov := Coverage{Collector: c, Spans: spans, Complete: e.cutHour.IsZero()}
	hasData := false
	have := map[string]bool{}
	for _, s := range spans {
		have[s.Status] = true
		if s.Status == StatusData {
			hasData = true
		}
		if s.Status != StatusData && s.Status != StatusNoEvents {
			cov.Complete = false
		}
	}
	switch {
	case hasData:
		cov.Status = StatusData
	default:
		for _, p := range precedence {
			if have[p] {
				cov.Status = p
				break
			}
		}
	}
	return cov
}
