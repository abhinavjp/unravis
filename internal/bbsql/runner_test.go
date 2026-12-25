package bbsql

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// runner_test.go pins the Tick contract (BBX-5-10): one tick at a time, one
// connection re-proven at every connect, allowlist-only sends, fixed budgets,
// fixed output shapes, and retention that cannot silently fill the drive.

// fakeSampler is a Sampler over an allowlisted statement. It never builds SQL:
// the runner resolves ID() through Statement.
type fakeSampler struct {
	id       string
	kind     string
	interval time.Duration
	decode   func([]Row) (any, bool, error)
}

func (s *fakeSampler) ID() string              { return s.id }
func (s *fakeSampler) Kind() string            { return s.kind }
func (s *fakeSampler) Interval() time.Duration { return s.interval }
func (s *fakeSampler) Decode(rows []Row) (any, bool, error) {
	if s.decode != nil {
		return s.decode(rows)
	}
	return []Waits{{WaitType: "XET_LRU_BATCH_PAGE", DeltaMs: 1, DeltaTasks: 2}}, false, nil
}

// fakeGatedSampler adds the optional Gate seam. It is a distinct type so a
// plain fakeSampler is never accidentally treated as gated.
type fakeGatedSampler struct {
	fakeSampler
	gateID   string
	gateRows []Row
	closed   bool
}

func (s *fakeGatedSampler) GateID() string { return s.gateID }

func (s *fakeGatedSampler) GateOpen(rows []Row) bool {
	s.gateRows = rows
	return !s.closed
}

func fakeWaitRows(n int) []Row {
	rows := make([]Row, 0, n)
	for i := 0; i < n; i++ {
		rows = append(rows, Row{"wait_type": fmt.Sprintf("XET_LRU_BATCH_PAGE_%d", i),
			"wait_time_ms": int64(i), "waiting_tasks_count": int64(i)})
	}
	return rows
}

// recQuery is the send seam: it records every text in order, replies from a
// table, and can inject an error or a re-entrant Tick.
type recQuery struct {
	mu       sync.Mutex
	seen     []string
	replies  map[string][]Row
	errFor   func(text string) error
	onQuery  func(text string)
	tickHook func()
}

func (q *recQuery) Query(ctx context.Context, text string) ([]Row, error) {
	q.mu.Lock()
	q.seen = append(q.seen, text)
	q.mu.Unlock()
	if q.onQuery != nil {
		q.onQuery(text)
	}
	// The seam honours its deadline the way the driver does, so a test that
	// overruns the tick budget sees the same fixed timeout error as production.
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if q.errFor != nil {
		if err := q.errFor(text); err != nil {
			return nil, err
		}
	}
	if rows, ok := q.replies[text]; ok {
		return rows, nil
	}
	return nil, nil
}

func (q *recQuery) texts() []string {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]string(nil), q.seen...)
}

func (q *recQuery) count(want string) int {
	n := 0
	for _, text := range q.texts() {
		if text == want {
			n++
		}
	}
	return n
}

func (q *recQuery) countID(id string) int {
	text, ok := Statement(id)
	if !ok {
		panic("test uses a non-allowlisted id " + id)
	}
	return q.count(text)
}

// ceilingOK replies to the two control statements the way a compliant login
// does: no privileged role flag set, no permission outside the ceiling.
func ceilingOK(q *recQuery) {
	row := Row{}
	for _, name := range ceilingRoleNames {
		row[name] = int64(0)
	}
	q.replies[Statements["bb:ceiling_role"]] = []Row{row}
	q.replies[Statements["bb:ceiling_perms"]] = nil
}

type runnerOpts struct {
	samplers []Sampler
	now      time.Time
	closeFn  func() error
}

func newFakeRunner(t *testing.T, q *recQuery, opts runnerOpts) *Runner {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "sql")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if q != nil {
		ceilingOK(q)
	}
	r := NewRunner(dir, ConnConfig{})
	r.samplers = opts.samplers
	r.Now = func() time.Time { return opts.now }
	closer := opts.closeFn
	if closer == nil {
		closer = func() error { return nil }
	}
	r.Connect = func(ConnConfig) (Queryer, func() error, error) { return q, closer, nil }
	return r
}

func readSampleLines(t *testing.T, dir string) []SampleDoc {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, "bb-sql-*.ndjson"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	var out []SampleDoc
	for _, p := range matches {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read %s: %v", p, err)
		}
		for _, raw := range strings.Split(string(data), "\n") {
			raw = strings.TrimSuffix(raw, "\r")
			if raw == "" {
				continue
			}
			var doc SampleDoc
			if err := json.Unmarshal([]byte(raw), &doc); err != nil {
				t.Fatalf("bad ndjson line %q: %v", raw, err)
			}
			out = append(out, doc)
		}
	}
	return out
}

