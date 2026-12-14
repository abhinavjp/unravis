package blackbox

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

var sqlT0 = time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC)

func TestSQLPlanAndDeadlockReadback(t *testing.T) {
	for _, tc := range []struct {
		name, kind, rows, plan string
		want                   sqlLineResult
	}{
		{"old query hash", "qhash", `[{"qHash":"0x0011223344556677","qCpuUs":5}]`, "", sqlLineOK},
		{"query and plan", "qhash", `[{"qHash":"0x0011223344556677","qPlanHash":"0xFFEEDDCCBBAA9988","qCpuUs":5}]`, "0xFFEEDDCCBBAA9988", sqlLineOK},
		{"bad plan hash", "qhash", `[{"qHash":"0x0011223344556677","qPlanHash":"0x1234"}]`, "", sqlLineBad},
		{"plan XML", "qhash", `[{"qHash":"0x0011223344556677","query_plan":"private"}]`, "", sqlLineBad},
		{"new deadlock", "deadlocks", `[{"kind":"deadlock","t":"2026-11-23T09:59:59Z","ms":0}]`, "", sqlLineOK},
		{"old health event", "health", `[{"kind":"longwait","t":"2026-11-23T09:59:59Z","ms":18000}]`, "", sqlLineOK},
		{"foreign event kind", "deadlocks", `[{"kind":"longwait","t":"2026-11-23T09:59:59Z","ms":18000}]`, "", sqlLineBad},
		{"victim id", "deadlocks", `[{"kind":"deadlock","t":"2026-11-23T09:59:59Z","ms":0,"victim":1}]`, "", sqlLineBad},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := `{"v":1,"kind":"` + tc.kind + `","t":"2026-11-23T10:00:00Z","rows":` + tc.rows + `}`
			s, result := decodeSQLLine([]byte(line))
			if result != tc.want {
				t.Fatalf("decode result = %v, want %v", result, tc.want)
			}
			if result != sqlLineOK {
				return
			}
			if tc.kind == "qhash" {
				if len(s.QHashes) != 1 || s.QHashes[0].PlanHash != tc.plan {
					t.Fatalf("queries = %+v", s.QHashes)
				}
			} else if len(s.Health) != 1 || !s.Health[0].T.Equal(sqlT0.Add(-time.Second)) {
				t.Fatalf("events = %+v", s.Health)
			}
		})
	}
}

func TestSQLFileNameMatchesTheWriter(t *testing.T) {
	for _, tm := range []time.Time{sqlT0, sqlT0.Add(37 * time.Minute), time.Date(2026, 1, 2, 23, 59, 0, 0, time.UTC)} {
		want := filepath.Base(bbsql.SamplePath("x", tm))
		if got := SQLFileNameFor(tm); got != want {
			t.Fatalf("name %q, writer says %q", got, want)
		}
		h, ok := SQLHourOfName(want)
		if !ok || !h.Equal(tm.Truncate(time.Hour)) {
			t.Fatalf("hour of %q = %v %v", want, h, ok)
		}
	}
}

func TestOnlySQLSampleFileNamesAreValid(t *testing.T) {
	for _, n := range []string{
		"", "bb-sql-.ndjson", "bb-sql-20261123-1.ndjson", "bb-sql-20261123-10.json", "bb-sql-20261123-10.ndjson.x", "bb-20261123-10.ndjson",
		"../bb-sql-20261123-10.ndjson", `sql\bb-sql-20261123-10.ndjson`, "bb-sql-20261123-10.ndjson/", "bb-sql- 0261123-10.ndjson", "bb-sql-+0261123-10.ndjson",
		"bb-sql-20261323-10.ndjson", "bb-sql-20261123-25.ndjson", "state.json", "status.json", "bb-sql-20261123-10.ndjson\x00", "bb-sql-20261123-10.ndjson%00",
	} {
		if ValidSQLFileName(n) {
			t.Errorf("%q must not be a SQL sample file name", n)
		}
	}
	if !ValidSQLFileName("bb-sql-20261123-10.ndjson") {
		t.Error("the real name was refused")
	}
	// A host recording name is not a SQL name and the other way round.
	if ValidFileName("bb-sql-20261123-10.ndjson") || ValidSQLFileName("bb-20261123-10.ndjson") {
		t.Error("the two name families must stay apart")
	}
}

func TestDecodeSQLLineEveryKind(t *testing.T) {
	cases := map[string]string{
		"requests":   `[{"waitType":"LCK_M_X","tasks":3,"maxWaitMs":900,"blocked":2,"headBlockers":1,"maxBlockMs":800},{"waitType":"RUNNING","tasks":5,"maxWaitMs":0,"blocked":0,"headBlockers":0,"maxBlockMs":0}]`,
		"waits":      `[{"waitType":"PAGEIOLATCH_SH","deltaMs":1200,"deltaTasks":40}]`,
		"schedulers": `{"currentTasks":12,"runnableTasks":2}`,
		"semaphores": `[{"poolId":2,"resourceSemaphoreId":0,"grantees":1,"waiters":0,"forced":0,"timeouts":0}]`,
		"tempdb":     `{"internalPages":100,"userPages":200}`,
		"filestats":  `[{"databaseId":5,"fileId":1,"readStallMs":10,"writeStallMs":4,"reads":5,"writes":2,"sizeOnDiskBytes":8192}]`,
		"ag":         `[{"databaseId":5,"syncState":2}]`,
	}
	for kind, rows := range cases {
		line := `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"` + kind + `","rows":` + rows + `}`
		s, res := decodeSQLLine([]byte(line))
		if res != sqlLineOK || s.Kind != kind || !s.T.Equal(sqlT0.Add(15*time.Second)) {
			t.Fatalf("%s: %v %+v", kind, res, s)
		}
	}
	s, _ := decodeSQLLine([]byte(`{"v":1,"t":"2026-11-23T10:00:15Z","kind":"requests","rows":` + cases["requests"] + `}`))
	if len(s.Requests) != 2 || s.Requests[0].Blocked != 2 || s.Requests[1].WaitType != "RUNNING" {
		t.Fatalf("requests decoded wrong: %+v", s.Requests)
	}
	s, _ = decodeSQLLine([]byte(`{"v":1,"t":"2026-11-23T10:00:15Z","kind":"schedulers","rows":` + cases["schedulers"] + `}`))
	if s.Schedulers == nil || s.Schedulers.RunnableTasks != 2 {
		t.Fatalf("schedulers: %+v", s.Schedulers)
	}
}

