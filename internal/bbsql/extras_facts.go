// extras_facts.go: the slow-moving facts of an instance, read once a day.
//
//	bb:facts     version, edition kind, cores, memory, uptime (one row)
//	bb:factsdb   database options, one row per database (numeric id, no names)
//	bb:factscfg  sp_configure values, one row per setting (numeric id, no names)
//
// Sources, checked on Microsoft Learn:
//   - sys.dm_os_sys_info (cpu_count, hyperthread_ratio, scheduler_count,
//     max_workers_count, physical_memory_kb, committed_target_kb,
//     virtual_machine_type int, sqlserver_start_time datetime) with
//     SERVERPROPERTY for ProductVersion, EngineEdition, IsClustered and
//     IsHadrEnabled
//   - sys.databases (database_id, compatibility_level, recovery_model, state,
//     user_access, page_verify_option, snapshot_isolation_state and the bit
//     options; is_query_store_on needs SQL Server 2016 or later)
//   - sys.configurations (configuration_id int, value and value_in_use
//     sql_variant that always hold an integer)
//   - sys.dm_server_services (instant file initialization) and
//     sys.dm_server_memory_dumps (count and age only, never a file name)
//   - tempdb.sys.database_files (counts and flags of its data files only)
//
// Permission: VIEW SERVER STATE for dm_os_sys_info (VIEW SERVER PERFORMANCE
// STATE on SQL Server 2022 and later), VIEW ANY DATABASE for the database list.
// Both are inside the C8 ceiling.
//
// An option SQL Server reports as NULL is written as 255 (unreadable), never as
// a real value. The bit options are CASE-wrapped, so a NULL reads as 0.
//
// No server name, machine name, instance name, database name, collation text or
// edition text is read. The edition is the numeric EngineEdition (2 Standard, 3
// Enterprise including Developer and Evaluation, 4 Express). Settings and
// database options carry their ids only: the reader maps an id to its name from
// the public configuration list, so no name travels in a sample.
package bbsql

import (
	"errors"
	"reflect"
	"regexp"
	"time"
)

const (
	CapFacts    = CapSingleRow
	CapFactsDB  = 512 // bb:factsdb fetches TOP 513, keeps 512
	CapFactsCfg = 256 // bb:factscfg fetches TOP 257, keeps 256
)

// The instance figures that are readable on every supported version, by a login with the rights of the grant script.
const factsColumns = `CAST(SERVERPROPERTY(N'ProductVersion') AS nvarchar(32)) AS f_version,
  CAST(SERVERPROPERTY(N'EngineEdition') AS int) AS f_engine_edition,
  ISNULL(CAST(SERVERPROPERTY(N'IsClustered') AS int), 0) AS f_clustered,
  ISNULL(CAST(SERVERPROPERTY(N'IsHadrEnabled') AS int), 0) AS f_hadr,
  cpu_count AS f_cpus,
  hyperthread_ratio AS f_ht_ratio,
  scheduler_count AS f_schedulers,
  max_workers_count AS f_max_workers,
  physical_memory_kb AS f_phys_kb,
  committed_target_kb AS f_target_kb,
  virtual_machine_type AS f_vm_type,
  CASE WHEN sqlserver_start_time <= GETDATE() THEN DATEDIFF(second, sqlserver_start_time, GETDATE()) ELSE 0 END AS f_uptime_sec`

// SQL Server 2016 SP2 and later.
const factsColumnsSP2 = `,
  sql_memory_model AS f_mem_model, socket_count AS f_sockets, numa_node_count AS f_numa`

// BL-1571: the reading is taken in steps (factsStepIDs). bb:facts asks for everything. Where the login may not read the two
// server views (Microsoft documents VIEW SERVER SECURITY STATE for them on SQL Server 2022 and later, which the grant script
// does not give) or the version lacks a column, the next step leaves those figures out and they are absent, never 0.
//
// The window counts and DISTINCT keep one row whatever the number of dumps.
const (
	factsSource = "sys.dm_os_sys_info LEFT JOIN sys.dm_server_services AS v ON v.servicename LIKE N'SQL Server (%' LEFT JOIN sys.dm_server_memory_dumps AS d ON 1 = 1"
	stmtFacts   = setPrefix + `SELECT DISTINCT TOP 2 ` + factsColumns + factsColumnsSP2 + `,
  CASE v.instant_file_initialization_enabled WHEN N'Y' THEN 1 WHEN N'N' THEN 0 END AS f_ifi,
  COUNT(d.creation_time) OVER () AS f_dumps,
  DATEDIFF(minute, MAX(d.creation_time) OVER (), SYSDATETIMEOFFSET()) AS f_dump_age_min
FROM ` + factsSource + ` /* unravis:bb:facts */`
	stmtFactsOS = setPrefix + `SELECT ` + factsColumns + factsColumnsSP2 + `
FROM sys.dm_os_sys_info /* unravis:bb:factsos */`
	stmtFactsOld = setPrefix + `SELECT ` + factsColumns + `
FROM sys.dm_os_sys_info /* unravis:bb:factsold */`
)

