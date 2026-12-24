package blackbox

import (
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// The five SQL Server cards of the Charts screen (BL-1330, docs/prototypes/blackbox-charts-sqlchecks/SPEC.md): processor share, backups,
// consistency checks, Agent jobs and the slowest query plans. One place decides what each card says, so the screen, the command line,
// the AI tools and Code mode give the same answer. A card is the LATEST reading in the window (never a mix of old and new rows), judged
// by the owner's rules D-1 to D-4, or the reason why there is none.
//
// Numbers and fixed words only: a database is its number, a job the first eight characters of its id, a query its fingerprint.

// The owner's rules (approved 2026-12-24, cmsg_01VVUHoHEyyvssnDwyqE3iAcPBq7vSabmcHt7Tna9Aprtu).
const (
	SQLLogBackupLateMin = 24 * 60                      // D-1: amber when the last log backup is older
	SQLCheckLateHours   = 14 * 24                      // D-2: amber when the last clean check is older
	SQLCPUHighPct       = 70                           // D-3: amber when SQL Server holds this much
	SQLCPUHighSec       = 10 * 60                      // D-3: for this long
	SQLPlanSlowRatio    = 4                            // D-4: amber when one plan of a query runs this many times longer than another
	SQLJobLongSec       = 2 * 60 * 60                  // a job running this long is marked (not one of D-1 to D-4)
	sqlCPUEverySec      = 60                           // bb:cpusplit is read once a minute
	sqlCPUHoleSec       = 180                          // readings further apart than this are not one stretch
	sqlCardMaxRows      = 20                           // rows of a card's table; More says how many were left out
	sqlStoreReadMaxAge  = 30 * time.Minute             // a round over 64 databases takes 16 minutes
	sqlStoreOtherMaxAge = 6*time.Hour + 30*time.Minute // a database that could not be read is asked again after 6 hours at most
)

// The cards, in the order they are shown.
const (
	SQLCardCPU        = "cpu"
	SQLCardBackups    = "backups"
	SQLCardChecks     = "checks"
	SQLCardJobs       = "jobs"
	SQLCardQueryStore = "queryStore"
)

// The states of a card. Only "reading" carries figures.
const (
	SQLCardReading      = "reading"
	SQLCardNotTicked    = "notTicked"    // nobody asked for it: What to record, or sql.queryStore
	SQLCardNoPermission = "noPermission" // the login may not read it
	SQLCardRefused      = "refused"      // SQL Server refused the sign-in, or the login has more rights than the recorder accepts
	SQLCardOff          = "off"          // stopped after too many failures
	SQLCardFailing      = "failing"      // the last tries failed, and it tries again
	SQLCardNotSupported = "notSupported" // this SQL Server does not have it
	SQLCardNoDatabases  = "noDatabases"  // no database has Query Store on
	SQLCardNoReading    = "noReading"    // asked for, and nothing read yet
	SQLCardUnknown      = "unknown"      // nothing read, and the recorder does not say why (an older one)
)

var sqlCardKinds = []struct {
	id    string
	kinds []string
}{
	{SQLCardCPU, []string{bbsql.KindCPUSplit}},
	{SQLCardBackups, []string{bbsql.KindBackups}},
	{SQLCardChecks, []string{bbsql.KindCheckDB, bbsql.KindSuspect}},
	{SQLCardJobs, []string{bbsql.KindJobsRunning, bbsql.KindJobFails}},
	{SQLCardQueryStore, []string{bbsql.KindQueryStore}},
}

// SQLCardKinds lists every sample kind the cards read.
func SQLCardKinds() []string {
	var out []string
	for _, c := range sqlCardKinds {
		out = append(out, c.kinds...)
	}
	return out
}

// SQLCardsFor keeps the cards that belong to the asked sub-selectors (sqlDmv.cpu, sqlDmv.upkeep, sqlDmv.jobs, sqlDmv.queryStore).
func SQLCardsFor(cards []SQLCheckCard, selectors []string) []SQLCheckCard {
	var out []SQLCheckCard
	for _, c := range cards {
		for _, k := range sqlCardKinds {
			if k.id == c.ID && slices.ContainsFunc(selectors, func(sel string) bool { return slices.Contains(SQLExtraKindsOf(sel), k.kinds[0]) }) {
				out = append(out, c)
			}
		}
	}
	return out
}

// SQLCheckPart is one check of a card and why it has no reading.
type SQLCheckPart struct {
	Check string `json:"check"`
	State string `json:"state"`
}

// SQLCheckCard is one card.
type SQLCheckCard struct {
	ID    string `json:"id"`
	State string `json:"state"`
	// Tone is good, warn, bad or idle.
	Tone string `json:"tone"`
	// ReadAt is the time of the newest reading behind the card.
	ReadAt *time.Time `json:"readAt,omitempty"`
	// Without lists the checks of this card that have no current reading while another one has.
	Without []SQLCheckPart `json:"without,omitempty"`
	// Fix is the SQL an administrator runs when the state is noPermission. Nothing here ever runs it.
	Fix        string            `json:"fix,omitempty"`
	CPU        *SQLCPUFigures    `json:"cpu,omitempty"`
	Backups    *SQLBackupFigures `json:"backups,omitempty"`
	Checks     *SQLCheckFigures  `json:"checks,omitempty"`
	Jobs       *SQLJobFigures    `json:"jobs,omitempty"`
	QueryStore *SQLStoreFigures  `json:"queryStore,omitempty"`
}

// SQLCPUFigures is the processor share over the window. Other and idle are absent where the server does not report them (Linux).
type SQLCPUFigures struct {
	Readings int       `json:"readings"`
	AvgPct   float64   `json:"avgPct"`
	MaxPct   int       `json:"maxPct"`
	MaxAt    time.Time `json:"maxAt"`
	OtherPct *float64  `json:"otherAvgPct,omitempty"`
	IdleMin  *int      `json:"idleMinPct,omitempty"`
	// HighSec is the longest stretch at 70% or more. HeadSec and TailSec are the stretches that touch the first and the last reading, so
	// the parts of a long range can be joined.
	HighSec int       `json:"highSec"`
	HeadSec int       `json:"headSec"`
	TailSec int       `json:"tailSec"`
	First   time.Time `json:"first"`
	Last    time.Time `json:"last"`
}

// SQLBackupRow is one user database. An absent age means none in the last 35 days.
type SQLBackupRow struct {
	DB      uint32 `json:"db"`
	FullMin *int64 `json:"fullMin,omitempty"`
	DiffMin *int64 `json:"diffMin,omitempty"`
	LogMin  *int64 `json:"logMin,omitempty"`
	// NeedsLog is true in full and bulk-logged recovery. LogLate is the owner's rule D-1 on it.
	NeedsLog bool `json:"needsLog"`
	LogLate  bool `json:"logLate"`
}

// SQLBackupFigures is the latest backup reading, user databases only, the worst first.
type SQLBackupFigures struct {
	Databases     int            `json:"databases"`
	NoFull        int            `json:"noFull"`
	LogLate       int            `json:"logLate"`
	Bad           int            `json:"withoutRecentBackup"`
	OldestFullMin *int64         `json:"oldestFullMin,omitempty"`
	OldestLogMin  *int64         `json:"oldestLogMin,omitempty"`
	Rows          []SQLBackupRow `json:"rows"`
	More          int            `json:"more,omitempty"`
	Cut           bool           `json:"cut,omitempty"` // the recorder's row cap left databases out: the counts are lower bounds
}

// SQLCheckRow is one user database and its last clean consistency check.
type SQLCheckRow struct {
	DB       uint32 `json:"db"`
	Never    bool   `json:"never"`
	AgeHours *int64 `json:"ageHours,omitempty"`
	Late     bool   `json:"late"`
}

// SQLCheckFigures is the latest reading of the consistency checks and the damaged pages.
type SQLCheckFigures struct {
	// Pages is set when the damaged pages were read, Dates when the server gives check dates.
	Pages           bool          `json:"pagesRead"`
	Damaged         int           `json:"damagedPages"`
	Repaired        int           `json:"repairedPages"`
	NewestDamageMin *int64        `json:"newestDamageMin,omitempty"`
	Dates           bool          `json:"checksRead"`
	Never           int           `json:"neverChecked"`
	Late            int           `json:"late"` // never checked, or longer ago than 14 days
	OldestHours     *int64        `json:"oldestHours,omitempty"`
	Rows            []SQLCheckRow `json:"rows"`
	More            int           `json:"more,omitempty"`
	Cut             bool          `json:"cut,omitempty"`
}

// SQLJobRow is one job. An absent figure was not read; RunningSec is also absent when the job was not running.
type SQLJobRow struct {
	Job        string `json:"job"`
	Failed     *int   `json:"failedLastDay,omitempty"`
	RunningSec *int64 `json:"runningSec,omitempty"`
}

// SQLJobFigures is the latest reading of the Agent jobs.
type SQLJobFigures struct {
	Failed     *int        `json:"failedLastDay,omitempty"`
	Running    *int        `json:"running,omitempty"`
	LongestSec *int64      `json:"longestRunningSec,omitempty"`
	Rows       []SQLJobRow `json:"rows"`
	More       int         `json:"more,omitempty"`
	Cut        bool        `json:"cut,omitempty"`
}

// SQLStoreRow is one plan. Times are milliseconds.
type SQLStoreRow struct {
	DB        uint32  `json:"db"`
	Plan      int64   `json:"plan"`
	Query     string  `json:"query"`
	LongestMs float64 `json:"longestMs"`
	AverageMs float64 `json:"averageMs"`
	Runs      int64   `json:"runs"`
	Plans     int64   `json:"plansOfQuery"`
	// Slower is the plan that rule D-4 points at: another plan of the same query runs at least 4 times faster.
	Slower bool `json:"slower"`
}

// SQLStoreFigures is the latest visit to each database's Query Store.
type SQLStoreFigures struct {
	Databases int `json:"databases"` // read
	Unread    int `json:"unread"`    // not readable at the last visit
	// Changed counts the queries D-4 names; Query, Plans and Ratio are the one with the biggest ratio.
	Changed    int     `json:"slowerQueries"`
	Query      string  `json:"query,omitempty"`
	QueryPlans int64   `json:"queryPlans,omitempty"`
	Ratio      float64 `json:"ratio,omitempty"`
	// RatioAtLeast is set when the faster plan is not in the recorder's list of the longest plans: it ran at most as long as the last plan
	// listed, so the real ratio is this one or more. Uncompared counts the queries with such a plan that this does not decide.
	RatioAtLeast bool          `json:"ratioAtLeast,omitempty"`
	Uncompared   int           `json:"notCompared,omitempty"`
	ManyPlans    bool          `json:"severalPlans"` // a query ran with more than one plan
	LongestMs    *float64      `json:"longestMs,omitempty"`
	Rows         []SQLStoreRow `json:"rows"` // the 4 plans with the longest runs
}

// SQLCardInput is what the cards are made from.
type SQLCardInput struct {
	Samples []SQLSample // any order; other kinds are ignored
	States  *SQLCheckStates
	// Denied says SQL Server is refusing the recorder now, for a window that ends now.
	Denied bool
}

// SQLCheckCards makes the five cards.
func SQLCheckCards(in SQLCardInput) []SQLCheckCard {
	latest := map[string]*SQLSample{}
	for i := range in.Samples {
		s := &in.Samples[i]
		if l := latest[s.Kind]; l == nil || !s.T.Before(l.T) {
			latest[s.Kind] = s
		}
	}
	out := make([]SQLCheckCard, 0, len(sqlCardKinds))
	for _, def := range sqlCardKinds {
		c := SQLCheckCard{ID: def.id, Tone: "idle"}
		read := map[string]*SQLSample{}
		for _, kind := range def.kinds {
			state := sqlKindState(kind, latest[kind], in)
			if state == SQLCardReading {
				read[kind] = latest[kind]
				if t := latest[kind].T.UTC(); c.ReadAt == nil || t.After(*c.ReadAt) {
					c.ReadAt = &t
				}
			} else {
				c.Without = append(c.Without, SQLCheckPart{kind, state})
			}
		}
		if len(read) == 0 {
			c.State = worstSQLState(c.Without)
			c.Without = nil
		} else {
			c.State = SQLCardReading
			switch def.id {
			case SQLCardCPU:
				cpuCard(&c, in)
			case SQLCardBackups:
				backupCard(&c, read[bbsql.KindBackups])
			case SQLCardChecks:
				checkCard(&c, read[bbsql.KindCheckDB], read[bbsql.KindSuspect])
			case SQLCardJobs:
				jobCard(&c, read[bbsql.KindJobFails], read[bbsql.KindJobsRunning])
			case SQLCardQueryStore:
				storeCard(&c, in.Samples)
			}
		}
		if c.State != SQLCardReading {
			c.ReadAt = nil
			if c.State == SQLCardNoPermission || c.State == SQLCardRefused || c.State == SQLCardOff || c.State == SQLCardFailing {
				c.Tone = "warn"
			}
			if c.State == SQLCardNoPermission {
				c.Fix = sqlCardFix(def.id)
			}
		}
		out = append(out, c)
	}
	return out
}

// sqlKindState says what one check has. The recorder's own word wins over a reading that is older than it.
func sqlKindState(kind string, last *SQLSample, in SQLCardInput) string {
	state := SQLCardUnknown
	if last != nil {
		state = SQLCardReading
	}
	if st := in.States; st != nil && (last == nil || !st.T.Before(last.T)) {
		word, asked := st.Checks[kind]
		switch {
		case !asked:
			return SQLCardNotTicked
		case word == bbsql.CheckNoPermission:
			return SQLCardNoPermission
		case word == bbsql.CheckRefused:
			return SQLCardRefused
		case word == bbsql.CheckOff:
			return SQLCardOff
		case word == bbsql.CheckNotSupported:
			return SQLCardNotSupported
		case word == bbsql.CheckNoDatabases:
			return SQLCardNoDatabases
		case last == nil && word == bbsql.CheckFailing:
			state = SQLCardFailing
		case last == nil:
			state = SQLCardNoReading
		}
	}
	if in.Denied {
		return SQLCardRefused
	}
	return state
}

// worstSQLState is the state of a card with no reading at all: the one a person has to act on first.
func worstSQLState(parts []SQLCheckPart) string {
	for _, s := range []string{SQLCardNoPermission, SQLCardRefused, SQLCardOff, SQLCardFailing, SQLCardNoReading, SQLCardUnknown, SQLCardNotSupported, SQLCardNoDatabases} {
		for _, p := range parts {
			if p.State == s {
				return s
			}
		}
	}
	return SQLCardNotTicked
}

func cpuCard(c *SQLCheckCard, in SQLCardInput) {
	var ss []*SQLSample
	for i := range in.Samples {
		if s := &in.Samples[i]; s.Kind == bbsql.KindCPUSplit && s.CPU != nil {
			ss = append(ss, s)
		}
	}
	if len(ss) == 0 {
		c.State = SQLCardNoReading
		return
	}
	sort.SliceStable(ss, func(i, j int) bool { return ss[i].T.Before(ss[j].T) })
	f := &SQLCPUFigures{Readings: len(ss), First: ss[0].T.UTC(), Last: ss[len(ss)-1].T.UTC(), MaxPct: -1}
	var other, sum float64
	nOther, runStart := 0, -1
	for i, s := range ss {
		if v := int(s.CPU.SQLPct); v > f.MaxPct {
			f.MaxPct, f.MaxAt = v, s.T.UTC()
		}
		if s.CPU.IdlePct != nil && (f.IdleMin == nil || int(*s.CPU.IdlePct) < *f.IdleMin) {
			v := int(*s.CPU.IdlePct)
			f.IdleMin = &v
		}
		sum += float64(s.CPU.SQLPct)
		if s.CPU.OtherPct != nil {
			other += float64(*s.CPU.OtherPct)
			nOther++
		}
		if s.CPU.SQLPct < SQLCPUHighPct {
			runStart = -1
			continue
		}
		if runStart < 0 || s.T.Sub(ss[i-1].T) > sqlCPUHoleSec*time.Second {
			runStart = i
		}
		sec := int(s.T.Sub(ss[runStart].T)/time.Second) + sqlCPUEverySec // each reading stands for its own minute
		f.HighSec = max(f.HighSec, sec)
		if runStart == 0 {
			f.HeadSec = sec
		}
		if i == len(ss)-1 {
			f.TailSec = sec
		}
	}
	f.AvgPct = sum / float64(len(ss))
	if nOther > 0 {
		v := other / float64(nOther)
		f.OtherPct = &v
	}
	c.CPU, c.Tone = f, "good"
	if f.HighSec >= SQLCPUHighSec {
		c.Tone = "warn"
	}
}

// SQLCPUPoint is one bucket of the processor card's drawing: averages in percent. Other and idle are absent where they were not read.
type SQLCPUPoint struct {
	T     int64    `json:"t"` // start of the bucket, ms since 1970
	SQL   float64  `json:"sql"`
	Other *float64 `json:"other,omitempty"`
	Idle  *float64 `json:"idle,omitempty"`
}

// SQLCPUPoints is the processor share per bucket, for the drawing only (the doors have the lines of sqlDmv.cpu). A bucket with no reading
// is absent, never 0.
func SQLCPUPoints(samples []SQLSample, start time.Time, bucket time.Duration) []SQLCPUPoint {
	type sums struct{ sql, other, idle, n, nOther float64 }
	buckets := map[int64]*sums{}
	for i := range samples {
		s := &samples[i]
		if s.Kind != bbsql.KindCPUSplit || s.CPU == nil || bucket <= 0 || s.T.Before(start) {
			continue
		}
		k := int64(s.T.Sub(start) / bucket)
		b := buckets[k]
		if b == nil {
			b = &sums{}
			buckets[k] = b
		}
		b.sql += float64(s.CPU.SQLPct)
		b.n++
		if s.CPU.IdlePct != nil && s.CPU.OtherPct != nil {
			b.other += float64(*s.CPU.OtherPct)
			b.idle += float64(*s.CPU.IdlePct)
			b.nOther++
		}
	}
	out := make([]SQLCPUPoint, 0, len(buckets))
	for k, b := range buckets {
		p := SQLCPUPoint{T: start.Add(time.Duration(k) * bucket).UnixMilli(), SQL: b.sql / b.n}
		if b.nOther > 0 {
			other, idle := b.other/b.nOther, b.idle/b.nOther
			p.Other, p.Idle = &other, &idle
		}
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].T < out[j].T })
	return out
}