func TestDecodeSQLLineKeepsAMissingReadingMissing(t *testing.T) {
	for _, rows := range []string{`null`, ``} {
		line := `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"waits","rows":` + rows + `}`
		if rows == "" {
			line = `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"waits"}`
		}
		s, res := decodeSQLLine([]byte(line))
		if res != sqlLineOK || s.Waits != nil || s.Kind != "waits" {
			t.Fatalf("%q: %v %+v", rows, res, s)
		}
	}
}

// BL-815: the head blocker's identity on a bb:requests row. A line written before the
// columns existed has neither key and reads as unknown, never zero; a line with the
// identity reads back exactly; and the reader refuses an identity the writer never writes.
func TestDecodeSQLLineRequestsHeadBlockerIdentity(t *testing.T) {
	const head = `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"requests","rows":`
	oldRow := `{"waitType":"LCK_M_X","tasks":3,"maxWaitMs":900,"blocked":2,"headBlockers":1,"maxBlockMs":800}`
	s, res := decodeSQLLine([]byte(head + `[` + oldRow + `]}`))
	if res != sqlLineOK || len(s.Requests) != 1 || s.Requests[0].HeadSessionID != nil || s.Requests[0].HeadQueryHash != nil {
		t.Fatalf("a line from before BL-815 must read as unknown: %v %+v", res, s.Requests)
	}

	newRow := `{"waitType":"LCK_M_X","tasks":3,"maxWaitMs":900,"blocked":2,"headBlockers":1,"maxBlockMs":800,"headSessionId":57,"headQueryHash":"0x1A2B3C4D5E6F7A8B"}`
	sessionOnly := `{"waitType":"LCK_M_X","tasks":3,"maxWaitMs":900,"blocked":2,"headBlockers":1,"maxBlockMs":800,"headSessionId":88}`
	s, res = decodeSQLLine([]byte(head + `[` + newRow + `,` + sessionOnly + `,` + oldRow + `]}`))
	if res != sqlLineOK || len(s.Requests) != 3 {
		t.Fatalf("a line with the identity: %v %+v", res, s.Requests)
	}
	a, b, c := s.Requests[0], s.Requests[1], s.Requests[2]
	if a.HeadSessionID == nil || *a.HeadSessionID != 57 || a.HeadQueryHash == nil || *a.HeadQueryHash != "0x1A2B3C4D5E6F7A8B" {
		t.Errorf("identity read back wrong: %+v", a)
	}
	if b.HeadSessionID == nil || *b.HeadSessionID != 88 || b.HeadQueryHash != nil {
		t.Errorf("a blocker with no known statement: want session 88 and an unknown hash, got %+v", b)
	}
	if c.HeadSessionID != nil || c.HeadQueryHash != nil {
		t.Errorf("a row without the identity must stay unknown: %+v", c)
	}

	tail := `"tasks":3,"maxWaitMs":900,"blocked":2,"headBlockers":1,"maxBlockMs":800`
	bad := map[string]string{
		"hash without 0x":        `{"waitType":"LCK_M_X",` + tail + `,"headSessionId":5,"headQueryHash":"1A2B3C4D5E6F7A8B"}`,
		"hash is query text":     `{"waitType":"LCK_M_X",` + tail + `,"headSessionId":5,"headQueryHash":"select * from t"}`,
		"all-zero hash":          `{"waitType":"LCK_M_X",` + tail + `,"headSessionId":5,"headQueryHash":"0x0000000000000000"}`,
		"hash without session":   `{"waitType":"LCK_M_X",` + tail + `,"headQueryHash":"0x1A2B3C4D5E6F7A8B"}`,
		"session zero":           `{"waitType":"LCK_M_X",` + tail + `,"headSessionId":0}`,
		"session above smallint": `{"waitType":"LCK_M_X",` + tail + `,"headSessionId":32768}`,
		"session as text":        `{"waitType":"LCK_M_X",` + tail + `,"headSessionId":"57"}`,
		"another identity key":   `{"waitType":"LCK_M_X",` + tail + `,"headSessionId":5,"headLogin":"sa"}`,
	}
	for name, row := range bad {
		if _, res := decodeSQLLine([]byte(head + `[` + row + `]}`)); res != sqlLineBad {
			t.Errorf("%s: accepted (%v)", name, res)
		}
	}
}

func TestDecodeSQLLineRefusesWhatTheWriterNeverWrites(t *testing.T) {
	bad := map[string]string{
		"unknown kind":         `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"sqltext","rows":[]}`,
		"unknown line field":   `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"waits","rows":[],"login":"sa"}`,
		"unknown row field":    `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"waits","rows":[{"waitType":"X","deltaMs":1,"deltaTasks":1,"sql_text":"select 1"}]}`,
		"query text as a wait": `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"waits","rows":[{"waitType":"select * from t","deltaMs":1,"deltaTasks":1}]}`,
		"lowercase wait":       `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"requests","rows":[{"waitType":"lck_m_x","tasks":1,"maxWaitMs":0,"blocked":0,"headBlockers":0,"maxBlockMs":0}]}`,
		"wait too long":        `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"waits","rows":[{"waitType":"` + strings.Repeat("A", 61) + `","deltaMs":1,"deltaTasks":1}]}`,
		"sync state out":       `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"ag","rows":[{"databaseId":1,"syncState":9}]}`,
		"string for a number":  `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"tempdb","rows":{"internalPages":"1","userPages":2}}`,
		"negative count":       `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"tempdb","rows":{"internalPages":-1,"userPages":2}}`,
		"object for a list":    `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"waits","rows":{"waitType":"X"}}`,
		"list for an object":   `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"schedulers","rows":[{"currentTasks":1,"runnableTasks":1}]}`,
		"no version":           `{"t":"2026-11-23T10:00:15Z","kind":"waits","rows":[]}`,
		"no time":              `{"v":1,"kind":"waits","rows":[]}`,
		"two values":           `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"waits","rows":[]} {"v":1}`,
		"trailing text":        `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"waits","rows":[]}x`,
		"not json":             `hello`,
		"too many waits":       `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"waits","rows":[` + strings.TrimSuffix(strings.Repeat(`{"waitType":"X","deltaMs":1,"deltaTasks":1},`, bbsql.CapWaits+1), ",") + `]}`,
		"too many semaphores":  `{"v":1,"t":"2026-11-23T10:00:15Z","kind":"semaphores","rows":[` + strings.TrimSuffix(strings.Repeat(`{"poolId":1,"resourceSemaphoreId":0,"grantees":0,"waiters":0},`, bbsql.CapSemaphores+1), ",") + `]}`,
	}
	for name, line := range bad {
		if _, res := decodeSQLLine([]byte(line)); res != sqlLineBad {
			t.Errorf("%s: accepted (%v)", name, res)
		}
	}
	// A newer writer is told apart from a damaged line, so the view can say "update Unravis".
	if _, res := decodeSQLLine([]byte(`{"v":2,"t":"2026-11-23T10:00:15Z","kind":"waits","rows":[]}`)); res != sqlLineNewer {
		t.Errorf("v2 = %v", res)
	}
}