func readStatusRaw(t *testing.T, dir string) StatusDoc {
	t.Helper()
	data, err := os.ReadFile(StatusPath(dir))
	if err != nil {
		t.Fatalf("read status: %v", err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var doc StatusDoc
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("status shape is not the fixed C11 fields: %v", err)
	}
	return doc
}

func sampleCount(t *testing.T, dir, kind string) int {
	t.Helper()
	n := 0
	for _, doc := range readSampleLines(t, dir) {
		if doc.Kind == kind {
			n++
		}
	}
	return n
}

func baseSampler(id, kind string) *fakeSampler {
	return &fakeSampler{id: id, kind: kind, interval: BaseInterval}
}

func TestTickSendsCeilingThenEachDueStatement(t *testing.T) {
	now := time.Date(2026, 3, 4, 5, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{
		Statements["bb:waits"]:      fakeWaitRows(3),
		Statements["bb:schedulers"]: {{}},
	}}
	r := newFakeRunner(t, q, runnerOpts{
		now: now,
		samplers: []Sampler{
			baseSampler("bb:schedulers", "schedulers"),
			baseSampler("bb:waits", "waits"),
		},
	})

	if err := r.Tick(now); err != nil {
		t.Fatalf("tick: %v", err)
	}

	texts := q.texts()
	if len(texts) == 0 {
		t.Fatal("nothing was sent")
	}
	// C8: the ceiling is proven before any sample statement.
	if texts[0] != Statements["bb:ceiling_role"] || texts[1] != Statements["bb:ceiling_perms"] {
		t.Fatalf("first sends are not the ceiling check: %q", texts[:2])
	}
	if q.countID("bb:waits") != 1 || q.countID("bb:schedulers") != 1 {
		t.Fatalf("each due sampler sends once, got %d waits / %d schedulers",
			q.countID("bb:waits"), q.countID("bb:schedulers"))
	}

	lines := readSampleLines(t, r.Dir)
	if len(lines) != 2 {
		t.Fatalf("sample lines = %d, want 2", len(lines))
	}
	for _, doc := range lines {
		if doc.V != 1 {
			t.Errorf("sample version = %d, want 1", doc.V)
		}
		if !doc.T.Equal(now) {
			t.Errorf("sample t = %v, want %v (the tick clock, in UTC)", doc.T, now)
		}
	}
	status := readStatusRaw(t, r.Dir)
	if !status.Enabled || status.State != StateOn || status.Failures != 0 || status.LastOK == nil {
		t.Errorf("status = %+v, want enabled/on/0/lastOK", status)
	}
	if r.Skipped() != 0 || r.Running() {
		t.Errorf("skipped = %d, running = %v after a completed tick", r.Skipped(), r.Running())
	}
}

// TestTickNeverQueuesOrOverlaps pins C4: a tick that starts while one is
// running is skipped and counted, and adds no sends of its own.
func TestTickNeverQueuesOrOverlaps(t *testing.T) {
	now := time.Date(2026, 3, 4, 6, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	r := newFakeRunner(t, q, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:waits", "waits")},
	})
	var innerErr error
	reentered := false
	q.onQuery = func(text string) {
		if text != Statements["bb:waits"] || reentered {
			return
		}
		reentered = true
		innerErr = r.Tick(now) // the timer fires while this tick is mid-flight
	}

	if err := r.Tick(now); err != nil {
		t.Fatalf("outer tick: %v", err)
	}
	if innerErr != nil {
		t.Fatalf("skipped tick returned %v, want nil", innerErr)
	}
	if !reentered {
		t.Fatal("the tick never re-entered, so overlap was not exercised")
	}
	if r.Skipped() != 1 {
		t.Errorf("Skipped() = %d, want 1", r.Skipped())
	}
	if got := q.countID("bb:waits"); got != 1 {
		t.Errorf("bb:waits sent %d times, want 1 (the skipped tick must send nothing)", got)
	}
	if got := sampleCount(t, r.Dir, "waits"); got != 1 {
		t.Errorf("waits samples = %d, want 1 (the skipped tick writes nothing)", got)
	}
}

// TestAutoOffSurvivesRestartWithoutQuerying: the persisted auto-off is
// authoritative, so a tick writes status and touches neither SQL nor samples.
func TestTickAutoOffWritesStatusOnly(t *testing.T) {
	now := time.Date(2026, 3, 4, 7, 0, 0, 0, time.UTC)
	dir := filepath.Join(t.TempDir(), "sql")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := Save(filepath.Join(dir, "state.json"), State{Interval: MaxInterval, Failures: 10, AutoOff: true, State: StateAutoOff}); err != nil {
		t.Fatalf("seed state: %v", err)
	}
	sent := 0
	q := &recQuery{replies: map[string][]Row{}}
	q.onQuery = func(string) { sent++ }
	r := NewRunner(dir, ConnConfig{})
	r.samplers = []Sampler{baseSampler("bb:waits", "waits")}
	r.Now = func() time.Time { return now }
	r.Connect = func(ConnConfig) (Queryer, func() error, error) { return q, func() error { return nil }, nil }

	if err := r.Tick(now); err != nil {
		t.Fatalf("tick while auto-off: %v", err)
	}
	if sent != 0 {
		t.Errorf("%d statements sent while auto-off, want 0", sent)
	}
	if len(readSampleLines(t, dir)) != 0 {
		t.Error("an auto-off tick wrote samples")
	}
	status := readStatusRaw(t, dir)
	if status.Enabled || status.State != StateAutoOff {
		t.Errorf("status = %+v, want disabled/auto-off", status)
	}
}

// TestCeilingRunsAtEveryConnect: a failure drops the connection, so the next
// tick must re-prove rights before sampling again (C8).
func TestCeilingRunsAtEveryConnect(t *testing.T) {
	now := time.Date(2026, 3, 4, 8, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	closes := 0
	r := newFakeRunner(t, q, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:waits", "waits")},
		closeFn: func() error {
			closes++
			return nil
		},
	})
	q.errFor = func(text string) error {
		if text == Statements["bb:waits"] {
			return &Error{CodeNetwork, "The local SQL Server could not be reached."}
		}
		return nil
	}

	if err := r.Tick(now); err != nil {
		var e *Error
		if !errors.As(err, &e) || e.Code != CodeNetwork {
			t.Fatalf("tick error = %v, want code %q", err, CodeNetwork)
		}
	}
	if closes != 1 {
		t.Errorf("closer ran %d times after a failure, want 1 (one connection, dropped on failure)", closes)
	}
	if got := q.countID("bb:ceiling_role"); got != 1 {
		t.Errorf("ceiling_role sent %d times on the failing tick, want 1", got)
	}

	// Heal: the second tick reconnects, so the ceiling runs again.
	q.errFor = nil
	if err := r.Tick(now.Add(BaseInterval)); err != nil {
		t.Fatalf("recovered tick: %v", err)
	}
	if got := q.countID("bb:ceiling_role"); got != 2 {
		t.Errorf("ceiling_role sent %d times across two connects, want 2", got)
	}
	if r.CurrentState().AutoOff {
		t.Error("a single failure latched auto-off, want back-off only")
	}
}

// TestPermissionFailureIsDeniedAndOwnerOnly: permission and login
// failures go straight to auto-off, which no later tick can clear.
func TestPermissionFailureIsDeniedAndOwnerOnly(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)
	for _, code := range []string{CodePermission, CodeLoginFailed} {
		q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
		q.errFor = func(text string) error {
			if text == Statements["bb:ceiling_role"] {
				return classified(code)
			}
			return nil
		}
		r := newFakeRunner(t, q, runnerOpts{
			now:      now,
			samplers: []Sampler{baseSampler("bb:waits", "waits")},
		})
		err := r.Tick(now)
		var e *Error
		if !errors.As(err, &e) || e.Code != code {
			t.Fatalf("%s: tick error = %v, want the fixed code", code, err)
		}
		if e.Message != classified(code).Message {
			t.Errorf("%s: message = %q, want the fixed sentence %q", code, e.Message, classified(code).Message)
		}
		st := r.CurrentState()
		if !st.AutoOff || st.State != StateDenied {
			t.Errorf("%s: state = %+v, want auto-off/denied", code, st)
		}
		status := readStatusRaw(t, r.Dir)
		if status.Enabled || status.State != StateDenied {
			t.Errorf("%s: status = %+v, want disabled/denied", code, status)
		}
		// Later ticks must not try again: only OwnerEnable re-arms the service.
		before := len(q.texts())
		if err := r.Tick(now.Add(time.Minute)); err != nil {
			t.Fatalf("%s: tick after denial: %v", code, err)
		}
		if got := len(q.texts()); got != before {
			t.Errorf("%s: sent %d more statements after denial, want 0", code, got-before)
		}
	}
}

// TestDriverTextNeverReachesDiskOrLog (C10): a raw driver error naming a
// database, an instance and a login must only ever surface as its fixed code,
// in the return value, the log and the files on disk. The send seam converts
// query errors itself, so this goes in through connect, where the driver's own
// text is what the runner receives.
func TestDriverTextNeverReachesDiskOrLog(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 30, 0, 0, time.UTC)
	raw := errors.New(`Cannot open database "ProdFin" requested by the login. ` +
		`Login failed for user 'CORP\svc-blackbox'.`)
	var logs []string
	r := newFakeRunner(t, nil, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:waits", "waits")},
	})
	r.Connect = func(ConnConfig) (Queryer, func() error, error) { return nil, nil, raw }
	r.Log = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }

	err := r.Tick(now)
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeLoginFailed {
		t.Fatalf("tick error = %v, want code %q", err, CodeLoginFailed)
	}
	if len(logs) == 0 {
		t.Error("a failed tick logged nothing")
	}

	for _, secret := range []string{"svc-blackbox", "ProdFin", "CORP", "Cannot open database"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("returned error leaks %q: %v", secret, err)
		}
		for _, line := range logs {
			if strings.Contains(line, secret) {
				t.Errorf("log leaks %q: %q", secret, line)
			}
			if !strings.Contains(line, CodeLoginFailed) {
				t.Errorf("log line %q does not name the fixed code", line)
			}
		}
		matches, globErr := filepath.Glob(filepath.Join(r.Dir, "*"))
		if globErr != nil {
			t.Fatalf("glob: %v", globErr)
		}
		for _, p := range matches {
			data, readErr := os.ReadFile(p)
			if readErr != nil {
				t.Fatalf("read %s: %v", p, readErr)
			}
			if strings.Contains(string(data), secret) {
				t.Errorf("%s leaks %q on disk", filepath.Base(p), secret)
			}
		}
	}
	if !r.CurrentState().AutoOff {
		t.Error("a login failure did not latch auto-off, so it would retry forever")
	}
}