func notNegative(v *int64) *int64 {
	if v == nil {
		return nil
	}
	n := max(*v, 0)
	return &n
}

// cutRows keeps the first rows of a table and says how many it left out.
func cutRows[T any](rows []T, n int) ([]T, int) {
	if rows == nil {
		rows = []T{}
	}
	if len(rows) <= n {
		return rows, 0
	}
	return rows[:n], len(rows) - n
}

func backupCard(c *SQLCheckCard, s *SQLSample) {
	f := &SQLBackupFigures{Cut: s.Truncated}
	var rows []SQLBackupRow
	rank := func(r SQLBackupRow) int {
		switch {
		case r.FullMin == nil:
			return 0
		case r.LogLate:
			return 1
		}
		return 2
	}
	for _, b := range s.Backups {
		if b.DatabaseID < sqlFirstUserDB {
			continue
		}
		r := SQLBackupRow{DB: b.DatabaseID, FullMin: notNegative(b.FullMin), DiffMin: notNegative(b.DiffMin), LogMin: notNegative(b.LogMin), NeedsLog: b.Model != 3}
		r.LogLate = r.NeedsLog && (r.LogMin == nil || *r.LogMin > SQLLogBackupLateMin)
		f.Databases++
		if r.FullMin == nil {
			f.NoFull++
		} else {
			f.OldestFullMin = olderAge(f.OldestFullMin, *r.FullMin)
		}
		if r.LogLate {
			f.LogLate++
		}
		if r.FullMin == nil || r.LogLate {
			f.Bad++
		}
		if r.NeedsLog && r.LogMin != nil {
			f.OldestLogMin = olderAge(f.OldestLogMin, *r.LogMin)
		}
		rows = append(rows, r)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if a, b := rank(rows[i]), rank(rows[j]); a != b {
			return a < b
		}
		return rows[i].DB < rows[j].DB
	})
	f.Rows, f.More = cutRows(rows, sqlCardMaxRows)
	c.Backups = f
	switch {
	case f.NoFull > 0:
		c.Tone = "bad"
	case f.LogLate > 0:
		c.Tone = "warn"
	case f.Databases > 0 && !f.Cut:
		c.Tone = "good"
	}
}

