// extras_jobs.go: bb:jobfails and bb:jobsrunning, SQL Server Agent jobs (BL-795): runs that failed or were cancelled in the last
// day, and jobs running now.
//
// Numbers and one opaque label only: a job is the first eight characters of its job_id, never its name, step text, message or
// owner. To find the job: SELECT name FROM msdb.dbo.sysjobs WHERE CONVERT(char(36), job_id) LIKE N'<label>%'.
//
// Rights: these msdb tables are not public. The owner adds them with the SQL Agent jobs grant script (run in SSMS; the recorder
// never grants anything). Without it these two kinds stop with "permission" and every other kind goes on; after the grant the
// recorder asks again when its service restarts.
package bbsql

import (
	"errors"
	"reflect"
	"regexp"
	"strings"
	"time"
)

const (
	jobFailsKind    = "jobfails"
	jobsRunningKind = "jobsrunning"

	jobFailsSource    = "msdb.dbo.sysjobhistory"
	jobsRunningSource = "msdb.dbo.sysjobactivity AS a LEFT JOIN msdb.dbo.sysjobactivity AS n ON n.job_id = a.job_id AND n.session_id > a.session_id CROSS JOIN sys.dm_os_sys_info AS i"

	// jobHistoryRows bounds how far back bb:jobfails reads: the history is scanned by its newest rows only.
	jobHistoryRows = 20000

	CapJobFails    = 32
	CapJobsRunning = 32
)

// step_id 0 is the job outcome row; run_status 0 failed, 3 cancelled. run_date is YYYYMMDD and run_time and run_duration are
// HHMMSS written as integers, all in the server's local time, so the age is computed by the server.
const stmtJobFails = setPrefix + `SELECT TOP 33 LOWER(LEFT(CONVERT(char(36), job_id), 8)) AS job_label, run_status AS job_status,
  DATEDIFF(second, DATEADD(second, run_time / 10000 * 3600 + run_time / 100 % 100 * 60 + run_time % 100, CAST(CAST(run_date AS char(8)) AS datetime)), GETDATE()) AS job_start_ago_s,
  run_duration / 10000 * 3600 + run_duration / 100 % 100 * 60 + run_duration % 100 AS job_dur_s
FROM msdb.dbo.sysjobhistory
WHERE instance_id > IDENT_CURRENT(N'msdb.dbo.sysjobhistory') - 20000 AND step_id = 0 AND (run_status = 0 OR run_status = 3)
  AND DATEADD(second, run_time / 10000 * 3600 + run_time / 100 % 100 * 60 + run_time % 100 + run_duration / 10000 * 3600 + run_duration / 100 % 100 * 60 + run_duration % 100, CAST(CAST(run_date AS char(8)) AS datetime)) > DATEADD(day, -1, GETDATE())
ORDER BY instance_id DESC /* unravis:bb:jobfails */`

// A row of sysjobactivity with a start and no stop, started since this SQL Server started and not superseded by a row of a later
// Agent session, is a job running now (a restarted Agent leaves its old rows with no stop for ever).
const stmtJobsRunning = setPrefix + `SELECT TOP 33 LOWER(LEFT(CONVERT(char(36), a.job_id), 8)) AS job_label,
  DATEDIFF(second, a.start_execution_date, GETDATE()) AS job_run_s
FROM msdb.dbo.sysjobactivity AS a LEFT JOIN msdb.dbo.sysjobactivity AS n ON n.job_id = a.job_id AND n.session_id > a.session_id CROSS JOIN sys.dm_os_sys_info AS i
WHERE n.session_id IS NULL AND a.start_execution_date >= i.sqlserver_start_time AND a.stop_execution_date IS NULL
ORDER BY a.start_execution_date /* unravis:bb:jobsrunning */`

// JobFailure is one failed or cancelled run.
type JobFailure struct {
	Job      string `json:"jobLabel"`
	Status   uint8  `json:"jobStatus"` // 0 failed, 3 cancelled
	StartAgo int64  `json:"jobStartAgoS"`
	Duration int64  `json:"jobDurS"`
}

// JobRunning is one job running at the time of the sample.
type JobRunning struct {
	Job     string `json:"jobLabel"`
	Seconds int64  `json:"jobRunS"`
}

var jobLabelRe = regexp.MustCompile(`^[0-9a-f]{8}$`)

var errJobRow = errors.New("bbsql: invalid agent job row")

// ValidJobFailure and ValidJobRunning are what a written row must satisfy to be read back.
func ValidJobFailure(j JobFailure) bool {
	return jobLabelRe.MatchString(j.Job) && (j.Status == 0 || j.Status == 3) && j.Duration >= 0
}
func ValidJobRunning(j JobRunning) bool { return jobLabelRe.MatchString(j.Job) }

type jobFailsSampler struct{}

func (jobFailsSampler) ID() string              { return "bb:jobfails" }
func (jobFailsSampler) Kind() string            { return jobFailsKind }
func (jobFailsSampler) Interval() time.Duration { return ExtraEvery5m }

// Decode keeps an empty list: no failed run in the last day is a reading.
func (jobFailsSampler) Decode(rows []Row) (any, bool, error) {
	out := []JobFailure{}
	truncated, err := decodeRows(rows, &out, CapJobFails)
	if err != nil {
		return nil, false, err
	}
	for i := range out {
		out[i].Job = strings.ToLower(out[i].Job)
		if !ValidJobFailure(out[i]) {
			return nil, false, errJobRow
		}
	}
	return out, truncated, nil
}

type jobsRunningSampler struct{}

func (jobsRunningSampler) ID() string              { return "bb:jobsrunning" }
func (jobsRunningSampler) Kind() string            { return jobsRunningKind }
func (jobsRunningSampler) Interval() time.Duration { return ExtraEvery30s }
func (jobsRunningSampler) Decode(rows []Row) (any, bool, error) {
	out := []JobRunning{}
	truncated, err := decodeRows(rows, &out, CapJobsRunning)
	if err != nil {
		return nil, false, err
	}
	for i := range out {
		out[i].Job = strings.ToLower(out[i].Job)
		if !ValidJobRunning(out[i]) {
			return nil, false, errJobRow
		}
	}
	return out, truncated, nil
}

func init() {
	// completeness: api-only recorded for a SQL service; read back through blackbox series --group sqlDmv.jobs (CLI, MCP, Code mode)
	registerExtraStatement("bb:jobfails", stmtJobFails, CapJobFails, jobFailsSource)
	// completeness: api-only same door, blackbox series --group sqlDmv.jobs (CLI, MCP, Code mode)
	registerExtraStatement("bb:jobsrunning", stmtJobsRunning, CapJobsRunning, jobsRunningSource)
	registerExtraColumns(map[string]string{
		"job_label": "jobLabel", "job_status": "jobStatus", "job_start_ago_s": "jobStartAgoS", "job_dur_s": "jobDurS", "job_run_s": "jobRunS",
	})
	registerExtraRowSpec(reflect.TypeOf(JobFailure{}), specAll("jobLabel", "jobStatus", "jobStartAgoS", "jobDurS"))
	registerExtraRowSpec(reflect.TypeOf(JobRunning{}), specAll("jobLabel", "jobRunS"))
	// completeness: api-only read back through blackbox series --group sqlDmv.jobs (CLI, MCP, Code mode)
	RegisterExtraFactory(TierEverything, func() Sampler { return &jobFailsSampler{} })
	// completeness: api-only read back through blackbox series --group sqlDmv.jobs (CLI, MCP, Code mode)
	RegisterExtraFactory(TierEverything, func() Sampler { return &jobsRunningSampler{} })
}