// TestSamplerOutsideAllowlistFailsClosed: a sampler cannot make the runner send
// anything that is not allowlisted.
func TestSamplerOutsideAllowlistFailsClosed(t *testing.T) {
	now := time.Date(2026, 3, 4, 10, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{}}
	r := newFakeRunner(t, q, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:does_not_exist", "ghost")},
	})
	err := r.Tick(now)
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeNotAllowed {
		t.Fatalf("tick error = %v, want code %q", err, CodeNotAllowed)
	}
	if len(q.texts()) != 2 {
		t.Errorf("statements sent = %d, want only the 2 ceiling checks", len(q.texts()))
	}
	if len(readSampleLines(t, r.Dir)) != 0 {
		t.Error("a non-allowlisted sampler wrote a sample")
	}
}

// TestGateClosesTheSampler: with the feature absent the gate statement is sent
// and the sampler's own DMV query never is, and nothing is written. The closed
// gate still advances the due time, so it is re-checked on the sampler's own
// cadence instead of every tick.
func TestGateClosesTheSampler(t *testing.T) {
	now := time.Date(2026, 3, 4, 11, 0, 0, 0, time.UTC)
	gated := &fakeGatedSampler{
		fakeSampler: fakeSampler{id: "bb:ag", kind: "ag", interval: DemotedInterval},
		gateID:      "bb:hadr",
		closed:      true,
	}
	q := &recQuery{replies: map[string][]Row{
		Statements["bb:hadr"]: {{"hadr": int64(0)}},
		Statements["bb:ag"]:   {{"database_id": int64(7), "synchronization_state": int64(1)}},
	}}
	r := newFakeRunner(t, q, runnerOpts{now: now, samplers: []Sampler{gated}})

	if err := r.Tick(now); err != nil {
		t.Fatalf("tick with a closed gate: %v", err)
	}
	if q.countID("bb:hadr") != 1 {
		t.Errorf("gate statement sent %d times, want 1", q.countID("bb:hadr"))
	}
	if got := q.countID("bb:ag"); got != 0 {
		t.Errorf("bb:ag sent %d times behind a closed gate, want 0", got)
	}
	if sampleCount(t, r.Dir, "ag") != 0 {
		t.Error("a closed gate still wrote an ag sample")
	}
	if gated.gateRows == nil {
		t.Fatal("GateOpen never saw the gate rows")
	}

	// Closed gate advances lastRun: the next tick must not re-send the gate.
	if err := r.Tick(now.Add(BaseInterval)); err != nil {
		t.Fatalf("second tick: %v", err)
	}
	if got := q.countID("bb:hadr"); got != 1 {
		t.Errorf("gate sent %d times on the tick right after a closed gate, want 1 (due time must advance)", got)
	}

	// Open gate: the sampler's statement goes and a line lands.
	gated.closed = false
	q.replies[Statements["bb:hadr"]] = []Row{{"hadr": int64(1)}}
	if err := r.Tick(now.Add(DemotedInterval)); err != nil {
		t.Fatalf("tick with the gate open: %v", err)
	}
	if q.countID("bb:hadr") != 2 {
		t.Errorf("gate sent %d times on its own cadence, want 2", q.countID("bb:hadr"))
	}
	if q.countID("bb:ag") != 1 {
		t.Errorf("bb:ag sent %d times with the gate open, want 1", q.countID("bb:ag"))
	}
	if sampleCount(t, r.Dir, "ag") != 1 {
		t.Errorf("ag samples = %d, want 1", sampleCount(t, r.Dir, "ag"))
	}
}

// TestUnreadableGateStaysClosed: a gate that cannot be read must not become a
// stream of sample failures, and must not query the feature either.
func TestUnreadableGateStaysClosed(t *testing.T) {
	now := time.Date(2026, 3, 4, 12, 0, 0, 0, time.UTC)
	gated := &fakeGatedSampler{
		fakeSampler: fakeSampler{id: "bb:ag", kind: "ag", interval: DemotedInterval},
		gateID:      "bb:hadr",
	}
	q := &recQuery{replies: map[string][]Row{}}
	q.errFor = func(text string) error {
		if text == Statements["bb:hadr"] {
			return &Error{CodeTimeout, "the gate ran long"}
		}
		return nil
	}
	r := newFakeRunner(t, q, runnerOpts{now: now, samplers: []Sampler{gated}})
	if err := r.Tick(now); err != nil {
		t.Fatalf("tick: %v", err)
	}
	if got := q.countID("bb:ag"); got != 0 {
		t.Errorf("bb:ag sent %d times when its gate failed, want 0", got)
	}
	if sampleCount(t, r.Dir, "ag") != 0 {
		t.Error("a failed gate still wrote an ag sample")
	}
	if r.CurrentState().Failures != 0 {
		t.Errorf("failures = %d, want 0: an unreadable gate is not an instance failure", r.CurrentState().Failures)
	}
}

// TestGateRightsErrorStillFailsTheTick: a gate that is refused is a C8/C10
// problem, not a missing feature, so it must reach fail().
func TestGateRightsErrorStillFailsTheTick(t *testing.T) {
	now := time.Date(2026, 3, 4, 12, 30, 0, 0, time.UTC)
	gated := &fakeGatedSampler{
		fakeSampler: fakeSampler{id: "bb:ag", kind: "ag", interval: DemotedInterval},
		gateID:      "bb:hadr",
	}
	q := &recQuery{replies: map[string][]Row{}}
	q.errFor = func(text string) error {
		if text == Statements["bb:hadr"] {
			return &Error{CodePermission, "refused"}
		}
		return nil
	}
	r := newFakeRunner(t, q, runnerOpts{now: now, samplers: []Sampler{gated}})
	err := r.Tick(now)
	var e *Error
	if !errors.As(err, &e) || e.Code != CodePermission {
		t.Fatalf("tick error = %v, want code %q", err, CodePermission)
	}
	if !r.CurrentState().AutoOff {
		t.Error("a refused gate did not latch auto-off")
	}
}

// TestDueSchedulingKeepsCadences: 15 s items every tick, 60 s items every
// fourth tick, with one shared clock.
func TestDueSchedulingKeepsCadences(t *testing.T) {
	now := time.Date(2026, 3, 4, 13, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{
		Statements["bb:waits"]:     fakeWaitRows(1),
		Statements["bb:filestats"]: {{}},
	}}
	r := newFakeRunner(t, q, runnerOpts{
		now: now,
		samplers: []Sampler{
			baseSampler("bb:waits", "waits"),
			&fakeSampler{id: "bb:filestats", kind: "filestats", interval: DemotedInterval},
		},
	})

	const ticks = 8
	for i := 0; i < ticks; i++ {
		if err := r.Tick(now); err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
		now = now.Add(BaseInterval)
	}
	if got := q.countID("bb:waits"); got != ticks {
		t.Errorf("bb:waits sent %d times over %d ticks, want %d", got, ticks, ticks)
	}
	if got := q.countID("bb:filestats"); got != ticks/4 {
		t.Errorf("bb:filestats sent %d times over %d ticks, want %d", got, ticks, ticks/4)
	}
	if got := q.countID("bb:ceiling_role"); got != 1 {
		t.Errorf("ceiling ran %d times over %d ticks on one connection, want 1", got, ticks)
	}
}