func checkCard(c *SQLCheckCard, checks, suspect *SQLSample) {
	f := &SQLCheckFigures{}
	var rows []SQLCheckRow
	if suspect != nil {
		f.Pages = true
		f.Cut = suspect.Truncated
		for _, p := range suspect.Suspect {
			if p.Type > 3 { // restored, repaired or freed
				f.Repaired += int(p.Pages)
				continue
			}
			f.Damaged += int(p.Pages)
			if age := max(p.AgeMin, 0); f.NewestDamageMin == nil || age < *f.NewestDamageMin {
				f.NewestDamageMin = &age
			}
		}
	}
	if checks != nil {
		f.Cut = f.Cut || checks.Truncated
		user := 0
		for _, d := range checks.CheckDB {
			if d.DatabaseID < sqlFirstUserDB {
				continue
			}
			user++
			if d.Never == 0 && d.AgeHours == nil {
				continue // the server does not keep the date (before SQL Server 2016 SP2): unknown, never "never"
			}
			r := SQLCheckRow{DB: d.DatabaseID, Never: d.Never == 1, AgeHours: notNegative(d.AgeHours)}
			r.Late = r.Never || *r.AgeHours > SQLCheckLateHours
			if r.Never {
				f.Never++
			} else {
				f.OldestHours = olderAge(f.OldestHours, *r.AgeHours)
			}
			if r.Late {
				f.Late++
			}
			rows = append(rows, r)
		}
		f.Dates = len(rows) > 0
		if user > 0 && !f.Dates {
			c.Without = append(c.Without, SQLCheckPart{bbsql.KindCheckDB, SQLCardNotSupported})
		}
	}
	age := func(r SQLCheckRow) int64 {
		if r.Never {
			return math.MaxInt64
		}
		return *r.AgeHours
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if a, b := age(rows[i]), age(rows[j]); a != b {
			return a > b
		}
		return rows[i].DB < rows[j].DB
	})
	f.Rows, f.More = cutRows(rows, sqlCardMaxRows)
	c.Checks = f
	switch {
	case f.Damaged > 0:
		c.Tone = "bad"
	case f.Late > 0:
		c.Tone = "warn"
	case f.Cut || !f.Pages && !f.Dates:
	default:
		c.Tone = "good"
	}
}

