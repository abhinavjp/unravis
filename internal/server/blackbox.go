package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
	"api-audit-explorer/internal/blackbox/statuscards"
	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/correlate"
	"api-audit-explorer/internal/discover"
	"api-audit-explorer/internal/discover/configparse"
	"api-audit-explorer/internal/investigate"
	"api-audit-explorer/internal/keeper"
	"api-audit-explorer/internal/sealedfile"
	"api-audit-explorer/internal/stall"
)

// Blackbox in Unravis (P9). The saved list (sealed, with read keys), the add flow,
// the this-PC actions and the host reading that feeds Step 9. Unravis only reads a
// Blackbox. The read key goes from the sealed list into the request header of the
// code that reads, and nowhere else: not into an answer, a log line, a case file
// or an export. A case that uses a Blackbox carries its name as a label only.

// BlackboxStore is the saved list. *bbsaved.Store is the real one.
type BlackboxStore interface {
	List() ([]bbsaved.Entry, error)
	Get(id string) (bbsaved.Entry, error)
	Find(canon, recHost, recName string) (bbsaved.Entry, bool)
	Add(in bbsaved.AddInput) (bbsaved.Entry, error)
	SetThisPC(id string, thisPC bool) error
	SetKey(id, key string) error
	SetRecorder(id, host, name string) error
	Remove(id string) error
	Key(id string) (string, error)
}

// BlackboxPC changes the Blackbox on this PC. *blackbox.ThisPC is the real one;
// tests and the demo give fakes, so no service is touched.
type BlackboxPC interface {
	Install(ctx context.Context, cfg blackbox.Config) (blackbox.InstallOutcome, error)
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
	Apply(ctx context.Context, cfg blackbox.Config) (blackbox.ApplyOutcome, error)
	// ApplyKeep is Apply that the helper refuses unless the installed settings still equal cfg (the doctor's "save again" fix).
	ApplyKeep(ctx context.Context, cfg blackbox.Config) (blackbox.ApplyOutcome, error)
	Remove(ctx context.Context, name string, deleteRecordings bool, confirmName string) (blackbox.RemoveOutcome, error)
	Snapshot(ctx context.Context) (blackbox.SnapshotOutcome, error)
	// Bundle saves the last 2 hours of the recorder's own notes into one zip, with Windows approval (BL-AUD-086).
	Bundle(ctx context.Context) (blackbox.BundleOutcome, error)
	Update(ctx context.Context) (blackbox.UpdateOutcome, error)
	// SetupSQL turns SQL collection on (one prompt); ClearSQLLogin deletes the saved SQL login.
	SetupSQL(ctx context.Context, loginFile, loginSHA string, windows, enable bool) (blackbox.SQLSetupOutcome, error)
	EnableSQL(ctx context.Context) (blackbox.SQLSetupOutcome, error)
	RepairService(ctx context.Context) (blackbox.RepairOutcome, error)
	RepairSQLService(ctx context.Context) (blackbox.RepairOutcome, error)
	ClearSQLLogin(ctx context.Context) error
	// SetupSQLHandover is SetupSQL for a saved login the key keeper holds: the helper fetches it from the keeper by the one-time id, so
	// no file is made and the login never reaches this process.
	SetupSQLHandover(ctx context.Context, handoverID, keeperPipe string, enable bool) (blackbox.SQLSetupOutcome, error)
	// SetRedisPassword has the helper fetch the Redis credential the key keeper holds by the one-time id, test it and save it sealed;
	// ClearRedisPassword deletes the saved one. Only the id and the pipe name reach the helper.
	SetRedisPassword(ctx context.Context, handoverID, keeperPipe string, tl blackbox.RedisTLS) error
	ClearRedisPassword(ctx context.Context) error
	// RunMongoCredential tests or saves a Mongo login using a keeper or private-pipe handover.
	RunMongoCredential(ctx context.Context, req blackbox.HelperRequest) (blackbox.HelperAnswer, error)
	ClearMongoCredentials(ctx context.Context) error
	// SetRedisPasswordPipe is for a PC with no key keeper: the typed login goes to the
	// helper over a one-time private pipe the app serves, never by file, command line or environment. delivered says the helper took it.
	SetRedisPasswordPipe(ctx context.Context, user, password string, tl blackbox.RedisTLS) (delivered bool, err error)
}

// BlackboxDeps wires the Blackbox pages. Only Store is required; a missing ThisPC
// turns the this-PC actions off, a missing Scan means nothing is found on this PC,
// and a missing Program means a pack cannot be built.
type BlackboxDeps struct {
	Store   BlackboxStore
	ThisPC  BlackboxPC
	Scan    func() (blackbox.LocalFound, error)
	Program blackbox.ProgramSource
	// ProgramVersion is the version of the unravis-blackbox.exe that ships with
	// Unravis ("" when it cannot be told). With the version the installed recorder
	// reports it decides whether an update is offered. nil makes no claim.
	ProgramVersion func() string
	// Open builds the reader of one place. nil uses the real folder and URL readers.
	Open func(loc blackbox.Location, key string) blackbox.Source
	// DetectTargets lists this PC's IIS app pools and running services for the
	// install wizard, with each source's own detection state. nil uses the real
	// detection (Windows only). Tests give a fake.
	DetectTargets func() bbTargetsDetection
	Now           func() time.Time
	// LocalNames lists the names and addresses this PC answers to, so an entry
	// added by an address or a share still counts as the Blackbox on this PC.
	// nil uses the real ones (blackbox.LocalNames).
	LocalNames func() []string
	// SQLStatus returns what `unravis-blackbox sql-status --json` prints for the recorder installed on this PC. It only reads. nil
	// means the recorder's SQL state is not asked for and the this-PC answer carries no sqlState.
	SQLStatus func(ctx context.Context) ([]byte, error)
	// Doctor returns what `unravis-blackbox doctor --json` prints for the recorder installed on this PC. It only reads. nil means the
	// route answers "not available in this build".
	Doctor func(ctx context.Context) ([]byte, error)
	// DoctorOnly runs `unravis-blackbox doctor --json --only <ids>` for a subset of checks.
	// nil (or ErrDoctorOnlyUnsupported) falls back to Doctor and filters the returned checks server-side.
	DoctorOnly func(ctx context.Context, ids []string) ([]byte, error)
	// RedisStatus returns what `unravis-blackbox redis-status --json` prints. It only reads. nil means the recorder's Redis state is not
	// asked for and the this-PC answer carries no redisState.
	RedisStatus func(ctx context.Context) ([]byte, error)
	// MongoStatus returns what `unravis-blackbox mongo-status --json` prints. It only reads. nil means the recorder's Mongo state is not
	// asked for and the this-PC answer carries no mongoState.
	MongoStatus func(ctx context.Context) ([]byte, error)
	// SetupRecordPath is the sealed file where the app keeps what the person set up (the SQL server and login name, the Mongo user; never a
	// password). Empty means no record is kept and no name is shown. SetupProtector seals it; nil means the current user's own sealing
	// (Windows only). See DefaultBlackboxSetupPath.
	SetupRecordPath string
	SetupProtector  sealedfile.Protector
}

// WithBlackbox attaches the Blackbox pages.
func WithBlackbox(d BlackboxDeps) Option {
	return func(h *handler) {
		if d.Store == nil {
			return
		}
		h.bb = newBlackboxHub(d)
	}
}

type blackboxHub struct {
	deps        BlackboxDeps
	stagingRoot string
	pcMu        sync.Mutex // one change to this PC at a time
	restart     restartState
	// fixCancelledAt is when the last doctor fix ended with a closed Windows approval box (the 30 s cooldown); fixNow is the clock (a test seam).
	fixMu          sync.Mutex
	fixCancelledAt time.Time
	fixNow         func() time.Time
	probes         connectionTestLimiter
	// quietProbes is the budget for quiet doctor re-checks while the Check this PC
	// screen is open, separate from probes so background polling cannot drain
	// the connection-test budget.
	quietProbes connectionTestLimiter
	// reveals is the budget of "show the read key". It is separate from probes,
	// so trying addresses cannot lock the owner out of the key, and it is tight:
	// the key is a secret (SEC-FIX-13).
	reveals connectionTestLimiter
	// thisPCNames is the budget of "is this typed SQL server this PC" answers; the page asks once per typed name.
	thisPCNames connectionTestLimiter
	// setup is the app's own record of the set-up it did (nil when none is kept).
	setup *bbSetupRecord
	// factsCache keeps the facts route's answers for a minute per Blackbox and window (SWP-1213-3).
	factsCache *bbFactsCache
}

func newBlackboxHub(d BlackboxDeps) *blackboxHub {
	b := &blackboxHub{deps: d}
	b.restart.now = b.now
	b.probes.limit = 30
	b.quietProbes.limit = 12
	b.reveals.limit = 5
	b.thisPCNames.limit = 120
	b.setup = newBBSetupRecord(d.SetupRecordPath, d.SetupProtector)
	b.factsCache = newBBFactsCache(b.now)
	return b
}

func (b *blackboxHub) localNames() []string {
	if b.deps.LocalNames != nil {
		return b.deps.LocalNames()
	}
	return blackbox.LocalNames()
}

func (b *blackboxHub) now() time.Time {
	if b.deps.Now != nil {
		return b.deps.Now()
	}
	return time.Now()
}

func (b *blackboxHub) open(loc blackbox.Location, key string) blackbox.Source {
	if b.deps.Open != nil {
		return b.deps.Open(loc, key)
	}
	if loc.Kind == blackbox.LocURL {
		return blackbox.NewHTTPSource(loc, key, nil)
	}
	return blackbox.NewFolderSource(loc)
}

// bbProbeTimeout and bbReadTimeout are how long a read may receive nothing (stall.With), not how long it may take (BL-814). The
// facts read, the SQL lane of the timeline and the host lane of an investigation use bbReadTimeout as a total: each answers with
// what it has when the time is up.
// Variables so a test can shorten them.
var (
	bbProbeTimeout = 8 * time.Second
	bbReadTimeout  = 40 * time.Second
)

const (
	bbActionTimeout = 3 * time.Minute
	// bbSQLSetupTimeout bounds turning SQL collection on: install, a stop of up to 30 seconds and a start, after the person has answered the prompt.
	bbSQLSetupTimeout = 5 * time.Minute
	bbMaxBody         = 1 << 20
	bbMaxSpan         = 7 * 24 * time.Hour
	bbMaxName         = 200
	bbNewestLook      = 10 * time.Minute
)

/* ------------------------------------------------------------- routes */

func bbExact(p string) func(string) (string, bool) { return exactPath(p) }

// bbEntryPath matches /api/blackbox/{id}<suffix> for an id the list made ("bb-...").
func bbEntryPath(suffix string) func(string) (string, bool) {
	return func(path string) (string, bool) {
		rest, ok := strings.CutPrefix(path, "/api/blackbox/")
		if !ok {
			return "", false
		}
		id, ok := strings.CutSuffix(rest, suffix)
		if !ok || !strings.HasPrefix(id, "bb-") || strings.Contains(id, "/") || len(id) > 64 {
			return "", false
		}
		return id, true
	}
}

func bbRoute(pattern string, match func(string) (string, bool), methods map[string]routeFunc) route {
	return route{pattern: pattern, match: match, methods: methods}
}

func bbM(method string, fn func(*handler, http.ResponseWriter, *http.Request, string)) map[string]routeFunc {
	return map[string]routeFunc{method: fn}
}

