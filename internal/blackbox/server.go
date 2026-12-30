package blackbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// TimeHeader carries the recorder's clock on every answer. A reader compares it
// with its own clock for the "Clock differs" check (more than 1 s).
const TimeHeader = "X-Blackbox-Time"

// Limits on what remote readers can ask of the recorder.
const (
	maxConcurrent = 8
	failWindow    = time.Minute
	maxFailures   = 5
	maxTrackedIPs = 1024 // addresses kept in the failure table
	// maxHeaderBytes: a reader sends a path and one key header.
	maxHeaderBytes = 8 << 10
	// maxConnections: open connections at once, so idle ones cannot starve readers (SEC-12).
	maxConnections = 32
	// maxConnectionsPerAddr: open connections from one address, inside the total,
	// so one host (or one local account) cannot fill every slot and shut out the
	// real reader (SEC-FIX-12).
	maxConnectionsPerAddr = 8
)

// StatusDoc is the answer of /status. Every answer carries Time.
type StatusDoc struct {
	Format          int        `json:"format"`
	Time            time.Time  `json:"time"`
	Name            string     `json:"name"`
	Version         string     `json:"version"`
	Host            string     `json:"host"`
	State           string     `json:"state"`
	Run             string     `json:"run"`
	IntervalSeconds int        `json:"intervalSeconds"`
	Started         time.Time  `json:"started"`
	FirstSample     *time.Time `json:"firstSample,omitempty"`
	LastSample      *time.Time `json:"lastSample,omitempty"`
	Samples         int        `json:"samples"`
	Files           int        `json:"files"`
	Bytes           int64      `json:"bytes"`
	Gaps            int        `json:"gaps"`
	FreePercent     *float64   `json:"freePercent,omitempty"`
	MinFreePercent  int        `json:"minFreePercent"`
	KeepDays        int        `json:"keepDays"`
	MaxGB           float64    `json:"maxGB"`
	ManifestOK      bool       `json:"manifestOK"`
	WriteOK         bool       `json:"writeOK"`
	Probe           Probe      `json:"probe"`
	SQL             SQLStatus  `json:"sql"`
	// Capabilities names what this recorder can do beyond the base set (RecorderCapabilities). An older recorder has none.
	Capabilities []string `json:"capabilities,omitempty"`
	// Update is the self-update state; absent from a Blackbox that does not report it.
	Update *UpdateStatus `json:"update,omitempty"`
	// Disks is the per-drive rows of the Disk space card (FID-22). Present only when blackbox.json has "diskDrives", so a
	// Blackbox that was never given a selection answers exactly as before. A recorder without CapDiskDrives never sends it.
	Disks *DiskStatus `json:"disks,omitempty"`
	// AutoSnapshots is the bundles the recorder made by itself, or did not make and why (autosnapshot.go). Absent when no
	// trigger is on and none was ever made.
	AutoSnapshots *AutoSnapshotStatus `json:"autoSnapshots,omitempty"`
}

// SQLStatus is the only SQL information /status carries (review C11): the four
// fields the SQL runner writes to <folder>\sql\status.json. No instance name,
// server version or error text ever crosses the plain-HTTP endpoint, and no SQL
// sample data is served at all (C12).
type SQLStatus struct {
	Enabled  bool       `json:"enabled"`
	State    string     `json:"state"`
	LastOK   *time.Time `json:"lastOK,omitempty"`
	Failures int        `json:"failures"`
	// Reason is the closed-set word of the last failed connect (BL-811, bbsql.FailReasons). It is read for `sql-status` only: it is
	// never written to /status, so the plain-HTTP document keeps its four fields.
	Reason string `json:"-"`
	// Code (a fixed bbsql Code*) and FailedAt (UTC) describe the same last failure; read for `sql-status` only, like Reason.
	Code     string     `json:"-"`
	FailedAt *time.Time `json:"-"`
	// Note is the fixed rights warning (a bbsql.RightsWarning sentence) while the login is wider than the recorder needs; recording
	// goes on. Read for `sql-status` and `status` only, like Reason, and kept only when it is one of the fixed sentences.
	Note string `json:"-"`
	// SettingsFallback says the SQL service started on the last-known-good settings (BL-1104). Local readers only, like Reason.
	SettingsFallback bool `json:"-"`
	// LOCAL diagnostic only: never part of fixed public HTTP /status.
	CrashReport *bbsql.CrashReport `json:"-"`
}

