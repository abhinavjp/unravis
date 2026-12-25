// extras_upkeep.go: bb:backups, bb:checkdb and bb:suspect, the upkeep state of each database (BL-795): when it was last backed
// up, when a consistency check (DBCC CHECKDB) last came back clean, and whether the engine has flagged damaged pages.
//
// Numbers only: a database is its database_id, never its name, a backup file path or a user.
//
// Rights: none beyond the C8 ceiling. msdb.dbo.backupset and msdb.dbo.suspect_pages are readable by every login through msdb's
// public role, and LastGoodCheckDbTime is a database property (SQL Server 2016 SP2 and later; NULL where the engine does not
// keep it). Where an administrator has revoked that access the one kind stops with "permission" and the rest go on.
//
// Ages are measured by the server on its own local clock, so they are an hour out for readings that span a clock change. A backup older than the look-back reads as
// "none in the look-back", never as a number.
package bbsql

import (
	"reflect"
	"time"
)

const (
	backupsKind = "backups"
	checkdbKind = "checkdb"
	suspectKind = "suspect"

	backupsSource = "sys.databases AS d LEFT JOIN msdb.dbo.backupset AS b ON b.database_name = d.name AND b.server_name = CAST(SERVERPROPERTY(N'ServerName') AS nvarchar(128)) AND b.backup_finish_date > DATEADD(day, - 35, GETDATE())"
	suspectSource = "msdb.dbo.suspect_pages"

	CapBackups = 64
	CapCheckDB = 64
	CapSuspect = 32

	// BackupLookbackDays is how far back bb:backups looks for a backup.
	BackupLookbackDays = 35
)

// database_id 2 is tempdb, which cannot be backed up or checked. state 0 is ONLINE.
const stmtBackups = setPrefix + `SELECT TOP 65 d.database_id AS database_id, CAST(d.recovery_model AS int) AS bak_model,
  DATEDIFF(minute, MAX(CASE WHEN b.type = N'D' THEN b.backup_finish_date END), GETDATE()) AS bak_full_min,
  DATEDIFF(minute, MAX(CASE WHEN b.type = N'I' THEN b.backup_finish_date END), GETDATE()) AS bak_diff_min,
  DATEDIFF(minute, MAX(CASE WHEN b.type = N'L' THEN b.backup_finish_date END), GETDATE()) AS bak_log_min
FROM sys.databases AS d LEFT JOIN msdb.dbo.backupset AS b ON b.database_name = d.name AND b.server_name = CAST(SERVERPROPERTY(N'ServerName') AS nvarchar(128)) AND b.backup_finish_date > DATEADD(day, -35, GETDATE())
WHERE d.database_id <> 2 AND d.state = 0
GROUP BY d.database_id, d.recovery_model
ORDER BY d.database_id /* unravis:bb:backups */`

// ck_never is 1 for the engine's "never checked" value (1900-01-01); ck_age_h is then NULL. Both NULL and 0 means unknown.
const stmtCheckDB = setPrefix + `SELECT TOP 65 database_id,
  CASE WHEN CAST(DATABASEPROPERTYEX(name, N'LastGoodCheckDbTime') AS datetime) < CAST(N'19010101' AS datetime) THEN 1 ELSE 0 END AS ck_never,
  CASE WHEN CAST(DATABASEPROPERTYEX(name, N'LastGoodCheckDbTime') AS datetime) >= CAST(N'19010101' AS datetime)
    THEN DATEDIFF(hour, CAST(DATABASEPROPERTYEX(name, N'LastGoodCheckDbTime') AS datetime), GETDATE()) END AS ck_age_h
FROM sys.databases
WHERE database_id <> 2 AND state = 0
ORDER BY database_id /* unravis:bb:checkdb */`

// event_type: 1 to 3 damaged, 4 restored, 5 repaired, 7 deallocated (msdb.dbo.suspect_pages).
const stmtSuspect = setPrefix + `SELECT TOP 33 database_id, event_type AS dmg_type, COUNT(*) AS dmg_pages,
  DATEDIFF(minute, MAX(last_update_date), GETDATE()) AS dmg_age_min
FROM msdb.dbo.suspect_pages
GROUP BY database_id, event_type
ORDER BY MAX(last_update_date) DESC /* unravis:bb:suspect */`

// Backup is one bb:backups row. An age is nil when there is no backup of that sort inside the look-back.
type Backup struct {
	DatabaseID uint32 `json:"databaseId"`
	Model      uint8  `json:"bakModel"` // 1 FULL, 2 BULK_LOGGED, 3 SIMPLE
	FullMin    *int64 `json:"bakFullMin,omitempty"`
	DiffMin    *int64 `json:"bakDiffMin,omitempty"`
	LogMin     *int64 `json:"bakLogMin,omitempty"`
}

