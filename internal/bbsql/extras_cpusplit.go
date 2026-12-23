// extras_cpusplit.go: bb:cpusplit, how the server's processor time was split between SQL Server, everything else and idle
// (BL-793).
//
// Source: the scheduler monitor ring buffer of sys.dm_os_ring_buffers, the engine's own once-a-minute reading. The record is a
// short XML text; it is NOT cast or queried as XML on the server (the BL-790 lesson): the newest record is selected as it is
// and two numbers are read out of it here. Nothing else of the text is kept. Permission: VIEW SERVER STATE (VIEW SERVER
// PERFORMANCE STATE on SQL Server 2022 and later), inside the C8 ceiling.
package bbsql

import (
	"errors"
	"regexp"
	"strconv"
	"time"
)

const (
	cpuSplitKind   = "cpusplit"
	cpuSplitSource = "sys.dm_os_ring_buffers AS r CROSS JOIN sys.dm_os_sys_info AS i"

	// cpuSplitMaxAgeS: the monitor writes once a minute; an older record means it stalled, and is not a reading of now.
	cpuSplitMaxAgeS = 180
	CapCPUSplit     = 1
)

const stmtCPUSplit = setPrefix + `SELECT TOP 2 r.record AS record, (i.ms_ticks - r.timestamp) / 1000 AS record_age_s,
  CASE WHEN CAST(SERVERPROPERTY(N'InstanceDefaultDataPath') AS nvarchar(260)) LIKE N'/%' THEN 1 ELSE 0 END AS on_linux
FROM sys.dm_os_ring_buffers AS r CROSS JOIN sys.dm_os_sys_info AS i
WHERE r.ring_buffer_type = N'RING_BUFFER_SCHEDULER_MONITOR'
ORDER BY r.timestamp DESC /* unravis:bb:cpusplit */`

// CPUSplit is the bb:cpusplit payload. SQLPct is SQL Server's share of all processors. IdlePct and OtherPct are absent for SQL
// Server on Linux, which always reports an idle figure of 0: calling the rest "other programs" would invent a culprit. On
// Windows 0 idle is a real reading (the machine is full).
type CPUSplit struct {
	SQLPct   uint8  `json:"cpuSqlPct"`
	IdlePct  *uint8 `json:"cpuIdlePct,omitempty"`
	OtherPct *uint8 `json:"cpuOtherPct,omitempty"`
}

var (
	cpuSplitSQLRe  = regexp.MustCompile(`<ProcessUtilization>(\d{1,3})</ProcessUtilization>`)
	cpuSplitIdleRe = regexp.MustCompile(`<SystemIdle>(\d{1,3})</SystemIdle>`)
	errCPUSplit    = errors.New("bbsql: invalid scheduler monitor record")
)

type cpuSplitSampler struct{}

func (cpuSplitSampler) ID() string              { return "bb:cpusplit" }
func (cpuSplitSampler) Kind() string            { return cpuSplitKind }
func (cpuSplitSampler) Interval() time.Duration { return DemotedInterval }

// Decode reads the newest record only. No record yet (a server that started under a minute ago) is not a sample.
func (cpuSplitSampler) Decode(rows []Row) (any, bool, error) {
	if len(rows) == 0 {
		return nil, false, nil
	}
	rec, ok := rows[0]["record"].(string)
	if !ok {
		return nil, false, errCPUSplit
	}
	age, ageOK := rows[0]["record_age_s"].(int64)
	linux, linuxOK := rows[0]["on_linux"].(int64)
	if !ageOK || !linuxOK {
		return nil, false, errCPUSplit
	}
	if age > cpuSplitMaxAgeS {
		return nil, false, nil
	}
	pct := func(re *regexp.Regexp) (uint8, bool) {
		m := re.FindStringSubmatch(rec)
		if m == nil {
			return 0, false
		}
		n, err := strconv.ParseUint(m[1], 10, 8)
		if err != nil || n > 100 {
			return 0, false
		}
		return uint8(n), true
	}
	sql, sqlOK := pct(cpuSplitSQLRe)
	idle, idleOK := pct(cpuSplitIdleRe)
	if !sqlOK || !idleOK {
		return nil, false, errCPUSplit
	}
	out := CPUSplit{SQLPct: sql}
	if linux == 0 || idle > 0 {
		// The two readings are taken together but rounded apart, so they can add up to a little over 100.
		var other uint8
		if rest := 100 - sql; idle < rest {
			other = rest - idle
		}
		out.IdlePct, out.OtherPct = &idle, &other
	}
	return out, false, nil
}

// ValidCPUSplit: the three shares are percentages and idle and other come together.
func ValidCPUSplit(c CPUSplit) bool {
	if c.SQLPct > 100 || (c.IdlePct == nil) != (c.OtherPct == nil) {
		return false
	}
	return c.IdlePct == nil || (*c.IdlePct <= 100 && *c.OtherPct <= 100)
}

func init() {
	// completeness: api-only recorded for a SQL service; read back through blackbox series --group sqlDmv.cpu (CLI, MCP, Code mode)
	registerExtraStatement("bb:cpusplit", stmtCPUSplit, CapCPUSplit, cpuSplitSource)
	RegisterExtraFactory(TierEverything, func() Sampler { return &cpuSplitSampler{} })
}