// TestDueJitter pins CORR-2: a slot read a hair early must still run. Run keeps
// fixed-rate monotonic deadlines, but the tick stamps the WALL clock, so a slot
// can be read a few tens of milliseconds before the exact interval has elapsed
// (timer granularity, a clock correction). Comparing with the bare interval
// then drops that whole slot and the 15 s items silently halve their cadence.
// due() allows a bounded slack instead - a tenth of the interval, at most one
// second - while the 60 s items must still not be pulled forward.
func TestDueJitter(t *testing.T) {
	base := time.Date(2026, 3, 4, 13, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{
		Statements["bb:waits"]:     fakeWaitRows(1),
		Statements["bb:filestats"]: {{}},
	}}
	clock := base
	r := newFakeRunner(t, q, runnerOpts{
		now: base,
		samplers: []Sampler{
			baseSampler("bb:waits", "waits"),
			&fakeSampler{id: "bb:filestats", kind: "filestats", interval: DemotedInterval},
		},
	})
	r.Now = func() time.Time { return clock }

	// Deterministic jitter in [0,50ms] - no clock, locale, home folder or network
	// input - so the run is identical every time and under load.
	const slots = 200
	early, prev := 0, time.Duration(0)
	for i := 0; i < slots; i++ {
		jitter := time.Duration(i*37%51) * time.Millisecond
		if i > 0 && jitter < prev {
			early++
		}
		prev = jitter
		clock = base.Add(time.Duration(i)*BaseInterval + jitter)
		if err := r.Tick(clock); err != nil {
			t.Fatalf("slot %d: %v", i, err)
		}
	}
	if early == 0 {
		t.Fatal("the jitter never went backwards, so an early slot was never exercised")
	}
	if got := q.countID("bb:waits"); got != slots {
		t.Errorf("bb:waits ran %d times over %d slots, want every slot (%d slots read early)", got, slots, early)
	}
	if got := sampleCount(t, r.Dir, "waits"); got != slots {
		t.Errorf("waits samples = %d, want %d (one per slot)", got, slots)
	}
	// The slack is bounded: the 60 s items still run every fourth slot, never on
	// the third, so jitter cannot turn them into 45 s items.
	if got := q.countID("bb:filestats"); got != slots/4 {
		t.Errorf("bb:filestats ran %d times over %d slots, want %d", got, slots, slots/4)
	}
	if r.Skipped() != 0 {
		t.Errorf("skipped = %d, want 0 (no tick overlapped)", r.Skipped())
	}

	// The backward-clock guard is kept: a wall clock that moved behind the last
	// run makes the sampler due at once, never stalled until it catches up.
	clock = clock.Add(-time.Hour)
	if err := r.Tick(clock); err != nil {
		t.Fatalf("tick after the clock moved back: %v", err)
	}
	if got := q.countID("bb:waits"); got != slots+1 {
		t.Errorf("bb:waits ran %d times after the clock moved back, want %d", got, slots+1)
	}
}

// TestOneSuccessPerTick: OnSuccess halves the interval, so calling it once per
// tick (not once per sampler) is what keeps a back-off step per tick.
func TestOneSuccessPerTick(t *testing.T) {
	now := time.Date(2026, 3, 4, 14, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{
		Statements["bb:waits"]:      fakeWaitRows(1),
		Statements["bb:schedulers"]: {{}},
		Statements["bb:tempdb"]:     {{}},
	}}
	r := newFakeRunner(t, q, runnerOpts{
		now: now,
		samplers: []Sampler{
			baseSampler("bb:waits", "waits"),
			baseSampler("bb:schedulers", "schedulers"),
			baseSampler("bb:tempdb", "tempdb"),
		},
	})
	r.state = State{Interval: 4 * BaseInterval, Failures: 2, State: StateBackingOff}

	if err := r.Tick(now); err != nil {
		t.Fatalf("tick: %v", err)
	}
	if got := r.CurrentState().Interval; got != 2*BaseInterval {
		t.Errorf("interval after one successful tick = %v, want %v (halve once, not three times)",
			got, 2*BaseInterval)
	}
	if got := r.CurrentState().Failures; got != 0 {
		t.Errorf("failures after success = %d, want 0", got)
	}
}

// TestFreeSpaceFloorStopsTheTick: below the owner's floor the tick writes
// nothing and reports the fixed disk code, without counting an instance
// failure (State tracks the instance, not the drive).
func TestFreeSpaceFloorStopsTheTick(t *testing.T) {
	now := time.Date(2026, 3, 4, 15, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	r := newFakeRunner(t, q, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:waits", "waits")},
	})
	r.MinFreePercent = 10
	r.FreePercent = func(string) (float64, error) { return 4.2, nil }

	err := r.Tick(now)
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeDiskLow {
		t.Fatalf("tick error = %v, want code %q", err, CodeDiskLow)
	}
	if len(q.texts()) != 0 {
		t.Errorf("statements sent = %d, want 0 (the floor is checked before connecting)", len(q.texts()))
	}
	if len(readSampleLines(t, r.Dir)) != 0 {
		t.Error("the tick wrote samples below the free-space floor")
	}
	if r.CurrentState().Failures != 0 {
		t.Errorf("failures = %d, want 0 (free space is not an instance failure)", r.CurrentState().Failures)
	}

	// Back above the floor: sampling resumes on its own.
	r.FreePercent = func(string) (float64, error) { return 40, nil }
	if err := r.Tick(now); err != nil {
		t.Fatalf("tick after the drive recovered: %v", err)
	}
	if sampleCount(t, r.Dir, "waits") != 1 {
		t.Error("sampling did not resume above the floor")
	}
}

// TestRotationBoundsTheFolder: old hours are swept, the current hour and any
// name that is not an hour are left alone.
func TestRotationBoundsTheFolder(t *testing.T) {
	now := time.Date(2026, 3, 4, 16, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	r := newFakeRunner(t, q, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:waits", "waits")},
	})
	r.KeepHours = 2

	write := func(name string) string {
		p := filepath.Join(r.Dir, name)
		if err := os.WriteFile(p, []byte("x\n"), 0o600); err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
		return name
	}
	old := write("bb-sql-" + now.Add(-3*time.Hour).UTC().Format(hourLayout) + ".ndjson")
	fresh := write("bb-sql-" + now.Add(-time.Hour).UTC().Format(hourLayout) + ".ndjson")
	oldState := write(StateSamplePrefix + now.Add(-3*time.Hour).UTC().Format(hourLayout) + SampleSuffix)
	bogus := write("bb-sql-20060102-99.ndjson")
	foreign := write("notes.txt")

	if err := r.Tick(now); err != nil {
		t.Fatalf("tick: %v", err)
	}
	for _, name := range []string{fresh, bogus, foreign} {
		if _, err := os.Stat(filepath.Join(r.Dir, name)); err != nil {
			t.Errorf("%s was removed, want kept (%v)", name, err)
		}
	}
	for _, name := range []string{old, oldState} {
		if _, err := os.Stat(filepath.Join(r.Dir, name)); !os.IsNotExist(err) {
			t.Errorf("%s survived rotation, want deleted (older than %d hours)", name, r.KeepHours)
		}
	}
	if _, err := os.Stat(SamplePath(r.Dir, now)); err != nil {
		t.Errorf("this hour's file is missing: %v", err)
	}

	// Rotation is one directory sweep per hour, not one per tick.
	r.rotated = ""
	if err := r.Tick(now.Add(BaseInterval)); err != nil {
		t.Fatalf("second tick: %v", err)
	}
	if r.rotated != now.Add(BaseInterval).UTC().Format(hourLayout) {
		t.Errorf("rotated = %q, want the current hour", r.rotated)
	}
}