// ServerOptions wire the status server.
type ServerOptions struct {
	Store    *Store
	Recorder *Recorder
	Config   Config
	Keys     *KeyCheck
	Now      func() time.Time
	// Update reports the self-update state in /status; nil leaves it out.
	Update func() *UpdateStatus
	// Diag is the diagnostics log served at /diag. Optional.
	Diag *DiagLog
	// Sources is the sources manifest served at /sources; nil or false before the first look answers 404.
	Sources func() (SourcesDoc, bool)
}

// Server is the status HTTP server. Reading is allowed only with the read key;
// the one page without a key is "/", and only from this PC.
type Server struct {
	o   ServerOptions
	now func() time.Time
	srv *http.Server
	sem chan struct{}

	mu    sync.Mutex
	fails map[string][]time.Time
}

// NewServer builds the server. It does not listen.
func NewServer(o ServerOptions) *Server {
	if o.Now == nil {
		o.Now = time.Now
	}
	s := &Server{o: o, now: o.Now, sem: make(chan struct{}, maxConcurrent), fails: map[string][]time.Time{}}
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleRoot)
	mux.HandleFunc("/status", s.guard(s.handleStatus))
	mux.HandleFunc("/manifest", s.guard(s.handleManifest))
	mux.HandleFunc("/diag", s.guard(s.handleDiag))
	mux.HandleFunc("/sources", s.guard(s.handleSources))
	mux.HandleFunc("/files", s.guard(s.handleFiles))
	mux.HandleFunc("/files/", s.guard(s.handleFile))
	mux.HandleFunc("/sql/files/", s.guard(s.handleSQLFile))
	// WriteTimeout bounds how long a stalled client can hold a recording file
	// open (an open file cannot be removed by housekeeping on Windows). Reads
	// answer ranges, so a reader that is cut off resumes where it stopped.
	s.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 2 * time.Minute, IdleTimeout: 30 * time.Second, MaxHeaderBytes: maxHeaderBytes}
	return s
}

// Handler is the HTTP handler, for tests.
func (s *Server) Handler() http.Handler { return s.srv.Handler }

// Listen opens the port. It is separate from Serve so that a busy port is an
// error the caller sees at start, not a message lost inside a goroutine.
func Listen(bind string, port int) (net.Listener, error) {
	return net.Listen("tcp", net.JoinHostPort(bind, strconv.Itoa(port)))
}

// Serve answers on ln until Shutdown.
func (s *Server) Serve(ln net.Listener) error {
	err := s.srv.Serve(newLimitListener(ln, maxConnections, maxConnectionsPerAddr))
	if err == http.ErrServerClosed {
		return nil
	}
	return err
}

// Shutdown stops the server, waiting for open requests until ctx ends.
func (s *Server) Shutdown(ctx context.Context) error { return s.srv.Shutdown(ctx) }

// crossSite says whether a browser marked the request as coming from another site.
func crossSite(secFetchSite string) bool {
	switch strings.ToLower(strings.TrimSpace(secFetchSite)) {
	case "cross-site", "same-site":
		return true
	}
	return false
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func isLoopback(r *http.Request) bool {
	ip := net.ParseIP(clientIP(r))
	return ip != nil && ip.IsLoopback()
}

func (s *Server) stamp(w http.ResponseWriter) time.Time {
	t := s.now().UTC()
	w.Header().Set(TimeHeader, t.Format(time.RFC3339Nano))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	return t
}

func (s *Server) writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) errorJSON(w http.ResponseWriter, code int, msg string) {
	s.writeJSON(w, code, map[string]any{"format": FormatVersion, "time": s.now().UTC(), "error": msg})
}