func jobCard(c *SQLCheckCard, fails, running *SQLSample) {
	f := &SQLJobFigures{}
	byJob := map[string]*SQLJobRow{}
	row := func(job string) *SQLJobRow {
		if byJob[job] == nil {
			byJob[job] = &SQLJobRow{Job: job}
			if fails != nil {
				byJob[job].Failed = new(int)
			}
		}
		return byJob[job]
	}
	if fails != nil {
		n := len(fails.JobFails)
		f.Failed, f.Cut = &n, fails.Truncated
		for _, j := range fails.JobFails {
			*row(j.Job).Failed++
		}
	}
	if running != nil {
		n := len(running.JobsRunning)
		f.Running, f.Cut = &n, f.Cut || running.Truncated
		for _, j := range running.JobsRunning {
			sec := max(j.Seconds, 0)
			f.LongestSec = olderAge(f.LongestSec, sec)
			r := row(j.Job)
			r.RunningSec = olderAge(r.RunningSec, sec)
		}
	}
	rows := make([]SQLJobRow, 0, len(byJob))
	for _, r := range byJob {
		rows = append(rows, *r)
	}
	val := func(n *int) int {
		if n == nil {
			return 0
		}
		return *n
	}
	sec := func(n *int64) int64 {
		if n == nil {
			return -1
		}
		return *n
	}
	sort.Slice(rows, func(i, j int) bool {
		if a, b := val(rows[i].Failed), val(rows[j].Failed); a != b {
			return a > b
		}
		if a, b := sec(rows[i].RunningSec), sec(rows[j].RunningSec); a != b {
			return a > b
		}
		return rows[i].Job < rows[j].Job
	})
	f.Rows, f.More = cutRows(rows, sqlCardMaxRows)
	c.Jobs, c.Tone = f, "good"
	if val(f.Failed) > 0 || sec(f.LongestSec) >= SQLJobLongSec {
		c.Tone = "warn"
	}
}