// TestValidHour: the file name is the clock rotation reads, so an unparsable or
// impossible hour must never be deleted.
func TestValidHour(t *testing.T) {
	for _, tc := range []struct {
		hour string
		want bool
	}{
		{"20260304-05", true},
		{"20260304-23", true},
		{"20260304-99", false},
		{"20260304-5", false},
		{"20260304505", false},
		{"20261304-05", false},
		{"", false},
	} {
		if got := validHour(tc.hour); got != tc.want {
			t.Errorf("validHour(%q) = %v, want %v", tc.hour, got, tc.want)
		}
	}
}

// TestRemainingClampsItemLimitsToTheTickBudget (C4): an item never gets more
// than the tick has left, and a spent budget stops the loop.
func TestRemainingClampsItemLimitsToTheTickBudget(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if got := remaining(ctx, quickLimit); got > quickLimit || got > 100*time.Millisecond {
		t.Errorf("remaining = %v, want <= the 100ms the tick has left", got)
	}
	if got := remaining(context.Background(), quickLimit); got != quickLimit {
		t.Errorf("remaining without a deadline = %v, want the full %v", got, quickLimit)
	}

	expired, cancelExpired := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancelExpired()
	time.Sleep(20 * time.Millisecond)
	if got := remaining(expired, longLimit); got > 0 {
		t.Errorf("remaining on a spent budget = %v, want <= 0", got)
	}

	if got := itemLimit(BaseInterval); got != quickLimit {
		t.Errorf("itemLimit(15s) = %v, want %v", got, quickLimit)
	}
	if got := itemLimit(DemotedInterval); got != longLimit {
		t.Errorf("itemLimit(60s) = %v, want %v", got, longLimit)
	}
}

// TestTickBudgetStopsTheLoopWithASpentDeadline: when the tick budget is gone
// the remaining samplers wait for the next tick instead of overrunning it.
func TestTickBudgetStopsTheLoopWithASpentDeadline(t *testing.T) {
	now := time.Date(2026, 3, 4, 17, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{
		Statements["bb:waits"]:      fakeWaitRows(1),
		Statements["bb:schedulers"]: {{}},
	}}
	r := newFakeRunner(t, q, runnerOpts{
		now: now,
		samplers: []Sampler{
			baseSampler("bb:waits", "waits"),
			baseSampler("bb:schedulers", "schedulers"),
		},
	})
	// Burn the whole 5 s tick budget inside the first item.
	q.onQuery = func(text string) {
		if text == Statements["bb:waits"] {
			time.Sleep(tickBudget + 50*time.Millisecond)
		}
	}
	// BL-812: a slow answer is not a failure. The first item ate the whole budget, so the tick ends without an error, the second
	// item waits for the next tick, and the state is untouched.
	if err := r.Tick(now); err != nil {
		t.Fatalf("tick error = %v, want nil: a slow answer is not a failure", err)
	}
	if got := q.countID("bb:schedulers"); got != 0 {
		t.Errorf("bb:schedulers sent %d times after the budget was spent, want 0", got)
	}
	if st := r.CurrentState(); st.Failures != 0 || st.AutoOff || st.Interval != BaseInterval {
		t.Errorf("state after a slow tick = %+v, want no failures, not auto-off, base interval", st)
	}
}

// TestRunStopsWithTheContextAndClosesTheConnection: leaving the service must
// release the one connection it holds, so the next start can open it again.
func TestRunStopsWithTheContextAndClosesTheConnection(t *testing.T) {
	now := time.Date(2026, 3, 4, 18, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	closed := 0
	r := newFakeRunner(t, q, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:waits", "waits")},
		closeFn: func() error {
			closed++
			return nil
		},
	})
	// Establish the connection first: Run's exit path is what releases it.
	if err := r.Tick(now); err != nil {
		t.Fatalf("setup tick: %v", err)
	}
	if closed != 0 {
		t.Fatalf("the closer ran %d times during a successful tick, want 0", closed)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run returned %v, want nil on context cancel", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run ignored the cancelled context")
	}
	if got := len(q.texts()); got != 3 {
		t.Errorf("statements sent = %d, want the 3 from the setup tick only", got)
	}
	if closed != 1 {
		t.Errorf("connection closed %d times on exit, want 1 (one connection, always released)", closed)
	}
	if r.Running() {
		t.Error("Run left the runner marked running")
	}
}

// TestStatePersistsAndAutoOffSurvivesRestart: the runner writes its own state
// next to the samples, and a restart reads the auto-off back.
func TestStatePersistsAndAutoOffSurvivesRestart(t *testing.T) {
	now := time.Date(2026, 3, 4, 19, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	q.errFor = func(text string) error {
		if text == Statements["bb:waits"] {
			return &Error{CodePermission, "refused"}
		}
		return nil
	}
	r := newFakeRunner(t, q, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:waits", "waits")},
	})

	// A permission failure latches at once (connection trouble no longer does: see TestConnectionTroubleKeepsRetrying).
	if err := r.Tick(now); err == nil {
		t.Fatal("want the injected failure")
	}
	st := r.CurrentState()
	if !st.AutoOff {
		t.Fatalf("state = %+v, want auto-off after a permission failure", st)
	}
	if st.State != StateDenied {
		t.Errorf("state string = %q, want %q", st.State, StateDenied)
	}

	// The persisted file is the same state, and a new Runner on the same folder
	// reads it back: nothing here can clear it.
	reloaded, err := Load(filepath.Join(r.Dir, "state.json"))
	if err != nil {
		t.Fatalf("load persisted state: %v", err)
	}
	if !reloaded.AutoOff || reloaded.Failures != st.Failures {
		t.Errorf("persisted state = %+v, want auto-off with %d failures", reloaded, st.Failures)
	}

	sent := 0
	q2 := &recQuery{replies: map[string][]Row{}}
	ceilingOK(q2)
	q2.onQuery = func(string) { sent++ }
	r2 := NewRunner(r.Dir, ConnConfig{})
	r2.samplers = []Sampler{baseSampler("bb:waits", "waits")}
	r2.Now = func() time.Time { return now }
	r2.Connect = func(ConnConfig) (Queryer, func() error, error) { return q2, func() error { return nil }, nil }
	if err := r2.Tick(now); err != nil {
		t.Fatalf("tick on the restarted service: %v", err)
	}
	if sent != 0 {
		t.Errorf("the restarted service sent %d statements while auto-off, want 0", sent)
	}

	// OwnerEnable is the only door back.
	OwnerEnable(&r2.state)
	if err := Save(filepath.Join(r2.Dir, "state.json"), r2.state); err != nil {
		t.Fatalf("owner enable: %v", err)
	}
	r3 := NewRunner(r2.Dir, ConnConfig{})
	r3.samplers = []Sampler{baseSampler("bb:waits", "waits")}
	r3.Now = func() time.Time { return now }
	r3.Connect = func(ConnConfig) (Queryer, func() error, error) { return q2, func() error { return nil }, nil }
	if err := r3.Tick(now); err != nil {
		t.Fatalf("tick after the owner re-enabled: %v", err)
	}
	if q2.countID("bb:waits") != 1 {
		t.Errorf("bb:waits sent %d times after OwnerEnable, want 1", q2.countID("bb:waits"))
	}
}