func init() {
	routes = append(routes,
		bbRoute("/api/blackbox", bbExact("/api/blackbox"), map[string]routeFunc{
			http.MethodGet:  func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbList(w, r) },
			http.MethodPost: func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbAdd(w, r, true) },
		}),
		bbRoute("/api/blackbox/test", bbExact("/api/blackbox/test"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbAdd(w, r, false) })),
		bbRoute("/api/blackbox/validate", bbExact("/api/blackbox/validate"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbValidate(w, r) })),
		bbRoute("/api/blackbox/pack", bbExact("/api/blackbox/pack"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbPack(w, r) })),
		bbRoute("/api/blackbox/this-pc", bbExact("/api/blackbox/this-pc"), bbM(http.MethodGet, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbThisPCScan(w, r) })),
		bbRoute("/api/blackbox/this-pc/doctor", bbExact("/api/blackbox/this-pc/doctor"), bbM(http.MethodGet, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbDoctor(w, r) })),
		// BL-823, BL-824: the saved results of the on-demand captures. Read-only; nothing here starts a capture.
		bbRoute("/api/blackbox/this-pc/captures", bbExact("/api/blackbox/this-pc/captures"), bbM(http.MethodGet, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbCaptures(w, r) })),
		// API-only until the Check this PC screen lands in the next PR (BL-doctor-consent); the screen is its caller.
		bbRoute("/api/blackbox/this-pc/doctor/sql-port", bbExact("/api/blackbox/this-pc/doctor/sql-port"), bbM(http.MethodGet, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbSQLPort(w, r) })),
		// API-only until the Check this PC screen lands in the next PR (BL-doctor-consent); the screen is its caller.
		bbRoute("/api/blackbox/this-pc/doctor/fixes", bbExact("/api/blackbox/this-pc/doctor/fixes"), bbM(http.MethodGet, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbDoctorFixes(w, r) })),
		// API-only until the Check this PC screen lands in the next PR (BL-doctor-consent); the screen is its caller.
		bbRoute("/api/blackbox/this-pc/doctor/fix", bbExact("/api/blackbox/this-pc/doctor/fix"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbDoctorFix(w, r) })),
		// API-only until the Check this PC screen lands in the next PR (BL-doctor-consent); the screen is its caller.
		bbRoute("/api/blackbox/this-pc/doctor/full-check", bbExact("/api/blackbox/this-pc/doctor/full-check"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbDoctorFull(w, r) })),
		bbRoute("/api/blackbox/this-pc/targets", bbExact("/api/blackbox/this-pc/targets"), bbM(http.MethodGet, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbTargets(w, r) })),
		bbRoute("/api/blackbox/this-pc/folders", bbExact("/api/blackbox/this-pc/folders"), bbM(http.MethodGet, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbFolders(w, r) })),
		bbRoute("/api/blackbox/this-pc/drives", bbExact("/api/blackbox/this-pc/drives"), bbM(http.MethodGet, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbDrives(w, r) })),
		bbRoute("/api/blackbox/this-pc/install", bbExact("/api/blackbox/this-pc/install"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbInstall(w, r) })),
		bbRoute("/api/blackbox/this-pc/start", bbExact("/api/blackbox/this-pc/start"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbStartStop(w, r, true) })),
		bbRoute("/api/blackbox/this-pc/stop", bbExact("/api/blackbox/this-pc/stop"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbStartStop(w, r, false) })),
		bbRoute("/api/blackbox/this-pc/apply", bbExact("/api/blackbox/this-pc/apply"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbApply(w, r) })),
		bbRoute("/api/blackbox/this-pc/remove", bbExact("/api/blackbox/this-pc/remove"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbRemoveThisPC(w, r) })),
		bbRoute("/api/blackbox/this-pc/update", bbExact("/api/blackbox/this-pc/update"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbUpdate(w, r) })),
		bbRoute("/api/blackbox/this-pc/sql/setup", bbExact("/api/blackbox/this-pc/sql/setup"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbSQLSetup(w, r) })),
		bbRoute("/api/blackbox/this-pc/sql/this-pc", bbExact("/api/blackbox/this-pc/sql/this-pc"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbSQLThisPC(w, r) })),
		bbRoute("/api/blackbox/this-pc/sql/login/clear", bbExact("/api/blackbox/this-pc/sql/login/clear"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbSQLClearLogin(w, r) })),
		bbRoute("/api/blackbox/this-pc/redis/check", bbExact("/api/blackbox/this-pc/redis/check"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbRedisCheck(w, r) })),
		bbRoute("/api/blackbox/this-pc/mongo/check", bbExact("/api/blackbox/this-pc/mongo/check"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbMongoCheck(w, r) })),
		bbRoute("/api/blackbox/this-pc/redis/credential", bbExact("/api/blackbox/this-pc/redis/credential"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbRedisCredential(w, r) })),
		bbRoute("/api/blackbox/this-pc/redis/credential/clear", bbExact("/api/blackbox/this-pc/redis/credential/clear"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbRedisClearCredential(w, r) })),
		bbRoute("/api/blackbox/this-pc/mongo/credential", bbExact("/api/blackbox/this-pc/mongo/credential"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbMongoCredential(w, r) })),
		bbRoute("/api/blackbox/this-pc/mongo/test", bbExact("/api/blackbox/this-pc/mongo/test"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbMongoTest(w, r) })),
		bbRoute("/api/blackbox/this-pc/mongo/credential/clear", bbExact("/api/blackbox/this-pc/mongo/credential/clear"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbMongoClearCredential(w, r) })),
		bbRoute("/api/blackbox/this-pc/snapshot", bbExact("/api/blackbox/this-pc/snapshot"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbSnapshot(w, r) })),
		bbRoute("/api/blackbox/this-pc/doctor/bundle", bbExact("/api/blackbox/this-pc/doctor/bundle"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, _ string) { h.bbBundle(w, r) })),
		bbRoute("/api/blackbox/{id}/check", bbEntryPath("/check"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, id string) { h.bbCheck(w, r, id) })),
		bbRoute("/api/blackbox/{id}/diagnostics", bbEntryPath("/diagnostics"), bbM(http.MethodGet, func(h *handler, w http.ResponseWriter, r *http.Request, id string) { h.bbDiagnostics(w, r, id) })),
		bbRoute("/api/blackbox/{id}/key", bbEntryPath("/key"), bbM(http.MethodPut, func(h *handler, w http.ResponseWriter, r *http.Request, id string) { h.bbSetKey(w, r, id) })),
		bbRoute("/api/blackbox/{id}/reveal-key", bbEntryPath("/reveal-key"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, id string) { h.bbRevealKey(w, r, id) })),
		bbRoute("/api/blackbox/{id}/host-reading", bbEntryPath("/host-reading"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, id string) { h.bbHostReading(w, r, id) })),
		bbRoute("/api/blackbox/{id}/facts", bbEntryPath("/facts"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, id string) { h.bbFacts(w, r, id) })),
		bbRoute("/api/blackbox/{id}/iis-routes", bbEntryPath("/iis-routes"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, id string) { h.bbIISRoutes(w, r, id) })),
		bbRoute("/api/blackbox/{id}/suspects", bbEntryPath("/suspects"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, id string) { h.bbSuspects(w, r, id) })),
		bbRoute("/api/blackbox/{id}/coverage", bbEntryPath("/coverage"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, id string) { h.bbCoverageScreen(w, r, id) })),
		bbRoute("/api/blackbox/{id}/coverage-window", bbEntryPath("/coverage-window"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, id string) { h.bbCoverageWindow(w, r, id) })),
		bbRoute("/api/blackbox/{id}/series", bbEntryPath("/series"), bbM(http.MethodPost, func(h *handler, w http.ResponseWriter, r *http.Request, id string) { h.bbSeries(w, r, id) })),
		bbRoute("/api/blackbox/{id}", bbEntryPath(""), bbM(http.MethodDelete, func(h *handler, w http.ResponseWriter, r *http.Request, id string) { h.bbRemoveEntry(w, r, id) })),
	)
}

/* --------------------------------------------------------------- DTOs */

// bbFacts is what the manifest says, for the list and the status screens.
type bbFacts struct {
	Name            string `json:"name"`
	Host            string `json:"host"`
	Version         string `json:"version,omitempty"`
	IntervalSeconds int    `json:"intervalSeconds"`
	// EffectiveIntervalSeconds is the interval the recorder really ticks at when
	// the light budget widened it (E2E-16). Absent when it runs at the configured
	// interval, so a reader that does not know the field loses nothing.
	EffectiveIntervalSeconds int        `json:"effectiveIntervalSeconds,omitempty"`
	State                    string     `json:"state"`
	FirstSample              *time.Time `json:"firstSample,omitempty"`
	LastSample               *time.Time `json:"lastSample,omitempty"`
	// PulledThrough is set only for a saved copy pulled from a server (its folder holds a pull record): when the pull finished.
	PulledThrough *time.Time `json:"pulledThrough,omitempty"`
	Files         int        `json:"files"`
	Samples       int        `json:"samples"`
	Gaps          int        `json:"gaps"`
	// LongestGapSeconds is the length of the longest gap in the manifest, so the status can say how long it was (D-B-51).
	LongestGapSeconds int `json:"longestGapSeconds,omitempty"`
	// Unread is the number of recording files that could not be read to the end. It is what makes a Blackbox Incomplete.
	Unread         int      `json:"unread,omitempty"`
	FreePercent    *float64 `json:"freePercent,omitempty"`
	MinFreePercent int      `json:"minFreePercent,omitempty"`
	// Bytes is the size of the recording files in the manifest. Absent when there are none.
	Bytes int64 `json:"bytes,omitempty"`
	// MaxGB and KeepDays are the recorder's own size cap and keep window, from its status page. Absent from a recorder that does not report them.
	MaxGB    float64 `json:"maxGB,omitempty"`
	KeepDays int     `json:"keepDays,omitempty"`
	// SQL is the SQL collector's own four-field status from the recorder's status page. Absent when the recorder does not report it.
	SQL *bbSQL `json:"sql,omitempty"`
	// Update is the recorder's own self-update state, copied from its status page. Absent from a recorder that does not report it.
	Update *bbUpdate `json:"update,omitempty"`
}

// bbSQL is the SQL collector state the recorder shows on its status page. It carries no instance name, version or error text.
type bbSQL struct {
	Enabled  bool       `json:"enabled"`
	State    string     `json:"state"`
	LastOK   *time.Time `json:"lastOK,omitempty"`
	Failures int        `json:"failures,omitempty"`
}

// bbUpdate is the recorder's update state as Unravis shows it. The words come from a recorder over plain HTTP, so each one is
// cut short and only the known states pass; the page shows them as text.
type bbUpdate struct {
	Mode    string     `json:"mode,omitempty"`
	State   string     `json:"state"`
	Latest  string     `json:"latest,omitempty"`
	Checked *time.Time `json:"checked,omitempty"`
	Result  string     `json:"result,omitempty"`
	Reason  string     `json:"reason,omitempty"`
}

var bbUpdateStates = map[string]bool{"idle": true, "managed": true, "available": true, "held": true, "skipped": true, "downloading": true, "installing": true, "failed": true, "off": true}

func capRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func bbUpdateFrom(u *blackbox.UpdateStatus) *bbUpdate {
	if u == nil || !bbUpdateStates[u.State] {
		return nil
	}
	out := &bbUpdate{Mode: capRunes(u.Mode, 20), State: u.State, Latest: capRunes(u.Latest, 40), Checked: u.Checked, Result: capRunes(u.Result, 300)}
	// BL-763: only a known code passes, and the sentence is this program's own, not the recorder's.
	if words := blackbox.OffReasonWords(u.Reason); u.State == "off" && words != "" {
		out.Reason, out.Result = u.Reason, words
	}
	if u.State == "failed" {
		out.Result = "" // the recorder's failure text can carry a path or a network error; the page says it in its own words
	}
	return out
}

type bbItem struct {
	bbsaved.Entry
	bbRestartStatus
	State blackbox.StateInfo `json:"state"`
	// StateReason repeats State.Reason at the top of the item so the screen can
	// say why a Blackbox is unreachable even when there are no facts to show:
	// "key", "wait", "busy", "newer-format", "share-dropped" or "timeout".
	StateReason string   `json:"stateReason,omitempty"`
	Facts       *bbFacts `json:"facts,omitempty"`
	// Disks is the recorder's rows of the watched drives and paths (FID-22), so the status cards of the command line and the AI
	// tools follow the same rule as the window (BL-1083).
	Disks *blackbox.DiskStatus `json:"disks,omitempty"`
	// AutoSnapshots is the bundles the recorder made by itself, rebuilt from closed words (BL-697).
	AutoSnapshots *blackbox.AutoSnapshotStatus `json:"autoSnapshots,omitempty"`
}

// localCertAuditor is what the this-PC helper offers for the administrator history line of a skipped certificate check
// (blackbox.Manager.AuditLocalCertSkip). A BlackboxPC that does not offer it leaves the line to the app-side log event.
type localCertAuditor interface {
	AuditLocalCertSkip(kind, address, mode string) error
}

// auditLocalCertSkip writes the audit line for a certificate check skipped on this PC and says whether the administrator history has it.
// When it does not, the app-side log event (the same words) is the record. The detail is the kind, the address and the mode: never a login.
func (h *handler) auditLocalCertSkip(r *http.Request, pc BlackboxPC, kind, address, mode string) bool {
	if a, ok := pc.(localCertAuditor); ok && a.AuditLocalCertSkip(kind, address, mode) == nil {
		return true
	}
	h.event(r, blackbox.LocalCertSkipAuditEvent, "source", kind, "address", address, "mode", mode)
	return false
}