func storeCard(c *SQLCheckCard, samples []SQLSample) {
	byDB := map[uint32]*SQLSample{}
	var newest time.Time
	for i := range samples {
		s := &samples[i]
		if s.Kind != bbsql.KindQueryStore || s.QueryStore == nil {
			continue
		}
		if s.T.After(newest) {
			newest = s.T
		}
		if had := byDB[s.QueryStore.DatabaseID]; had == nil || !s.T.Before(had.T) {
			byDB[s.QueryStore.DatabaseID] = s
		}
	}
	f := &SQLStoreFigures{}
	outcomes := map[string]int{}
	type query struct {
		db   uint32
		hash string
	}
	type span struct {
		lo, hi  float64
		plans   int64
		listed  int64
		atLeast bool
	}
	spans := map[query]*span{}
	var rows []SQLStoreRow
	for db, s := range byDB {
		q := s.QueryStore
		limit := sqlStoreReadMaxAge
		if q.Outcome != bbsql.QueryStoreRead {
			limit = sqlStoreOtherMaxAge
		}
		if newest.Sub(s.T) > limit {
			continue // no longer visited: a dropped database, or Query Store turned off there
		}
		if q.Outcome != bbsql.QueryStoreRead {
			outcomes[q.Outcome]++
			f.Unread++
			continue
		}
		f.Databases++
		for _, p := range q.Plans {
			r := SQLStoreRow{DB: db, Plan: p.PlanID, Query: p.QHash, LongestMs: float64(p.MaxUs) / 1000, AverageMs: float64(p.AvgUs) / 1000, Runs: p.Execs, Plans: p.PlanCount}
			rows = append(rows, r)
			if p.PlanCount < 2 {
				continue
			}
			f.ManyPlans = true
			k := query{db, p.QHash}
			if x := spans[k]; x == nil {
				spans[k] = &span{lo: r.LongestMs, hi: r.LongestMs, plans: p.PlanCount, listed: 1}
			} else {
				x.lo, x.hi, x.plans, x.listed = min(x.lo, r.LongestMs), max(x.hi, r.LongestMs), max(x.plans, p.PlanCount), x.listed+1
			}
		}
		if n := len(q.Plans); s.Truncated && n > 0 { // the list is the longest plans in order: one that is not on it is no slower than the last
			last := float64(q.Plans[n-1].MaxUs) / 1000
			for k, x := range spans {
				if k.db == db && x.listed < x.plans && last < x.lo {
					x.lo, x.atLeast = last, true
				}
			}
		}
	}
	if f.Databases == 0 {
		c.State = storeUnreadState(outcomes)
		return
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.LongestMs != b.LongestMs {
			return a.LongestMs > b.LongestMs
		}
		if a.DB != b.DB {
			return a.DB < b.DB
		}
		return a.Plan < b.Plan
	})
	ratio := func(x *span) float64 {
		if x == nil || x.lo <= 0 {
			return 0
		}
		return x.hi / x.lo
	}
	for i := range rows { // in table order, so the query that is named is the same every time
		r := &rows[i]
		x := spans[query{r.DB, r.Query}]
		if q := ratio(x); q >= SQLPlanSlowRatio && r.LongestMs == x.hi {
			r.Slower = true
			f.Changed++
			if q > f.Ratio {
				f.Ratio, f.Query, f.QueryPlans, f.RatioAtLeast = q, r.Query, x.plans, x.atLeast
			}
			x.hi = -1 // one plan per query is the slow one
		}
	}
	for _, x := range spans {
		if x.hi >= 0 && x.listed < x.plans {
			f.Uncompared++
		}
	}
	if len(rows) > 0 {
		f.LongestMs = &rows[0].LongestMs
	}
	f.Rows, _ = cutRows(rows, SQLMaxStorePlans)
	first := map[query]int{} // the plans of one query stand together, at the place of its longest
	for i, r := range f.Rows {
		if _, ok := first[query{r.DB, r.Query}]; !ok {
			first[query{r.DB, r.Query}] = i
		}
	}
	sort.SliceStable(f.Rows, func(i, j int) bool {
		a, b := f.Rows[i], f.Rows[j]
		return first[query{a.DB, a.Query}] < first[query{b.DB, b.Query}]
	})
	c.QueryStore, c.Tone = f, "good"
	if f.Changed > 0 {
		c.Tone = "warn"
	}
}