const factsDBColumns = `d.database_id, ISNULL(d.compatibility_level, 255) AS fdb_compat,
  ISNULL(d.recovery_model, 255) AS fdb_recovery, ISNULL(d.state, 255) AS fdb_state, ISNULL(d.user_access, 255) AS fdb_access,
  ISNULL(d.page_verify_option, 255) AS fdb_page_verify, ISNULL(d.snapshot_isolation_state, 255) AS fdb_snapshot,
  CASE WHEN d.is_read_only = 1 THEN 1 ELSE 0 END AS fdb_read_only,
  CASE WHEN d.is_auto_close_on = 1 THEN 1 ELSE 0 END AS fdb_auto_close,
  CASE WHEN d.is_auto_shrink_on = 1 THEN 1 ELSE 0 END AS fdb_auto_shrink,
  CASE WHEN d.is_auto_create_stats_on = 1 THEN 1 ELSE 0 END AS fdb_auto_create_stats,
  CASE WHEN d.is_auto_update_stats_on = 1 THEN 1 ELSE 0 END AS fdb_auto_update_stats,
  CASE WHEN d.is_read_committed_snapshot_on = 1 THEN 1 ELSE 0 END AS fdb_rcsi,
  CASE WHEN d.is_query_store_on = 1 THEN 1 ELSE 0 END AS fdb_query_store,
  CASE WHEN d.is_encrypted = 1 THEN 1 ELSE 0 END AS fdb_encrypted,
  CASE WHEN d.is_auto_update_stats_async_on = 1 THEN 1 WHEN d.is_auto_update_stats_async_on = 0 THEN 0 END AS fdb_async_stats,
  CASE WHEN d.is_parameterization_forced = 1 THEN 1 WHEN d.is_parameterization_forced = 0 THEN 0 END AS fdb_forced_param,
  CASE WHEN d.source_database_id IS NULL THEN 0 ELSE 1 END AS fdb_is_snapshot,
  d.delayed_durability AS fdb_delayed_dur,
  NULLIF(COUNT(f.file_id) OVER (PARTITION BY d.database_id), 0) AS fdb_td_files,
  CASE WHEN MIN(f.size) OVER (PARTITION BY d.database_id) < MAX(f.size) OVER (PARTITION BY d.database_id) THEN 1
    WHEN MIN(f.size) OVER (PARTITION BY d.database_id) = MAX(f.size) OVER (PARTITION BY d.database_id) THEN 0 END AS fdb_td_uneven,
  SUM(CASE WHEN f.is_percent_growth = 1 THEN 1 WHEN f.is_percent_growth = 0 THEN 0 END) OVER (PARTITION BY d.database_id) AS fdb_td_pct_grow,
  SUM(CASE WHEN f.growth = 0 THEN 1 WHEN f.growth > 0 THEN 0 END) OVER (PARTITION BY d.database_id) AS fdb_td_no_grow`

// The file layout is tempdb's alone: every login may read tempdb's own file list, while sys.master_files shows its rows only to a
// login with VIEW ANY DEFINITION or more, which is above the ceiling. DISTINCT folds tempdb's files into its one row.
const (
	factsDBSource = "sys.databases AS d LEFT JOIN tempdb.sys.database_files AS f ON d.database_id = 2 AND f.type = 0"
	stmtFactsDB   = setPrefix + `SELECT DISTINCT TOP 513 ` + factsDBColumns + `,
  CASE WHEN d.is_accelerated_database_recovery_on = 1 THEN 1 WHEN d.is_accelerated_database_recovery_on = 0 THEN 0 END AS fdb_adr
FROM ` + factsDBSource + `
ORDER BY d.database_id /* unravis:bb:factsdb */`
	// SQL Server 2017 and earlier have no accelerated database recovery.
	stmtFactsDBOld = setPrefix + `SELECT DISTINCT TOP 513 ` + factsDBColumns + `
FROM ` + factsDBSource + `
ORDER BY d.database_id /* unravis:bb:factsdbold */`
)