type bbThisPC struct {
	bbRestartStatus
	// OwnNames are the names this PC answers to, lowercased: its host name, its FQDN when it can be resolved, and "localhost". Never an
	// address. At most bbOwnNamesMax. The page uses them to tell "this PC" for a typed SQL, Redis or Mongo host.
	OwnNames []string              `json:"ownNames"`
	Headline *statuscards.Headline `json:"headline,omitempty"`
	Cards    []statuscards.Card    `json:"cards,omitempty"`
	Facts    *bbFacts              `json:"facts,omitempty"`
	// Available is true when this build can change the Blackbox on this PC.
	Available bool `json:"available"`
	// Scanned is false when this PC could not be asked (nothing is claimed then).
	Scanned   bool `json:"scanned"`
	Installed bool `json:"installed"`
	Running   bool `json:"running"`
	// SQLInstalled and SQLRunning are the SQL service's state (UnravisBlackboxSql), from the service manager only.
	SQLInstalled bool `json:"sqlInstalled,omitempty"`
	SQLRunning   bool `json:"sqlRunning,omitempty"`
	// The recorder's own SQL state, from its sql-status: "ok", "needs-grant" or "waiting", why a refusal happened (reason), whether
	// the grant script is to be shown, the script, the recorder's own sentence and the time of its last good read. Absent when the
	// recorder was not asked or its answer was not understood.
	SQLState  string `json:"sqlState,omitempty"`
	SQLReason string `json:"sqlReason,omitempty"`
	// SQLCode is the last failure's fixed public code (from bbsql's closed list) and SQLFailedAt its UTC time, both only when the recorder
	// reports them and they pass the checks in fillSQLFailure. No screen shows them (frozen status look).
	SQLCode        string     `json:"sqlCode,omitempty"`
	SQLFailedAt    *time.Time `json:"sqlFailedAt,omitempty"`
	SQLShowGrant   bool       `json:"sqlShowGrant,omitempty"`
	SQLGrantScript string     `json:"sqlGrantScript,omitempty"`
	SQLSay         string     `json:"sqlSay,omitempty"`
	SQLLastOK      *time.Time `json:"sqlLastOK,omitempty"`
	// How the SQL service signs in, from the recorder: "windows", "sql" or "none". SQLSignInFacts says the installed recorder reports it at
	// all (an older one does not, and then nothing below is set). SQLLogin is the constant Windows account for "windows"; for "sql" it and
	// SQLServer come from this app's own record, only while the recorder's login time still matches the record's, and then SQLSignInFrom is
	// "app". With the method alone it is "recorder". No password is ever here.
	SQLSignIn      string `json:"sqlSignIn,omitempty"`
	SQLLogin       string `json:"sqlLogin,omitempty"`
	SQLServer      string `json:"sqlServer,omitempty"`
	SQLSignInFrom  string `json:"sqlSignInFrom,omitempty"`
	SQLSignInFacts bool   `json:"sqlSignInFacts"`
	// RecorderCapabilities are the recorder's own capability words (closed list, at most 32), so the page can tell an older recorder from a newer one.
	RecorderCapabilities []string `json:"recorderCapabilities,omitempty"`
	// The recorder's own Redis state, from its redis-status: a state word from a fixed list, our own sentence for it, whether the
	// read-only user script is to be shown (and the script), the Redis major version, and what the recorder knows about its sign-in.
	RedisState         string     `json:"redisState"`
	RedisSay           string     `json:"redisSay"`
	RedisShowScript    bool       `json:"redisShowScript"`
	RedisAclScript     string     `json:"redisAclScript,omitempty"`
	RedisVersion       int        `json:"redisVersion"`
	RedisAclPossible   bool       `json:"redisAclPossible"`
	RedisHasCredential bool       `json:"redisHasCredential"`
	RedisLastOK        *time.Time `json:"redisLastOK,omitempty"`
	// RedisRemoteAddress is the canonical host:port of a Redis on another server that the recorder reads (BL-1195), empty for this PC's
	// own Redis. The status screen opens its Redis form on it.
	RedisRemoteAddress string `json:"redisRemoteAddress,omitempty"`

	// The recorder's own Mongo state, from its mongo-status, the same way: a state word from a fixed list, our own sentence, whether the
	// read-only user script is to be shown (and the script), the Mongo major version, and what the recorder knows about its sign-in.
	MongoState         string `json:"mongoState"`
	MongoSay           string `json:"mongoSay"`
	MongoShowScript    bool   `json:"mongoShowScript"`
	MongoAclScript     string `json:"mongoAclScript,omitempty"`
	MongoVersion       int    `json:"mongoVersion"`
	MongoReplicaSet    bool   `json:"mongoReplicaSet"`
	MongoHasCredential bool   `json:"mongoHasCredential"`
	// MongoAcceptedRemote is present only while the saved Mongo connection is a pinned other server: {address, tlsMode, acceptedAt}.
	MongoAcceptedRemote *statuscards.MongoAcceptedRemote `json:"mongoAcceptedRemote,omitempty"`
	MongoWide           bool                             `json:"mongoWide"`
	MongoLastOK         *time.Time                       `json:"mongoLastOK,omitempty"`
	// MongoUser is the user name this app saved with the recorder's Mongo login, shown only while the recorder's own saved-at time still
	// matches the record's. Never a password.
	MongoUser        string `json:"mongoUser,omitempty"`
	Name             string `json:"name,omitempty"`
	Folder           string `json:"folder,omitempty"`
	Port             int    `json:"port,omitempty"`
	Bind             string `json:"bind,omitempty"`
	ConfigUnreadable bool   `json:"configUnreadable,omitempty"`
	// Listed is true when the list holds an entry that stands for it.
	Listed  bool   `json:"listed"`
	ListID  string `json:"listId,omitempty"`
	Problem string `json:"problem,omitempty"`
	// Settings is what the installed service runs with, so Apply settings starts from it.
	Settings *blackbox.Config `json:"settings,omitempty"`
	// RecorderVersion is the version the installed recorder reports (only when
	// its status could be read), ProgramVersion the one that ships with Unravis.
	// UpdateAvailable says the installed recorder is older than the shipped one;
	// the update itself compares the programs and may still answer "already
	// current" (a local build reports "dev" and names no release).
	RecorderVersion string `json:"recorderVersion,omitempty"`
	ProgramVersion  string `json:"programVersion,omitempty"`
	UpdateAvailable bool   `json:"updateAvailable"`
}

// bbHelpScripts is the text an administrator on another server runs to give the recorder read access to each database. It is the
// recorder program's own text (one source), so the screen never keeps a copy that could drift (BBFLOW-8).
type bbHelpScripts struct {
	SQL   string `json:"sql"`
	Redis string `json:"redis"`
	Mongo string `json:"mongo"`
	// SQLLogin is the grant for a recorder that signs in with a SQL login (FID-24): blackbox.SQLLoginPlaceholder marks where the window
	// writes the login, as a bracketed identifier with the same rule as blackbox.SQLGrantScriptFor.
	SQLLogin string `json:"sqlLogin"`
}

type bbListAnswer struct {
	Items       []bbItem      `json:"items"`
	ThisPC      bbThisPC      `json:"thisPc"`
	CanPack     bool          `json:"canPack"`
	HelpScripts bbHelpScripts `json:"helpScripts"`
}

type bbFailure struct {
	Stage       string              `json:"stage,omitempty"`
	Error       string              `json:"error"`
	Reason      string              `json:"reason"`
	What        string              `json:"what,omitempty"`
	Next        string              `json:"next,omitempty"`
	State       *blackbox.StateInfo `json:"state,omitempty"`
	Warning     string              `json:"warning,omitempty"`
	AcceptToken string              `json:"acceptToken,omitempty"`
	// Existing is the entry already in the list, on a duplicate.
	Existing *bbItem `json:"existing,omitempty"`
}

func (b *blackboxHub) facts(rd *blackbox.Reading, rep *blackbox.ReadReport) *bbFacts {
	if rd == nil {
		return nil
	}
	m := rd.Manifest
	f := &bbFacts{
		Name: m.Name, Host: m.Host, Version: m.Version, IntervalSeconds: m.IntervalSeconds, State: m.State,
		FirstSample: m.FirstSample, LastSample: m.LastSample, Files: len(m.Files), Gaps: len(m.Gaps),
	}
	if m.EffectiveIntervalSeconds > 0 && m.EffectiveIntervalSeconds != m.IntervalSeconds {
		f.EffectiveIntervalSeconds = m.EffectiveIntervalSeconds
	}
	for _, fe := range m.Files {
		f.Samples += fe.Samples
		f.Bytes += fe.Bytes
	}
	for _, g := range m.Gaps {
		if g.Seconds > f.LongestGapSeconds {
			f.LongestGapSeconds = g.Seconds
		}
	}
	if rep != nil {
		f.Unread = len(rep.Dropped) + len(rep.Missing)
	}
	if rd.Status != nil {
		f.FreePercent = rd.Status.FreePercent
		f.MinFreePercent = rd.Status.MinFreePercent
		f.MaxGB, f.KeepDays = rd.Status.MaxGB, rd.Status.KeepDays
		if q := rd.Status.SQL; q.State != "" {
			f.SQL = &bbSQL{Enabled: q.Enabled, State: capRunes(q.State, 40), LastOK: q.LastOK, Failures: q.Failures}
		}
		up := rd.Status.Update
		if up == nil {
			up = blackbox.UpdateTooOldToSay(rd.Status.Version)
		}
		f.Update = bbUpdateFrom(up)
	}
	return f
}

/* ------------------------------------------------------------ looking */

type bbLook struct {
	State   blackbox.StateInfo
	Reading *blackbox.Reading
	Report  *blackbox.ReadReport
	Err     error
}

func readFail(kind blackbox.ReadKind, msg string) error {
	return &blackbox.ReadError{Kind: kind, Message: msg}
}

// source opens the reader of a saved entry. The key is read from the sealed list
// here, handed to the reader and kept nowhere else.
func (b *blackboxHub) source(e bbsaved.Entry) (blackbox.Source, error) {
	loc, err := blackbox.ParseLocation(e.Location)
	if err != nil {
		return nil, readFail(blackbox.ReadNotFound, "The saved place of this Blackbox is not valid any more. Remove it and add it again.")
	}
	key := ""
	if loc.NeedsKey() {
		if kb, held := b.deps.Store.(keeperBB); held {
			// The read key is in the key keeper (owner ruling B19): the keyed reads go through it.
			return kb.KeyedSource(e.ID, loc), nil
		}
		k, kerr := b.deps.Store.Key(e.ID)
		if kerr != nil || k == "" {
			return nil, readFail(blackbox.ReadKeyRefused, "No read key could be opened for this Blackbox. Type the read key again.")
		}
		key = k
	}
	return b.open(loc, key), nil
}

// lookAt reads the manifest, the status and the newest minutes of one place and
// derives the state to show. placed is false for a this-PC entry whose service is
// gone: nothing is read then.
func (b *blackboxHub) lookAt(ctx context.Context, src blackbox.Source, placed bool) bbLook {
	if !placed {
		return bbLook{State: blackbox.DeriveState(blackbox.StateInput{Placed: false})}
	}
	ctx, cancel := stall.With(ctx, bbProbeTimeout)
	defer cancel()
	rd, err := blackbox.ProbeSource(ctx, src, b.now)
	if err != nil {
		return bbLook{Err: err, State: blackbox.DeriveState(blackbox.StateInput{Placed: true, Err: err})}
	}
	var rep *blackbox.ReadReport
	var recent []blackbox.Sample
	if rd.Manifest.LastSample != nil {
		last := *rd.Manifest.LastSample
		if got, r, rerr := blackbox.ReadSamples(ctx, src, rd.Manifest, last.Add(-bbNewestLook), last.Add(time.Second)); rerr == nil {
			rep = &r
			recent = got
		}
	}
	return bbLook{Reading: &rd, Report: rep, State: blackbox.DeriveState(blackbox.StateInput{Placed: true, Reading: &rd, Report: rep, Recent: recent})}
}

// scan asks this PC what it runs. nil means it could not be asked or cannot be.
func (b *blackboxHub) scan() (*blackbox.LocalFound, error) {
	if b.deps.Scan == nil {
		return nil, nil
	}
	f, err := b.deps.Scan()
	if err != nil {
		return nil, err
	}
	return &f, nil
}

func stoppedHere() blackbox.StateInfo {
	return blackbox.StateInfo{
		State: blackbox.SStopped, Label: blackbox.SStopped.Label(), Tone: blackbox.ToneIdle, Readiness: blackbox.WordPartlyReady,
		Detail: "The Blackbox service on this PC is stopped. Its recordings are kept; nothing new is recorded. Start it to record again.",
	}
}

// lookEntry looks at one saved entry.
func (b *blackboxHub) lookEntry(ctx context.Context, e bbsaved.Entry, found *blackbox.LocalFound) bbLook {
	placed := true
	if e.ThisPC && found != nil && !found.Installed {
		placed = false
	}
	// The service on this PC belongs to another name: this entry's service is gone.
	if e.ThisPC && found != nil && found.Installed && found.Name != "" && e.RecorderName != "" && !strings.EqualFold(found.Name, e.RecorderName) {
		placed = false
	}
	src, err := b.source(e)
	if err != nil {
		return bbLook{Err: err, State: blackbox.DeriveState(blackbox.StateInput{Placed: placed, Err: err})}
	}
	l := b.lookAt(ctx, src, placed)
	if l.Reading != nil && l.Err == nil {
		l.State = b.savedState(e, l.State, l.Reading.Manifest.LastSample)
	}
	if l.Err != nil && e.ThisPC && found != nil && found.Installed && !found.Running {
		l.State = stoppedHere()
	}
	if l.Reading != nil && e.RecorderHost == "" && e.RecorderName == "" {
		_ = b.deps.Store.SetRecorder(e.ID, l.Reading.Manifest.Host, l.Reading.Manifest.Name)
	}
	return l
}

func (b *blackboxHub) savedState(e bbsaved.Entry, state blackbox.StateInfo, last *time.Time) blackbox.StateInfo {
	if state.State == blackbox.SIncomplete || !b.isPulledCopy(e) && b.copyOf(e, last) == nil {
		return state
	}
	if last == nil {
		return blackbox.PulledCopyState(time.Time{})
	}
	return blackbox.PulledCopyState(*last)
}

// copyOf is the saved-copy fact of a folder Blackbox, from the pull record in its folder. The recorder on this PC is never a copy.
func (b *blackboxHub) copyOf(e bbsaved.Entry, newest *time.Time) *coverage.Copy {
	if e.ThisPC || e.Kind != blackbox.LocFolder {
		return nil
	}
	return coverage.CopyOf(e.Location, newest, b.now())
}

func (b *blackboxHub) isPulledCopy(e bbsaved.Entry) bool {
	if b.stagingRoot == "" || e.Kind != blackbox.LocFolder {
		return false
	}
	location := strings.ToLower(filepath.Clean(e.Location))
	root := strings.ToLower(filepath.Clean(b.stagingRoot))
	sep := string(filepath.Separator)
	return location != root && strings.HasPrefix(location, strings.TrimSuffix(root, sep)+sep)
}

func (b *blackboxHub) item(e bbsaved.Entry, l bbLook) bbItem {
	it := bbItem{Entry: e, State: l.State, StateReason: l.State.Reason, Facts: b.facts(l.Reading, l.Report)}
	if it.Facts != nil {
		if c := b.copyOf(e, it.Facts.LastSample); c != nil {
			it.Facts.PulledThrough = &c.PulledThrough
		}
	}
	if l.Reading != nil && l.Reading.Status != nil {
		it.Disks = l.Reading.Status.Disks
		it.AutoSnapshots = blackbox.CleanAutoSnapshots(l.Reading.Status.AutoSnapshots)
	}
	return it
}