// TestDecodeFailureIsAFixedError: a sampler that cannot decode its rows fails
// the tick with a fixed code and writes a partial-free line count of zero.
func TestDecodeFailureIsAFixedError(t *testing.T) {
	now := time.Date(2026, 3, 4, 20, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	r := newFakeRunner(t, q, runnerOpts{
		now: now,
		samplers: []Sampler{&fakeSampler{
			id: "bb:waits", kind: "waits", interval: BaseInterval,
			decode: func([]Row) (any, bool, error) {
				return nil, false, errors.New("driver said something verbose")
			},
		}},
	})
	err := r.Tick(now)
	var e *Error
	if !errors.As(err, &e) || e.Code != CodeFailed {
		t.Fatalf("tick error = %v, want code %q", err, CodeFailed)
	}
	if strings.Contains(err.Error(), "verbose") {
		t.Errorf("error text leaked: %v", err)
	}
	if sampleCount(t, r.Dir, "waits") != 0 {
		t.Error("an undecodable sample was still written")
	}
	if r.CurrentState().Failures != 1 {
		t.Errorf("failures = %d, want 1", r.CurrentState().Failures)
	}
}

// obsSampler is a fakeSampler that keeps every Observation the runner hands it
// and records how many were already in hand when each Decode started, so a test
// can see both the stamp the runner chose and the Observe-before-Decode order.
// The runner is single-goroutine (Tick is non-re-entrant), so no locking.
type obsSampler struct {
	fakeSampler
	obs         []Observation
	obsAtDecode []int
}

func (s *obsSampler) Observe(o Observation) { s.obs = append(s.obs, o) }

func (s *obsSampler) Decode(rows []Row) (any, bool, error) {
	s.obsAtDecode = append(s.obsAtDecode, len(s.obs))
	return s.fakeSampler.Decode(rows)
}

// TestTickObservationTimeIsPostQuery pins CORR-4: Observation.Time is when the
// counters were actually read - the runner clock stamped right AFTER the query
// returns - not the tick start. A delta is a difference of two sightings, so a
// tick-start stamp overstates every span by the query's own duration and hides
// that the read happened late. SampleDoc.T and the hourly file name are the
// OTHER clock and must not move: they are the tick slot the sample belongs to.
func TestTickObservationTimeIsPostQuery(t *testing.T) {
	base := time.Date(2026, 3, 4, 5, 0, 0, 0, time.UTC)
	// Every query burns 3 s of the runner clock. The last tick starts at
	// 05:59:59, so its post-query stamp falls in the NEXT hour: exactly the
	// case that would move the sample between hourly files if the stamp leaked
	// into the bucketing.
	const queryCost = 3 * time.Second
	starts := []time.Time{base, base.Add(BaseInterval), base.Add(time.Hour - time.Second)}
	clock := base
	s := &obsSampler{fakeSampler: *baseSampler("bb:waits", "waits")}
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	q.onQuery = func(text string) {
		if text == Statements["bb:waits"] {
			clock = clock.Add(queryCost)
		}
	}
	r := newFakeRunner(t, q, runnerOpts{now: base, samplers: []Sampler{s}})
	r.Now = func() time.Time { return clock }

	for i, start := range starts {
		clock = start
		if err := r.Tick(start); err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
	}
	if len(s.obs) != len(starts) {
		t.Fatalf("observations = %d, want %d", len(s.obs), len(starts))
	}
	for i, o := range s.obs {
		want := starts[i].Add(queryCost)
		if !o.Time.Equal(want) {
			t.Errorf("observation %d Time = %v, want the post-query stamp %v (tick start was %v)",
				i, o.Time, want, starts[i])
		}
		if o.Time.Location() != time.UTC {
			t.Errorf("observation %d Time = %v, want UTC", i, o.Time)
		}
	}
	// Delta spacing: two ticks 15 s apart with the same query cost are 15 s
	// apart in observation time, and every stamp stays inside its own slot.
	if got := s.obs[1].Time.Sub(s.obs[0].Time); got != BaseInterval {
		t.Errorf("observation spacing = %v, want the %v cadence", got, BaseInterval)
	}
	for i := range s.obs {
		if s.obs[i].Time.Before(starts[i]) {
			t.Errorf("observation %d Time = %v, before its own tick start %v", i, s.obs[i].Time, starts[i])
		}
		if i+1 < len(s.obs) && s.obs[i].Time.After(starts[i+1]) {
			t.Errorf("observation %d Time = %v overran the next tick start %v", i, s.obs[i].Time, starts[i+1])
		}
	}
	for i, n := range s.obsAtDecode {
		if n != i+1 {
			t.Errorf("decode %d saw %d observations, want %d (Observe still runs before Decode)", i, n, i+1)
		}
	}
	lines := readSampleLines(t, r.Dir)
	if len(lines) != len(starts) {
		t.Fatalf("sample lines = %d, want %d", len(lines), len(starts))
	}
	for i, doc := range lines {
		if !doc.T.Equal(starts[i]) {
			t.Errorf("sample %d t = %v, want the tick start %v (hourly bucketing clock)", i, doc.T, starts[i])
		}
	}
	if _, err := os.Stat(SamplePath(r.Dir, starts[len(starts)-1])); err != nil {
		t.Errorf("the straddling tick did not land in its own hour file: %v", err)
	}
	if _, err := os.Stat(SamplePath(r.Dir, starts[len(starts)-1].Add(queryCost))); !os.IsNotExist(err) {
		t.Error("a next-hour file exists: the post-query stamp leaked into the hourly bucketing")
	}
}

// waitsRowsFor is one top-20 reply with a given cumulative wait_time_ms, so a
// stateful sampler has a real counter series to subtract.
func waitsRowsFor(cum int64) []Row {
	return []Row{{"wait_type": "XET_LRU_BATCH_PAGE", "wait_time_ms": cum, "waiting_tasks_count": cum / 100}}
}

// waitsDeltaAt reads one sample line's waits payload (nil when the cycle only
// recorded a baseline).
func waitsDeltaAt(t *testing.T, dir string, idx int) []Waits {
	t.Helper()
	lines := readSampleLines(t, dir)
	if idx >= len(lines) {
		t.Fatalf("sample lines = %d, want more than %d", len(lines), idx)
	}
	if lines[idx].Rows == nil {
		return nil
	}
	data, err := json.Marshal(lines[idx].Rows)
	if err != nil {
		t.Fatalf("re-encode rows: %v", err)
	}
	var out []Waits
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("decode rows: %v", err)
	}
	return out
}