const stmtFactsCfg = setPrefix + `SELECT TOP 257 configuration_id AS cfg_id, CAST(value_in_use AS bigint) AS cfg_value, CAST(value AS bigint) AS cfg_set
FROM sys.configurations
ORDER BY configuration_id /* unravis:bb:factscfg */`

// maxDumpAgeMin (50 years) is older than any real memory dump.
const maxDumpAgeMin = 50 * 365 * 24 * 60

// The statements of the two kinds that step down, fullest first.
var (
	factsStepIDs   = []string{"bb:facts", "bb:factsos", "bb:factsold"}
	factsDBStepIDs = []string{"bb:factsdb", "bb:factsdbold"}
)

// versionRe is the shape of ProductVersion: 2 to 4 dot-separated numbers.
var (
	versionRe     = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,6}){1,3}$`)
	errFactsShape = errors.New("bbsql: invalid facts value")
)

// Facts is the bb:facts payload.
type Facts struct {
	Version       string `json:"fVersion"`
	EngineEdition uint8  `json:"fEngineEdition"`
	Clustered     uint8  `json:"fClustered"`
	Hadr          uint8  `json:"fHadr"`
	CPUs          uint32 `json:"fCpus"`
	HTRatio       uint32 `json:"fHtRatio"`
	Schedulers    uint32 `json:"fSchedulers"`
	MaxWorkers    uint32 `json:"fMaxWorkers"`
	PhysKb        uint64 `json:"fPhysKb"`
	TargetKb      uint64 `json:"fTargetKb"`
	VMType        uint8  `json:"fVmType"`
	UptimeSec     uint64 `json:"fUptimeSec"`
	// BL-1571. Each is nil when the server did not give it, and in recordings from before it existed.
	MemModel   *uint8  `json:"fMemModel,omitempty"`   // 1 conventional, 2 lock pages in memory, 3 large pages
	Sockets    *uint32 `json:"fSockets,omitempty"`    // processor sockets
	NumaNodes  *uint32 `json:"fNumaNodes,omitempty"`  // hardware and soft NUMA nodes
	IFI        *uint8  `json:"fIfi,omitempty"`        // 1 when instant file initialization is on; nil on Linux, which lists no engine service
	Dumps      *uint32 `json:"fDumps,omitempty"`      // memory dump files SQL Server knows of
	DumpAgeMin *int64  `json:"fDumpAgeMin,omitempty"` // age of the newest one; nil with none
}

type factsSampler struct{ step int }

func (s *factsSampler) ID() string           { return factsStepIDs[s.step] }
func (s *factsSampler) stepDown() bool       { return stepDownIn(&s.step, factsStepIDs) }
func (factsSampler) Kind() string            { return "facts" }
func (factsSampler) Interval() time.Duration { return ExtraEveryDay }

func (factsSampler) Decode(rows []Row) (any, bool, error) {
	var out []Facts
	truncated, err := decodeRows(rows, &out, CapFacts)
	if err != nil {
		return nil, false, err
	}
	if len(out) == 0 {
		return nil, truncated, nil
	}
	f := out[0]
	if a := f.DumpAgeMin; a != nil && *a > maxDumpAgeMin { // SQL Server on Linux dates every dump 1601: no date at all
		f.DumpAgeMin = nil
	} else if a != nil && *a < 0 { // the clock was set back since the dump
		*a = 0
	}
	if !ValidFacts(f) {
		return nil, false, errFactsShape
	}
	return f, truncated, nil
}

// FactsDB is one database's options, by numeric id.
type FactsDB struct {
	DatabaseID uint32 `json:"databaseId"`
	Compat     uint16 `json:"fdbCompat"`
	Recovery   uint8  `json:"fdbRecovery"`
	State      uint8  `json:"fdbState"`
	Access     uint8  `json:"fdbAccess"`
	PageVerify uint8  `json:"fdbPageVerify"`
	Snapshot   uint8  `json:"fdbSnapshot"`
	ReadOnly   uint8  `json:"fdbReadOnly"`
	AutoClose  uint8  `json:"fdbAutoClose"`
	AutoShrink uint8  `json:"fdbAutoShrink"`
	AutoCreate uint8  `json:"fdbAutoCreateStats"`
	AutoUpdate uint8  `json:"fdbAutoUpdateStats"`
	RCSI       uint8  `json:"fdbRcsi"`
	QueryStore uint8  `json:"fdbQueryStore"`
	Encrypted  uint8  `json:"fdbEncrypted"`
	// BL-1571. Each is nil when the server did not give it, and in recordings from before it existed.
	AsyncStats  *uint8 `json:"fdbAsyncStats,omitempty"`  // statistics are updated in the background
	ForcedParam *uint8 `json:"fdbForcedParam,omitempty"` // forced parameterization
	IsSnapshot  *uint8 `json:"fdbIsSnapshot,omitempty"`  // the database is a snapshot of another one
	DelayedDur  *uint8 `json:"fdbDelayedDur,omitempty"`  // 0 disabled, 1 allowed, 2 forced
	ADR         *uint8 `json:"fdbAdr,omitempty"`         // accelerated database recovery, SQL Server 2019 and later
	// The data files of tempdb, on its own row only.
	TdFiles   *uint32 `json:"fdbTdFiles,omitempty"`
	TdUneven  *uint8  `json:"fdbTdUneven,omitempty"`  // 1 when they are not all the same size
	TdPctGrow *uint32 `json:"fdbTdPctGrow,omitempty"` // files that grow by a percentage
	TdNoGrow  *uint32 `json:"fdbTdNoGrow,omitempty"`  // files that may not grow
}

type factsDBSampler struct{ step int }

func (s *factsDBSampler) ID() string           { return factsDBStepIDs[s.step] }
func (s *factsDBSampler) stepDown() bool       { return stepDownIn(&s.step, factsDBStepIDs) }
func (factsDBSampler) Kind() string            { return "factsdb" }
func (factsDBSampler) Interval() time.Duration { return ExtraEveryDay }

func (factsDBSampler) Decode(rows []Row) (any, bool, error) {
	var out []FactsDB
	truncated, err := decodeRows(rows, &out, CapFactsDB)
	if err != nil {
		return nil, false, err
	}
	for _, d := range out {
		if !ValidFactsDB(d) {
			return nil, false, errFactsShape
		}
	}
	if len(out) == 0 {
		return nil, false, nil
	}
	return out, truncated, nil
}

// FactsCfg is one sp_configure value, by numeric configuration id.
type FactsCfg struct {
	ID    uint32 `json:"cfgId"`
	Value int64  `json:"cfgValue"`
	// Set is the configured value; it differs from Value while a change waits for RECONFIGURE or a restart (BL-1571). Nil in
	// recordings from before it existed.
	Set *int64 `json:"cfgSet,omitempty"`
}

// configMinMemoryID is "min server memory (MB)". Its default is configured as 0 and runs as 16, which is not a pending change.
const (
	configMinMemoryID      = 1543
	configMinMemoryDefault = 16
)

// Pending says whether a change of the setting is waiting to take effect. known is false for a recording that holds no configured value.
func (c FactsCfg) Pending() (pending, known bool) {
	if c.Set == nil {
		return false, false
	}
	if c.ID == configMinMemoryID && *c.Set == 0 && c.Value == configMinMemoryDefault {
		return false, true
	}
	return *c.Set != c.Value, true
}

type factsCfgSampler struct{}

func (factsCfgSampler) ID() string              { return "bb:factscfg" }
func (factsCfgSampler) Kind() string            { return "factscfg" }
func (factsCfgSampler) Interval() time.Duration { return ExtraEveryDay }

func (factsCfgSampler) Decode(rows []Row) (any, bool, error) {
	var out []FactsCfg
	truncated, err := decodeRows(rows, &out, CapFactsCfg)
	if err != nil {
		return nil, false, err
	}
	if len(out) == 0 {
		return nil, false, nil
	}
	return out, truncated, nil
}

func init() {
	registerExtraStatement("bb:facts", stmtFacts, CapFacts, factsSource)
	registerExtraStatement("bb:factsos", stmtFactsOS, CapFacts, "sys.dm_os_sys_info")
	registerExtraStatement("bb:factsold", stmtFactsOld, CapFacts, "sys.dm_os_sys_info")
	registerExtraColumns(map[string]string{
		"f_version": "fVersion", "f_engine_edition": "fEngineEdition", "f_clustered": "fClustered", "f_hadr": "fHadr",
		"f_cpus": "fCpus", "f_ht_ratio": "fHtRatio", "f_schedulers": "fSchedulers", "f_max_workers": "fMaxWorkers",
		"f_phys_kb": "fPhysKb", "f_target_kb": "fTargetKb", "f_vm_type": "fVmType", "f_uptime_sec": "fUptimeSec",
		"f_mem_model": "fMemModel", "f_sockets": "fSockets", "f_numa": "fNumaNodes", "f_ifi": "fIfi", "f_dumps": "fDumps", "f_dump_age_min": "fDumpAgeMin",
	})
	registerExtraRowSpec(reflect.TypeOf(Facts{}), specWith([]string{"fMemModel", "fSockets", "fNumaNodes", "fIfi", "fDumps", "fDumpAgeMin"},
		"fVersion", "fEngineEdition", "fClustered", "fHadr", "fCpus", "fHtRatio", "fSchedulers",
		"fMaxWorkers", "fPhysKb", "fTargetKb", "fVmType", "fUptimeSec"))
	RegisterExtraFactory(TierEverything, func() Sampler { return &factsSampler{} })

	registerExtraStatement("bb:factsdb", stmtFactsDB, CapFactsDB, factsDBSource)
	registerExtraStatement("bb:factsdbold", stmtFactsDBOld, CapFactsDB, factsDBSource)
	registerExtraColumns(map[string]string{
		"fdb_compat": "fdbCompat", "fdb_recovery": "fdbRecovery", "fdb_state": "fdbState", "fdb_access": "fdbAccess",
		"fdb_page_verify": "fdbPageVerify", "fdb_snapshot": "fdbSnapshot", "fdb_read_only": "fdbReadOnly",
		"fdb_auto_close": "fdbAutoClose", "fdb_auto_shrink": "fdbAutoShrink", "fdb_auto_create_stats": "fdbAutoCreateStats",
		"fdb_auto_update_stats": "fdbAutoUpdateStats", "fdb_rcsi": "fdbRcsi", "fdb_query_store": "fdbQueryStore",
		"fdb_encrypted": "fdbEncrypted", "fdb_async_stats": "fdbAsyncStats", "fdb_forced_param": "fdbForcedParam",
		"fdb_is_snapshot": "fdbIsSnapshot", "fdb_delayed_dur": "fdbDelayedDur", "fdb_adr": "fdbAdr", "fdb_td_files": "fdbTdFiles",
		"fdb_td_uneven": "fdbTdUneven", "fdb_td_pct_grow": "fdbTdPctGrow", "fdb_td_no_grow": "fdbTdNoGrow",
	})
	registerExtraRowSpec(reflect.TypeOf(FactsDB{}), specWith([]string{"fdbAsyncStats", "fdbForcedParam",
		"fdbIsSnapshot", "fdbDelayedDur", "fdbAdr", "fdbTdFiles", "fdbTdUneven", "fdbTdPctGrow", "fdbTdNoGrow"},
		"databaseId", "fdbCompat", "fdbRecovery", "fdbState", "fdbAccess", "fdbPageVerify", "fdbSnapshot",
		"fdbReadOnly", "fdbAutoClose", "fdbAutoShrink", "fdbAutoCreateStats", "fdbAutoUpdateStats", "fdbRcsi",
		"fdbQueryStore", "fdbEncrypted"))
	RegisterExtraFactory(TierEverything, func() Sampler { return &factsDBSampler{} })

	registerExtraStatement("bb:factscfg", stmtFactsCfg, CapFactsCfg, "sys.configurations")
	registerExtraColumns(map[string]string{"cfg_id": "cfgId", "cfg_value": "cfgValue", "cfg_set": "cfgSet"})
	registerExtraRowSpec(reflect.TypeOf(FactsCfg{}), specWith([]string{"cfgSet"}, "cfgId", "cfgValue"))
	RegisterExtraFactory(TierEverything, func() Sampler { return &factsCfgSampler{} })
}