// fakeSQLSource serves hourly files from a map; an error entry is returned as the open error.
type fakeSQLSource struct {
	files map[string]string
	errs  map[string]error
	opens []string
}

func (f *fakeSQLSource) Manifest(context.Context) (ManifestRead, error) { return ManifestRead{}, nil }
func (f *fakeSQLSource) Status(context.Context) (*StatusDoc, error)     { return nil, nil }
func (f *fakeSQLSource) OpenFile(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("not used")
}
func (f *fakeSQLSource) OpenSQLFile(_ context.Context, name string) (io.ReadCloser, error) {
	f.opens = append(f.opens, name)
	if e, ok := f.errs[name]; ok {
		return nil, e
	}
	b, ok := f.files[name]
	if !ok {
		return nil, readErr(ReadNotFound, "gone", fs.ErrNotExist)
	}
	return io.NopCloser(strings.NewReader(b)), nil
}

func sqlLineAt(tm time.Time, kind, rows string) string {
	return `{"v":1,"t":"` + tm.UTC().Format(time.RFC3339Nano) + `","kind":"` + kind + `","rows":` + rows + "}\n"
}

func TestReadSQLSamplesReadsTheHoursOfTheWindowInOrder(t *testing.T) {
	f := &fakeSQLSource{files: map[string]string{
		SQLFileNameFor(sqlT0):                    sqlLineAt(sqlT0.Add(45*time.Minute), "tempdb", `{"internalPages":1,"userPages":2}`) + sqlLineAt(sqlT0.Add(5*time.Minute), "tempdb", `{"internalPages":3,"userPages":4}`),
		SQLFileNameFor(sqlT0.Add(time.Hour)):     sqlLineAt(sqlT0.Add(65*time.Minute), "schedulers", `{"currentTasks":1,"runnableTasks":0}`),
		SQLFileNameFor(sqlT0.Add(-time.Hour)):    sqlLineAt(sqlT0.Add(-5*time.Minute), "tempdb", `{"internalPages":9,"userPages":9}`),
		SQLFileNameFor(sqlT0.Add(2 * time.Hour)): sqlLineAt(sqlT0.Add(125*time.Minute), "tempdb", `{"internalPages":9,"userPages":9}`),
	}}
	from, to := sqlT0.Add(10*time.Minute), sqlT0.Add(90*time.Minute)
	got, rep, err := ReadSQLSamples(context.Background(), f, from, to)
	if err != nil {
		t.Fatal(err)
	}
	// 10:10 to 11:30 touches the 10:00 and 11:00 files only; the 10:05 line is before the window.
	if len(f.opens) != 2 {
		t.Fatalf("opened %v", f.opens)
	}
	if len(got) != 2 || !got[0].T.Equal(sqlT0.Add(45*time.Minute)) || !got[1].T.Equal(sqlT0.Add(65*time.Minute)) {
		t.Fatalf("samples = %+v", got)
	}
	if rep.Files != 2 || rep.Samples != 2 || rep.Missing != 0 || rep.Locked || rep.Corrupt != 0 {
		t.Fatalf("report = %+v", rep)
	}
}

func TestReadSQLSamplesSaysWhyThereIsNothing(t *testing.T) {
	from, to := sqlT0, sqlT0.Add(3*time.Hour)
	// The service never ran: every hour is simply missing, which is not an error.
	f := &fakeSQLSource{}
	got, rep, err := ReadSQLSamples(context.Background(), f, from, to)
	if err != nil || len(got) != 0 || rep.Missing != 3 || rep.Locked || rep.Dropped != 0 {
		t.Fatalf("missing: %v %+v %+v", err, got, rep)
	}
	// A locked folder.
	f = &fakeSQLSource{errs: map[string]error{SQLFileNameFor(sqlT0): readErr(ReadUnreachable, "locked", fs.ErrPermission)}}
	_, rep, err = ReadSQLSamples(context.Background(), f, from, to)
	if err != nil || !rep.Locked {
		t.Fatalf("locked: %v %+v", err, rep)
	}
	// Another failure in one hour does not hide the others.
	f = &fakeSQLSource{
		errs:  map[string]error{SQLFileNameFor(sqlT0): readErr(ReadUnreachable, "dropped", errors.New("x"))},
		files: map[string]string{SQLFileNameFor(sqlT0.Add(time.Hour)): sqlLineAt(sqlT0.Add(61*time.Minute), "tempdb", `{"internalPages":1,"userPages":1}`)},
	}
	got, rep, err = ReadSQLSamples(context.Background(), f, from, to)
	if err != nil || len(got) != 1 || rep.Dropped != 1 || rep.Missing != 1 {
		t.Fatalf("dropped: %v %+v %+v", err, got, rep)
	}
	// A refused key fails the read: it would fail every hour.
	f = &fakeSQLSource{errs: map[string]error{SQLFileNameFor(sqlT0): readErr(ReadKeyRefused, "key", nil)}}
	if _, _, err = ReadSQLSamples(context.Background(), f, from, to); KindOf(err) != ReadKeyRefused {
		t.Fatalf("key: %v", err)
	}
	// A source with no SQL files at all says so.
	_, rep, err = ReadSQLSamples(context.Background(), noSQLSource{}, from, to)
	if err != nil || !rep.Unsupported {
		t.Fatalf("unsupported: %v %+v", err, rep)
	}
	// An empty or backwards window reads nothing.
	if _, rep, _ = ReadSQLSamples(context.Background(), &fakeSQLSource{}, to, from); rep.Missing != 0 {
		t.Fatalf("backwards: %+v", rep)
	}
}