// TestTickObservationSpacingKeepsDeltaContinuity guards the risk of CORR-4 on
// the real delta sampler: the post-query stamp must not make the runner break a
// sampler's continuity. The observation span has to stay the real gap between
// two counter reads, no delta may span the failure gap, and one read yields
// exactly one line - nothing dropped, nothing counted twice.
func TestTickObservationSpacingKeepsDeltaContinuity(t *testing.T) {
	base := time.Date(2026, 3, 4, 6, 0, 0, 0, time.UTC)
	const queryCost = 3 * time.Second
	clock := base
	s := &waitsSampler{}
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: waitsRowsFor(100)}}
	q.onQuery = func(text string) {
		if text == Statements["bb:waits"] {
			clock = clock.Add(queryCost)
		}
	}
	r := newFakeRunner(t, q, runnerOpts{now: base, samplers: []Sampler{s}})
	r.Now = func() time.Time { return clock }

	tick := func(i int, start time.Time) {
		t.Helper()
		clock = start
		if err := r.Tick(start); err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
	}
	// waitsSampler keeps only its latest Observation, so snapshot it after every
	// read that got one.
	var seen []Observation
	tickObs := func(i int, start time.Time) {
		t.Helper()
		tick(i, start)
		seen = append(seen, s.obs)
	}

	tickObs(1, base)
	if waitsDeltaAt(t, r.Dir, 0) != nil {
		t.Error("the first cycle emitted a delta with nothing to subtract")
	}
	q.replies[Statements["bb:waits"]] = waitsRowsFor(200)
	tickObs(2, base.Add(DemotedInterval))
	delta := waitsDeltaAt(t, r.Dir, 1)
	if len(delta) != 1 || delta[0].DeltaMs != 100 {
		t.Errorf("second cycle delta = %+v, want one row of 100 ms", delta)
	}
	if len(seen) != 2 {
		t.Fatalf("observations = %d, want 2", len(seen))
	}
	if seen[0].Epoch != seen[1].Epoch {
		t.Errorf("epochs differ across two clean ticks: %d vs %d", seen[0].Epoch, seen[1].Epoch)
	}
	if got := seen[1].Time.Sub(seen[0].Time); got != DemotedInterval {
		t.Errorf("observation span = %v, want the %v cadence the delta covers", got, DemotedInterval)
	}

	// One read fails: no line for it, and the gap it leaves must stay unobserved.
	q.errFor = func(text string) error {
		if text == Statements["bb:waits"] {
			return &Error{CodeNetwork, "unreachable"}
		}
		return nil
	}
	failedAt := base.Add(2 * DemotedInterval)
	clock = failedAt
	if err := r.Tick(failedAt); err == nil {
		t.Fatal("the injected query failure did not reach the tick")
	}
	if got := sampleCount(t, r.Dir, "waits"); got != 2 {
		t.Errorf("waits lines = %d after a failed tick, want 2 (a failed read writes nothing)", got)
	}
	if !seen[1].Time.Equal(s.obs.Time) {
		t.Errorf("the failed read stamped %v, want the last real read %v: an Observation means the counters were read",
			s.obs.Time, seen[1].Time)
	}

	// The first read after the failure rebaselines: the counters it skipped are
	// missing, never attributed to this interval.
	q.errFor = nil
	q.replies[Statements["bb:waits"]] = waitsRowsFor(400)
	tickObs(4, base.Add(3*DemotedInterval))
	if waitsDeltaAt(t, r.Dir, 2) != nil {
		t.Error("the cycle after the failure emitted a delta spanning the gap")
	}
	if len(seen) != 3 {
		t.Fatalf("observations = %d, want 3 (the failed tick observes nothing)", len(seen))
	}
	if seen[2].Epoch == seen[1].Epoch {
		t.Error("the epoch survived a failed read and a reconnect, so the next delta would span the gap")
	}

	q.replies[Statements["bb:waits"]] = waitsRowsFor(500)
	tickObs(5, base.Add(4*DemotedInterval))
	after := waitsDeltaAt(t, r.Dir, 3)
	if len(after) != 1 || after[0].DeltaMs != 100 {
		t.Errorf("post-rebaseline delta = %+v, want one row of 100 ms (not the 400 ms the gap hides)", after)
	}
	if got := sampleCount(t, r.Dir, "waits"); got != 4 {
		t.Errorf("waits lines = %d, want 4 (one per successful read)", got)
	}
	if got := seen[3].Time.Sub(seen[2].Time); got != DemotedInterval {
		t.Errorf("observation span after the failure = %v, want %v", got, DemotedInterval)
	}
	if r.Skipped() != 0 {
		t.Errorf("skipped = %d, want 0", r.Skipped())
	}
}

// TestTruncatedFlagReachesTheLine: C6's cap signal must be visible in the NDJSON.
func TestTruncatedFlagReachesTheLine(t *testing.T) {
	now := time.Date(2026, 3, 4, 21, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(CapWaits + 1)}}
	r := newFakeRunner(t, q, runnerOpts{
		now: now,
		samplers: []Sampler{&fakeSampler{
			id: "bb:waits", kind: "waits", interval: BaseInterval,
			decode: func(rows []Row) (any, bool, error) {
				var out []Waits
				truncated, err := decodeRows(rows, &out, CapWaits)
				return out, truncated, err
			},
		}},
	})
	if err := r.Tick(now); err != nil {
		t.Fatalf("tick: %v", err)
	}
	lines := readSampleLines(t, r.Dir)
	if len(lines) != 1 {
		t.Fatalf("lines = %d, want 1", len(lines))
	}
	if !lines[0].Truncated {
		t.Error("truncated = false for an over-cap reply, want true (C6)")
	}
	raw, err := os.ReadFile(SamplePath(r.Dir, now))
	if err != nil {
		t.Fatalf("read samples: %v", err)
	}
	if strings.Contains(string(raw), `"truncated":false`) {
		t.Error("a false truncated flag was persisted, want the field omitted")
	}
}

// TestUnreadableCeilingProofLatchesImmediately (rc.90): an unreadable C8 proof is "could not check what this login can
// do", a warning. The tick succeeds, the sampler runs, and nothing latches denied or auto-off.
func TestUnreadableCeilingProofLatchesImmediately(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	q.errFor = func(text string) error {
		if text == Statements["bb:ceiling_role"] {
			return &ceilingError{errCeilingUnreadable}
		}
		return nil
	}
	r := newFakeRunner(t, q, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:waits", "waits")},
	})
	if err := r.Tick(now); err != nil {
		t.Fatalf("tick failed on an unreadable rights proof: %v", err)
	}
	st := r.CurrentState()
	if st.AutoOff || st.State == StateDenied {
		t.Fatalf("state = %+v, want recording to go on after an unreadable proof", st)
	}
	if got := q.countID("bb:waits"); got != 1 {
		t.Errorf("%d sampler statements sent, want 1", got)
	}
}