/* --------------------------------------------------------- unavailable */

func (h *handler) bbReady(w http.ResponseWriter) bool {
	if h.bb == nil {
		writeJSON(w, http.StatusServiceUnavailable, bbFailure{Error: "Blackbox is not available in this build.", Reason: "unavailable"}, 4096)
		return false
	}
	return true
}

func bbStoreFailure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, keeper.ErrNotRunning):
		writeJSON(w, http.StatusServiceUnavailable, bbFailure{Error: keeperStoppedText, Reason: "keeper-stopped"}, 4096)
	case errors.Is(err, keeper.ErrImpostor):
		writeJSON(w, http.StatusServiceUnavailable, bbFailure{Error: keeperImpostorText, Reason: "keeper-impostor"}, 4096)
	case errors.Is(err, keeper.ErrKeeperHeld):
		writeJSON(w, http.StatusForbidden, bbFailure{Error: "The key keeper holds this read key and never gives it out.", Reason: "keeper-held", Next: "On a PC set up for everyone, Unravis never shows a saved read key. Ask the person who looks after this PC."}, 4096)
	case errors.Is(err, bbsaved.ErrNotFound):
		writeJSON(w, http.StatusNotFound, bbFailure{Error: err.Error(), Reason: "not-listed"}, 4096)
	case errors.Is(err, bbsaved.ErrCorrupt):
		writeJSON(w, http.StatusConflict, bbFailure{Error: err.Error(), Reason: "list-damaged", Next: "The file was left as it is. Restore it from a backup, or move it away to start a new list."}, 4096)
	case errors.Is(err, bbsaved.ErrTooMany), errors.Is(err, bbsaved.ErrInvalid):
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: err.Error(), Reason: "invalid"}, 4096)
	default:
		// The person sees one plain sentence; the log keeps the real reason (for example the pipe refusing this account).
		log.Printf("Saved Blackbox list unavailable: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, bbFailure{Error: bbsaved.ErrUnavailable.Error(), Reason: "list-unavailable"}, 4096)
	}
}

/* ---------------------------------------------------------------- list */

func (h *handler) bbList(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	b := h.bb
	entries, err := b.deps.Store.List()
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	found, scanErr := b.scan()
	_, generation := b.restart.snapshot()
	items := make([]bbItem, len(entries))
	looks := make([]bbLook, len(entries))
	var wg sync.WaitGroup
	for i := range entries {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			looks[i] = b.lookEntry(r.Context(), entries[i], found)
			items[i] = b.item(entries[i], looks[i])
		}(i)
	}
	wg.Wait()
	// A read has just told which recorder an entry reaches: use it now, so an entry
	// added by an address or a share is recognised on this very list.
	for i := range items {
		if f := items[i].Facts; f != nil {
			if entries[i].RecorderHost == "" {
				entries[i].RecorderHost = f.Host
			}
			if entries[i].RecorderName == "" {
				entries[i].RecorderName = f.Name
			}
		}
	}
	// An entry the person added by hand that is this PC's Blackbox says so now, so the
	// panel offers it the this-PC controls and not the "another server" note.
	if i := b.adoptThisPC(entries, found); i >= 0 {
		items[i].ThisPC = entries[i].ThisPC
		if items[i].Facts != nil {
			items[i].Facts.PulledThrough = nil // a live recorder of this PC, whatever lies in its folder
		}
	}
	pc := b.thisPCBlock(entries, found, scanErr)
	var local *bbItem
	for i := range items {
		if items[i].ID == pc.ListID {
			items[i] = b.restartStatus(items[i], looks[i], generation)
			local = &items[i]
			break
		}
	}
	pc = b.statusPC(r.Context(), pc, local)
	if local != nil {
		pc.bbRestartStatus = local.bbRestartStatus
	} else {
		pc.Restarting, _ = b.restart.snapshot()
	}
	b.markUpdate(&pc, items)
	writeJSON(w, http.StatusOK, bbListAnswer{Items: items, ThisPC: pc, CanPack: b.deps.Program != nil, HelpScripts: bbHelpScripts{SQL: blackbox.SQLGrantScript, Redis: blackbox.RedisAclScript(), Mongo: blackbox.MongoAclScript(), SQLLogin: blackbox.SQLLoginGrantTemplate}}, maxResponseBytes)
}

// markUpdate fills the update fields of the this-PC block from the version the
// installed recorder reported in the list (its entry's facts) and the version
// that ships with Unravis. No claim is made without the shipped one; a recorder
// that reports no version (older build, or stopped) is offered the update.
func (b *blackboxHub) markUpdate(t *bbThisPC, items []bbItem) {
	if !t.Installed || !t.Available || b.deps.ProgramVersion == nil {
		return
	}
	for _, it := range items {
		if it.ThisPC && it.Facts != nil {
			t.RecorderVersion = it.Facts.Version
			break
		}
	}
	t.ProgramVersion = b.deps.ProgramVersion()
	t.UpdateAvailable = blackbox.UpdateAvailable(t.RecorderVersion, t.ProgramVersion)
}

const (
	bbOwnNamesMax     = 8
	bbOwnNamesTimeout = 2 * time.Second
	bbOwnNamesKeep    = 5 * time.Minute
)

// ownHostname and ownCanonicalName are the name seams: the OS host name and the resolver's canonical (full) name for it.
var (
	ownHostname      = os.Hostname
	ownCanonicalName = func(ctx context.Context, host string) (string, error) {
		return net.DefaultResolver.LookupCNAME(ctx, host)
	}
)

var ownNamesCache struct {
	sync.Mutex
	at    time.Time
	names []string
}

// ownNames lists this PC's names for the page (see bbThisPC.OwnNames). The answer is kept for a few minutes so a status refresh does not
// ask the resolver every time.
func ownNames() []string {
	ownNamesCache.Lock()
	defer ownNamesCache.Unlock()
	if ownNamesCache.names != nil && time.Since(ownNamesCache.at) < bbOwnNamesKeep {
		return append([]string(nil), ownNamesCache.names...)
	}
	names := make([]string, 0, bbOwnNamesMax)
	add := func(n string) {
		n = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(n), "."))
		if n == "" || len(n) > 255 || len(names) >= bbOwnNamesMax {
			return
		}
		if _, err := netip.ParseAddr(strings.Trim(n, "[]")); err == nil {
			return // a name, never an address
		}
		for _, have := range names {
			if have == n {
				return
			}
		}
		names = append(names, n)
	}
	if host, err := ownHostname(); err == nil && strings.TrimSpace(host) != "" {
		add(host)
		ctx, cancel := context.WithTimeout(context.Background(), bbOwnNamesTimeout)
		if full, err := ownCanonicalName(ctx, host); err == nil {
			add(full)
		}
		cancel()
	}
	add("localhost")
	ownNamesCache.names, ownNamesCache.at = names, time.Now()
	return append([]string(nil), names...)
}

func (b *blackboxHub) thisPCBlock(entries []bbsaved.Entry, found *blackbox.LocalFound, scanErr error) bbThisPC {
	t := bbThisPC{Available: b.deps.ThisPC != nil, OwnNames: ownNames()}
	for _, e := range entries {
		if e.ThisPC {
			t.Listed, t.ListID = true, e.ID
			break
		}
	}
	// An entry the person added by hand (its folder, an address of this PC, a share
	// of this PC's recorder) stands for the Blackbox on this PC too.
	if !t.Listed {
		if i := b.recognisedEntry(entries, found); i >= 0 {
			t.Listed, t.ListID = true, entries[i].ID
		}
	}
	switch {
	case scanErr != nil:
		t.Problem = "This PC could not be asked whether a Blackbox is installed."
	case found != nil:
		t.Scanned = true
		t.Installed, t.Running = found.Installed, found.Running
		t.SQLInstalled, t.SQLRunning = found.SQLInstalled, found.SQLRunning
		t.Name, t.Folder, t.Port, t.Bind, t.ConfigUnreadable = found.Name, found.Folder, found.Port, found.Bind, found.ConfigUnreadable
		t.Settings = found.Settings
	}
	return t
}

func (h *handler) bbThisPCScan(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	b := h.bb
	marker, _ := b.restart.snapshot()
	restartOnly := r.URL.Query().Get("view") == "restart"
	if restartOnly {
		w.Header().Set("Cache-Control", "no-store")
		if marker == nil {
			writeJSON(w, http.StatusOK, bbRestartStatus{}, 1024)
			return
		}
	}
	entries, err := b.deps.Store.List()
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	found, scanErr := b.scan()
	pc := b.thisPCBlock(entries, found, scanErr)
	var local *bbItem
	if marker != nil {
		for _, e := range entries {
			if e.ID == pc.ListID {
				e.ThisPC = true
				item := b.statusItem(r.Context(), e, found)
				local = &item
				break
			}
		}
		if local == nil {
			item := bbItem{Entry: bbsaved.Entry{ThisPC: true}}
			_, generation := b.restart.snapshot()
			localState := bbLook{State: stoppedHere()}
			item = b.restartStatus(item, localState, generation)
			local = &item
		}
	}
	if restartOnly {
		writeJSON(w, http.StatusOK, local.bbRestartStatus, 1024)
		return
	}
	pc = b.statusPC(blackbox.FreshSQLStatus(r.Context()), pc, local)
	if local != nil {
		pc.bbRestartStatus = local.bbRestartStatus
		if local.Restarting != nil || local.RestartNote != "" {
			pc.Facts = local.Facts
			pc.Headline, pc.Cards = bbRestartCards(*local, pc)
		}
	}
	writeJSON(w, http.StatusOK, pc, 32768+bbSQLScriptMax+bbRedisScriptMax+bbMongoScriptMax)
}

/* ------------------------------------------------------- wizard targets */

// TargetName is one detected install target: a name and what is known about its
// running state, and nothing else. No command line, binary path, environment or
// account ever goes into it (BBX-1-10).
type TargetName struct {
	Name string `json:"name"`
	// Running is present only when the running state was actually read (W2-07).
	// A target whose state could not be read carries no running claim at all;
	// State says "unknown" instead. Configuration presence is never a running
	// claim: a stopped pool must not be advertised as running.
	Running *bool `json:"running,omitempty"`
	// State is the fixed operational code: "running", "stopped" or "unknown".
	// Optional, so an older client keeps reading name and running alone.
	State string `json:"state,omitempty"`
}

// AppPoolTarget is one detected IIS app pool target with up to three IIS sites configured to use it
// (in numeric site-id order) and the count of any further sites.
type AppPoolTarget struct {
	Name      string              `json:"name"`
	Running   *bool               `json:"running,omitempty"`
	State     string              `json:"state,omitempty"`
	Sites     []blackbox.PoolSite `json:"sites"`
	SitesMore int                 `json:"sitesMore"`
}

// The fixed operational state codes of a detected target (W2-07). No other
// value is ever sent, and never an error text.
const (
	bbTargetRunning = "running"
	bbTargetStopped = "stopped"
	bbTargetUnknown = "unknown"
)

// The fixed per-source detection codes (W2-06). They tell "no IIS on this box"
// (not-found) from "could not read IIS" (unavailable). No other value is ever
// sent, and never an error text, path or command line.
const (
	bbSourceDetected    = "detected"
	bbSourceUnavailable = "unavailable"
	bbSourceNotFound    = "not-found"
)

// bbTargetsDetection is one read of this PC's install targets. The two sources
// are independent (W2-06): each is attempted whatever the other does, and what
// one source read is kept when the other fails.
type bbTargetsDetection struct {
	AppPools      []AppPoolTarget
	Services      []TargetName
	AppPoolsState string // one of the bbSource codes
	ServicesState string // one of the bbSource codes
}

// detected is true when at least one source was read, so the wizard is offered
// whatever could be read. It is false only when neither source answered.
func (d bbTargetsDetection) detected() bool {
	return d.AppPoolsState == bbSourceDetected || d.ServicesState == bbSourceDetected
}

type bbTargetsAnswer struct {
	AppPools []AppPoolTarget `json:"appPools"`
	Services []TargetName    `json:"services"`
	Detected bool            `json:"detected"`
	// Per-source detection state (W2-06), optional for older clients: one of
	// the bbSource codes. Detected stays the combined claim it always was.
	AppPoolsState string `json:"appPoolsState,omitempty"`
	ServicesState string `json:"servicesState,omitempty"`
}

// bbMaxTargets caps each list the wizard is offered.
const bbMaxTargets = 256

