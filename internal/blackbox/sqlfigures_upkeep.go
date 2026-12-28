package blackbox

import "strconv"

// The figures of the processor split (BL-793), database upkeep and SQL Server Agent jobs (BL-795). A database is its number and a
// job the first eight characters of its id. Per-database lines and counts cover user databases only (number 5 and up): the system
// databases are rarely backed up or checked on the same schedule and would crowd the lines that matter.

const (
	sqlFirstUserDB = 5
	// sqlJobNewSec is one bb:jobfails interval: a run that ended inside it is new since the reading before.
	sqlJobNewSec = 300
	// sqlNeverWeight ranks "never" above any real age.
	sqlNeverWeight = 1e12
)

type sqlAddItem func(dim, item, key string, v, weight float64)

func upkeepFigures(s *SQLSample, add func(string, float64), addItem sqlAddItem) {
	switch s.Kind {
	case "cpusplit":
		if c := s.CPU; c != nil {
			add("cpuSplit.sqlPct", float64(c.SQLPct))
			if c.IdlePct != nil && c.OtherPct != nil {
				add("cpuSplit.otherPct", float64(*c.OtherPct))
				add("cpuSplit.idlePct", float64(*c.IdlePct))
			}
		}
	case "backups":
		backupFigures(s, add, addItem)
	case "checkdb":
		checkDBFigures(s, add, addItem)
	case "suspect":
		suspectFigures(s, add)
	case "jobfails":
		jobFailFigures(s, add, addItem)
	case "jobsrunning":
		jobRunningFigures(s, add, addItem)
	case "traceflags":
		traceFlagFigures(s, add, addItem)
	default:
		incidentFigures(s, add, addItem)
		clusterFigures(s, add, addItem)
	}
}

func userDB(id uint32) (string, bool) {
	return "db" + strconv.FormatUint(uint64(id), 10), id >= sqlFirstUserDB
}

// backupFigures: an age is drawn only when a backup exists inside the look-back; "no full backup" and "full recovery with no log
// backup" are counted, so a missing backup is a number and never a silent gap.
func backupFigures(s *SQLSample, add func(string, float64), addItem sqlAddItem) {
	var dbs, noFull, noLog int
	var oldestFull, oldestLog *int64
	for _, b := range s.Backups {
		item, user := userDB(b.DatabaseID)
		if !user {
			continue
		}
		dbs++
		weight := float64(sqlNeverWeight)
		if b.FullMin == nil {
			noFull++
		} else {
			weight = float64(max(*b.FullMin, 0))
			addItem("backupdb", item, "backups."+item+".fullAgeMin", weight, weight)
			oldestFull = olderAge(oldestFull, *b.FullMin)
		}
		if b.DiffMin != nil {
			addItem("backupdb", item, "backups."+item+".diffAgeMin", float64(max(*b.DiffMin, 0)), weight)
		}
		if b.LogMin != nil {
			addItem("backupdb", item, "backups."+item+".logAgeMin", float64(max(*b.LogMin, 0)), weight)
			oldestLog = olderAge(oldestLog, *b.LogMin)
		} else if b.Model != 3 { // SIMPLE recovery has no log backups
			noLog++
		}
	}
	if dbs == 0 {
		return
	}
	// A reading cut at its row cap gives no totals: the databases left out could be the worst.
	if s.Truncated {
		return
	}
	add("backups.databases", float64(dbs))
	add("backups.noFullBackup", float64(noFull))
	add("backups.noLogBackup", float64(noLog))
	if oldestFull != nil {
		add("backups.oldestFullAgeMin", float64(*oldestFull))
	}
	if oldestLog != nil {
		add("backups.oldestLogAgeMin", float64(*oldestLog))
	}
}

func olderAge(cur *int64, v int64) *int64 {
	v = max(v, 0)
	if cur == nil || v > *cur {
		return &v
	}
	return cur
}

func checkDBFigures(s *SQLSample, add func(string, float64), addItem sqlAddItem) {
	var known, never int
	var oldest *int64
	for _, c := range s.CheckDB {
		item, user := userDB(c.DatabaseID)
		if !user {
			continue
		}
		switch {
		case c.Never == 1:
			known++
			never++
		case c.AgeHours != nil:
			known++
			v := float64(max(*c.AgeHours, 0))
			addItem("checkdbdb", item, "checkdb."+item+".ageHours", v, v)
			oldest = olderAge(oldest, *c.AgeHours)
		}
	}
	// A server that does not keep the date (SQL Server before 2016 SP2) gives no line, never a false "never".
	if known == 0 || s.Truncated {
		return
	}
	add("checkdb.neverChecked", float64(never))
	if oldest != nil {
		add("checkdb.oldestAgeHours", float64(*oldest))
	}
}

// suspectFigures: event types 1 to 3 are damaged pages; 4, 5 and 7 were restored, repaired or deallocated.
func suspectFigures(s *SQLSample, add func(string, float64)) {
	if s.Truncated {
		return
	}
	var pages, repaired float64
	var newest *int64
	for _, p := range s.Suspect {
		if p.Type > 3 {
			repaired += float64(p.Pages)
			continue
		}
		pages += float64(p.Pages)
		if newest == nil || p.AgeMin < *newest {
			v := max(p.AgeMin, 0)
			newest = &v
		}
	}
	add("suspect.damagedPages", pages)
	add("suspect.repairedPages", repaired)
	if newest != nil {
		add("suspect.newestDamageAgeMin", float64(*newest))
	}
}