// throttled says whether ip has failed too often in the last minute.
func (s *Server) throttled(ip string, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := s.fails[ip][:0]
	for _, t := range s.fails[ip] {
		if now.Sub(t) < failWindow {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(s.fails, ip)
	} else {
		s.fails[ip] = kept
	}
	return len(kept) >= maxFailures
}

func (s *Server) fail(ip string, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, known := s.fails[ip]; !known && len(s.fails) >= maxTrackedIPs {
		s.evictLocked(now)
	}
	s.fails[ip] = append(s.fails[ip], now)
}

// evictLocked makes room in the failure table. Addresses whose failures are all
// outside the window go first. If the table is still full, the address with the
// fewest recent failures goes (the oldest of those on a tie), so a spray of
// one-off addresses pushes out other one-off addresses and never an address that
// is locked out.
func (s *Server) evictLocked(now time.Time) {
	for ip, ts := range s.fails {
		if len(ts) == 0 || now.Sub(ts[len(ts)-1]) >= failWindow {
			delete(s.fails, ip)
		}
	}
	if len(s.fails) < maxTrackedIPs {
		return
	}
	victim, n, last := "", 0, time.Time{}
	for ip, ts := range s.fails {
		l := ts[len(ts)-1]
		if victim == "" || len(ts) < n || (len(ts) == n && l.Before(last)) {
			victim, n, last = ip, len(ts), l
		}
	}
	delete(s.fails, victim)
}

// guard wraps a handler with method, key, throttle and concurrency checks.
func (s *Server) guard(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		servedRequests.Add(1)
		now := s.stamp(w)
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			s.errorJSON(w, http.StatusMethodNotAllowed, "read only: GET and HEAD only")
			return
		}
		// A page in a browser must never be able to read this (SEC-09): readers are
		// programs, which send neither header.
		if r.Header.Get("Origin") != "" || crossSite(r.Header.Get("Sec-Fetch-Site")) {
			s.errorJSON(w, http.StatusForbidden, "this endpoint is for the Unravis program, not for a web page")
			return
		}
		ip := clientIP(r)
		given := r.Header.Get(KeyHeader)
		keyOK := s.o.Keys != nil && s.o.Keys.Check(given)
		// The key is checked first (SEC-09): somebody who sprays wrong keys from the
		// reader's address locks out the wrong keys, never the right one. The
		// throttle only changes the answer to 429; it does not slow guessing down,
		// which the length of the key (160 bits) does (SEC-FIX-14). A request with
		// no key at all is not a guess and is not counted.
		if !keyOK {
			if s.throttled(ip, now) {
				w.Header().Set("Retry-After", "60")
				s.errorJSON(w, http.StatusTooManyRequests, "too many wrong keys from this address; wait a minute")
				return
			}
			if given != "" {
				s.fail(ip, now)
			}
			s.errorJSON(w, http.StatusUnauthorized, "the read key is missing or wrong")
			return
		}
		select {
		case s.sem <- struct{}{}:
			defer func() { <-s.sem }()
		default:
			w.Header().Set("Retry-After", "5")
			s.errorJSON(w, http.StatusServiceUnavailable, "busy: too many readers at once")
			return
		}
		h(w, r)
	}
}

func (s *Server) handleRoot(w http.ResponseWriter, r *http.Request) {
	s.stamp(w)
	if r.URL.Path != "/" || !isLoopback(r) {
		http.NotFound(w, r)
		return
	}
	st := s.o.Recorder.Status(s.now())
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("Unravis Blackbox " + s.o.Config.Name + ": " + st.State + "\n" +
		"Read the status with the read key in the " + KeyHeader + " header: /status, /manifest, /files, /files/<name>.\n"))
}