// TestSlowCeilingProofDoesNotLatchDenied: a rights-check query that times out,
// drops or fails is not a verdict on the login. The tick fails closed (no
// sampler statement is sent), the state backs off, and the next connect proves
// the ceiling again and recovers. Only a real verdict latches (BL-839 follow-up).
// BL-812: a ceiling timeout (CodeTimeout) does not fail the tick - it just
// skips sampling and records a slow-read marker.
func TestSlowCeilingProofDoesNotLatchDenied(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)
	for _, code := range []string{CodeTimeout, CodeConnectTimeout, CodeNetwork, CodeConnect, CodeQuery, CodeFailed} {
		slow := true
		q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
		q.errFor = func(text string) error {
			if slow && text == Statements["bb:ceiling_role"] {
				return &Error{code, "x"}
			}
			return nil
		}
		r := newFakeRunner(t, q, runnerOpts{
			now:      now,
			samplers: []Sampler{baseSampler("bb:waits", "waits")},
		})
		// BL-812: CodeTimeout does not fail the tick, other codes do.
		tickErr := r.Tick(now)
		if code == CodeTimeout {
			if tickErr != nil {
				t.Fatalf("%s: tick returned error %v, want nil (BL-812)", code, tickErr)
			}
		} else {
			if tickErr == nil {
				t.Fatalf("%s: tick succeeded although the rights proof failed", code)
			}
		}
		st := r.CurrentState()
		if st.AutoOff || st.State == StateDenied {
			t.Fatalf("%s: state = %+v, want backing off and still enabled", code, st)
		}
		if got := q.countID("bb:waits"); got != 0 {
			t.Errorf("%s: %d sampler statements sent without a passed proof, want 0", code, got)
		}
		slow = false
		if err := r.Tick(now.Add(time.Hour)); err != nil {
			t.Fatalf("%s: tick after the server recovered: %v", code, err)
		}
		if got := q.countID("bb:waits"); got != 1 {
			t.Errorf("%s: sampler sent %d times after recovery, want 1", code, got)
		}
		if st := r.CurrentState(); st.AutoOff {
			t.Errorf("%s: auto-off after recovery: %+v", code, st)
		}
	}
}

// BL-812: a ceiling timeout (CodeTimeout) records a slow-read marker, does not
// latch, and the next tick reconnects and re-proves.
func TestCeilingTimeoutRecordsSlowRead(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)
	slow := true
	q := &recQuery{replies: map[string][]Row{
		Statements["bb:ceiling_role"]:  {{}},
		Statements["bb:ceiling_perms"]: {},
		Statements["bb:waits"]:         fakeWaitRows(1),
	}}
	q.errFor = func(text string) error {
		if slow && text == Statements["bb:ceiling_role"] {
			return &Error{CodeTimeout, "query-timeout"}
		}
		return nil
	}
	r := newFakeRunner(t, q, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:waits", "waits")},
	})

	// First tick: ceiling timeout, no sampling, slowReads incremented.
	if err := r.Tick(now); err != nil {
		t.Fatalf("tick1: %v", err)
	}
	st := r.CurrentState()
	if st.AutoOff || st.State == StateDenied {
		t.Fatalf("tick1: state = %+v, want enabled", st)
	}
	if got := q.countID("bb:waits"); got != 0 {
		t.Errorf("tick1: %d sampler statements sent, want 0", got)
	}
	doc := readStatusRaw(t, r.Dir)
	if doc.SlowReads != 1 {
		t.Fatalf("tick1: status SlowReads = %d, want 1", doc.SlowReads)
	}

	// Second tick: ceiling passes, sampling works.
	slow = false
	if err := r.Tick(now.Add(time.Hour)); err != nil {
		t.Fatalf("tick2: %v", err)
	}
	if got := q.countID("bb:waits"); got != 1 {
		t.Errorf("tick2: sampler sent %d times, want 1", got)
	}
	doc = readStatusRaw(t, r.Dir)
	if doc.SlowReads != 1 {
		t.Fatalf("tick2: status SlowReads = %d, want 1 (the count stays until the service restarts)", doc.SlowReads)
	}
}

// BL-812: a statement timeout (CodeTimeout) in the sampler loop is NOT a
// failure: Failures stays 0, AutoOff stays false, Interval stays at BaseInterval,
// the connection is kept, and slowReads is incremented in the status file.
func TestBL812SamplerTimeoutNotAFailure(t *testing.T) {
	now := time.Date(2026, 3, 4, 9, 0, 0, 0, time.UTC)
	// A query that times out for the sampler (but ceiling passes).
	q := &recQuery{replies: map[string][]Row{
		Statements["bb:ceiling_role"]:  {{}},
		Statements["bb:ceiling_perms"]: {},
		Statements["bb:waits"]:         fakeWaitRows(1),
	}}
	q.errFor = func(text string) error {
		if text == Statements["bb:waits"] {
			return &Error{CodeTimeout, "query-timeout"}
		}
		return nil
	}
	r := newFakeRunner(t, q, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:waits", "waits")},
	})

	// Run 12 consecutive ticks with timeouts.
	for i := 0; i < 12; i++ {
		if err := r.Tick(now.Add(time.Duration(i) * BaseInterval)); err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
		st := r.CurrentState()
		if st.Failures != 0 {
			t.Fatalf("tick %d: Failures = %d, want 0", i, st.Failures)
		}
		if st.AutoOff {
			t.Fatalf("tick %d: AutoOff = true, want false", i)
		}
		if st.Interval != BaseInterval {
			t.Fatalf("tick %d: Interval = %v, want %v", i, st.Interval, BaseInterval)
		}
		if !r.connected {
			t.Fatalf("tick %d: connection dropped, want kept", i)
		}
	}

	// Check the status file has slowReads == 12.
	doc := readStatusRaw(t, r.Dir)
	if doc.SlowReads != 12 {
		t.Fatalf("status SlowReads = %d, want 12", doc.SlowReads)
	}
	if doc.LastSlowAt == nil {
		t.Fatal("status LastSlowAt is nil, want a time")
	}

	// The next real error still increments Failures.
	q.errFor = func(text string) error {
		if text == Statements["bb:waits"] {
			return &Error{CodeQuery, "query-failed"}
		}
		return nil
	}
	if err := r.Tick(now.Add(13 * BaseInterval)); err == nil {
		t.Fatal("tick with real error succeeded, want failure")
	}
	st := r.CurrentState()
	if st.Failures != 1 {
		t.Fatalf("after real error: Failures = %d, want 1", st.Failures)
	}
}

// TestConnectionTroubleKeepsRetrying (FM-007): twelve failed ticks in a row from a network failure no longer switch the reader off for good: it keeps
// retrying at the 15 minute cap and recovers by itself when SQL Server is back.
func TestConnectionTroubleKeepsRetrying(t *testing.T) {
	now := time.Date(2026, 3, 4, 19, 0, 0, 0, time.UTC)
	q := &recQuery{replies: map[string][]Row{Statements["bb:waits"]: fakeWaitRows(1)}}
	down := true
	q.errFor = func(text string) error {
		if down && text == Statements["bb:waits"] {
			return &Error{CodeNetwork, "unreachable"}
		}
		return nil
	}
	r := newFakeRunner(t, q, runnerOpts{
		now:      now,
		samplers: []Sampler{baseSampler("bb:waits", "waits")},
	})
	for i := 0; i < AutoOffFailures+2; i++ {
		if err := r.Tick(now); err == nil {
			t.Fatalf("tick %d: want the injected failure", i)
		}
		now = now.Add(r.CurrentState().Interval)
	}
	st := r.CurrentState()
	if st.AutoOff || st.State != StateBackingOff || !st.LongTrouble() || st.Interval != MaxInterval {
		t.Fatalf("state = %+v, want backing-off at the cap, not auto-off", st)
	}
	down = false
	if err := r.Tick(now); err != nil {
		t.Fatalf("tick after SQL Server came back: %v", err)
	}
	if st := r.CurrentState(); st.Failures != 0 || st.State != StateOn {
		t.Fatalf("state after recovery = %+v, want the failures cleared", st)
	}
}
