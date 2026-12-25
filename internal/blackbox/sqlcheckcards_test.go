package blackbox

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// BL-1330: the five SQL Server cards. Every threshold below is an owner decision (D-1 to D-4, approved 2026-12-24).

var cardT0 = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)

func cardOf(t *testing.T, cards []SQLCheckCard, id string) SQLCheckCard {
	t.Helper()
	for _, c := range cards {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("no card %s", id)
	return SQLCheckCard{}
}

func cardFrom(t *testing.T, id string, samples ...SQLSample) SQLCheckCard {
	t.Helper()
	return cardOf(t, SQLCheckCards(SQLCardInput{Samples: samples}), id)
}

func cpuRun(from time.Time, every time.Duration, pct ...uint8) []SQLSample {
	var out []SQLSample
	for i, p := range pct {
		idle, other := 100-p, uint8(0)
		out = append(out, SQLSample{T: from.Add(time.Duration(i) * every), Kind: "cpusplit", CPU: &bbsql.CPUSplit{SQLPct: p, IdlePct: &idle, OtherPct: &other}})
	}
	return out
}

func repeatPct(p uint8, n int) []uint8 {
	out := make([]uint8, n)
	for i := range out {
		out[i] = p
	}
	return out
}

func TestSQLCardsAreFiveInTheApprovedOrder(t *testing.T) {
	var ids []string
	for _, c := range SQLCheckCards(SQLCardInput{}) {
		ids = append(ids, c.ID)
		if c.State != SQLCardUnknown || c.Tone != "idle" {
			t.Errorf("%s with no data and no word from the recorder = %s %s", c.ID, c.State, c.Tone)
		}
	}
	if got := strings.Join(ids, " "); got != "cpu backups checks jobs queryStore" {
		t.Errorf("cards = %s", got)
	}
}

func TestSQLCPUCardIsAmberAfterTenMinutesAtSeventy(t *testing.T) { // D-3
	for _, tc := range []struct {
		name    string
		samples []SQLSample
		sec     int
		tone    string
	}{
		{"ten minutes at 70", cpuRun(cardT0, time.Minute, repeatPct(70, 10)...), 600, "warn"},
		{"nine minutes at 70", cpuRun(cardT0, time.Minute, append(repeatPct(70, 9), 10)...), 540, "good"},
		{"69 is not 70", cpuRun(cardT0, time.Minute, repeatPct(69, 60)...), 0, "good"},
		{"a dip starts again", cpuRun(cardT0, time.Minute, append(append(repeatPct(90, 6), 20), repeatPct(90, 6)...)...), 360, "good"},
		{"a hole in the readings starts again", append(cpuRun(cardT0, time.Minute, repeatPct(90, 6)...), cpuRun(cardT0.Add(20*time.Minute), time.Minute, repeatPct(90, 6)...)...), 360, "good"},
	} {
		c := cardFrom(t, SQLCardCPU, tc.samples...)
		if c.State != SQLCardReading || c.CPU.HighSec != tc.sec || c.Tone != tc.tone {
			t.Errorf("%s: %s %d s %s, want %d s %s", tc.name, c.State, c.CPU.HighSec, c.Tone, tc.sec, tc.tone)
		}
	}
	// Linux gives no idle and no other share: absent, never zero.
	c := cardFrom(t, SQLCardCPU, SQLSample{T: cardT0, Kind: "cpusplit", CPU: &bbsql.CPUSplit{SQLPct: 5}})
	if c.CPU.OtherPct != nil || c.CPU.IdleMin != nil {
		t.Errorf("shares nobody read were filled in: %+v", c.CPU)
	}
}

func TestSQLBackupCard(t *testing.T) { // D-1
	c := cardFrom(t, SQLCardBackups, SQLSample{T: cardT0, Kind: "backups", Backups: []bbsql.Backup{
		{DatabaseID: 1, Model: 1}, // master: not a user database
		{DatabaseID: 5, Model: 1, FullMin: i64(100), LogMin: i64(24 * 60)},
		{DatabaseID: 6, Model: 1, FullMin: i64(200), LogMin: i64(24*60 + 1)},
		{DatabaseID: 7, Model: 2, FullMin: i64(300)},
		{DatabaseID: 8, Model: 3, FullMin: i64(400)}, // simple recovery takes no log backup
	}})
	b := c.Backups
	if b.Databases != 4 || b.LogLate != 2 || b.NoFull != 0 || b.Bad != 2 || c.Tone != "warn" || *b.OldestFullMin != 400 {
		t.Errorf("late logs: %+v tone %s", b, c.Tone)
	}
	if b.Rows[0].DB != 6 || b.Rows[1].DB != 7 || b.Rows[3].NeedsLog {
		t.Errorf("the late ones are not first: %+v", b.Rows)
	}
	c = cardFrom(t, SQLCardBackups, SQLSample{T: cardT0, Kind: "backups", Backups: []bbsql.Backup{{DatabaseID: 5, Model: 3, FullMin: i64(1)}, {DatabaseID: 9, Model: 3}}})
	if c.Tone != "bad" || c.Backups.NoFull != 1 || c.Backups.Rows[0].DB != 9 {
		t.Errorf("no full backup: %+v tone %s", c.Backups, c.Tone)
	}
	c = cardFrom(t, SQLCardBackups, SQLSample{T: cardT0, Kind: "backups", Truncated: true, Backups: []bbsql.Backup{{DatabaseID: 5, Model: 3, FullMin: i64(1)}}})
	if c.Tone == "good" {
		t.Error("a list that was cut off is called good")
	}
}

func TestSQLConsistencyCard(t *testing.T) { // D-2
	reading := func(pages []bbsql.SuspectPages, checks ...bbsql.CheckDB) SQLCheckCard {
		return cardFrom(t, SQLCardChecks, SQLSample{T: cardT0, Kind: "suspect", Suspect: pages}, SQLSample{T: cardT0, Kind: "checkdb", CheckDB: checks})
	}
	if c := reading(nil, bbsql.CheckDB{DatabaseID: 5, AgeHours: i64(14 * 24)}); c.Tone != "good" || c.Checks.Late != 0 {
		t.Errorf("14 days exactly: %+v %s", c.Checks, c.Tone)
	}
	if c := reading(nil, bbsql.CheckDB{DatabaseID: 5, AgeHours: i64(14*24 + 1)}, bbsql.CheckDB{DatabaseID: 6, Never: 1}); c.Tone != "warn" || c.Checks.Late != 2 || c.Checks.Never != 1 || c.Checks.Rows[0].DB != 6 {
		t.Errorf("late and never: %+v %s", c.Checks, c.Tone)
	}
	if c := reading([]bbsql.SuspectPages{{DatabaseID: 5, Type: 1, Pages: 2, AgeMin: 30}, {DatabaseID: 5, Type: 5, Pages: 9}}, bbsql.CheckDB{DatabaseID: 5, AgeHours: i64(1)}); c.Tone != "bad" || c.Checks.Damaged != 2 || c.Checks.Repaired != 9 {
		t.Errorf("damaged pages: %+v %s", c.Checks, c.Tone)
	}
	// An older SQL Server gives no date. That is "not available", never "never checked".
	if c := reading(nil, bbsql.CheckDB{DatabaseID: 5}); c.Checks.Never != 0 || c.Checks.Dates || len(c.Without) != 1 || c.Without[0].State != SQLCardNotSupported {
		t.Errorf("a server without dates: %+v without %+v", c.Checks, c.Without)
	}
}

func TestSQLJobsCard(t *testing.T) {
	c := cardFrom(t, SQLCardJobs,
		SQLSample{T: cardT0, Kind: "jobfails", JobFails: []bbsql.JobFailure{{Job: "aaaaaaaa"}, {Job: "aaaaaaaa"}, {Job: "bbbbbbbb"}}},
		SQLSample{T: cardT0, Kind: "jobsrunning", JobsRunning: []bbsql.JobRunning{{Job: "bbbbbbbb", Seconds: 60}}})
	if *c.Jobs.Failed != 3 || *c.Jobs.Running != 1 || c.Tone != "warn" || c.Jobs.Rows[0].Job != "aaaaaaaa" || *c.Jobs.Rows[0].Failed != 2 {
		t.Errorf("jobs = %+v %s", c.Jobs, c.Tone)
	}
	quiet := cardFrom(t, SQLCardJobs, SQLSample{T: cardT0, Kind: "jobfails", JobFails: []bbsql.JobFailure{}}, SQLSample{T: cardT0, Kind: "jobsrunning", JobsRunning: []bbsql.JobRunning{}})
	if quiet.Tone != "good" || *quiet.Jobs.Failed != 0 || *quiet.Jobs.Running != 0 {
		t.Errorf("nothing failed and nothing running is a reading: %+v %s", quiet.Jobs, quiet.Tone)
	}
	// Only one half was read: the other is absent, never zero.
	half := cardFrom(t, SQLCardJobs, SQLSample{T: cardT0, Kind: "jobsrunning", JobsRunning: []bbsql.JobRunning{}})
	if half.Jobs.Failed != nil || len(half.Without) != 1 || half.Without[0].Check != "jobfails" {
		t.Errorf("half read: %+v without %+v", half.Jobs, half.Without)
	}
}

func store(at time.Time, db uint32, outcome string, plans ...bbsql.QueryStorePlan) SQLSample {
	return SQLSample{T: at, Kind: "querystore", QueryStore: &bbsql.QueryStore{DatabaseID: db, Outcome: outcome, Plans: plans}}
}

func plan(id int64, hash string, maxMs, count int64) bbsql.QueryStorePlan {
	return bbsql.QueryStorePlan{PlanID: id, QHash: hash, MaxUs: maxMs * 1000, AvgUs: maxMs * 500, Execs: 3, PlanCount: count}
}

func TestSQLQueryStoreCard(t *testing.T) { // D-4
	c := cardFrom(t, SQLCardQueryStore, store(cardT0, 5, bbsql.QueryStoreRead, plan(1, "0xAA", 400, 2), plan(2, "0xAA", 100, 2)))
	if s := c.QueryStore; c.Tone != "warn" || s.Changed != 1 || s.Ratio != 4 || !s.Rows[0].Slower || s.Rows[1].Slower {
		t.Errorf("4 times slower: %+v %s", s, c.Tone)
	}
	c = cardFrom(t, SQLCardQueryStore, store(cardT0, 5, bbsql.QueryStoreRead, plan(1, "0xAA", 399, 2), plan(2, "0xAA", 100, 2)))
	if s := c.QueryStore; c.Tone != "good" || s.Changed != 0 || !s.ManyPlans {
		t.Errorf("just under 4 times: %+v %s", s, c.Tone)
	}
	// The recorder keeps the longest plans only. A fast plan that is not on a full list ran at most as long as the last one on it.
	full := store(cardT0, 5, bbsql.QueryStoreRead, plan(1, "0xAA", 400, 2), plan(2, "0xBB", 200, 2), plan(3, "0xCC", 50, 1))
	full.Truncated = true
	c = cardFrom(t, SQLCardQueryStore, full)
	if s := c.QueryStore; c.Tone != "warn" || s.Changed != 2 || s.Ratio != 8 || !s.RatioAtLeast || s.Uncompared != 0 {
		t.Errorf("a fast plan outside the list: %+v %s", s, c.Tone)
	}
	full.QueryStore.Plans[2].MaxUs = 180000
	c = cardFrom(t, SQLCardQueryStore, full)
	if s := c.QueryStore; s.Changed != 0 || s.Uncompared != 2 {
		t.Errorf("a fast plan that cannot be judged: %+v", s)
	}
	c = cardFrom(t, SQLCardQueryStore, store(cardT0, 5, bbsql.QueryStoreRead, plan(1, "0xAA", 4200, 2), plan(3, "0xBB", 1100, 1), plan(4, "0xCC", 900, 1), plan(2, "0xAA", 500, 2)))
	if r := c.QueryStore.Rows; r[0].Plan != 1 || r[1].Plan != 2 || r[2].Plan != 3 {
		t.Errorf("the plans of one query do not stand together: %+v", r)
	}
	// The same fingerprint in another database is another query.
	c = cardFrom(t, SQLCardQueryStore, store(cardT0, 5, bbsql.QueryStoreRead, plan(1, "0xAA", 4000, 1)), store(cardT0, 6, bbsql.QueryStoreRead, plan(1, "0xAA", 10, 1)))
	if c.QueryStore.Changed != 0 || c.QueryStore.Databases != 2 {
		t.Errorf("two databases were mixed: %+v", c.QueryStore)
	}
	if c := cardFrom(t, SQLCardQueryStore, store(cardT0, 5, bbsql.QueryStoreCannotOpen)); c.State != SQLCardNoPermission || c.Fix == "" || c.Tone != "warn" {
		t.Errorf("no database can be opened = %s %s", c.State, c.Tone)
	}
}

// The latest reading only: nothing that has gone from the server may stay on the card.
func TestSQLCardsNeverShowAStaleValue(t *testing.T) {
	c := cardFrom(t, SQLCardBackups,
		SQLSample{T: cardT0.Add(time.Hour), Kind: "backups", Backups: []bbsql.Backup{{DatabaseID: 5, Model: 3, FullMin: i64(1)}}},
		SQLSample{T: cardT0, Kind: "backups", Backups: []bbsql.Backup{{DatabaseID: 5, Model: 3, FullMin: i64(1)}, {DatabaseID: 9, Model: 3}}})
	if c.Backups.Databases != 1 || c.Tone != "good" || !c.ReadAt.Equal(cardT0.Add(time.Hour)) {
		t.Errorf("a dropped database is still there: %+v", c.Backups)
	}
	c = cardFrom(t, SQLCardJobs,
		SQLSample{T: cardT0, Kind: "jobsrunning", JobsRunning: []bbsql.JobRunning{{Job: "aaaaaaaa", Seconds: 9000}}},
		SQLSample{T: cardT0.Add(time.Minute), Kind: "jobsrunning", JobsRunning: []bbsql.JobRunning{}})
	if *c.Jobs.Running != 0 || len(c.Jobs.Rows) != 0 || c.Tone != "good" {
		t.Errorf("a job that ended is still running: %+v", c.Jobs)
	}
	c = cardFrom(t, SQLCardQueryStore, store(cardT0, 5, bbsql.QueryStoreRead, plan(1, "0xAA", 9000, 1)), store(cardT0.Add(31*time.Minute), 6, bbsql.QueryStoreRead, plan(2, "0xBB", 10, 1)))
	if c.QueryStore.Databases != 1 || len(c.QueryStore.Rows) != 1 || c.QueryStore.Rows[0].DB != 6 {
		t.Errorf("a database that is no longer visited is still there: %+v", c.QueryStore)
	}
}

func TestSQLCardStatesComeFromTheRecorder(t *testing.T) {
	old := SQLSample{T: cardT0, Kind: "backups", Backups: []bbsql.Backup{{DatabaseID: 5, Model: 3, FullMin: i64(1)}}}
	at := func(min int, checks map[string]string) *SQLCheckStates {
		return &SQLCheckStates{T: cardT0.Add(time.Duration(min) * time.Minute), Checks: checks}
	}
	for _, tc := range []struct {
		name    string
		in      SQLCardInput
		state   string
		tone    string
		withFix bool
	}{
		{"not ticked", SQLCardInput{States: at(1, map[string]string{})}, SQLCardNotTicked, "idle", false},
		{"unticked after a reading: the old value goes", SQLCardInput{Samples: []SQLSample{old}, States: at(1, map[string]string{})}, SQLCardNotTicked, "idle", false},
		{"a reading newer than the word wins", SQLCardInput{Samples: []SQLSample{old}, States: at(-1, map[string]string{})}, SQLCardReading, "good", false},
		{"no permission", SQLCardInput{States: at(1, map[string]string{"backups": bbsql.CheckNoPermission})}, SQLCardNoPermission, "warn", true},
		{"stopped", SQLCardInput{States: at(1, map[string]string{"backups": bbsql.CheckOff})}, SQLCardOff, "warn", false},
		{"trying again", SQLCardInput{States: at(1, map[string]string{"backups": bbsql.CheckFailing})}, SQLCardFailing, "warn", false},
		{"one failed try keeps the last reading", SQLCardInput{Samples: []SQLSample{old}, States: at(1, map[string]string{"backups": bbsql.CheckFailing})}, SQLCardReading, "good", false},
		{"ticked, not read yet", SQLCardInput{States: at(1, map[string]string{"backups": bbsql.CheckOn})}, SQLCardNoReading, "idle", false},
		{"SQL Server refuses it now", SQLCardInput{Samples: []SQLSample{old}, Denied: true}, SQLCardRefused, "warn", false},
	} {
		c := cardOf(t, SQLCheckCards(tc.in), SQLCardBackups)
		if c.State != tc.state || c.Tone != tc.tone || (c.Fix != "") != tc.withFix || (c.Backups != nil) != (tc.state == SQLCardReading) || (c.ReadAt != nil) != (tc.state == SQLCardReading) {
			t.Errorf("%s: state %s tone %s fix %v figures %v", tc.name, c.State, c.Tone, c.Fix != "", c.Backups != nil)
		}
	}
}

type stateSource struct {
	Source
	files map[string]string
}

func (s stateSource) OpenSQLFile(_ context.Context, name string) (io.ReadCloser, error) {
	if d, ok := s.files[name]; ok {
		return io.NopCloser(strings.NewReader(d)), nil
	}
	return nil, errors.New("no such file")
}

func TestReadSQLCheckStates(t *testing.T) {
	line := func(at time.Time, rows string) string {
		return `{"v":1,"t":"` + at.Format(time.RFC3339) + `","kind":"checkstate","rows":` + rows + `}` + "\n"
	}
	src := stateSource{files: map[string]string{
		SQLStateFileNameFor(cardT0): line(cardT0, `[]`) + "{torn\n" + line(cardT0.Add(time.Minute), `[{"check":"backups","state":"no-permission"}]`) +
			line(cardT0.Add(2*time.Minute), `[{"check":"SecretDb","state":"on"}]`) + line(cardT0.Add(40*time.Minute), `[{"check":"backups","state":"on"}]`),
	}}
	for name := range src.files {
		if !ValidSQLFileName(name) {
			t.Errorf("the Blackbox would not serve %s", name)
		}
	}
	got := ReadSQLCheckStates(context.Background(), src, cardT0, cardT0.Add(30*time.Minute))
	if got == nil || !got.T.Equal(cardT0.Add(time.Minute)) || got.Checks["backups"] != bbsql.CheckNoPermission {
		t.Errorf("the last good line inside the window = %+v", got)
	}
	if got := ReadSQLCheckStates(context.Background(), src, cardT0, cardT0.Add(80*time.Minute)); got == nil || got.Checks["backups"] != bbsql.CheckOn {
		t.Errorf("the hour before the end was not read: %+v", got)
	}
	// Two hours without a line: the service was not running, so an old word says nothing about the end of the window.
	if got := ReadSQLCheckStates(context.Background(), src, cardT0, cardT0.Add(3*time.Hour)); got != nil {
		t.Errorf("an old line speaks for a later time: %+v", got)
	}
}

func TestSQLCPUPointsLeaveHolesEmpty(t *testing.T) {
	pts := SQLCPUPoints(append(cpuRun(cardT0, time.Minute, 10, 30), cpuRun(cardT0.Add(10*time.Minute), time.Minute, 50)...), cardT0, 2*time.Minute)
	if len(pts) != 2 || pts[0].SQL != 20 || pts[1].SQL != 50 || pts[1].T != cardT0.Add(10*time.Minute).UnixMilli() {
		t.Errorf("points = %+v", pts)
	}
}