// noSQLSource is a Source with no SQL files to offer (it does not implement SQLSource).
type noSQLSource struct{}

func (noSQLSource) Manifest(context.Context) (ManifestRead, error) { return ManifestRead{}, nil }
func (noSQLSource) Status(context.Context) (*StatusDoc, error)     { return nil, nil }
func (noSQLSource) OpenFile(context.Context, string) (io.ReadCloser, error) {
	return nil, errors.New("not used")
}

func TestReadSQLSamplesCountsDamageAndCutLines(t *testing.T) {
	good := sqlLineAt(sqlT0.Add(time.Minute), "tempdb", `{"internalPages":1,"userPages":1}`)
	body := good + "not json\n" + `{"v":1,"t":"2026-11-23T10:02:00Z","kind":"waits","rows":[{"waitType":"x y","deltaMs":1,"deltaTasks":1}]}` + "\n" +
		`{"v":2,"t":"2026-11-23T10:03:00Z","kind":"waits","rows":[]}` + "\n" + good +
		`{"v":1,"t":"2026-11-23T10:04:00Z","kind":"tempdb","rows":{"inter` // cut: the writer is in the middle of this line
	f := &fakeSQLSource{files: map[string]string{SQLFileNameFor(sqlT0): body}}
	got, rep, err := ReadSQLSamples(context.Background(), f, sqlT0, sqlT0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || rep.Corrupt != 2 || rep.Torn != 1 || !rep.Newer {
		t.Fatalf("got %d, report %+v", len(got), rep)
	}
}

func TestReadSQLSamplesBoundsALineAndTheWholeRead(t *testing.T) {
	// A line longer than the cap is skipped to its end and counted; the next line is read.
	long := `{"v":1,"t":"2026-11-23T10:01:00Z","kind":"waits","rows":[` + strings.Repeat(" ", maxSQLLineBytes+10) + `]}` + "\n"
	body := long + sqlLineAt(sqlT0.Add(2*time.Minute), "tempdb", `{"internalPages":1,"userPages":1}`)
	f := &fakeSQLSource{files: map[string]string{SQLFileNameFor(sqlT0): body}}
	got, rep, _ := ReadSQLSamples(context.Background(), f, sqlT0, sqlT0.Add(time.Hour))
	if len(got) != 1 || rep.Corrupt != 1 {
		t.Fatalf("long line: %d %+v", len(got), rep)
	}
	// A byte budget stops the read and says it is incomplete.
	var left int64 = 100
	var lines = 1000
	_, st := readSQLFile(strings.NewReader(strings.Repeat(good1, 50)), sqlT0, sqlT0.Add(time.Hour), &left, &lines)
	if !st.limited {
		t.Fatalf("byte budget did not stop the read: %+v", st)
	}
	left, lines = 1<<30, 3
	_, st = readSQLFile(strings.NewReader(strings.Repeat(good1, 50)), sqlT0, sqlT0.Add(time.Hour), &left, &lines)
	if !st.limited {
		t.Fatalf("line budget did not stop the read: %+v", st)
	}
	// More hours than the cap keeps the newest and says so.
	f = &fakeSQLSource{}
	_, rep, _ = ReadSQLSamples(context.Background(), f, sqlT0, sqlT0.Add(time.Duration(maxSQLReadHours+5)*time.Hour))
	if !rep.Limited || len(f.opens) != maxSQLReadHours {
		t.Fatalf("hours: limited=%v opened=%d", rep.Limited, len(f.opens))
	}
	// The newest hour is read first, so a byte or line limit costs the start of the range, never the latest hours.
	if f.opens[0] != SQLFileNameFor(sqlT0.Add(time.Duration(maxSQLReadHours+4)*time.Hour)) {
		t.Fatalf("newest hour not read first: %s", f.opens[0])
	}
	if f.opens[len(f.opens)-1] != SQLFileNameFor(sqlT0.Add(5*time.Hour)) {
		t.Fatalf("oldest kept hour: %s", f.opens[len(f.opens)-1])
	}
}

var good1 = sqlLineAt(sqlT0.Add(time.Minute), "tempdb", `{"internalPages":1,"userPages":1}`)

func TestReadSQLSamplesStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := ReadSQLSamples(ctx, &fakeSQLSource{}, sqlT0, sqlT0.Add(time.Hour))
	if err == nil {
		t.Fatal("a cancelled read must say so")
	}
}

/* ---------------------------------------------------------- folder source */

func TestFolderSourceReadsTheSQLSubfolderAndWordsALockedOne(t *testing.T) {
	dir := t.TempDir()
	loc := Location{Kind: LocFolder, Path: dir}
	src := NewFolderSource(loc)
	// No sql folder: the hours are missing, not an error.
	_, rep, err := ReadSQLSamples(context.Background(), src, sqlT0, sqlT0.Add(time.Hour))
	if err != nil || rep.Missing != 1 || rep.Locked {
		t.Fatalf("no folder: %v %+v", err, rep)
	}
	sub := filepath.Join(dir, SQLDataSubdir)
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, SQLFileNameFor(sqlT0)), []byte(good1), 0o600); err != nil {
		t.Fatal(err)
	}
	got, rep, err := ReadSQLSamples(context.Background(), src, sqlT0, sqlT0.Add(time.Hour))
	if err != nil || len(got) != 1 || rep.Files != 1 {
		t.Fatalf("folder: %v %d %+v", err, len(got), rep)
	}
	// A name that is not an SQL sample file is refused before any file is touched.
	for _, n := range []string{"state.json", "status.json", "../bb-20261123-10.ndjson", "bb-20261123-10.ndjson"} {
		if _, err := src.OpenSQLFile(context.Background(), n); KindOf(err) != ReadBadData {
			t.Errorf("%q: %v", n, err)
		}
	}
	// A link in place of the file is refused, never followed.
	if err := os.Symlink(filepath.Join(sub, SQLFileNameFor(sqlT0)), filepath.Join(sub, SQLFileNameFor(sqlT0.Add(time.Hour)))); err == nil {
		if rc, err := src.OpenSQLFile(context.Background(), SQLFileNameFor(sqlT0.Add(time.Hour))); err == nil {
			_ = rc.Close()
			t.Error("a link was opened")
		}
	}
}