// bbTargetList sorts by name, drops duplicates and empty names, and caps the
// list. It always returns a non-nil slice so an empty list serializes as [].
func bbTargetList(in []TargetName) []TargetName {
	seen := make(map[string]bool, len(in))
	out := make([]TargetName, 0, len(in))
	for _, t := range in {
		if t.Name == "" || seen[t.Name] {
			continue
		}
		seen[t.Name] = true
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if len(out) > bbMaxTargets {
		out = out[:bbMaxTargets]
	}
	return out
}

// bbAppPoolList sorts by name, drops duplicates and empty names, caps the list,
// and ensures Sites is non-nil so an unused pool serializes as [] and 0.
func bbAppPoolList(in []AppPoolTarget) []AppPoolTarget {
	seen := make(map[string]bool, len(in))
	out := make([]AppPoolTarget, 0, len(in))
	for _, t := range in {
		if t.Name == "" || seen[t.Name] {
			continue
		}
		seen[t.Name] = true
		if t.Sites == nil {
			t.Sites = []blackbox.PoolSite{}
		}
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if len(out) > bbMaxTargets {
		out = out[:bbMaxTargets]
	}
	return out
}

func (b *blackboxHub) targets() bbTargetsDetection {
	if b.deps.DetectTargets != nil {
		return b.deps.DetectTargets()
	}
	return detectTargets()
}

// bbTargets offers the wizard the IIS app pools and running services detected on
// this PC. It is a read-only GET: it runs the detection on demand, asks for no
// elevation, and changes nothing. A PC where neither source could be read
// answers 200 with empty lists and detected=false, never an error and never a
// guess. What one source read is offered even when the other failed (W2-06),
// and the per-source state says which failed and why, in fixed codes.
func (h *handler) bbTargets(w http.ResponseWriter, _ *http.Request) {
	if !h.bbReady(w) {
		return
	}
	d := h.bb.targets()
	pools, services := d.AppPools, d.Services
	if !d.detected() {
		pools, services = nil, nil
	}
	writeJSON(w, http.StatusOK, bbTargetsAnswer{
		AppPools: bbAppPoolList(pools), Services: bbTargetList(services), Detected: d.detected(),
		AppPoolsState: d.AppPoolsState, ServicesState: d.ServicesState,
	}, 256<<10)
}

// detectTargets reads this PC through the existing discovery entry points: the
// app pool names from applicationHost.config (configparse.ParseAppHost, the same
// read IISSiteDirs does) and the running win32 services (Env.Services.List).
// The sources are independent (W2-06): a failed config read never suppresses
// service enumeration, and a failed service list never discards readable pools.
// Off Windows nothing is claimed: both sources unavailable, detected=false.
// Names only; the path and image fields the discovery structs carry are dropped
// here and never serialized.
func detectTargets() bbTargetsDetection {
	env, err := discover.NewSystemEnv()
	if err != nil {
		return bbTargetsDetection{AppPoolsState: bbSourceUnavailable, ServicesState: bbSourceUnavailable}
	}
	return detectTargetsEnv(env)
}

// detectTargetsEnv is detectTargets over one Env, so tests drive the same
// orchestration with a fake host and no real config or service is touched.
func detectTargetsEnv(env discover.Env) bbTargetsDetection {
	pools, poolsState := bbAppPools(env)
	services, servicesState := bbRunningServices(env)
	return bbTargetsDetection{AppPools: pools, Services: services, AppPoolsState: poolsState, ServicesState: servicesState}
}

// bbAppPools reads the pool names from applicationHost.config through env.FS,
// the way discover.IISSiteDirs reads the same file. A missing config is
// "not-found" (no IIS on this box); a refused, oversized or unparsable one is
// "unavailable" (IIS may be here but could not be read). applicationHost.config
// lists the configured pools only: configuration presence is not operational
// state (W2-07), so every pool is offered with state "unknown" and no running
// claim. internal/discover has no read-only pool-state source (Env.Procs carries
// image names only, never the command line that names a pool), so the running
// state is not guessed from configuration.
func bbAppPools(env discover.Env) ([]AppPoolTarget, string) {
	if env.FS == nil {
		return nil, bbSourceUnavailable
	}
	roots := discover.DefaultIISRoots()
	if w := os.Getenv("windir"); w != "" {
		roots.WinDir = w
	}
	cfg := discover.WinJoin(roots.WinDir, `System32\inetsrv\config\applicationHost.config`)
	fi, err := env.FS.Stat(cfg)
	if err != nil {
		if discover.IsNotFound(err) {
			return nil, bbSourceNotFound
		}
		return nil, bbSourceUnavailable
	}
	if fi.IsDir || fi.Reparse || fi.Size > discover.MaxConfigBytes {
		return nil, bbSourceUnavailable
	}
	b, err := env.FS.Head(cfg, discover.MaxConfigBytes)
	if err != nil {
		return nil, bbSourceUnavailable
	}
	ah, err := configparse.ParseAppHost(bytes.NewReader(b))
	if err != nil || ah == nil {
		return nil, bbSourceUnavailable
	}
	poolSites := blackbox.PoolSitesFromConfig(b)
	out := make([]AppPoolTarget, 0, len(ah.Pools))
	for _, p := range ah.Pools {
		ps := poolSites[strings.ToLower(p.Name)]
		sites := ps.Sites
		if sites == nil {
			sites = []blackbox.PoolSite{}
		}
		out = append(out, AppPoolTarget{
			Name:      p.Name,
			State:     bbTargetUnknown,
			Sites:     sites,
			SitesMore: ps.More,
		})
	}
	return out, bbSourceDetected
}

// bbRunningServices lists the running win32 services through Env.Services.List
// (EnumServicesStatusEx on Windows). Only names and the running state are kept;
// BinaryDir and Image are dropped. The state comes from the service control
// manager, so it is known: running=true with state "running". A list that cannot
// be read is "unavailable" and never discards the pools the other source read.
func bbRunningServices(env discover.Env) ([]TargetName, string) {
	if env.Services == nil {
		return nil, bbSourceUnavailable
	}
	list, err := env.Services.List()
	if err != nil {
		return nil, bbSourceUnavailable
	}
	out := make([]TargetName, 0, len(list))
	for _, s := range list {
		if s.State == "running" {
			running := true
			out = append(out, TargetName{Name: s.Name, Running: &running, State: bbTargetRunning})
		}
	}
	return out, bbSourceDetected
}

/* ----------------------------------------------------------------- add */

type bbAddBody struct {
	Name     string `json:"name"`
	Location string `json:"location"`
	Key      string `json:"key"`
}

// readNext is the next step for a read that failed.
func readNext(st blackbox.StateInfo) string {
	switch st.State {
	case blackbox.SNotFound:
		return "Check the folder, share or address, and that a Blackbox is set up there."
	case blackbox.SUnreachable:
		switch st.Reason {
		case "key":
			return "Type the read key again. It is shown once, when the Blackbox is installed on its server."
		case "wait":
			return "Wait a minute, then try again. Too many wrong keys were tried from this PC."
		case "busy":
			return "Try again in a minute. The Blackbox is serving as many readers as it allows."
		case "newer-format":
			return "Update Unravis to a version that matches the Blackbox."
		}
		return "Check that the server is on, the Blackbox service is running, and that this PC can reach the share or port."
	}
	return ""
}

func failFromLook(w http.ResponseWriter, l bbLook) {
	st := l.State
	msg := st.Detail
	var re *blackbox.ReadError
	if errors.As(l.Err, &re) {
		msg = re.Message
	}
	writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: msg, Reason: bbReason(st), Next: readNext(st), State: &st}, 8192)
}

// bbInvalid is the refusal for settings that failed Validate. A folder or a listen address a person typed wrong
// also carries a plain sentence (What), so the page never shows the file name or the field name.
func bbInvalid(err error) bbFailure {
	return bbFailure{Error: err.Error(), Reason: blackbox.ReasonInvalid, What: blackbox.PlainReason(err)}
}

func bbReason(st blackbox.StateInfo) string {
	if st.Reason != "" {
		return st.Reason
	}
	return string(st.State)
}

func bbDuplicate(e bbsaved.Entry, it bbItem) bbFailure {
	return bbFailure{Error: "That Blackbox is already in the list as " + e.Name + ". It was not added again.", Reason: "duplicate", Existing: &it}
}

// bbAdd adds a Blackbox (save true) or only tries it (save false). A Blackbox that
// cannot be read is never saved: the add fails with the reason and nothing is kept.
func (h *handler) bbAdd(w http.ResponseWriter, r *http.Request, save bool) {
	if !h.bbReady(w) {
		return
	}
	b := h.bb
	var body bbAddBody
	if !decodeJSON(w, r, &body) {
		return
	}
	if !b.probes.allow() {
		writeJSON(w, http.StatusTooManyRequests, bbFailure{Error: "Too many tries in a minute.", Reason: "rate", Next: "Wait a minute and try again."}, 4096)
		return
	}
	loc, err := blackbox.ParseLocation(body.Location)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: err.Error(), Reason: "location"}, 4096)
		return
	}
	if save {
		// The same place typed again is a duplicate whatever key came with it, so it is answered before the key is tried.
		if e, found := b.deps.Store.Find(loc.Canonical(), "", ""); found {
			it := b.item(e, b.lookEntry(r.Context(), e, nil))
			writeJSON(w, http.StatusConflict, bbDuplicate(e, it), 16384)
			return
		}
	}
	key := strings.TrimSpace(body.Key)
	if loc.NeedsKey() && key == "" {
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: "Type the read key for this address.", Reason: "key", Next: readNext(blackbox.StateInfo{State: blackbox.SUnreachable, Reason: "key"})}, 4096)
		return
	}
	name := strings.TrimSpace(body.Name)
	if len(name) > bbMaxName {
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: "The name is too long.", Reason: "invalid"}, 4096)
		return
	}
	l := b.lookAt(r.Context(), b.open(loc, key), true)
	if l.Err != nil {
		failFromLook(w, l)
		return
	}
	if name == "" {
		name = l.Reading.Manifest.Name
	}
	if !save {
		writeJSON(w, http.StatusOK, struct {
			OK    bool               `json:"ok"`
			Name  string             `json:"name"`
			State blackbox.StateInfo `json:"state"`
			Facts *bbFacts           `json:"facts"`
		}{true, name, l.State, b.facts(l.Reading, l.Report)}, 16384)
		return
	}
	e, err := b.deps.Store.Add(bbsaved.AddInput{
		Name: name, Location: loc, Key: key,
		RecorderHost: l.Reading.Manifest.Host, RecorderName: l.Reading.Manifest.Name,
	})
	switch {
	case errors.Is(err, bbsaved.ErrDuplicate):
		it := b.item(e, b.lookEntry(r.Context(), e, nil))
		writeJSON(w, http.StatusConflict, bbDuplicate(e, it), 16384)
		return
	case err != nil:
		bbStoreFailure(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, b.item(e, l), 16384)
}

func (h *handler) bbCheck(w http.ResponseWriter, r *http.Request, id string) {
	if !h.bbReady(w) {
		return
	}
	e, err := h.bb.deps.Store.Get(id)
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	found, _ := h.bb.scan()
	if !e.ThisPC {
		if marker, _ := h.bb.restart.snapshot(); marker != nil && h.bb.isThisPCEntry(id) {
			e.ThisPC = true
		}
	}
	writeJSON(w, http.StatusOK, h.bb.statusItem(r.Context(), e, found), 16384)
}

// bbDiagResponse is the Diagnostics view: the plain-words cause, the newest log
// lines, and the text to copy.
type bbDiagResponse struct {
	State    string                 `json:"state"`
	Label    string                 `json:"label"`
	Detail   string                 `json:"detail"`
	Headline string                 `json:"headline"`
	Findings []blackbox.DiagFinding `json:"findings"`
	Lines    int                    `json:"lines"`
	Log      string                 `json:"log"`
	Text     string                 `json:"text"`
}

const bbDiagShownLines = 200

// bbDiagnostics answers GET /api/blackbox/{id}/diagnostics: it reads the
// recorder's diagnostics log (from the folder or over the address), says in plain
// words what slowed it, and gives a ready-to-copy text.
func (h *handler) bbDiagnostics(w http.ResponseWriter, r *http.Request, id string) {
	if !h.bbReady(w) {
		return
	}
	b := h.bb
	e, err := b.deps.Store.Get(id)
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	if !b.probes.allow() {
		writeJSON(w, http.StatusTooManyRequests, bbFailure{Error: "Too many tries in a minute.", Reason: "rate", Next: "Wait a minute and try again."}, 4096)
		return
	}
	found, _ := b.scan()
	look := b.lookEntry(r.Context(), e, found)
	src, serr := b.source(e)
	if serr != nil {
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: serr.Error(), Reason: "location"}, 4096)
		return
	}
	var raw []byte
	if ds, ok := src.(blackbox.DiagSource); ok {
		ctx, cancel := stall.With(r.Context(), bbProbeTimeout)
		defer cancel()
		raw, err = ds.Diagnostics(ctx)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, bbFailure{Error: err.Error(), Reason: "unreachable", State: &look.State}, 4096)
			return
		}
	}
	base := blackbox.DefaultIntervalSecond
	if look.Reading != nil && look.Reading.Manifest.IntervalSeconds > 0 {
		base = look.Reading.Manifest.IntervalSeconds
	}
	// The recorder's clock dates the log lines; judge a stopped log on it.
	now := b.now()
	if look.Reading != nil && !look.Reading.ServerTime.IsZero() {
		now = look.Reading.ServerTime
	}
	if look.Reading != nil {
		now = b.copyOf(e, look.Reading.Manifest.LastSample).AsOf(now) // a saved copy's log ends at the pull, not because it stopped
	}
	text := string(raw)
	rep := blackbox.DiagnoseLate(text, now, base)
	header := []string{"State: " + look.State.Label + ". " + look.State.Detail, "Checked: " + b.now().UTC().Format(time.RFC3339)}
	if look.Reading != nil {
		m := look.Reading.Manifest
		header = append(header, fmt.Sprintf("Blackbox version %s, interval %d s (now %d s)", m.Version, m.IntervalSeconds, m.CadenceSeconds()))
		if m.LastSample != nil {
			header = append(header, "Last sample: "+m.LastSample.UTC().Format(time.RFC3339))
		}
	}
	full := blackbox.FormatDiagText(header, rep, text, bbDiagShownLines)
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) > bbDiagShownLines {
		lines = lines[len(lines)-bbDiagShownLines:]
	}
	writeJSON(w, http.StatusOK, bbDiagResponse{State: string(look.State.State), Label: look.State.Label, Detail: look.State.Detail,
		Headline: rep.Headline, Findings: rep.Findings, Lines: rep.Lines, Log: strings.Join(lines, "\n"), Text: full}, 1<<20)
}