// sqlStatusMaxAge is the documented freshness rule (W8-04): the SQL runner
// rewrites status.json on EVERY tick, and the longest tick interval is the C7
// back-off cap of 15 minutes. 20 minutes = that cap plus a 5-minute margin, so
// a file older than this (or implausibly far in the future) means the SQL
// service is no longer updating it — stopped, removed or crashed — and /status
// reports off instead of trusting an old enabled:true record forever. The
// file's modification time is the heartbeat; it is private metadata, and the
// public field set stays exactly the four C11 fields.
const sqlStatusMaxAge = 20 * time.Minute

// sqlStatusMaxBytes bounds the status file BEFORE any allocation (W8-04).
const sqlStatusMaxBytes = 4096

// readSQLStatus reads the SQL runner's status file best-effort: one small file
// read per /status, on demand, no goroutine. Missing, unreadable, non-regular,
// oversized, stale, malformed or inconsistent means the WHOLE off object, never
// an error answer and never a partial record (W8-04). The size is bounded
// BEFORE any allocation: Stat refuses an oversized file up front and the read
// itself is capped at sqlStatusMaxBytes+1, so a corrupt/oversized status file
// can never make /status allocate the whole file (W12-04). The document is
// validated in full: required fields present, exactly one JSON value
// (trailing data or delimiters refused), nonnegative failures, a whitelisted
// state, enabled agreeing with state, and a non-zero lastOK when present. No
// instance name, version or error text can leak through the file: only the
// fields named below are ever copied out.
// A key this reader does not know is IGNORED, never copied and never a reason
// to blank the record (BL-630 review round 3). The runner adds keys to this
// file as it grows (slowReads and lastSlowAt for BL-812, crashReport for
// BL-630), and a reader that refused the whole file for each one reported a
// working SQL service as off - which the CLI turns into "unknown". A known
// key with a value of the wrong type still blanks the record.
// slowReads and lastSlowAt (BL-812) are parsed and range-checked, not blanking
// the record: the runner writes them, so a strict parser that did not know them
// would report the whole SQL status off. An out-of-range value (a negative
// count, a zero or a future time - the last one is what a clock step back after
// a statement timeout leaves) is DROPPED and the record is kept, exactly as the
// optional fields below are. The optional crashReport (BL-630) is dropped when
// it fails bbsql.ValidCrashReport; it never blanks the record.
func readSQLStatus(folder string, now time.Time) SQLStatus {
	off := SQLStatus{State: "off"}
	path := filepath.Join(SQLDataDir(folder), "status.json")
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() {
		return off
	}
	f, err := os.Open(path)
	if err != nil {
		return off
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > sqlStatusMaxBytes {
		return off
	}
	if age := now.Sub(fi.ModTime()); age > sqlStatusMaxAge || age < -sqlStatusMaxAge {
		return off
	}
	data, err := io.ReadAll(io.LimitReader(f, sqlStatusMaxBytes+1))
	if err != nil || len(data) > sqlStatusMaxBytes {
		return off
	}
	// Pointer fields make a MISSING required field detectable; json.Unmarshal
	// into the value struct would silently default it.
	var p struct {
		Enabled     *bool              `json:"enabled"`
		State       *string            `json:"state"`
		LastOK      *time.Time         `json:"lastOK"`
		Failures    *int               `json:"failures"`
		Reason      *string            `json:"reason"` // BL-811, optional; an old file has none
		Code        *string            `json:"code"`
		FailedAt    *time.Time         `json:"failedAt"`
		Note        *string            `json:"note"` // optional: rights warning, additive
		SlowReads   *int               `json:"slowReads"`
		LastSlowAt  *time.Time         `json:"lastSlowAt"`
		CrashReport *bbsql.CrashReport `json:"crashReport"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&p); err != nil {
		return off
	}
	// A second decode must hit EOF: dec.More() alone accepts a trailing
	// delimiter after a complete object.
	if err := dec.Decode(new(json.RawMessage)); err != io.EOF {
		return off
	}
	if p.Enabled == nil || p.State == nil || p.Failures == nil {
		return off
	}
	// The crash report is an OPTIONAL local diagnostic, like the note and the reason below: one that fails its own
	// validation is dropped and the rest of the record is kept. Blanking the whole SQL status because of a local
	// diagnostic would let a clock that stepped back (or a damaged report) turn the recording status off - the
	// mirror of "any inability to prove privacy disables capture, not SQL recording". Nothing from the dropped
	// report reaches a reader: ValidCrashReport is still the only gate that lets one through at all.
	var crash *bbsql.CrashReport
	if bbsql.ValidCrashReport(p.CrashReport, now) {
		crash = p.CrashReport
	}
	// slowReads and lastSlowAt are never published (they are not fields of SQLStatus); the strict parser only has to KNOW
	// the keys the runner writes, or the recorder's own file would blank its own SQL section. An out-of-range value is
	// therefore dropped here and the record survives - a clock that stepped back after a statement timeout must not turn
	// the recorder's own SQL section to "off", the same rule the optional fields above follow.
	if p.SlowReads != nil && *p.SlowReads < 0 {
		p.SlowReads = nil
	}
	if p.LastSlowAt != nil && (p.LastSlowAt.IsZero() || p.LastSlowAt.After(now.Add(time.Minute))) {
		p.LastSlowAt = nil
	}
	st := SQLStatus{Enabled: *p.Enabled, State: *p.State, LastOK: p.LastOK, Failures: *p.Failures, CrashReport: crash}
	if st.Failures < 0 {
		return off
	}
	switch st.State {
	case "on", "backing-off", "auto-off", "denied", "off":
	default:
		return off
	}
	// enabled must agree with state: only on/backing-off are enabled; a
	// latched or off record can never advertise enabled:true.
	if st.Enabled != (st.State == "on" || st.State == "backing-off") {
		return off
	}
	if st.LastOK != nil && st.LastOK.IsZero() {
		return off
	}
	// The note is a courtesy too: only one of the fixed sentences, and only while the reader is enabled.
	if st.Enabled && p.Note != nil && bbsql.ValidRightsNote(*p.Note) {
		st.Note = *p.Note
	}
	// The reason is a courtesy: a word outside the closed set, or one that does not fit the state, is dropped and the rest of the
	// record is kept (an old or odd reason must never blank the SQL status).
	if st.State == "backing-off" || st.State == "auto-off" || st.State == "denied" {
		if p.Reason != nil && bbsql.ValidReason(*p.Reason) {
			st.Reason = *p.Reason
		}
		if p.Code != nil && bbsql.ValidCode(*p.Code) {
			st.Code = *p.Code
		}
		if p.FailedAt != nil && !p.FailedAt.IsZero() && !p.FailedAt.After(now.Add(time.Minute)) {
			t := p.FailedAt.UTC()
			st.FailedAt = &t
		}
	}
	return st
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	now := s.now().UTC()
	doc := BuildStatusDoc(now, s.o.Config, s.o.Store.Manifest(), s.o.Recorder.Status(now), s.o.Store.ManifestWritable())
	if s.o.Update != nil {
		doc.Update = s.o.Update()
	}
	s.writeJSON(w, http.StatusOK, doc)
}

// BuildStatusDoc is the one place the /status document is put together, shared by the HTTP handler and the offline
// `unravis-blackbox status`. The caller adds Update, which only a running recorder knows.
func BuildStatusDoc(now time.Time, cfg Config, m Manifest, st RecorderStatus, manifestOK bool) StatusDoc {
	doc := StatusDoc{
		Format: FormatVersion, Time: now, Name: cfg.Name, Version: m.Version, Host: m.Host,
		State: st.State, Run: st.RunID, IntervalSeconds: cfg.IntervalSeconds, Started: st.Started,
		FirstSample: m.FirstSample, LastSample: m.LastSample,
		Samples: m.SampleCount(), Files: len(m.Files), Bytes: m.TotalBytes(), Gaps: len(m.Gaps),
		MinFreePercent: cfg.MinFreePercent, KeepDays: cfg.KeepDays, MaxGB: cfg.MaxGB,
		ManifestOK: manifestOK, WriteOK: st.WriteOK, Probe: Probe{Enabled: false},
		SQL: readSQLStatus(cfg.Folder, now), Capabilities: RecorderCapabilities(),
	}
	if st.FreeKnown {
		p := st.FreePercent
		doc.FreePercent = &p
	}
	doc.Disks = st.Disks
	doc.AutoSnapshots = ReadAutoSnapshots(cfg)
	return doc
}

// handleDiag serves the newest part of the diagnostics log as plain text.
func (s *Server) handleDiag(w http.ResponseWriter, r *http.Request) {
	b := s.o.Diag.Tail(DiagTailBytes)
	if len(b) == 0 {
		s.errorJSON(w, http.StatusNotFound, "no diagnostics log yet")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write(b)
}

// handleSources serves the sources manifest (where the logs of this server are). Paths and counts only.
func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	if s.o.Sources != nil {
		if doc, ok := s.o.Sources(); ok {
			s.writeJSON(w, http.StatusOK, doc)
			return
		}
	}
	s.errorJSON(w, http.StatusNotFound, "no sources manifest yet")
}

func (s *Server) handleManifest(w http.ResponseWriter, r *http.Request) {
	s.writeJSON(w, http.StatusOK, map[string]any{"format": FormatVersion, "time": s.now().UTC(), "manifest": s.o.Store.Manifest()})
}

func (s *Server) handleFiles(w http.ResponseWriter, r *http.Request) {
	m := s.o.Store.Manifest()
	s.writeJSON(w, http.StatusOK, map[string]any{"format": FormatVersion, "time": s.now().UTC(), "files": m.Files, "current": s.o.Store.CurrentFile()})
}

// errRecordingRefused is the fixed refusal for a recording entry that fails
// containment: a link/junction/reparse alias, a non-regular object, or a root
// that is itself a link. It never carries a path or provider text (handoff §3).
var errRecordingRefused = errors.New("recording entry refused")

// openRecordingFile opens one recording entry inside dir under a handle-based,
// race-resistant containment/no-follow policy (W12-05, SEC-4):
//
//   - The root must be a real directory, never a symlink/junction: os.OpenRoot
//     follows links in the root name, so a reparse root is refused before it is
//     pinned (Lstat, not Stat — no following).
//   - The root is then pinned as a directory HANDLE (os.OpenRoot). Substituting
//     an ancestor of dir after this point cannot redirect the open: the handle
//     keeps referencing the original directory.
//   - The entry is opened RELATIVE to that handle (Root.Open), which enforces
//     containment of the path on BOTH platforms: no component may escape the
//     root and absolute link targets are refused. Containment is not no-follow:
//     a relative link to another file in the same folder was measured on this
//     Windows host being followed to that file's bytes, so neither the Windows
//     open nor the Unix one is relied on to refuse a reparse point.
//   - No-follow on the FINAL component is this function's own guard, on every
//     platform: root.Lstat on the same pinned root refuses a symlink or
//     irregular entry even when its target is a regular file inside the folder,
//     and os.SameFile ties that Lstat to the opened handle's Stat, so an entry
//     substituted between open and stat is refused, never served under an
//     alias. Any Lstat/Stat error fails closed.
//   - The FINAL object is checked on the opened handle (never the path): it
//     must be a regular file, so directories, devices and pipes are refused
//     even when they carry a valid recording basename.
//
// The caller still owns basename/shape validation and the read-key guard; this
// only adds filesystem containment underneath them.
func openRecordingFile(dir, name string) (*os.File, error) {
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || IsLinkAt(fi.Mode(), dir, "") {
		return nil, errRecordingRefused
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	li, err := root.Lstat(name)
	if err != nil {
		f.Close()
		return nil, err
	}
	if IsLinkAt(li.Mode(), dir, name) {
		f.Close()
		return nil, errRecordingRefused
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if !IsPlainFileAt(st.Mode(), dir, name) || !os.SameFile(li, st) {
		f.Close()
		return nil, errRecordingRefused
	}
	return f, nil
}

// handleFile serves one recording file. Only names that are recording files are
// served; a path, a snapshot or the manifest is never reachable this way. The
// open is handle-based and no-follow (W12-05): a valid basename that is a
// filesystem link, or sits under a substituted ancestor, is refused instead of
// being followed out of the recordings folder.
func (s *Server) handleFile(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/files/")
	// A per-minute summary (BL-1009) is served by its own name, under the same guard and the same no-follow open.
	if (!ValidFileName(name) && !ValidSummaryName(name)) || name != filepath.Base(name) {
		s.errorJSON(w, http.StatusNotFound, "no such recording file")
		return
	}
	f, err := openRecordingFile(s.o.Store.Dir(), name)
	if err != nil {
		s.errorJSON(w, http.StatusNotFound, "no such recording file")
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		s.errorJSON(w, http.StatusInternalServerError, "cannot read the file")
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	// ServeContent answers ranges, so a reader can resume or tail the open file.
	http.ServeContent(w, r, name, st.ModTime(), f)
}

// handleSQLFile serves one hourly SQL sample file from <recordings>\sql. That folder is locked to
// SYSTEM, Administrators and the SQL service account, so an ordinary reader cannot open it; this
// recorder (LocalSystem) can, and hands the file to a holder of the read key. The same guard,
// containment and name rules apply as for a recording file, and the name must be exactly a SQL
// sample file name: no path, no other file of the folder (state.json, status.json) is reachable.
// The files hold numbers, enum states and validated wait types only (C9).
func (s *Server) handleSQLFile(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/sql/files/")
	if !ValidSQLFileName(name) || name != filepath.Base(name) {
		s.errorJSON(w, http.StatusNotFound, "no such SQL sample file")
		return
	}
	f, err := openRecordingFile(SQLDataDir(s.o.Store.Dir()), name)
	if err != nil {
		s.errorJSON(w, http.StatusNotFound, "no such SQL sample file")
		return
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		s.errorJSON(w, http.StatusInternalServerError, "cannot read the file")
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	http.ServeContent(w, r, name, st.ModTime(), f)
}

// limitListener caps the connections open at once, and the ones open from one
// address. A connection past either cap is closed straight away rather than
// queued, so a flood of idle connections cannot keep the real reader waiting
// (SEC-12, SEC-FIX-12).
type limitListener struct {
	net.Listener
	slots   chan struct{}
	perAddr int
	mu      sync.Mutex
	byAddr  map[string]int
}

// newLimitListener allows max open connections, at most perAddr of them from
// one remote address (perAddr 0 or more than max means only the total applies).
func newLimitListener(ln net.Listener, max, perAddr int) net.Listener {
	if perAddr <= 0 || perAddr > max {
		perAddr = max
	}
	return &limitListener{Listener: ln, slots: make(chan struct{}, max), perAddr: perAddr, byAddr: map[string]int{}}
}

// addrKey is the remote host without the port.
func addrKey(a net.Addr) string {
	if a == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(a.String())
	if err != nil {
		return a.String()
	}
	return host
}

func (l *limitListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		key := addrKey(c.RemoteAddr())
		l.mu.Lock()
		if l.byAddr[key] >= l.perAddr {
			l.mu.Unlock()
			c.Close()
			continue
		}
		select {
		case l.slots <- struct{}{}:
			l.byAddr[key]++
			l.mu.Unlock()
			return &limitConn{Conn: c, release: func() {
				l.mu.Lock()
				if l.byAddr[key]--; l.byAddr[key] <= 0 {
					delete(l.byAddr, key)
				}
				l.mu.Unlock()
				<-l.slots
			}}, nil
		default:
			l.mu.Unlock()
			c.Close()
		}
	}
}

type limitConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *limitConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.release)
	return err
}