func TestFolderSourceWithAnotherFileSystemOffersNoSQLFolder(t *testing.T) {
	src := &FolderSource{Loc: Location{Kind: LocFolder, Path: `D:\x`}, Access: fakeAccess{}}
	_, rep, err := ReadSQLSamples(context.Background(), src, sqlT0, sqlT0.Add(time.Hour))
	if err != nil || rep.Missing != 1 {
		t.Fatalf("%v %+v", err, rep)
	}
}

type fakeAccess struct{}

func (fakeAccess) ReadFile(string) ([]byte, error)    { return nil, fs.ErrNotExist }
func (fakeAccess) Open(string) (io.ReadCloser, error) { return nil, fs.ErrNotExist }

/* ------------------------------------------------------------ recorder route */

func writeSQLFile(t *testing.T, g *srvRig, name, body string) {
	t.Helper()
	sub := SQLDataDir(g.s.Dir())
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestSQLFilesAreServedBehindTheReadKeyOnly(t *testing.T) {
	g := newSrvRig(t)
	name := SQLFileNameFor(sqlT0)
	writeSQLFile(t, g, name, good1)
	code, body := sqlGet(t, g, "/sql/files/"+name, g.key)
	if code != http.StatusOK || string(body) != good1 {
		t.Fatalf("with key: %d %q", code, body)
	}
	for _, key := range []string{"", "wrong"} {
		code, body = sqlGet(t, g, "/sql/files/"+name, key)
		if code != http.StatusUnauthorized || strings.Contains(string(body), "internalPages") {
			t.Fatalf("key %q: %d %q", key, code, body)
		}
	}
}

func TestOnlySQLSampleFilesAreServedFromTheLockedFolder(t *testing.T) {
	g := newSrvRig(t)
	writeSQLFile(t, g, "state.json", `{"secret":"state"}`)
	writeSQLFile(t, g, "status.json", `{"secret":"status"}`)
	writeSQLFile(t, g, SQLFileNameFor(sqlT0), good1)
	for _, p := range []string{
		"/sql/files/state.json", "/sql/files/status.json", "/sql/files/", "/sql/files", "/sql/files/..%2Fmanifest.json", "/sql/files/../manifest.json",
		"/sql/files/" + SQLFileNameFor(sqlT0.Add(time.Hour)), // an hour with no file
		"/files/" + SQLFileNameFor(sqlT0),                    // the host route must not serve it
		"/sql/", "/sql/state.json",
	} {
		code, body := sqlGet(t, g, p, g.key)
		if code == http.StatusOK || strings.Contains(string(body), "secret") || strings.Contains(string(body), "internalPages") {
			t.Errorf("%s: %d %q", p, code, body)
		}
	}
	// The host route still refuses an SQL file name, and the SQL route refuses a host file name.
	if code, _ := sqlGet(t, g, "/sql/files/"+FileNameFor(g.clk.t), g.key); code == http.StatusOK {
		t.Error("the SQL route served a host recording")
	}
}

func TestSQLRouteRefusesALinkedFolderOrFile(t *testing.T) {
	g := newSrvRig(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, SQLFileNameFor(sqlT0)), []byte("outside"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The sql folder is a link to somewhere else.
	if err := os.Symlink(outside, SQLDataDir(g.s.Dir())); err != nil {
		t.Skip("symlinks not available: " + err.Error())
	}
	code, body := sqlGet(t, g, "/sql/files/"+SQLFileNameFor(sqlT0), g.key)
	if code == http.StatusOK || strings.Contains(string(body), "outside") {
		t.Fatalf("linked folder served: %d %q", code, body)
	}
}

func TestHTTPSourceReadsSQLSamplesFromTheRecorder(t *testing.T) {
	g := newSrvRig(t)
	writeSQLFile(t, g, SQLFileNameFor(sqlT0), good1)
	loc, err := ParseLocation(g.ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	src := NewHTTPSource(loc, g.key, nil)
	got, rep, err := ReadSQLSamples(context.Background(), src, sqlT0, sqlT0.Add(time.Hour))
	if err != nil || len(got) != 1 || rep.Files != 1 || got[0].Tempdb == nil || got[0].Tempdb.UserPages != 1 {
		t.Fatalf("%v %+v %+v", err, got, rep)
	}
	// An hour the recorder has no file for (or an older recorder with no route) is a missing hour.
	_, rep, err = ReadSQLSamples(context.Background(), src, sqlT0.Add(time.Hour), sqlT0.Add(2*time.Hour))
	if err != nil || rep.Missing != 1 {
		t.Fatalf("missing: %v %+v", err, rep)
	}
	// A wrong key fails the read with the key words.
	bad := NewHTTPSource(loc, "wrong", nil)
	if _, _, err = ReadSQLSamples(context.Background(), bad, sqlT0, sqlT0.Add(time.Hour)); KindOf(err) != ReadKeyRefused {
		t.Fatalf("wrong key: %v", err)
	}
}

func TestDecodeSQLLineFromANewerWriterIsNewerNotDamaged(t *testing.T) {
	_, res := decodeSQLLine([]byte(`{"v":2,"t":"2026-11-23T10:00:00Z","kind":"tempdb","rows":null,"addedLater":true}`))
	if res != sqlLineNewer {
		t.Fatalf("got %v", res)
	}
	if _, res := decodeSQLLine([]byte(`{"v":1,"t":"2026-11-23T10:00:00Z","kind":"tempdb","rows":null,"extra":1}`)); res != sqlLineBad {
		t.Fatalf("v1 with an unknown field must stay damaged: %v", res)
	}
}

// sqlGet reads one path of the test server and closes the body itself.
func sqlGet(t *testing.T, g *srvRig, path, key string) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, g.ts.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if key != "" {
		req.Header.Set(KeyHeader, key)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, b
}

// The query-text file of the SQL service (bb-sqlq-<hour>) is not a downloadable sample file: /sql/files/ serves on the read key alone.
func TestTheQueryTextFileIsNotADownloadableSQLSample(t *testing.T) {
	if ValidSQLFileName("bb-sqlq-20261123-10.ndjson") {
		t.Fatal("the statement-text file name is served as a SQL sample")
	}
}

// BL-790: the bb:health line reads back strictly.
// health event shape.
func TestDecodeSQLLineHealth(t *testing.T) {
	line := `{"v":1,"t":"2026-11-23T10:05:00Z","kind":"health","rows":[` +
		`{"kind":"longwait","t":"2026-11-23T10:01:00Z","ms":31000},{"kind":"deadlock","t":"2026-11-23T10:02:00Z","ms":0}]}`
	s, res := decodeSQLLine([]byte(line))
	if res != sqlLineOK || len(s.Health) != 2 {
		t.Fatalf("decode = %v %+v", res, s)
	}
	if s.Health[0].Kind != "longwait" || s.Health[0].Ms != 31000 || s.Health[1].Kind != "deadlock" ||
		!s.Health[1].T.Equal(time.Date(2026, 11, 23, 10, 2, 0, 0, time.UTC)) {
		t.Errorf("Health = %+v", s.Health)
	}
	// An empty reading is a sample with no events, not a bad line.
	if s, res := decodeSQLLine([]byte(`{"v":1,"t":"2026-11-23T10:05:00Z","kind":"health","rows":null}`)); res != sqlLineOK || s.Health != nil {
		t.Errorf("empty = %v %+v", res, s)
	}
}

func TestDecodeSQLLineHealthRefusesWhatTheWriterNeverWrites(t *testing.T) {
	head := `{"v":1,"t":"2026-11-23T10:05:00Z","kind":"health","rows":`
	bad := map[string]string{
		"unknown kind":     head + `[{"kind":"error","t":"2026-11-23T10:01:00Z","ms":0}]}`,
		"text as kind":     head + `[{"kind":"select * from t","t":"2026-11-23T10:01:00Z","ms":0}]}`,
		"extra field":      head + `[{"kind":"deadlock","t":"2026-11-23T10:01:00Z","ms":0,"graph":"<x/>"}]}`,
		"deadlock with ms": head + `[{"kind":"deadlock","t":"2026-11-23T10:01:00Z","ms":5}]}`,
		"short longwait":   head + `[{"kind":"longwait","t":"2026-11-23T10:01:00Z","ms":100}]}`,
		"huge ms":          head + `[{"kind":"longwait","t":"2026-11-23T10:01:00Z","ms":9999999999999999}]}`,
		"no time":          head + `[{"kind":"deadlock","ms":0}]}`,
		"negative ms":      head + `[{"kind":"longwait","t":"2026-11-23T10:01:00Z","ms":-1}]}`,
		"object for list":  head + `{"kind":"deadlock","t":"2026-11-23T10:01:00Z","ms":0}}`,
		"too many":         head + `[` + strings.TrimSuffix(strings.Repeat(`{"kind":"deadlock","t":"2026-11-23T10:01:00Z","ms":0},`, bbsql.CapHealth+1), ",") + `]}`,
	}
	for name, line := range bad {
		if _, res := decodeSQLLine([]byte(line)); res != sqlLineBad {
			t.Errorf("%s: accepted (%v)", name, res)
		}
	}
}

// pendingExtraKinds are the extra kinds the writer can record that the reader cannot read yet (BL-792).
// GAP-10 added the readers of the last of them, so the list is empty; a new extra the reader cannot
// decode yet is named here, and the test below fails if a kind is listed here and also decoded, and
// fails if a new extra is registered with neither a reader nor a place on this list.
var pendingExtraKinds = map[string]bool{}

// Every kind the writer's extra registry holds either has a SampleKinds entry AND a decoder,
// or is named in the pending list. Neither table may hold a kind the other lacks.
func TestEveryExtraKindHasAReader(t *testing.T) {
	registered := map[string]bool{}
	for _, k := range bbsql.ExtraKinds() {
		registered[k] = true
		_, capped := bbsql.SampleKinds[k]
		_, decoded := sqlKindDecoders[k]
		switch {
		case pendingExtraKinds[k]:
			if capped || decoded {
				t.Errorf("extra %q is on the pending list but already has a reader (cap=%v decoder=%v): remove it from the list", k, capped, decoded)
			}
		case !capped || !decoded:
			t.Errorf("extra %q is registered by the writer but the reader has no complete support (SampleKinds=%v decoder=%v); add both, or name it in pendingExtraKinds", k, capped, decoded)
		}
	}
	for k := range pendingExtraKinds {
		if !registered[k] {
			t.Errorf("pending kind %q is not a registered extra: remove it from the list", k)
		}
	}
	for k := range bbsql.SampleKinds {
		if _, ok := sqlKindDecoders[k]; !ok {
			t.Errorf("SampleKinds has %q but decodeSQLLine has no case for it", k)
		}
	}
	for k := range sqlKindDecoders {
		if _, ok := bbsql.SampleKinds[k]; !ok {
			t.Errorf("a decoder exists for %q but SampleKinds has no entry", k)
		}
	}
}

// BL-792: the bb:waiting line reads back strictly.
func TestDecodeSQLLineWaiting(t *testing.T) {
	line := `{"v":1,"t":"2026-11-23T10:05:00Z","kind":"waiting","rows":[` +
		`{"waitType":"LCK_M_X","wtTasks":4,"wtMaxMs":9000,"wtBlocked":4,"wtBlockers":1,"wtMaxBlockMs":8000},` +
		`{"waitType":"PAGEIOLATCH_SH","wtTasks":2,"wtMaxMs":15,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}]}`
	s, res := decodeSQLLine([]byte(line))
	if res != sqlLineOK || s.Kind != "waiting" || len(s.Waiting) != 2 {
		t.Fatalf("decode = %v %+v", res, s)
	}
	if w := s.Waiting[0]; w.WaitType != "LCK_M_X" || w.Tasks != 4 || w.MaxMs != 9000 || w.Blocked != 4 || w.Blockers != 1 || w.MaxBlockMs != 8000 {
		t.Errorf("Waiting[0] = %+v", w)
	}
	// An empty reading (nothing waiting) is a sample with no rows, not a bad line.
	if s, res := decodeSQLLine([]byte(`{"v":1,"t":"2026-11-23T10:05:00Z","kind":"waiting","rows":null}`)); res != sqlLineOK || s.Waiting != nil || s.Kind != "waiting" {
		t.Errorf("empty = %v %+v", res, s)
	}
	// A newer writer's line is "newer", not corrupt.
	if _, res := decodeSQLLine([]byte(`{"v":2,"t":"2026-11-23T10:05:00Z","kind":"waiting","rows":[{"waitType":"X","newField":1}]}`)); res != sqlLineNewer {
		t.Errorf("v2 = %v, want newer", res)
	}
}

func TestDecodeSQLLineWaitingRefusesWhatTheWriterNeverWrites(t *testing.T) {
	head := `{"v":1,"t":"2026-11-23T10:05:00Z","kind":"waiting","rows":`
	row := `{"waitType":"LCK_M_X","wtTasks":1,"wtMaxMs":1,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}`
	bad := map[string]string{
		"unknown field":      head + `[{"waitType":"LCK_M_X","wtTasks":1,"wtMaxMs":1,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0,"resource":"KEY: 5:72"}]}`,
		"trailing value":     `{"v":1,"t":"2026-11-23T10:05:00Z","kind":"waiting","rows":[` + row + `]} {"x":1}`,
		"trailing in rows":   head + `[` + row + `] [` + row + `]}`,
		"over cap":           head + `[` + strings.TrimSuffix(strings.Repeat(row+",", bbsql.CapWaiting+1), ",") + `]}`,
		"lower-case type":    head + `[{"waitType":"lck_m_x","wtTasks":1,"wtMaxMs":1,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}]}`,
		"text as wait type":  head + `[{"waitType":"SELECT * FROM t","wtTasks":1,"wtMaxMs":1,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}]}`,
		"empty wait type":    head + `[{"waitType":"","wtTasks":1,"wtMaxMs":1,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}]}`,
		"too long wait type": head + `[{"waitType":"` + strings.Repeat("A", 61) + `","wtTasks":1,"wtMaxMs":1,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}]}`,
		"negative number":    head + `[{"waitType":"LCK_M_X","wtTasks":-1,"wtMaxMs":1,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}]}`,
		"number as string":   head + `[{"waitType":"LCK_M_X","wtTasks":"1","wtMaxMs":1,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}]}`,
		"null row":           head + `[null]}`,
		"object for list":    head + row + `}`,
		"only a wait type":   head + `[{"waitType":"LCK_M_X"}]}`,
		"a field missing":    head + `[{"waitType":"LCK_M_X","wtTasks":1,"wtMaxMs":1,"wtBlocked":0,"wtBlockers":0}]}`,
		"a field null":       head + `[{"waitType":"LCK_M_X","wtTasks":null,"wtMaxMs":1,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}]}`,
		"keys in other case": head + `[{"WAITTYPE":"LCK_M_X","WTTASKS":1,"wtMaxMs":1,"wtBlocked":0,"wtBlockers":0,"wtMaxBlockMs":0}]}`,
	}
	for name, line := range bad {
		if _, res := decodeSQLLine([]byte(line)); res != sqlLineBad {
			t.Errorf("%s: accepted (%v)", name, res)
		}
	}
	// Exactly at the cap is fine.
	atCap := head + `[` + strings.TrimSuffix(strings.Repeat(row+",", bbsql.CapWaiting), ",") + `]}`
	if s, res := decodeSQLLine([]byte(atCap)); res != sqlLineOK || len(s.Waiting) != bbsql.CapWaiting {
		t.Errorf("at cap = %v len %d", res, len(s.Waiting))
	}
}

// BL-792: the bb:locks line reads back strictly.
func TestDecodeSQLLineLocks(t *testing.T) {
	line := `{"v":1,"t":"2026-11-23T10:05:00Z","kind":"locks","truncated":true,"rows":[` +
		`{"lockDb":5,"lockType":"KEY","lockMode":"X","lockStatus":"GRANT","lockCount":120},` +
		`{"lockDb":5,"lockType":"OBJECT","lockMode":"Sch-S","lockStatus":"WAIT","lockCount":3},` +
		`{"lockDb":7,"lockType":"KEY","lockMode":"RangeS_U","lockStatus":"CONVERT","lockCount":1}]}`
	s, res := decodeSQLLine([]byte(line))
	if res != sqlLineOK || s.Kind != "locks" || !s.Truncated || len(s.Locks) != 3 {
		t.Fatalf("decode = %v %+v", res, s)
	}
	if l := s.Locks[1]; l.DB != 5 || l.Type != "OBJECT" || l.Mode != "Sch-S" || l.Status != "WAIT" || l.Count != 3 {
		t.Errorf("Locks[1] = %+v", l)
	}
	if s, res := decodeSQLLine([]byte(`{"v":1,"t":"2026-11-23T10:05:00Z","kind":"locks","rows":null}`)); res != sqlLineOK || s.Locks != nil {
		t.Errorf("empty = %v %+v", res, s)
	}
	if _, res := decodeSQLLine([]byte(`{"v":3,"t":"2026-11-23T10:05:00Z","kind":"locks","rows":{"x":1}}`)); res != sqlLineNewer {
		t.Errorf("v3 = %v, want newer", res)
	}
}

func TestDecodeSQLLineLocksRefusesWhatTheWriterNeverWrites(t *testing.T) {
	head := `{"v":1,"t":"2026-11-23T10:05:00Z","kind":"locks","rows":`
	one := func(typ, mode, status string) string {
		return `{"lockDb":5,"lockType":"` + typ + `","lockMode":"` + mode + `","lockStatus":"` + status + `","lockCount":1}`
	}
	good := one("KEY", "X", "GRANT")
	bad := map[string]string{
		"unknown field":    head + `[{"lockDb":5,"lockType":"KEY","lockMode":"X","lockStatus":"GRANT","lockCount":1,"resource":"(a1b2)"}]}`,
		"trailing value":   `{"v":1,"t":"2026-11-23T10:05:00Z","kind":"locks","rows":[` + good + `]} 7`,
		"over cap":         head + `[` + strings.TrimSuffix(strings.Repeat(good+",", bbsql.CapLocks+1), ",") + `]}`,
		"lower-case type":  head + `[` + one("key", "X", "GRANT") + `]}`,
		"type with space":  head + `[` + one("KEY LOCK", "X", "GRANT") + `]}`,
		"type digits":      head + `[` + one("KEY2", "X", "GRANT") + `]}`,
		"empty type":       head + `[` + one("", "X", "GRANT") + `]}`,
		"empty mode":       head + `[` + one("KEY", "", "GRANT") + `]}`,
		"mode with space":  head + `[` + one("KEY", "X Y", "GRANT") + `]}`,
		"mode too long":    head + `[` + one("KEY", strings.Repeat("A", 21), "GRANT") + `]}`,
		"lower-case state": head + `[` + one("KEY", "X", "grant") + `]}`,
		"empty status":     head + `[` + one("KEY", "X", "") + `]}`,
		"status as text":   head + `[` + one("KEY", "X", "drop table") + `]}`,
		"negative db":      head + `[{"lockDb":-1,"lockType":"KEY","lockMode":"X","lockStatus":"GRANT","lockCount":1}]}`,
		"single object":    head + good + `}`,
		"no count or db":   head + `[{"lockType":"KEY","lockMode":"X","lockStatus":"GRANT"}]}`,
		"count missing":    head + `[{"lockDb":5,"lockType":"KEY","lockMode":"X","lockStatus":"GRANT"}]}`,
		"db null":          head + `[{"lockDb":null,"lockType":"KEY","lockMode":"X","lockStatus":"GRANT","lockCount":1}]}`,
	}
	for name, line := range bad {
		if _, res := decodeSQLLine([]byte(line)); res != sqlLineBad {
			t.Errorf("%s: accepted (%v)", name, res)
		}
	}
	atCap := head + `[` + strings.TrimSuffix(strings.Repeat(good+",", bbsql.CapLocks), ",") + `]}`
	if s, res := decodeSQLLine([]byte(atCap)); res != sqlLineOK || len(s.Locks) != bbsql.CapLocks {
		t.Errorf("at cap = %v len %d", res, len(s.Locks))
	}
}

// The shared helpers: an array kind refuses an object and a single-row kind refuses an array.
func TestDecodeSQLLineShapesAreNotInterchangeable(t *testing.T) {
	head := `{"v":1,"t":"2026-11-23T10:05:00Z","kind":`
	for name, line := range map[string]string{
		"array for single-row kind": head + `"tempdb","rows":[{"internalPages":1,"userPages":2}]}`,
		"object for array kind":     head + `"locks","rows":{"lockDb":5,"lockType":"KEY","lockMode":"X","lockStatus":"GRANT","lockCount":1}}`,
		"unknown kind":              head + `"nosuchkind","rows":[]}`,
	} {
		if _, res := decodeSQLLine([]byte(line)); res != sqlLineBad {
			t.Errorf("%s: accepted (%v)", name, res)
		}
	}
}

// Every kind the writer can record is either read back (a cap and a decoder) or named as never served, and never both. A new sampler that
// is neither fails here, so a kind such as the scrubbed query text can never be served by accident.
func TestEveryWrittenKindIsServedOrNotServed(t *testing.T) {
	written := bbsql.WrittenKinds()
	if len(written) == 0 {
		t.Fatal("the writer registers no kind")
	}
	seen := map[string]bool{}
	for _, k := range written {
		seen[k] = true
		_, capped := bbsql.SampleKinds[k]
		_, decoded := sqlKindDecoders[k]
		_, notServed := bbsql.NotServedKinds[k]
		switch {
		case notServed && (capped || decoded):
			t.Errorf("kind %q is named as never served but the reader can serve it (cap=%v decoder=%v)", k, capped, decoded)
		case !notServed && (!capped || !decoded):
			t.Errorf("kind %q is written but neither read back (cap=%v decoder=%v) nor named in bbsql.NotServedKinds", k, capped, decoded)
		}
	}
	if !seen["qtext"] {
		t.Error("the text sampler is not among the written kinds: the guard would not cover it")
	}
	for k := range bbsql.NotServedKinds {
		if !seen[k] {
			t.Errorf("kind %q is named as never served but the writer does not write it", k)
		}
	}
}

// A query-text line is skipped and counted as not served: never decoded, never handed back, never counted as damage, even when its rows
// would decode, and even when such a line turns up in a numbers file.
func TestQueryTextLineIsNeverServed(t *testing.T) {
	line := `{"v":1,"t":"2026-11-23T10:05:00Z","kind":"qtext","rows":[{"qhash":"0x00AB00CD00EF0011","qText":"SELECT ? FROM t"}]}`
	if s, res := decodeSQLLine([]byte(line)); res != sqlLineNotServed || s.Kind != "" {
		t.Fatalf("decode = %v %+v", res, s)
	}
	// A malformed one (version 1 with no time) is still damage, not a quiet skip.
	if _, res := decodeSQLLine([]byte(`{"v":1,"kind":"qtext","rows":[]}`)); res != sqlLineBad {
		t.Errorf("qtext line with no time = %v", res)
	}
	// A newer version is never decoded either: it reads as newer or not served, never as a served sample.
	if s, res := decodeSQLLine([]byte(`{"v":2,"t":"2026-11-23T10:05:00Z","kind":"qtext","rows":[{"qText":"SELECT 1"}]}`)); res == sqlLineOK || s.Kind == "qtext" {
		t.Errorf("version 2 qtext line = %v %+v", res, s)
	}
	from, to := time.Date(2026, 11, 23, 10, 0, 0, 0, time.UTC), time.Date(2026, 11, 23, 11, 0, 0, 0, time.UTC)
	file := line + "\n" + `{"v":1,"t":"2026-11-23T10:05:00Z","kind":"tempdb","rows":{"internalPages":1,"userPages":2}}` + "\n"
	bytesLeft, linesLeft := int64(1<<20), 1000
	all := map[string]bool{"qtext": true}
	out, st := readSQLFileFor(strings.NewReader(file), from, to, &bytesLeft, &linesLeft, all)
	if st.notServed != 1 || st.corrupt != 0 || st.lines != 2 || len(out) != 1 || out[0].Kind != "tempdb" {
		t.Errorf("read = %+v, %d samples", st, len(out))
	}
	for _, s := range out {
		if s.Kind == "qtext" {
			t.Error("a query-text sample was handed back")
		}
	}
}