type bbKeyBody struct {
	Key string `json:"key"`
}

// bbSetKey replaces the sealed key of a URL entry. The new key is tried first, so a
// wrong one never replaces a good one.
func (h *handler) bbSetKey(w http.ResponseWriter, r *http.Request, id string) {
	if !h.bbReady(w) {
		return
	}
	b := h.bb
	var body bbKeyBody
	if !decodeJSON(w, r, &body) {
		return
	}
	e, err := b.deps.Store.Get(id)
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	key := strings.TrimSpace(body.Key)
	if e.Kind != blackbox.LocURL || key == "" {
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: "Only a Blackbox reached by an address has a read key, and the key cannot be empty.", Reason: "invalid"}, 4096)
		return
	}
	if !b.probes.allow() {
		writeJSON(w, http.StatusTooManyRequests, bbFailure{Error: "Too many tries in a minute.", Reason: "rate", Next: "Wait a minute and try again."}, 4096)
		return
	}
	loc, err := blackbox.ParseLocation(e.Location)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: err.Error(), Reason: "location"}, 4096)
		return
	}
	l := b.lookAt(r.Context(), b.open(loc, key), true)
	if l.Err != nil {
		failFromLook(w, l)
		return
	}
	b.factsCache.forget(id) // the answers read with the old key (SWP-1213-3)
	if err := b.deps.Store.SetKey(id, key); err != nil {
		bbStoreFailure(w, err)
		return
	}
	e, _ = b.deps.Store.Get(id)
	writeJSON(w, http.StatusOK, b.item(e, l), 16384)
}

// bbRevealKeyAnswer is the one place a read key leaves the sealed list: the answer to
// a press of Show or Copy on a Blackbox installed on this PC (A33, wireframe 65).
type bbRevealKeyAnswer struct {
	Key string `json:"key"`
}

// recognisedEntry is the index of the saved entry that is the Blackbox found on this
// PC although it was added by hand (its folder, an address of this PC, a share of this
// PC's recorder), or -1. An entry that already says it is this PC is not looked for.
func (b *blackboxHub) recognisedEntry(entries []bbsaved.Entry, found *blackbox.LocalFound) int {
	if found == nil || !found.Installed {
		return -1
	}
	for _, e := range entries {
		if e.ThisPC {
			return -1
		}
	}
	local := b.localNames()
	for i, e := range entries {
		loc, err := blackbox.ParseLocation(e.Location)
		if err != nil || !found.IsEntry(loc, e.RecorderHost, e.RecorderName, local) {
			continue
		}
		// The folder is this one but the recorder in it has another name: it is not the
		// service installed here, so it is not offered the this-PC controls.
		if found.Name != "" && e.RecorderName != "" && !strings.EqualFold(found.Name, e.RecorderName) {
			continue
		}
		return i
	}
	return -1
}

// adoptThisPC makes the entry that stands for the installed Blackbox on this PC say so:
// the page picks the this-PC controls (Stop, Snapshot, update) from that flag, so a
// recognised entry must carry it, in the answer and, best effort, in the saved list. It
// returns the index of the entry that is this PC, or -1. entries is changed in place.
func (b *blackboxHub) adoptThisPC(entries []bbsaved.Entry, found *blackbox.LocalFound) int {
	if found == nil || !found.Installed {
		return -1
	}
	for i, e := range entries {
		if e.ThisPC {
			return i
		}
	}
	i := b.recognisedEntry(entries, found)
	if i < 0 {
		return -1
	}
	entries[i].ThisPC = true
	_ = b.deps.Store.SetThisPC(entries[i].ID, true) // best effort: the answer is right either way
	return i
}

// bbRevealKey answers POST /api/blackbox/{id}/reveal-key with the sealed read key of
// the Blackbox that this Unravis installed on this PC, so its owner can give the key
// to another PC's Unravis. It is a POST, never cached, never logged and never kept: the
// page holds the key only while it is on view. A key the owner typed for another
// server is not given back, and neither is any key of a folder or share (none exists).
func (h *handler) bbRevealKey(w http.ResponseWriter, _ *http.Request, id string) {
	if !h.bbReady(w) {
		return
	}
	e, err := h.bb.deps.Store.Get(id)
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	if !e.ThisPC && !h.bb.isThisPCEntry(id) {
		writeJSON(w, http.StatusForbidden, bbFailure{Error: "A read key is shown only for the Blackbox installed on this PC.", Reason: "not-this-pc"}, 4096)
		return
	}
	if !h.bb.reveals.allow() {
		writeJSON(w, http.StatusTooManyRequests, bbFailure{Error: "The read key was asked for too often in a minute.", Reason: "rate", Next: "Wait a minute and try again."}, 4096)
		return
	}
	key, err := h.bb.deps.Store.Key(id)
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	if key == "" {
		writeJSON(w, http.StatusNotFound, bbFailure{Error: "This Blackbox has no read key saved.", Reason: "no-key", Next: "Remove it from this PC and install it again to make a new key."}, 4096)
		return
	}
	// An audit line: which entry and that a key was shown, never the key (SEC-18).
	log.Printf("Blackbox read key shown for saved entry %s", id)
	writeJSON(w, http.StatusOK, bbRevealKeyAnswer{Key: key}, 1024)
}

// bbRemoveEntry takes a Blackbox out of the list and drops its sealed key. The
// Blackbox itself, on its server, and its recordings are not touched.
func (h *handler) bbRemoveEntry(w http.ResponseWriter, _ *http.Request, id string) {
	if !h.bbReady(w) {
		return
	}
	h.bb.factsCache.forget(id) // its kept facts answers (SWP-1213-3)
	if err := h.bb.deps.Store.Remove(id); err != nil {
		bbStoreFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Removed bool   `json:"removed"`
		Note    string `json:"note"`
	}{true, "Removed from the list. The Blackbox and its recordings were not touched."}, 4096)
}

/* ---------------------------------------------------------- pack, check */

// bbConfigBody reads settings over the defaults, so a field that is not sent keeps
// its default.
func bbConfigBody(w http.ResponseWriter, r *http.Request) (blackbox.Config, bool) {
	cfg := blackbox.Default()
	if !decodeJSON(w, r, &cfg) {
		return cfg, false
	}
	return cfg, true
}

func (h *handler) bbValidate(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	cfg, ok := bbConfigBody(w, r)
	if !ok {
		return
	}
	// ?only=sqlLoad (BL-1195) judges the SQL picks alone: while the Place a Blackbox pop-up is being filled in, the name and
	// the Windows folder are not ready to be checked (the default folder is not a full path on a Linux host).
	check := cfg.Validate
	if r.URL.Query().Get("only") == "sqlLoad" {
		check = cfg.ValidateSQL
	}
	if err := check(); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, bbInvalid(err), 4096)
		return
	}
	// LoadWarning (BL-1195) lets the Place a Blackbox pop-up show the warning for ticks that are not saved yet.
	ok200 := struct {
		OK          bool   `json:"ok"`
		LoadWarning string `json:"loadWarning,omitempty"`
	}{OK: true}
	if cfg.SQLHeavyOutsideDeep() {
		ok200.LoadWarning = blackbox.SQLHeavyWarning
	}
	writeJSON(w, http.StatusOK, ok200, 1024)
}

// bbPack builds the pack zip for the settings: the program, blackbox.json and a
// README. No read key is in it: the key is made on the server at install.
func (h *handler) bbPack(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	cfg, ok := bbConfigBody(w, r)
	if !ok {
		return
	}
	if err := cfg.Validate(); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, bbInvalid(err), 4096)
		return
	}
	if h.bb.deps.Program == nil {
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: blackbox.ErrNoProgram.Error(), Reason: blackbox.ReasonNoProgram}, 4096)
		return
	}
	var buf bytes.Buffer
	info, err := blackbox.BuildPack(&buf, cfg, h.bb.deps.Program)
	if err != nil {
		// The settings were already checked above, so what is left is a problem with
		// the program or the pack itself. Say that in the words it already has, not
		// the generic "settings are not allowed".
		if errors.Is(err, blackbox.ErrNoProgram) {
			writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: err.Error(), Reason: blackbox.ReasonNoProgram}, 4096)
			return
		}
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: err.Error(), Reason: blackbox.ReasonInvalid, What: err.Error()}, 4096)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": info.FileName}))
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

/* ------------------------------------------------------------ this PC */

func (h *handler) bbPC(w http.ResponseWriter) (BlackboxPC, bool) {
	if !h.bbReady(w) {
		return nil, false
	}
	if h.bb.deps.ThisPC == nil {
		writeJSON(w, http.StatusServiceUnavailable, bbFailure{
			Error: "This build cannot change the Blackbox on this PC.", Reason: "no-helper",
			Next: "Use the pack and set the Blackbox up on the server by hand.",
		}, 4096)
		return nil, false
	}
	return h.bb.deps.ThisPC, true
}

// bbLockPC lets one change to this PC run at a time. A second press while one is
// running is refused, not queued: the person would otherwise get two permission
// prompts.
func (h *handler) bbLockPC(w http.ResponseWriter) bool {
	if !h.bb.pcMu.TryLock() {
		writeJSON(w, http.StatusConflict, bbFailure{Error: "Another change to the Blackbox on this PC is still running.", Reason: "busy-here", Next: "Wait for it to finish."}, 4096)
		return false
	}
	return true
}

func bbPCFailure(w http.ResponseWriter, err error) {
	var te *blackbox.ThisPCError
	if errors.As(err, &te) {
		what, next := blackbox.FailureWords(te.Reason)
		// A reason with no words of its own would hide the real cause behind the generic line, so say the cause.
		// A failed update says in its own sentence whether the previous program was put back and whether the recorder runs.
		own := te.Reason == string(blackbox.ReasonUpdateFailed) && te.Message != ""
		if own || (what == blackbox.GenericFailure && te.Message != "" && te.Message != blackbox.GenericFailure) {
			what = te.Message
		}
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: te.Message, Reason: te.Reason, What: what, Next: next}, 8192)
		return
	}
	what, next := blackbox.FailureWords("other")
	writeJSON(w, http.StatusInternalServerError, bbFailure{Error: what, Reason: "other", What: what, Next: next}, 4096)
}

// thisPCEntry is the list entry that stands for the Blackbox on this PC.
func (b *blackboxHub) thisPCEntry() (bbsaved.Entry, bool) {
	es, err := b.deps.Store.List()
	if err != nil {
		return bbsaved.Entry{}, false
	}
	found, _ := b.scan()
	if i := b.adoptThisPC(es, found); i >= 0 {
		return es[i], true
	}
	for _, e := range es {
		if e.ThisPC {
			return e, true
		}
	}
	return bbsaved.Entry{}, false
}

// isThisPCEntry says whether the saved entry with this id stands for the Blackbox
// installed on this PC, flagged or only recognised (and then flagged now).
func (b *blackboxHub) isThisPCEntry(id string) bool {
	e, ok := b.thisPCEntry()
	return ok && e.ID == id
}

func (h *handler) bbInstall(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	cfg, ok := bbConfigBody(w, r)
	if !ok {
		return
	}
	if err := cfg.Validate(); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, bbInvalid(err), 4096)
		return
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	ctx = h.bb.beginRestart(ctx, restartStart)
	defer h.bb.restart.End()
	out, err := pc.Install(ctx, cfg)
	if err != nil {
		bbPCFailure(w, err)
		return
	}
	// The read key exists now and is known only here. It is sealed at once under
	// the loopback address and dropped; it is never in an answer.
	key := out.ReadKey
	out.ReadKey = ""
	loc, perr := blackbox.ParseLocation("http://" + hostPort(blackbox.ProbeHost(cfg.Bind), out.Port))
	var e bbsaved.Entry
	var serr error
	if perr == nil {
		e, serr = h.bb.deps.Store.Add(bbsaved.AddInput{Name: out.Name, Location: loc, Key: key, ThisPC: true, RecorderName: out.Name})
		if errors.Is(serr, bbsaved.ErrDuplicate) {
			// Already in the list (added by hand before): keep that entry, give it the
			// key the new install made and mark it as run by this PC.
			h.bb.factsCache.forget(e.ID) // the answers read with the old key (SWP-1213-3)
			serr = h.bb.deps.Store.SetKey(e.ID, key)
			if serr == nil {
				serr = h.bb.deps.Store.SetThisPC(e.ID, true)
			}
		}
	} else {
		serr = perr
	}
	key = ""
	if serr != nil {
		writeJSON(w, http.StatusInternalServerError, bbFailure{
			Error:  "The Blackbox was installed on this PC, but Unravis could not save its read key.",
			Reason: "key-not-saved",
			Next:   "Remove the Blackbox from this PC and install it again.",
		}, 4096)
		return
	}
	g, _ := h.bb.deps.Store.Get(e.ID)
	h.bb.restart.expectReading()
	writeJSON(w, http.StatusCreated, struct {
		Installed bool   `json:"installed"`
		Name      string `json:"name"`
		Folder    string `json:"folder"`
		Port      int    `json:"port"`
		Entry     bbItem `json:"entry"`
		// BindWarning is set when the status port listens beyond this PC (SEC-10).
		BindWarning string `json:"bindWarning,omitempty"`
	}{true, out.Name, out.Folder, out.Port, bbItem{Entry: g, State: blackbox.DeriveState(blackbox.StateInput{Placed: true, Err: readFail(blackbox.ReadUnreachable, "The Blackbox has just been installed and has not answered yet. Press Check in a few seconds.")})}, blackbox.BindWarning(cfg.Bind)}, 16384)
}