// storeUnreadState is the state of the card when no database could be read.
func storeUnreadState(outcomes map[string]int) string {
	switch {
	case outcomes[bbsql.QueryStoreTooMany]+outcomes[bbsql.QueryStoreNoPermission]+outcomes[bbsql.QueryStoreCannotOpen] > 0:
		return SQLCardNoPermission
	case outcomes[bbsql.QueryStoreError]+outcomes[bbsql.QueryStoreTimeout]+outcomes[bbsql.QueryStoreFailed] > 0:
		return SQLCardFailing
	case outcomes[bbsql.QueryStoreOff] > 0:
		return SQLCardNoDatabases
	case outcomes[bbsql.QueryStoreNotSupported] > 0:
		return SQLCardNotSupported
	}
	return SQLCardNoReading
}

// The lines an administrator adds for the optional checks. unravis-blackbox prints the same lines, commented out, in its grant script.
const (
	sqlGrantMsdbUser = `IF NOT EXISTS (SELECT 1 FROM sys.database_principals WHERE name = N'NT SERVICE\UnravisBlackboxSql')
    CREATE USER [NT SERVICE\UnravisBlackboxSql] FOR LOGIN [NT SERVICE\UnravisBlackboxSql];`
	SQLJobsGrant = `USE msdb;
` + sqlGrantMsdbUser + `
GRANT SELECT ON dbo.sysjobhistory (instance_id, job_id, step_id, run_status, run_date, run_time, run_duration) TO [NT SERVICE\UnravisBlackboxSql];
GRANT SELECT ON dbo.sysjobactivity TO [NT SERVICE\UnravisBlackboxSql];`
	SQLQueryStoreGrant = `USE [your database];
` + sqlGrantMsdbUser
	sqlUpkeepGrant = `USE msdb;
` + sqlGrantMsdbUser + `
GRANT SELECT ON dbo.backupset TO [NT SERVICE\UnravisBlackboxSql];
GRANT SELECT ON dbo.suspect_pages TO [NT SERVICE\UnravisBlackboxSql];`
	sqlFixTail = `
-- If the recorder signs in with a saved SQL login, write that login instead of NT SERVICE\UnravisBlackboxSql.
-- Then restart the Blackbox SQL service (UnravisBlackboxSql): it asks again only when it starts.`
)

func sqlCardFix(id string) string {
	const head = "-- Run in SSMS as an admin. The Blackbox never runs this for you.\n"
	switch id {
	case SQLCardJobs:
		return head + SQLJobsGrant + sqlFixTail
	case SQLCardQueryStore:
		return head + "-- In each database that has Query Store on and should be read. Add no role there: a login with more rights is not used.\n" + SQLQueryStoreGrant + sqlFixTail
	case SQLCardBackups, SQLCardChecks:
		return SQLGrantScript + "\n-- Backup history and damaged pages are readable by every login unless that was taken away in msdb. To give it back:\n" + sqlUpkeepGrant + sqlFixTail
	}
	return SQLGrantScript + sqlFixTail
}

// CommentOut puts the dashes before each line of a script, for a script that offers it as an option.
func CommentOut(script string) string { return "-- " + strings.ReplaceAll(script, "\n", "\n-- ") }

// SQLCardFixScripts is every script a card can show, by card id, for the run-twice lint.
func SQLCardFixScripts() map[string]string {
	out := map[string]string{}
	for _, id := range []string{SQLCardCPU, SQLCardBackups, SQLCardChecks, SQLCardJobs, SQLCardQueryStore} {
		out[id] = sqlCardFix(id)
	}
	return out
}