// CheckDB is one bb:checkdb row. Never is 1 when no clean check was ever recorded; AgeHours is nil then, and also when the
// server does not keep the date (Never 0).
type CheckDB struct {
	DatabaseID uint32 `json:"databaseId"`
	Never      uint8  `json:"ckNever"`
	AgeHours   *int64 `json:"ckAgeH,omitempty"`
}

// SuspectPages is one bb:suspect row: pages of one database with one event type.
type SuspectPages struct {
	DatabaseID uint32 `json:"databaseId"`
	Type       uint8  `json:"spType"`
	Pages      uint32 `json:"spPages"`
	AgeMin     int64  `json:"spAgeMin"`
}

// ValidBackup, ValidCheckDB and ValidSuspect are what a written row must satisfy to be read back.
func ValidBackup(b Backup) bool { return b.DatabaseID >= 1 && b.Model >= 1 && b.Model <= 3 }
func ValidCheckDB(c CheckDB) bool {
	return c.DatabaseID >= 1 && c.Never <= 1 && (c.Never == 0 || c.AgeHours == nil)
}
func ValidSuspect(s SuspectPages) bool {
	return s.DatabaseID >= 1 && s.Type >= 1 && s.Type <= 7 && s.Pages >= 1
}

type backupsSampler struct{}

func (backupsSampler) ID() string              { return "bb:backups" }
func (backupsSampler) Kind() string            { return backupsKind }
func (backupsSampler) Interval() time.Duration { return ExtraEveryHr }
func (backupsSampler) Decode(rows []Row) (any, bool, error) {
	var out []Backup
	truncated, err := decodeRows(rows, &out, CapBackups)
	return out, truncated, err
}

type checkdbSampler struct{}

func (checkdbSampler) ID() string              { return "bb:checkdb" }
func (checkdbSampler) Kind() string            { return checkdbKind }
func (checkdbSampler) Interval() time.Duration { return ExtraEveryHr }
func (checkdbSampler) Decode(rows []Row) (any, bool, error) {
	var out []CheckDB
	truncated, err := decodeRows(rows, &out, CapCheckDB)
	return out, truncated, err
}

type suspectSampler struct{}

func (suspectSampler) ID() string              { return "bb:suspect" }
func (suspectSampler) Kind() string            { return suspectKind }
func (suspectSampler) Interval() time.Duration { return ExtraEvery5m }

// Decode keeps an empty list: "no damaged page" is a reading, and the healthy one.
func (suspectSampler) Decode(rows []Row) (any, bool, error) {
	out := []SuspectPages{}
	truncated, err := decodeRows(rows, &out, CapSuspect)
	return out, truncated, err
}

func init() {
	// completeness: api-only recorded for a SQL service; read back through blackbox series --group sqlDmv.upkeep (CLI, MCP, Code mode)
	registerExtraStatement("bb:backups", stmtBackups, CapBackups, backupsSource)
	// completeness: api-only same door, blackbox series --group sqlDmv.upkeep (CLI, MCP, Code mode)
	registerExtraStatement("bb:checkdb", stmtCheckDB, CapCheckDB, "sys.databases")
	// completeness: api-only same door, blackbox series --group sqlDmv.upkeep (CLI, MCP, Code mode)
	registerExtraStatement("bb:suspect", stmtSuspect, CapSuspect, suspectSource)
	registerExtraColumns(map[string]string{
		"bak_model": "bakModel", "bak_full_min": "bakFullMin", "bak_diff_min": "bakDiffMin", "bak_log_min": "bakLogMin",
		"ck_never": "ckNever", "ck_age_h": "ckAgeH",
		"dmg_type": "spType", "dmg_pages": "spPages", "dmg_age_min": "spAgeMin",
	})
	registerExtraRowSpec(reflect.TypeOf(Backup{}), rowSpec{cols: map[string]colRule{
		"databaseId": req(), "bakModel": req(), "bakFullMin": reqNull(), "bakDiffMin": reqNull(), "bakLogMin": reqNull(),
	}})
	registerExtraRowSpec(reflect.TypeOf(CheckDB{}), rowSpec{cols: map[string]colRule{
		"databaseId": req(), "ckNever": req(), "ckAgeH": reqNull(),
	}})
	registerExtraRowSpec(reflect.TypeOf(SuspectPages{}), specAll("databaseId", "spType", "spPages", "spAgeMin"))
	// completeness: api-only read back through blackbox series --group sqlDmv.upkeep (CLI, MCP, Code mode)
	RegisterExtraFactory(TierEverything, func() Sampler { return &backupsSampler{} })
	// completeness: api-only read back through blackbox series --group sqlDmv.upkeep (CLI, MCP, Code mode)
	RegisterExtraFactory(TierEverything, func() Sampler { return &checkdbSampler{} })
	// completeness: api-only read back through blackbox series --group sqlDmv.upkeep (CLI, MCP, Code mode)
	RegisterExtraFactory(TierEverything, func() Sampler { return &suspectSampler{} })
}