func (h *handler) bbStartStop(w http.ResponseWriter, r *http.Request, start bool) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	reason, action := restartStop, pc.Stop
	if start {
		reason, action = restartStart, pc.Start
	}
	ctx = h.bb.beginRestart(ctx, reason)
	defer h.bb.restart.End()
	err := action(ctx)
	if err != nil {
		bbPCFailure(w, err)
		return
	}
	if start {
		h.bb.restart.expectReading()
	}
	writeJSON(w, http.StatusOK, struct {
		OK      bool `json:"ok"`
		Started bool `json:"started"`
	}{true, start}, 1024)
}

// hostPort joins an address and a port, with brackets around an IPv6 address.
func hostPort(host string, port int) string {
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	return host + ":" + strconv.Itoa(port)
}

// bbApplyLocked is the reason of an Apply that tried to change what Unravis
// reaches the Blackbox by.
const bbApplyLocked = "settings-locked"

// bbApplyReaches checks, before any permission prompt, that an Apply keeps the
// name, port and listening address the saved entry reaches the Blackbox by. The
// entry stores them at Place time and nothing updates them, so a change would
// leave the service installed while the list says Not placed or Unreachable
// (E2E-04). The folder and what is recorded may change. found is what the
// service runs with now; nil means it could not be read, and the helper decides.
func bbApplyReaches(found *blackbox.LocalFound, cfg blackbox.Config) (bbFailure, bool) {
	if found == nil || !found.Installed || found.ConfigUnreadable || found.Name == "" || found.Port == 0 {
		return bbFailure{}, false
	}
	var changed []string
	if cfg.Name != found.Name {
		changed = append(changed, "name")
	}
	if cfg.Port != found.Port {
		changed = append(changed, "port")
	}
	if blackbox.ProbeHost(cfg.Bind) != blackbox.ProbeHost(found.Bind) {
		changed = append(changed, "listening address")
	}
	if len(changed) == 0 {
		return bbFailure{}, false
	}
	what := "The " + strings.Join(changed, " and ") + " cannot be changed after the Blackbox is placed."
	return bbFailure{
		Error:  what + " Nothing was changed.",
		Reason: bbApplyLocked,
		What:   what,
		Next:   "Unravis finds the Blackbox by them. Keep them as they are, or remove the Blackbox and place it again with the new ones.",
	}, true
}

func (h *handler) bbApply(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	cfg, ok := bbConfigBody(w, r)
	if !ok {
		return
	}
	if err := cfg.Validate(); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, bbInvalid(err), 4096)
		return
	}
	found, _ := h.bb.scan()
	// A whole settings body that does not mention record.processScope (the Blackbox page does not know the key yet) keeps the saved level (top5 to all); only
	// an explicit top10 turns it back. Without this, saving the interval would quietly undo an opt-in made through the command line.
	if found != nil && found.Settings != nil && cfg.Record.ProcessScope == "" && found.Settings.Record.ProcessScope != "" {
		cfg.Record.ProcessScope = found.Settings.Record.ProcessScope
	}
	// BL-1009: the same for the per-minute summaries. The page does not send the key, so a body without it keeps the saved choice; an explicit
	// "summaries": {"minute": false} turns it off.
	if found != nil && found.Settings != nil && cfg.Summaries == nil && found.Settings.Summaries != nil {
		keep := *found.Settings.Summaries
		cfg.Summaries = &keep
	}
	if f, locked := bbApplyReaches(found, cfg); locked {
		writeJSON(w, http.StatusUnprocessableEntity, f, 4096)
		return
	}
	// BL-1219: the same gate as the record route. A whole settings body must not give an older recorder a key that stops it.
	if found != nil && found.Settings != nil {
		_, iisNow := cfg.Collectors[iisLogCollector]
		if _, iisSaved := found.Settings.Collectors[iisLogCollector]; iisNow && !iisSaved && !h.recorderReadsIISLog(r.Context()) {
			writeJSON(w, http.StatusConflict, bbFailure{Error: recordIISLogOld, Reason: bbReasonTooOld, What: recordIISLogOld, Next: "Update the Blackbox on this PC, then try again."}, 4096)
			return
		}
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	out, ok := h.bb.bbApplyHeld(ctx, w, pc, found, cfg)
	if ok {
		// Keeping query text is always logged (the switch and the size, never any text), also when it is switched on by a whole settings
		// body from the Place a Blackbox pop-up.
		before := false
		if found != nil && found.Settings != nil {
			before, _ = found.Settings.SQLQueryText()
		}
		if now, size := cfg.SQLQueryText(); now != before {
			value := "off"
			if now {
				value = "on"
			}
			h.event(r, "blackbox_query_text", "value", value, "size", size, "route", "apply")
		}
		writeJSON(w, http.StatusOK, out, 4096)
	}
}

// bbApplyHeld writes cfg through the apply-and-restart path. The caller holds the this-PC lock. A failure is already answered and ok is
// false; otherwise the answer is returned for the caller to send (or to build on).
func (b *blackboxHub) bbApplyHeld(ctx context.Context, w http.ResponseWriter, pc BlackboxPC, found *blackbox.LocalFound, cfg blackbox.Config) (bbApplyAnswer, bool) {
	reason := restartApply
	if found != nil && found.Settings != nil && found.Settings.Record.ProcessScope != cfg.Record.ProcessScope {
		reason = restartLevel
	}
	ctx = b.beginRestart(ctx, reason)
	defer b.restart.End()
	applied, err := pc.Apply(ctx, cfg)
	if err != nil {
		bbPCFailure(w, err)
		return bbApplyAnswer{}, false
	}
	out := bbApplyAnswer{OK: true, Restarted: applied.Restarted, BindWarning: blackbox.BindWarning(cfg.Bind)}
	if applied.Restarted {
		b.restart.expectReading()
	}
	if applied.SQLSettingsUnlocked {
		out.SQLWarning = blackbox.SQLSettingsUnlockedText
	}
	if found != nil && found.Installed && found.Folder != "" && !sameFolder(found.Folder, cfg.Folder) {
		out.OldFolder = found.Folder
		out.Note = "The recorder now writes to " + cfg.Folder + ". The recordings already made stay in " + found.Folder + ": they are not moved, and removing the Blackbox with its recordings deletes only the new folder. Move or delete the old ones by hand."
	}
	return out, true
}

// bbApplyAnswer is what a finished Apply says. OldFolder and Note are set only
// when the recordings folder changed: the earlier recordings stay where they were.
type bbApplyAnswer struct {
	OK        bool   `json:"ok"`
	Restarted bool   `json:"restarted"`
	OldFolder string `json:"oldFolder,omitempty"`
	Note      string `json:"note,omitempty"`
	// BindWarning is set when the status port listens beyond this PC (SEC-10).
	BindWarning string `json:"bindWarning,omitempty"`
	// SQLWarning is set when the SQL service's settings lock could not be put
	// back after the save (BL-139): the recorder applied, the SQL service did not.
	SQLWarning string `json:"sqlWarning,omitempty"`
}

// sameFolder says two folder spellings name one folder (Windows is not case
// sensitive and ignores a trailing separator).
func sameFolder(a, b string) bool {
	return strings.EqualFold(filepath.Clean(strings.TrimSpace(a)), filepath.Clean(strings.TrimSpace(b)))
}

type bbRemoveBody struct {
	DeleteRecordings bool   `json:"deleteRecordings"`
	ConfirmName      string `json:"confirmName"`
}

// bbRemoveThisPC removes the service from this PC. The recordings stay unless the
// person chose to delete them and typed the Blackbox name. The entry and its
// sealed key leave the list either way: a new install makes a new key.
func (h *handler) bbRemoveThisPC(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	var body bbRemoveBody
	if !decodeJSON(w, r, &body) {
		return
	}
	entry, listed := h.bb.thisPCEntry()
	name := ""
	if listed {
		name = entry.RecorderName
		if name == "" {
			name = entry.Name
		}
	}
	if name == "" {
		if found, err := h.bb.scan(); err == nil && found != nil {
			name = found.Name
		}
	}
	if name == "" {
		what, next := blackbox.FailureWords(blackbox.ReasonNotInstall)
		writeJSON(w, http.StatusUnprocessableEntity, bbFailure{Error: what, Reason: blackbox.ReasonNotInstall, What: what, Next: next}, 4096)
		return
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	ctx = h.bb.beginRestart(ctx, restartStop)
	defer h.bb.restart.End()
	out, err := pc.Remove(ctx, name, body.DeleteRecordings, body.ConfirmName)
	// A stale entry whose service is already gone has nothing left to remove but
	// the entry itself: that is what the person pressed Remove for.
	var te *blackbox.ThisPCError
	staleEntry := errors.As(err, &te) && te.Reason == blackbox.ReasonNotInstall && listed && !body.DeleteRecordings
	if err != nil && !staleEntry {
		// The remove stops with the service still installed, so the entry stays:
		// it is the only way to reach the Blackbox again.
		bbPCFailure(w, err)
		return
	}
	ans := bbRemoveAnswer{ServiceRemoved: out.ServiceRemoved, RecordingsDeleted: out.RecordingsDeleted, FilesDeleted: out.FilesDeleted, SQLServiceRemoved: out.SQLServiceRemoved, Note: out.Note}
	if listed {
		h.bb.factsCache.forget(entry.ID) // its kept facts answers (SWP-1213-3)
		if rerr := h.bb.deps.Store.Remove(entry.ID); rerr != nil {
			if ans.Note != "" {
				ans.Note += " "
			}
			ans.Note += "The Blackbox was removed from this PC, but its entry could not be taken off the list. Use Remove on the entry in the list."
		} else {
			ans.EntryRemoved = true
		}
	}
	writeJSON(w, http.StatusOK, ans, 4096)
}

// bbRemoveAnswer is what a finished remove says. EntryRemoved is false when the
// list entry stayed (it could not be removed, or there was none); Note carries a
// warning that did not stop the remove.
type bbRemoveAnswer struct {
	ServiceRemoved    bool   `json:"serviceRemoved"`
	RecordingsDeleted bool   `json:"recordingsDeleted"`
	FilesDeleted      int    `json:"filesDeleted"`
	SQLServiceRemoved bool   `json:"sqlServiceRemoved"`
	EntryRemoved      bool   `json:"entryRemoved"`
	Note              string `json:"note,omitempty"`
}

// bbUpdate replaces the installed recorder program with the one that ships with
// Unravis. One administrator prompt; settings, key and recordings are kept.
func (h *handler) bbUpdate(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	ctx = h.bb.beginRestart(ctx, restartUpdate)
	defer h.bb.restart.End()
	out, err := pc.Update(ctx)
	if err != nil {
		bbPCFailure(w, err)
		return
	}
	if out.Restarted {
		h.bb.restart.expectReading()
	}
	writeJSON(w, http.StatusOK, struct {
		OK         bool   `json:"ok"`
		Updated    bool   `json:"updated"`
		WasRunning bool   `json:"wasRunning"`
		Restarted  bool   `json:"restarted"`
		OldHash    string `json:"oldHash,omitempty"`
		NewHash    string `json:"newHash,omitempty"`
		NewVersion string `json:"newVersion,omitempty"`
	}{true, out.Updated, out.WasRunning, out.Restarted, out.OldHash, out.NewHash, out.NewVersion}, 4096)
}

func (h *handler) bbSnapshot(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	out, err := pc.Snapshot(ctx)
	if err != nil {
		bbPCFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Dir        string `json:"dir"`
		Bytes      int64  `json:"bytes"`
		Recordings int    `json:"recordings"`
		Logs       int    `json:"logs"`
	}{out.Dir, out.Bytes, out.Recordings, out.Logs}, 4096)
}

// bbBundle saves the support bundle of the doctor (BL-AUD-086): the last 2 hours of the recorder's own notes in one zip, after Windows
// approval. It takes no input; the answer is where the zip is and how big it is, nothing from inside it.
func (h *handler) bbBundle(w http.ResponseWriter, r *http.Request) {
	pc, ok := h.bbPC(w)
	if !ok {
		return
	}
	if !h.bbLockPC(w) {
		return
	}
	defer h.bb.pcMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), bbActionTimeout)
	defer cancel()
	out, err := pc.Bundle(ctx)
	if err != nil {
		reason := "other"
		var te *blackbox.ThisPCError
		if errors.As(err, &te) && bbReasonWord(te.Reason) {
			reason = te.Reason
		}
		h.event(r, "blackbox_doctor_bundle", "outcome", "failed", "reason", reason)
		bbPCFailure(w, err)
		return
	}
	h.event(r, "blackbox_doctor_bundle", "outcome", "done", "files", strconv.Itoa(out.Files))
	writeJSON(w, http.StatusOK, struct {
		Path     string `json:"path"`
		ZipBytes int64  `json:"zipBytes"`
		Files    int    `json:"files"`
	}{out.Path, out.ZipBytes, out.Files}, 4096)
}

// bbReasonWord is true for a short fixed reason word (lower case letters and dashes), the only kind written to the log.
func bbReasonWord(s string) bool {
	if s == "" || len(s) > 40 {
		return false
	}
	for _, c := range s {
		if (c < 'a' || c > 'z') && c != '-' {
			return false
		}
	}
	return true
}

/* -------------------------------------------------------- host reading */