func jobFailFigures(s *SQLSample, add func(string, float64), addItem sqlAddItem) {
	runs := map[string]float64{}
	var fresh float64
	for _, j := range s.JobFails {
		runs[j.Job]++
		if j.StartAgo-j.Duration <= sqlJobNewSec {
			fresh++
		}
	}
	add("jobs.newFailures", fresh)
	if !s.Truncated {
		add("jobs.failedLastDay", float64(len(s.JobFails)))
	}
	for job, n := range runs {
		addItem("job", "j"+job, "jobs.j"+job+".failedLastDay", n, n)
	}
}

func jobRunningFigures(s *SQLSample, add func(string, float64), addItem sqlAddItem) {
	longest := map[string]float64{}
	var top float64
	for _, j := range s.JobsRunning {
		v := float64(max(j.Seconds, 0))
		longest[j.Job] = max(longest[j.Job], v)
		top = max(top, v)
	}
	if !s.Truncated {
		add("jobs.running", float64(len(s.JobsRunning)))
	}
	add("jobs.longestRunningSec", top)
	for job, v := range longest {
		addItem("job", "j"+job, "jobs.j"+job+".runningSec", v, v)
	}
}

// traceFlagFigures: how many global flags are on (0 is a reading) and a line per flag, lowest number first when there are many.
func traceFlagFigures(s *SQLSample, add func(string, float64), addItem sqlAddItem) {
	if !s.Truncated {
		add("traceFlags.on", float64(len(s.TraceFlags)))
	}
	for _, f := range s.TraceFlags {
		item := "tf" + strconv.Itoa(f.Flag)
		addItem("traceflag", item, "traceFlags."+item+".on", 1, float64(-f.Flag))
	}
}

// sqlUpkeepKinds are the sample kinds upkeepFigures draws.
var sqlUpkeepKinds = []string{"cpusplit", "backups", "checkdb", "suspect", "jobfails", "jobsrunning", "traceflags"}

// sqlUpkeepFixedWords and sqlUpkeepItemWords are the plain words of these lines (added to sqlFixedWords and sqlItemWords).
var sqlUpkeepFixedWords = map[string]string{
	"cpuSplit.sqlPct":   "Processor time used by SQL Server, in percent of all processors, read once a minute.",
	"cpuSplit.otherPct": "Processor time used by everything else on the machine, in percent. High beside a low SQL Server figure means another program is taking the processors.",
	"cpuSplit.idlePct":  "Processor time nothing used, in percent. No line for this or for other programs means the server does not report it (SQL Server on Linux).",

	"backups.databases":        "User databases that were online when backup history was read (once an hour).",
	"backups.noFullBackup":     "User databases with no full backup in the last 35 days. Anything above 0 is worth a look. On an availability group a backup taken on another copy is not seen here.",
	"backups.noLogBackup":      "User databases in full or bulk-logged recovery with no log backup in the last 35 days. Their log can grow until it fills the disk.",
	"backups.oldestFullAgeMin": "Age of the oldest last full backup among user databases that have one, in minutes.",
	"backups.oldestLogAgeMin":  "Age of the oldest last log backup among user databases that have one, in minutes. This is how much work could be lost.",

	"checkdb.neverChecked":   "User databases that have never had a clean consistency check (DBCC CHECKDB).",
	"checkdb.oldestAgeHours": "Hours since the last clean consistency check, for the user database checked longest ago.",

	"suspect.damagedPages":       "Pages SQL Server has flagged as damaged and not yet repaired. Anything above 0 is urgent.",
	"suspect.repairedPages":      "Flagged pages that were later restored, repaired or freed.",
	"suspect.newestDamageAgeMin": "Minutes since the newest damaged page was flagged.",

	"traceFlags.on": "Global trace flags switched on, read once an hour. A trace flag changes how SQL Server behaves for every session.",

	"jobs.newFailures":       "SQL Server Agent job runs that failed or were cancelled in the five minutes before the reading.",
	"jobs.failedLastDay":     "Job runs that failed or were cancelled in the last 24 hours.",
	"jobs.running":           "SQL Server Agent jobs running at that moment.",
	"jobs.longestRunningSec": "How long the longest-running job had been running, in seconds (0 when none ran).",
}

var sqlUpkeepItemWords = map[string]string{
	"backups.fullAgeMin": "Minutes since the last full backup of this database. Only the databases backed up longest ago are drawn.",
	"backups.diffAgeMin": "Minutes since the last differential backup of this database.",
	"backups.logAgeMin":  "Minutes since the last log backup of this database.",
	"checkdb.ageHours":   "Hours since this database last passed a consistency check. Only those checked longest ago are drawn.",
	"jobs.failedLastDay": "Failed or cancelled runs of this job in the last 24 hours. To name the job: SELECT name FROM msdb.dbo.sysjobs WHERE CONVERT(char(36), job_id) LIKE N'<the eight characters>%'.",
	"traceFlags.on":      "This trace flag was switched on for every session. It was not read for one session only.",
	"jobs.runningSec":    "How long this job had been running at that moment, in seconds.",
}

func init() {
	for k, v := range sqlUpkeepFixedWords {
		sqlFixedWords[k] = v
	}
	for k, v := range sqlUpkeepItemWords {
		sqlItemWords[k] = v
	}
}