type bbWindow struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

func (w bbWindow) valid() bool {
	return !w.Start.IsZero() && w.End.After(w.Start) && w.End.Sub(w.Start) <= bbMaxSpan
}

// validRange is valid without the length limit: only the series read, which reports how far it got, takes any length.
func (w bbWindow) validRange() bool { return !w.Start.IsZero() && w.End.After(w.Start) }

func (w bbWindow) engine() investigate.Window {
	return investigate.Window{Start: w.Start.UTC(), End: w.End.UTC()}
}

type bbHostBody struct {
	Incident  bbWindow `json:"incident"`
	Reference bbWindow `json:"reference"`
}

type bbReadSummary struct {
	Files   int      `json:"files"`
	Samples int      `json:"samples"`
	Torn    int      `json:"torn"`
	Dropped []string `json:"dropped"`
	Missing []string `json:"missing"`
}

type bbHostAnswer struct {
	Step       investigate.Step   `json:"step"`
	H1         investigate.Tri    `json:"h1"`
	Gaps       []investigate.Span `json:"gaps"`
	Onset      *time.Time         `json:"onset,omitempty"`
	TopProcess string             `json:"topProcess,omitempty"`
	Covered    int                `json:"covered"`
	Note       string             `json:"note,omitempty"`
	Read       bbReadSummary      `json:"read"`
	State      blackbox.StateInfo `json:"state"`
}

// hostRead is a Blackbox read for the two windows, ready for the engine.
type hostRead struct {
	Input  investigate.HostInput
	Report blackbox.ReadReport
	State  blackbox.StateInfo
}

func addNames(dst []string, src []string) []string {
	for _, n := range src {
		dup := false
		for _, d := range dst {
			if d == n {
				dup = true
				break
			}
		}
		if !dup {
			dst = append(dst, n)
		}
	}
	return dst
}

// readHost reads the samples of the windows from a saved Blackbox. A window that
// cannot be read in full leaves a gap in the samples, and the gap rule (A35) in the
// engine decides what that means; nothing is filled in.
func (b *blackboxHub) readHost(ctx context.Context, e bbsaved.Entry, windows ...investigate.Window) (hostRead, error) {
	rd, kept, rep, err := b.readSamples(ctx, e, windows...)
	if err != nil {
		return hostRead{}, err
	}
	hi := correlate.HostInput(rd.Manifest, kept)
	state := blackbox.DeriveState(blackbox.StateInput{Placed: true, Reading: &rd, Report: &rep})
	return hostRead{Input: hi, Report: rep, State: b.savedState(e, state, rd.Manifest.LastSample)}, nil
}

// readPacked is readSamples for one window with the samples kept packed, so a
// long window is not all in memory at once (BL-AUD-075).
func (b *blackboxHub) readPacked(ctx context.Context, e bbsaved.Entry, w investigate.Window) (blackbox.Reading, *blackbox.PackedSamples, blackbox.ReadReport, error) {
	ctx, cancel := stall.With(ctx, bbReadTimeout)
	defer cancel()
	var none blackbox.ReadReport
	src, err := b.source(e)
	if err != nil {
		return blackbox.Reading{}, nil, none, err
	}
	rd, err := blackbox.ProbeSource(ctx, src, b.now)
	if err != nil {
		return blackbox.Reading{}, nil, none, err
	}
	if !w.Valid() {
		return rd, &blackbox.PackedSamples{}, none, nil
	}
	packed, rep, err := blackbox.ReadPacked(ctx, src, rd.Manifest, w.Start, w.End)
	if err != nil {
		return blackbox.Reading{}, nil, none, err
	}
	return rd, packed, rep, nil
}

// readSamples is the read under readHost: the samples of the windows, in time
// order with repeats removed, with the manifest and the report of what could not
// be read. The charts view uses it too, so both see the same recording.
func (b *blackboxHub) readSamples(ctx context.Context, e bbsaved.Entry, windows ...investigate.Window) (blackbox.Reading, []blackbox.Sample, blackbox.ReadReport, error) {
	return b.readSamplesWith(ctx, e, blackbox.ReadOptions{}, windows...)
}

// readSamplesWith is readSamples that decodes only the sample groups opts names (blackbox.ReadOptions).
func (b *blackboxHub) readSamplesWith(ctx context.Context, e bbsaved.Entry, opts blackbox.ReadOptions, windows ...investigate.Window) (blackbox.Reading, []blackbox.Sample, blackbox.ReadReport, error) {
	limit := stall.With
	if opts.StopBefore > 0 {
		limit = context.WithTimeout // this read ends early by itself and keeps the newest hours, so it needs a total time
	}
	ctx, cancel := limit(ctx, bbReadTimeout)
	defer cancel()
	src, err := b.source(e)
	if err != nil {
		return blackbox.Reading{}, nil, blackbox.ReadReport{}, err
	}
	rd, err := blackbox.ProbeSource(ctx, src, b.now)
	if err != nil {
		return blackbox.Reading{}, nil, blackbox.ReadReport{}, err
	}
	var all []blackbox.Sample
	var rep blackbox.ReadReport
	skipped := 0
	for _, w := range windows {
		if !w.Valid() {
			continue
		}
		part, r, rerr := blackbox.ReadSamplesWith(ctx, src, rd.Manifest, w.Start, w.End, opts)
		if rerr != nil {
			return blackbox.Reading{}, nil, blackbox.ReadReport{}, rerr
		}
		// Lines the read checked but did not keep (opts.Groups) still count as recorded samples. They are not de-duplicated across
		// windows as kept samples are, so overlapping windows would count a line twice; the facts route passes one window.
		skipped += r.Samples - len(part)
		all = append(all, part...)
		rep.Files += r.Files
		rep.Torn = addNames(rep.Torn, r.Torn)
		rep.Dropped = addNames(rep.Dropped, r.Dropped)
		rep.Missing = addNames(rep.Missing, r.Missing)
		rep.Newer = rep.Newer || r.Newer
		// Carry the coverage reasons the reader now reports, so a merged read
		// cannot look complete when a part was corrupt, capped or budget-limited.
		rep.Corrupt = addNames(rep.Corrupt, r.Corrupt)
		rep.Capped = rep.Capped || r.Capped
		rep.OmittedFiles += r.OmittedFiles
		rep.Limited = rep.Limited || r.Limited
	}
	kept := correlate.SortUnique(all)
	rep.Samples = len(kept) + skipped
	return rd, kept, rep, nil
}

// readSQLSamples reads the SQL service's samples for a window through the same source as the
// host samples. It never fails the charts: a read that cannot be made (key refused, cancelled)
// keeps the samples already read and sets Failed.
// nil means the SQL part was not read at all.
//
// extras names the sub-selectors of the SQL extras that were asked for (sqlDmv.memory and so on, already checked); only the samples of
// those families are kept, the rest are read, checked and dropped.
//
// cards also reads the kinds of the five SQL Server cards. Their samples go into Cards and, unless a sub-selector asked for the same kind,
// not into Samples, so the lines and counts of the answer stay as they were.
func (b *blackboxHub) readSQLSamples(ctx context.Context, e bbsaved.Entry, win bbWindow, extras []string, cards bool) *bbSQLRead {
	ctx, cancel := stall.With(ctx, bbReadTimeout)
	defer cancel()
	src, err := b.source(e)
	if err != nil {
		return nil
	}
	kinds, families := map[string]bool{}, map[string]bool{}
	for _, sel := range extras {
		for _, k := range blackbox.SQLExtraKindsOf(sel) {
			kinds[k] = true
		}
		for _, f := range blackbox.SQLExtraFamilies(sel) {
			families[f] = true
		}
	}
	read := maps.Clone(kinds)
	read[bbsql.KindQObject] = true // the objects of the top statements (BL-1175): they come back in the report, not as samples
	if cards {
		for _, k := range blackbox.SQLCardKinds() {
			read[k] = true
		}
	}
	ss, rep, err := blackbox.ReadSQLSamplesFor(ctx, src, win.Start, win.End, read)
	// A read that stopped early (timeout, cancel, key refused, throttled) keeps what was read and says so: the view then
	// tells the person some points are missing instead of acting as if the server were older.
	out := &bbSQLRead{Samples: ss, Report: rep, Failed: err != nil, Families: families}
	if cards {
		out.Samples = nil
		for _, s := range ss {
			card := slices.Contains(blackbox.SQLCardKinds(), s.Kind)
			if card {
				out.Cards = append(out.Cards, s)
			}
			if !card || kinds[s.Kind] {
				out.Samples = append(out.Samples, s)
			}
		}
		out.States = blackbox.ReadSQLCheckStates(ctx, src, win.Start, win.End)
	}
	return out
}

func summarize(r blackbox.ReadReport) bbReadSummary {
	s := bbReadSummary{Files: r.Files, Samples: r.Samples, Torn: len(r.Torn), Dropped: r.Dropped, Missing: r.Missing}
	if s.Dropped == nil {
		s.Dropped = []string{}
	}
	if s.Missing == nil {
		s.Missing = []string{}
	}
	return s
}

// bbHostReading reads one saved Blackbox for the two windows and answers what Step 9
// (the host) says, with the gap warning.
func (h *handler) bbHostReading(w http.ResponseWriter, r *http.Request, id string) {
	if !h.bbReady(w) {
		return
	}
	w = lateAnswer{w}
	b := h.bb
	var body bbHostBody
	if !decodeJSON(w, r, &body) {
		return
	}
	if !body.Incident.valid() || !body.Reference.valid() {
		writeError(w, http.StatusBadRequest, "Request validation failed.")
		return
	}
	e, err := b.deps.Store.Get(id)
	if err != nil {
		bbStoreFailure(w, err)
		return
	}
	in := investigate.Input{Incident: body.Incident.engine(), Reference: body.Reference.engine()}
	hr, err := b.readHost(r.Context(), e, in.Incident, in.Reference)
	if err != nil {
		st := blackbox.DeriveState(blackbox.StateInput{Placed: true, Err: err})
		failFromLook(w, bbLook{Err: err, State: st})
		return
	}
	res := in.ApplyHost(hr.Input)
	step := investigate.Analyze(in).Steps[9]
	if step.UntestedSpans == nil {
		step.UntestedSpans = []investigate.Span{}
	}
	gaps := res.Gaps
	if gaps == nil {
		gaps = []investigate.Span{}
	}
	ans := bbHostAnswer{
		Step: step, H1: res.Lanes["H1"], Gaps: gaps, Onset: res.Onset, TopProcess: res.TopProcess,
		Covered: res.Covered, Note: res.Note, Read: summarize(hr.Report), State: hr.State,
	}
	if ans.H1 == "" {
		ans.H1 = investigate.Unknown
	}
	writeJSON(w, http.StatusOK, ans, maxResponseBytes)
}

/* ------------------------------------------------------------ the case */

// blackboxTagKind is the SourceTag kind of a Blackbox a case uses. The tag holds
// the Blackbox name as its label and nothing else: no address, no key.
const blackboxTagKind = "blackbox"

// applyBlackboxLane adds the host lane to an investigation when the case uses a
// Blackbox. The Blackbox is found by its name in the saved list and read with its
// sealed key on this side. A Blackbox that was removed from the list, or cannot be
// read, adds a warning and leaves the host lane unknown.
func (h *handler) applyBlackboxLane(ctx context.Context, c casestore.Case, in *investigate.Input, read *investigationRead) {
	if h.bb == nil {
		return
	}
	var inner casestore.Case = c
	if sc, wrapped := c.(*sharedCase); wrapped {
		inner = sc.Case
	}
	t, ok := inner.(casestore.Tagger)
	if !ok {
		return
	}
	tags, err := t.Sources(ctx)
	if err != nil {
		return
	}
	var names []string
	for _, tag := range tags {
		if tag.Kind != blackboxTagKind {
			continue
		}
		n := strings.TrimSpace(tag.Label)
		dup := false
		for _, x := range names {
			if strings.EqualFold(x, n) {
				dup = true
			}
		}
		if n != "" && !dup {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return
	}
	if len(names) > 1 {
		read.Warnings = append(read.Warnings, "This case uses "+strconv.Itoa(len(names))+" Blackboxes. Only the first, "+names[0]+", is read for the host in this release.")
	}
	name := names[0]
	entries, err := h.bb.deps.Store.List()
	if err != nil {
		read.Warnings = append(read.Warnings, "The saved Blackbox list could not be read, so the host lane was not tested.")
		return
	}
	var entry *bbsaved.Entry
	for i := range entries {
		if strings.EqualFold(entries[i].Name, name) {
			entry = &entries[i]
			break
		}
	}
	if entry == nil {
		read.Warnings = append(read.Warnings, "The Blackbox "+name+" is no longer in the Blackbox list, so the host lane was not tested. Add it again to use it.")
		return
	}
	// The host lane is one part of an investigation with its own total time: a slow recorder must not use up the other lanes' share.
	ctx, cancel := context.WithTimeout(ctx, bbReadTimeout)
	defer cancel()
	hr, err := h.bb.readHost(ctx, *entry, in.Incident, in.Reference)
	if err != nil {
		msg := "The Blackbox " + name + " could not be read, so the host lane was not tested."
		var re *blackbox.ReadError
		if errors.As(err, &re) {
			msg += " " + re.Message
		}
		read.Warnings = append(read.Warnings, msg)
		return
	}
	if hr.Report.Incomplete() {
		read.Warnings = append(read.Warnings, "Part of the Blackbox "+name+" could not be read to the end. What was read is used, and the rest counts as a gap.")
	}
	in.ApplyHost(hr.Input)
}
