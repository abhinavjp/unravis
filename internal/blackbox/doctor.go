package blackbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// DoctorState is the outcome of one doctor check.
type DoctorState string

const (
	DoctorOK      DoctorState = "ok"
	DoctorWarn    DoctorState = "warn"
	DoctorFail    DoctorState = "fail"
	DoctorUnknown DoctorState = "unknown"
	DoctorSkipped DoctorState = "skipped"
)

// Overall verdict words.
const (
	VerdictHealthy  = "healthy"
	VerdictDegraded = "degraded"
	VerdictFailing  = "failing"
	VerdictUnknown  = "unknown"
)

// Check IDs (closed set, in report order).
const (
	CheckElevation           = "elevation"
	CheckHostService         = "host-service"
	CheckRecording           = "recording"
	CheckSettings            = "settings"
	CheckSQLService          = "sql-service"
	CheckSQLReader           = "sql-reader"
	CheckSQLPort             = "sql-port"
	CheckSQLInstallRecord    = "sql-install-record"
	CheckMongo               = "mongo"
	CheckRedis               = "redis"
	CheckProgramFolderRights = "program-folder-rights"
	CheckLeftovers           = "leftovers"
)

// Closed reason constants across all doctor checks.
const (
	DoctorReasonNeedsAdmin  = "needs-admin"
	DoctorReasonNotElevated = "not-elevated"

	DoctorReasonNotInstalled       = "not-installed"
	DoctorReasonStopped            = "stopped"
	DoctorReasonStoppedByPerson    = "stopped-by-person"
	DoctorReasonStartDisabled      = "start-disabled"
	DoctorReasonNoRestartOnFailure = "no-restart-on-failure"
	DoctorReasonStateUnreadable    = "state-unreadable"

	DoctorReasonNoSamples         = "no-samples"
	DoctorReasonLate              = "late"
	DoctorReasonFolderMissing     = "folder-missing"
	DoctorReasonFolderNotWritable = "folder-not-writable"
	DoctorReasonDiskLow           = "disk-low"
	DoctorReasonGaps              = "gaps"

	DoctorReasonUnreadable  = "unreadable"
	DoctorReasonInvalid     = "invalid"
	DoctorReasonNewerFormat = "newer-format"
	DoctorReasonMissing     = "missing"

	DoctorReasonTurnedOff   = "turned-off"
	DoctorReasonDenied      = "denied"
	DoctorReasonWaiting     = "waiting"
	DoctorReasonStatusStale = "status-stale"
	DoctorReasonConnect     = bbsql.ReasonConnect
	DoctorReasonTLS         = bbsql.ReasonTLS
	DoctorReasonLogin       = bbsql.ReasonLogin
	DoctorReasonTimeout     = bbsql.ReasonTimeout
	DoctorReasonQuery       = bbsql.ReasonQuery
	DoctorReasonRights      = bbsql.ReasonRights
	DoctorReasonOther       = bbsql.ReasonOther

	DoctorReasonPortNotSet       = "port-not-set"
	DoctorReasonNothingListening = "nothing-listening"
	DoctorReasonInstanceNamed    = "instance-named"

	DoctorReasonRecordMissing     = "record-missing"
	DoctorReasonSettingsMismatch  = "settings-mismatch"
	DoctorReasonSettingsNotLocked = "settings-not-locked"

	DoctorReasonNotConfigured = "not-configured"

	DoctorReasonNamedAccountCanWrite = "named-account-can-write"

	DoctorReasonOrphanSQLService = "orphan-sql-service"
	DoctorReasonOrphanFiles      = "orphan-files"
)

// DoctorCheck is one dependency check in a DoctorReport.
type DoctorCheck struct {
	ID     string         `json:"id"`
	State  DoctorState    `json:"state"`
	Reason string         `json:"reason,omitempty"`
	Say    string         `json:"say"`
	Fix    []string       `json:"fix,omitempty"`
	Facts  map[string]any `json:"facts,omitempty"`
}

// DoctorReport is the full read-only health report of `unravis-blackbox doctor`.
type DoctorReport struct {
	Version  string        `json:"version"`
	At       time.Time     `json:"at"`
	Verdict  string        `json:"verdict"`
	Elevated bool          `json:"elevated"`
	Checks   []DoctorCheck `json:"checks"`
}

// doctorReasonEntry is one entry in the closed reason registry.
type doctorReasonEntry struct {
	CheckID string
	Reason  string
	Say     string
	Fix     []string
}

const fixRunElevated = "Run this command from an elevated (Run as administrator) prompt"

// doctorReasonRegistry is the single source of truth for every non-ok check reason,
// its default plain-English sentence and its ordered fix steps.
var doctorReasonRegistry = []doctorReasonEntry{
	// elevation
	{
		CheckID: CheckElevation, Reason: DoctorReasonNotElevated,
		Say: "Not running as administrator, so admin-only checks were skipped.",
		Fix: []string{fixRunElevated},
	},
	// host-service
	{
		CheckID: CheckHostService, Reason: DoctorReasonNotInstalled,
		Say: "The UnravisBlackbox service is not installed.",
		Fix: []string{"Run as administrator: unravis-blackbox install"},
	},
	{
		CheckID: CheckHostService, Reason: DoctorReasonStopped,
		Say: "The UnravisBlackbox service is installed but stopped.",
		Fix: []string{"Run as administrator: unravis-blackbox start"},
	},
	{
		CheckID: CheckHostService, Reason: DoctorReasonStoppedByPerson,
		Say: "The UnravisBlackbox service was stopped by an operator.",
		Fix: []string{"Run as administrator: unravis-blackbox start"},
	},
	{
		CheckID: CheckHostService, Reason: DoctorReasonStartDisabled,
		Say: "The UnravisBlackbox service is disabled and will not start automatically.",
		Fix: []string{"Run as administrator: sc.exe config " + ServiceName + " start= auto", "Run as administrator: unravis-blackbox start"},
	},
	{
		CheckID: CheckHostService, Reason: DoctorReasonNoRestartOnFailure,
		Say: "The UnravisBlackbox service is not configured to restart automatically after a failure.",
		Fix: []string{
			"Run as administrator: sc.exe failure " + ServiceName + " reset= 86400 actions= restart/5000/restart/15000/restart/60000",
			"Run as administrator: sc.exe failureflag " + ServiceName + " 1",
		},
	},
	{
		CheckID: CheckHostService, Reason: DoctorReasonStateUnreadable,
		Say: "The UnravisBlackbox service state could not be read.",
		Fix: []string{fixRunElevated},
	},
	// recording
	{
		CheckID: CheckRecording, Reason: DoctorReasonNoSamples,
		Say: "The recording folder has no samples yet.",
		Fix: []string{"Run as administrator: unravis-blackbox start"},
	},
	{
		CheckID: CheckRecording, Reason: DoctorReasonLate,
		Say: "The newest sample is older than expected for the configured interval.",
		Fix: []string{"unravis-blackbox status", "Run as administrator: unravis-blackbox start"},
	},
	{
		CheckID: CheckRecording, Reason: DoctorReasonFolderMissing,
		Say: "The recordings folder does not exist.",
		Fix: []string{"Run as administrator: unravis-blackbox start"},
	},
	{
		CheckID: CheckRecording, Reason: DoctorReasonFolderNotWritable,
		Say: "The recordings folder is not writable.",
		Fix: []string{"Run as administrator: unravis-blackbox apply"},
	},
	{
		CheckID: CheckRecording, Reason: DoctorReasonDiskLow,
		Say: "Free space on the recordings drive is below the configured minimum.",
		Fix: []string{"Free disk space on the recordings drive.", "Or lower the size cap. Run as administrator: unravis-blackbox config set keep.maxGB 1"},
	},
	{
		CheckID: CheckRecording, Reason: DoctorReasonGaps,
		Say: "The recording history contains gaps where samples were missed.",
		Fix: []string{"unravis-blackbox status"},
	},
	// settings
	{
		CheckID: CheckSettings, Reason: DoctorReasonUnreadable,
		Say: "The settings file could not be read.",
		Fix: []string{fixRunElevated},
	},
	{
		CheckID: CheckSettings, Reason: DoctorReasonInvalid,
		Say: "The settings file is not valid.",
		Fix: []string{"Run as administrator: unravis-blackbox apply"},
	},
	{
		CheckID: CheckSettings, Reason: DoctorReasonNewerFormat,
		Say: "The settings file was written by a newer version of Unravis Blackbox.",
		Fix: []string{"Run as administrator: unravis-blackbox update"},
	},
	{
		CheckID: CheckSettings, Reason: DoctorReasonMissing,
		Say: "The settings file is missing.",
		Fix: []string{"Run as administrator: unravis-blackbox install"},
	},
	// sql-service
	{
		CheckID: CheckSQLService, Reason: DoctorReasonNotInstalled,
		Say: "The SQL recording service is not installed, so SQL recording cannot run.",
		Fix: []string{
			"Run as administrator: unravis-blackbox install-sql",
			"Run the grant it prints in SQL Server Management Studio",
			"Run as administrator: unravis-blackbox enable-sql",
		},
	},
	{
		CheckID: CheckSQLService, Reason: DoctorReasonStopped,
		Say: "The SQL recording service is installed but stopped.",
		Fix: []string{"Run as administrator: unravis-blackbox enable-sql"},
	},
	{
		CheckID: CheckSQLService, Reason: DoctorReasonStartDisabled,
		Say: "The SQL recording service is disabled and will not start automatically.",
		Fix: []string{"Run as administrator: sc.exe config " + SQLServiceName + " start= auto", "Run as administrator: unravis-blackbox enable-sql"},
	},
	{
		CheckID: CheckSQLService, Reason: DoctorReasonNoRestartOnFailure,
		Say: "The SQL recording service is not configured to restart automatically after a failure.",
		Fix: []string{
			"Run as administrator: sc.exe failure " + SQLServiceName + " reset= 86400 actions= restart/5000/restart/15000/restart/60000",
			"Run as administrator: sc.exe failureflag " + SQLServiceName + " 1",
		},
	},
	{
		CheckID: CheckSQLService, Reason: DoctorReasonStateUnreadable,
		Say: "The SQL recording service state could not be read.",
		Fix: []string{fixRunElevated},
	},
	// sql-reader
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonTurnedOff,
		Say: "The SQL reader turned itself off after repeated failures. Fix the cause, then run enable-sql.",
		Fix: []string{"Run as administrator: unravis-blackbox enable-sql"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonDenied,
		Say: "The SQL reader is latched off as denied.",
		Fix: []string{"Run the grant in SQL Server Management Studio", "Run as administrator: unravis-blackbox enable-sql"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonWaiting,
		Say: "The SQL service is running, but the reader has not recorded a good sample yet.",
		Fix: []string{"unravis-blackbox sql-status"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonStatusStale,
		Say: "The SQL status file is older than 20 minutes while the SQL service is running.",
		Fix: []string{"unravis-blackbox sql-status", "Run as administrator: unravis-blackbox enable-sql"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonConnect,
		Say: SQLReasonSay(bbsql.ReasonConnect),
		Fix: []string{"unravis-blackbox sql-status", "Run as administrator: unravis-blackbox enable-sql"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonTLS,
		Say: SQLReasonSay(bbsql.ReasonTLS),
		Fix: []string{"Run as administrator: unravis-blackbox sql-fetch-cert", "Run as administrator: unravis-blackbox config set probe.serverCertificate fetched", "Run as administrator: unravis-blackbox enable-sql"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonLogin,
		Say: SQLReasonSay(bbsql.ReasonLogin),
		Fix: []string{"Run the grant in SQL Server Management Studio", "Run as administrator: unravis-blackbox enable-sql"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonTimeout,
		Say: SQLReasonSay(bbsql.ReasonTimeout),
		Fix: []string{"unravis-blackbox sql-status"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonQuery,
		Say: SQLReasonSay(bbsql.ReasonQuery),
		Fix: []string{"unravis-blackbox sql-status"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonRights,
		Say: SQLReasonSay(bbsql.ReasonRights),
		Fix: []string{"Run the grant in SQL Server Management Studio", "Run as administrator: unravis-blackbox enable-sql"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonDiskLow,
		Say: "The SQL reader is paused because free disk space is low.",
		Fix: []string{"Free disk space on the recordings drive"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonOther,
		Say: SQLReasonSay(bbsql.ReasonOther),
		Fix: []string{"unravis-blackbox sql-status"},
	},
	// sql-port
	{
		CheckID: CheckSQLPort, Reason: DoctorReasonPortNotSet,
		Say: "probe.port is not set, so the SQL reader dials the default port 1433, and nothing is listening there.",
		Fix: []string{"Find the port SQL Server listens on (SQL Server Configuration Manager, TCP/IP properties), or start SQL Server if it is stopped.", "Run as administrator: unravis-blackbox config set probe.port <the port SQL Server listens on>", "For a named instance instead. Run as administrator: unravis-blackbox config set probe.instance <instance name>", "unravis-blackbox doctor (to check again)"},
	},
	{
		CheckID: CheckSQLPort, Reason: DoctorReasonNothingListening,
		Say: "Nothing is listening on the local SQL port.",
		Fix: []string{"Start SQL Server if it is stopped, or find the port it really listens on (SQL Server Configuration Manager, TCP/IP properties).", "Run as administrator: unravis-blackbox config set probe.port <the port SQL Server listens on>", "unravis-blackbox doctor (to check again)"},
	},
	{
		CheckID: CheckSQLPort, Reason: DoctorReasonInstanceNamed,
		Say: "The SQL reader is set to a named SQL Server instance, which this check cannot probe from here.",
		Fix: []string{"unravis-blackbox sql-status"},
	},
	// sql-install-record
	{
		CheckID: CheckSQLInstallRecord, Reason: DoctorReasonRecordMissing,
		Say: "The SQL install record is missing.",
		Fix: []string{"Run as administrator: unravis-blackbox remove-sql", "Run as administrator: unravis-blackbox install-sql"},
	},
	{
		CheckID: CheckSQLInstallRecord, Reason: DoctorReasonSettingsMismatch,
		Say: "The SQL install record points to different settings than the active recorder.",
		Fix: []string{"Run as administrator: unravis-blackbox remove-sql", "Run as administrator: unravis-blackbox install-sql"},
	},
	{
		CheckID: CheckSQLInstallRecord, Reason: DoctorReasonSettingsNotLocked,
		Say: SQLSettingsUnlockedText,
		Fix: []string{"Run as administrator: unravis-blackbox apply"},
	},
	// mongo
	{
		CheckID: CheckMongo, Reason: DoctorReasonNotConfigured,
		Say: "MongoDB recording is switched off in settings.",
		Fix: []string{"Run as administrator: unravis-blackbox config set mongo.status on"},
	},
	{
		CheckID: CheckMongo, Reason: MongoCredentialNeeded,
		Say: mongoSay[MongoCredentialNeeded],
		Fix: []string{"unravis-blackbox mongo-status", "Run as administrator: unravis-blackbox set-mongo-credentials"},
	},
	{
		CheckID: CheckMongo, Reason: MongoAuthRefused,
		Say: mongoSay[MongoAuthRefused],
		Fix: []string{"unravis-blackbox mongo-status", "Run as administrator: unravis-blackbox set-mongo-credentials"},
	},
	{
		CheckID: CheckMongo, Reason: MongoDown,
		Say: mongoSay[MongoDown],
		Fix: []string{"unravis-blackbox mongo-status"},
	},
	{
		CheckID: CheckMongo, Reason: MongoNotTrusted,
		Say: mongoSay[MongoNotTrusted],
		Fix: []string{"unravis-blackbox mongo-status"},
	},
	{
		CheckID: CheckMongo, Reason: MongoWide,
		Say: mongoSay[MongoWide],
		Fix: []string{"unravis-blackbox mongo-status", "Run as administrator: unravis-blackbox set-mongo-credentials"},
	},
	{
		CheckID: CheckMongo, Reason: MongoDenied,
		Say: mongoSay[MongoDenied],
		Fix: []string{"unravis-blackbox mongo-status", "Run as administrator: unravis-blackbox set-mongo-credentials"},
	},
	{
		CheckID: CheckMongo, Reason: MongoWordNotInstalled,
		Say: mongoSay[MongoWordNotInstalled],
		Fix: []string{"unravis-blackbox mongo-status"},
	},
	{
		CheckID: CheckMongo, Reason: MongoWordUnknown,
		Say: mongoSay[MongoWordUnknown],
		Fix: []string{"unravis-blackbox mongo-status"},
	},
	// redis
	{
		CheckID: CheckRedis, Reason: DoctorReasonNotConfigured,
		Say: "Redis recording is switched off in settings.",
		Fix: []string{"Run as administrator: unravis-blackbox config set redis.info on"},
	},
	{
		CheckID: CheckRedis, Reason: RedisPasswordNeeded,
		Say: redisSay[RedisPasswordNeeded],
		Fix: []string{"unravis-blackbox redis-status", "Run as administrator: unravis-blackbox set-redis-password"},
	},
	{
		CheckID: CheckRedis, Reason: RedisPasswordRefused,
		Say: redisSay[RedisPasswordRefused],
		Fix: []string{"unravis-blackbox redis-status", "Run as administrator: unravis-blackbox set-redis-password"},
	},
	{
		CheckID: CheckRedis, Reason: RedisDown,
		Say: redisSay[RedisDown],
		Fix: []string{"unravis-blackbox redis-status"},
	},
	{
		CheckID: CheckRedis, Reason: RedisNotTrusted,
		Say: redisSay[RedisNotTrusted],
		Fix: []string{"unravis-blackbox redis-status"},
	},
	{
		CheckID: CheckRedis, Reason: RedisDenied,
		Say: redisSay[RedisDenied],
		Fix: []string{"unravis-blackbox redis-status", "Run as administrator: unravis-blackbox set-redis-password"},
	},
	{
		CheckID: CheckRedis, Reason: RedisWordTooOldForUser,
		Say: redisSay[RedisWordTooOldForUser],
		Fix: []string{"unravis-blackbox redis-status", "Run as administrator: unravis-blackbox set-redis-password"},
	},
	{
		CheckID: CheckRedis, Reason: RedisWordNotInstalled,
		Say: redisSay[RedisWordNotInstalled],
		Fix: []string{"unravis-blackbox redis-status"},
	},
	{
		CheckID: CheckRedis, Reason: RedisWordUnknown,
		Say: redisSay[RedisWordUnknown],
		Fix: []string{"unravis-blackbox redis-status"},
	},
	// program-folder-rights
	{
		CheckID: CheckProgramFolderRights, Reason: DoctorReasonNamedAccountCanWrite,
		Say: "An extra account can change files in the recorder's program folder, so it could replace the recorder program",
		Fix: []string{"No action is required for the recorder to work; to tighten, remove that account's write access in the folder's Security tab"},
	},
	// leftovers
	{
		CheckID: CheckLeftovers, Reason: DoctorReasonOrphanSQLService,
		Say: "The UnravisBlackboxSql service is still installed even though the main UnravisBlackbox service is not.",
		Fix: []string{"Run as administrator: unravis-blackbox remove-sql"},
	},
	{
		CheckID: CheckLeftovers, Reason: DoctorReasonOrphanFiles,
		Say: "Leftover Blackbox install files remain even though the services are not installed.",
		Fix: []string{"Run as administrator: unravis-blackbox remove"},
	},
}

func lookupReason(checkID, reason string) doctorReasonEntry {
	for _, e := range doctorReasonRegistry {
		if e.CheckID == checkID && e.Reason == reason {
			return e
		}
	}
	return doctorReasonEntry{}
}

func checkFromRegistry(checkID string, state DoctorState, reason string, facts map[string]any) DoctorCheck {
	e := lookupReason(checkID, reason)
	fix := append([]string(nil), e.Fix...)
	return DoctorCheck{
		ID:     checkID,
		State:  state,
		Reason: reason,
		Say:    e.Say,
		Fix:    fix,
		Facts:  facts,
	}
}

func skippedNeedsAdmin(checkID string) DoctorCheck {
	return DoctorCheck{
		ID:     checkID,
		State:  DoctorSkipped,
		Reason: DoctorReasonNeedsAdmin,
		Say:    "Skipped because this command is not running as administrator.",
		Fix:    []string{fixRunElevated},
	}
}

func skippedUnreadableSettings(checkID string, cfgAdminSkipped bool) DoctorCheck {
	if cfgAdminSkipped {
		return skippedNeedsAdmin(checkID)
	}
	return DoctorCheck{
		ID:     checkID,
		State:  DoctorSkipped,
		Reason: DoctorReasonUnreadable,
		Say:    "Skipped because the recorder settings could not be read.",
		Fix:    []string{"Run as administrator: unravis-blackbox apply"},
	}
}

// RunDoctor inspects the machine through env in one pass and returns a complete DoctorReport.
// It is pure over DoctorEnv and now, never starts or modifies anything, and never returns secrets or paths.
func RunDoctor(env DoctorEnv, now time.Time) DoctorReport {
	nowUTC := now.UTC().Truncate(time.Second)
	elevated := env.IsAdmin()

	rep := DoctorReport{
		At:       nowUTC,
		Elevated: elevated,
		Checks:   make([]DoctorCheck, 0, 12),
	}

	// 1. elevation
	if elevated {
		rep.Checks = append(rep.Checks, DoctorCheck{
			ID:    CheckElevation,
			State: DoctorOK,
			Say:   "Running as administrator.",
		})
	} else {
		rep.Checks = append(rep.Checks, checkFromRegistry(CheckElevation, DoctorWarn, DoctorReasonNotElevated, nil))
	}

	// 2. host-service
	hostSvc, hostErr := env.ServiceState(ServiceName)
	var hostDetail ServiceDetail
	var hostDetailErr error
	if hostErr == nil && hostSvc != SvcNotInstalled {
		hostDetail, hostDetailErr = env.ServiceDetail(ServiceName)
	}
	rep.Checks = append(rep.Checks, evalHostService(env, hostSvc, hostErr, hostDetail, hostDetailErr))

	// 3. settings (needed for folder, sql-port, mongo, redis)
	cfgRes := env.LoadSettings()
	settingsCheck, cfgOK := evalSettings(elevated, cfgRes)
	cfgAdminSkipped := settingsCheck.State == DoctorSkipped && settingsCheck.Reason == DoctorReasonNeedsAdmin

	// 4. recording
	var recCheck DoctorCheck
	if !cfgOK {
		recCheck = skippedUnreadableSettings(CheckRecording, cfgAdminSkipped)
	} else {
		recCheck = evalRecording(env, cfgRes.Config, hostSvc, nowUTC)
	}
	rep.Checks = append(rep.Checks, recCheck, settingsCheck)

	// 5. sql-service
	sqlSvc, sqlErr := env.ServiceState(SQLServiceName)
	var sqlDetail ServiceDetail
	var sqlDetailErr error
	if sqlErr == nil && sqlSvc != SvcNotInstalled {
		sqlDetail, sqlDetailErr = env.ServiceDetail(SQLServiceName)
	}
	var sqlRun SQLStatus
	var sqlFacts SQLFacts
	var sqlAge time.Duration
	var sqlFound bool
	if cfgOK {
		sqlRun, sqlFacts, sqlAge, sqlFound = env.SQLStatus(cfgRes.Config.Folder, nowUTC)
	}
	rep.Checks = append(rep.Checks, evalSQLService(sqlSvc, sqlErr, sqlDetail, sqlDetailErr, sqlRun))

	// 6. sql-reader
	rep.Checks = append(rep.Checks, evalSQLReader(env, cfgOK, cfgRes.Config.Folder, sqlSvc, sqlErr, sqlRun, sqlFacts, sqlAge, sqlFound, nowUTC))

	// 7. sql-port
	rep.Checks = append(rep.Checks, evalSQLPort(env, cfgOK, cfgAdminSkipped, cfgRes.Config))

	// 8. sql-install-record
	rep.Checks = append(rep.Checks, evalSQLInstallRecord(env, elevated, sqlSvc, cfgOK, cfgRes))

	// 9. mongo
	rep.Checks = append(rep.Checks, evalMongo(env, cfgOK, cfgAdminSkipped, cfgRes.Config, nowUTC))

	// 10. redis
	rep.Checks = append(rep.Checks, evalRedis(env, cfgOK, cfgAdminSkipped, cfgRes.Config, nowUTC))

	// 11. program-folder-rights
	rep.Checks = append(rep.Checks, evalProgramFolderRights(env, elevated))

	// 12. leftovers
	rep.Checks = append(rep.Checks, evalLeftovers(env, hostSvc, sqlSvc))

	rep.Verdict = computeVerdict(rep.Checks)
	return rep
}

func computeVerdict(checks []DoctorCheck) string {
	hasFail := false
	hasWarn := false
	hostUnknown := false
	for _, c := range checks {
		switch c.State {
		case DoctorFail:
			hasFail = true
		case DoctorWarn:
			hasWarn = true
		case DoctorUnknown:
			if c.ID == CheckHostService {
				hostUnknown = true
			}
		}
	}
	if hasFail {
		return VerdictFailing
	}
	if hostUnknown {
		return VerdictUnknown
	}
	if hasWarn {
		return VerdictDegraded
	}
	return VerdictHealthy
}

func evalHostService(env DoctorEnv, st SvcState, err error, detail ServiceDetail, detailErr error) DoctorCheck {
	facts := map[string]any{"service": ServiceName}
	if err != nil {
		return checkFromRegistry(CheckHostService, DoctorUnknown, DoctorReasonStateUnreadable, facts)
	}
	facts["state"] = st.String()
	if st == SvcNotInstalled {
		return checkFromRegistry(CheckHostService, DoctorFail, DoctorReasonNotInstalled, facts)
	}
	if st == SvcStopped || st == SvcStopPending {
		if env.HasStoppedByPersonMarker() {
			return checkFromRegistry(CheckHostService, DoctorWarn, DoctorReasonStoppedByPerson, facts)
		}
		return checkFromRegistry(CheckHostService, DoctorFail, DoctorReasonStopped, facts)
	}
	if detailErr == nil {
		facts["startType"] = detail.StartType
		facts["recoveryActions"] = detail.HasRecovery
		facts["nonCrashFailures"] = detail.NonCrashFailures
		if detail.StartType == "disabled" {
			return checkFromRegistry(CheckHostService, DoctorFail, DoctorReasonStartDisabled, facts)
		}
		if !detail.HasRecovery || !detail.NonCrashFailures {
			return checkFromRegistry(CheckHostService, DoctorWarn, DoctorReasonNoRestartOnFailure, facts)
		}
	}
	return DoctorCheck{
		ID:    CheckHostService,
		State: DoctorOK,
		Say:   "The UnravisBlackbox service is installed, running, and configured to restart on failure.",
		Facts: facts,
	}
}

func evalSettings(elevated bool, res DoctorConfigResult) (DoctorCheck, bool) {
	if res.Err == nil {
		facts := map[string]any{"publicCopy": res.FromPublic}
		return DoctorCheck{
			ID:    CheckSettings,
			State: DoctorOK,
			Say:   "The settings file is present and valid.",
			Facts: facts,
		}, true
	}
	switch {
	case errors.Is(res.Err, os.ErrPermission) || (!elevated && !os.IsNotExist(res.Err) && !errors.Is(res.Err, ErrInvalidConfig) && !errors.Is(res.Err, ErrNewerFormat)):
		if !elevated {
			return skippedNeedsAdmin(CheckSettings), false
		}
		return checkFromRegistry(CheckSettings, DoctorFail, DoctorReasonUnreadable, nil), false
	case os.IsNotExist(res.Err):
		if !elevated {
			return skippedNeedsAdmin(CheckSettings), false
		}
		return checkFromRegistry(CheckSettings, DoctorFail, DoctorReasonMissing, nil), false
	case errors.Is(res.Err, ErrNewerFormat):
		return checkFromRegistry(CheckSettings, DoctorFail, DoctorReasonNewerFormat, nil), false
	case errors.Is(res.Err, ErrInvalidConfig):
		return checkFromRegistry(CheckSettings, DoctorFail, DoctorReasonInvalid, nil), false
	default:
		return checkFromRegistry(CheckSettings, DoctorFail, DoctorReasonUnreadable, nil), false
	}
}

func evalRecording(env DoctorEnv, cfg Config, hostSvc SvcState, now time.Time) DoctorCheck {
	f := env.RecordingFacts(cfg.Folder)
	if !f.FolderExists {
		return checkFromRegistry(CheckRecording, DoctorFail, DoctorReasonFolderMissing, nil)
	}
	if f.FolderWritableKnown && !f.FolderWritable {
		return checkFromRegistry(CheckRecording, DoctorFail, DoctorReasonFolderNotWritable, nil)
	}
	if f.FreeKnown && f.FreePercent < float64(cfg.MinFreePercent) {
		return checkFromRegistry(CheckRecording, DoctorWarn, DoctorReasonDiskLow, map[string]any{
			"freePercent": f.FreePercent,
			"minPercent":  cfg.MinFreePercent,
		})
	}
	if f.ManifestErr != nil || f.Samples == 0 || f.LastSample == nil {
		state := DoctorWarn
		if hostSvc == SvcRunning {
			state = DoctorFail
		}
		return checkFromRegistry(CheckRecording, state, DoctorReasonNoSamples, nil)
	}
	cadence := f.CadenceSeconds
	if cadence <= 0 {
		cadence = cfg.IntervalSeconds
	}
	if IsLate(*f.LastSample, now, cadence) {
		ageSec := int(now.Sub(*f.LastSample).Seconds())
		if ageSec < 0 {
			ageSec = 0
		}
		state := DoctorWarn
		if hostSvc == SvcRunning {
			state = DoctorFail
		}
		c := checkFromRegistry(CheckRecording, state, DoctorReasonLate, map[string]any{
			"ageSeconds":     ageSec,
			"cadenceSeconds": cadence,
		})
		c.Say = fmt.Sprintf("The newest sample is %ds old (expected every %ds).", ageSec, cadence)
		return c
	}
	if f.Gaps > 0 {
		c := checkFromRegistry(CheckRecording, DoctorWarn, DoctorReasonGaps, map[string]any{
			"gaps":    f.Gaps,
			"samples": f.Samples,
		})
		c.Say = fmt.Sprintf("The recording history has %d gaps across %d samples.", f.Gaps, f.Samples)
		return c
	}
	facts := map[string]any{"samples": f.Samples}
	if f.FreeKnown {
		facts["freePercent"] = f.FreePercent
	}
	return DoctorCheck{
		ID:    CheckRecording,
		State: DoctorOK,
		Say:   "Recording is active and samples are arriving on time.",
		Facts: facts,
	}
}

func evalSQLService(st SvcState, err error, detail ServiceDetail, detailErr error, run SQLStatus) DoctorCheck {
	facts := map[string]any{"service": SQLServiceName}
	if err != nil {
		return checkFromRegistry(CheckSQLService, DoctorUnknown, DoctorReasonStateUnreadable, facts)
	}
	facts["state"] = st.String()
	if st == SvcNotInstalled {
		return checkFromRegistry(CheckSQLService, DoctorFail, DoctorReasonNotInstalled, facts)
	}
	if st == SvcStopped || st == SvcStopPending {
		c := checkFromRegistry(CheckSQLService, DoctorFail, DoctorReasonStopped, facts)
		if run.State == "denied" || run.Reason == bbsql.ReasonLogin || run.Reason == bbsql.ReasonRights {
			c.Fix = []string{
				"Run the grant in SQL Server Management Studio",
				"Run as administrator: unravis-blackbox enable-sql",
			}
		}
		return c
	}
	if detailErr == nil {
		facts["startType"] = detail.StartType
		facts["recoveryActions"] = detail.HasRecovery
		facts["nonCrashFailures"] = detail.NonCrashFailures
		if detail.StartType == "disabled" {
			return checkFromRegistry(CheckSQLService, DoctorFail, DoctorReasonStartDisabled, facts)
		}
		if !detail.HasRecovery || !detail.NonCrashFailures {
			return checkFromRegistry(CheckSQLService, DoctorWarn, DoctorReasonNoRestartOnFailure, facts)
		}
	}
	return DoctorCheck{
		ID:    CheckSQLService,
		State: DoctorOK,
		Say:   "The UnravisBlackboxSql service is installed, running, and configured to restart on failure.",
		Facts: facts,
	}
}

func evalSQLReader(env DoctorEnv, cfgOK bool, folder string, sqlSvc SvcState, sqlErr error, run SQLStatus, _ SQLFacts, age time.Duration, found bool, now time.Time) DoctorCheck {
	if sqlErr != nil {
		return DoctorCheck{
			ID:     CheckSQLReader,
			State:  DoctorSkipped,
			Reason: DoctorReasonWaiting,
			Say:    "Skipped because the SQL service state could not be read.",
			Fix:    []string{fixRunElevated},
		}
	}
	if sqlSvc == SvcNotInstalled {
		// Never offer the grant while the SQL service is not installed.
		return DoctorCheck{
			ID:     CheckSQLReader,
			State:  DoctorSkipped,
			Reason: DoctorReasonWaiting,
			Say:    "The SQL reader cannot run because the SQL service is not installed.",
			Fix:    []string{"Run as administrator: unravis-blackbox install-sql"},
		}
	}
	if sqlSvc != SvcRunning {
		return DoctorCheck{
			ID:     CheckSQLReader,
			State:  DoctorSkipped,
			Reason: DoctorReasonWaiting,
			Say:    "The SQL reader is not sampling because the SQL service is stopped.",
			Fix:    []string{"Run as administrator: unravis-blackbox enable-sql"},
		}
	}

	if cfgOK && (!found || age > 20*time.Minute) {
		facts := map[string]any{"statusFound": found}
		if found {
			facts["ageMinutes"] = int(age.Minutes())
		}
		c := checkFromRegistry(CheckSQLReader, DoctorWarn, DoctorReasonStatusStale, facts)
		if found {
			c.Say = fmt.Sprintf("The SQL status file is %dm old (older than 20 minutes) while the SQL service is running.", int(age.Minutes()))
		}
		return c
	}

	// Check persisted latch if accessible and public status did not already show auto-off.
	if cfgOK && run.State != "auto-off" && run.State != "denied" {
		if autoOff, lerr := env.SQLLatchAutoOff(folder); lerr == nil && autoOff {
			run.State = "auto-off"
		}
	}

	w := DescribeSQL(sqlSvc, sqlErr, run)
	switch w.State {
	case SQLWordWorking:
		return DoctorCheck{
			ID:    CheckSQLReader,
			State: DoctorOK,
			Say:   "The SQL reader is sampling.",
		}
	case SQLWordTurnedOff:
		facts := map[string]any{}
		var details []string
		if w.Reason != "" {
			facts["reason"] = w.Reason
			details = append(details, "reason: "+w.Reason)
		}
		if w.Code != "" {
			facts["code"] = w.Code
			details = append(details, "code: "+w.Code)
		}
		if w.FailedAt != nil {
			ageSec := int(now.Sub(*w.FailedAt).Seconds())
			if ageSec < 0 {
				ageSec = 0
			}
			facts["failedAtAgeSeconds"] = ageSec
			details = append(details, fmt.Sprintf("%dm ago", ageSec/60))
		}
		c := checkFromRegistry(CheckSQLReader, DoctorFail, DoctorReasonTurnedOff, facts)
		if len(details) > 0 {
			c.Say = fmt.Sprintf("The SQL reader turned itself off after repeated failures (%s). Fix the cause, then run enable-sql.", strings.Join(details, ", "))
		}
		return c
	case SQLWordNeedsGrant:
		reason := mapSQLReasonToDoctor(w.Reason, DoctorReasonDenied)
		facts := map[string]any{}
		if w.Reason != "" {
			facts["reason"] = w.Reason
		}
		if w.Code != "" {
			facts["code"] = w.Code
		}
		c := checkFromRegistry(CheckSQLReader, DoctorFail, reason, facts)
		c.Say = w.Say
		return c
	default:
		if run.Code == bbsql.CodeDiskLow {
			return checkFromRegistry(CheckSQLReader, DoctorWarn, DoctorReasonDiskLow, nil)
		}
		if run.State == "backing-off" && run.Reason != "" {
			reason := mapSQLReasonToDoctor(run.Reason, DoctorReasonWaiting)
			facts := map[string]any{"reason": run.Reason}
			if run.Code != "" {
				facts["code"] = run.Code
			}
			c := checkFromRegistry(CheckSQLReader, DoctorWarn, reason, facts)
			return c
		}
		return checkFromRegistry(CheckSQLReader, DoctorWarn, DoctorReasonWaiting, nil)
	}
}

func mapSQLReasonToDoctor(r, fallback string) string {
	switch r {
	case bbsql.ReasonConnect, bbsql.ReasonTLS, bbsql.ReasonLogin, bbsql.ReasonTimeout, bbsql.ReasonQuery, bbsql.ReasonRights, bbsql.ReasonOther:
		return r
	default:
		return fallback
	}
}

func evalSQLPort(env DoctorEnv, cfgOK, cfgAdminSkipped bool, cfg Config) DoctorCheck {
	if !cfgOK {
		return skippedUnreadableSettings(CheckSQLPort, cfgAdminSkipped)
	}
	if cfg.Probe.Instance != "" {
		return checkFromRegistry(CheckSQLPort, DoctorWarn, DoctorReasonInstanceNamed, nil)
	}
	port := cfg.Probe.Port
	isDefault := port == 0
	if isDefault {
		port = 1433
	}
	facts := map[string]any{"port": port, "default": isDefault}
	if err := env.DialLocalTCP(port, time.Second); err != nil {
		if isDefault {
			return checkFromRegistry(CheckSQLPort, DoctorFail, DoctorReasonPortNotSet, facts)
		}
		c := checkFromRegistry(CheckSQLPort, DoctorFail, DoctorReasonNothingListening, facts)
		c.Say = fmt.Sprintf("Nothing is listening on the configured SQL port 127.0.0.1:%d.", port)
		return c
	}
	// Something listens on the port the reader dials (the default 1433 when probe.port is not set): that is a working setup.
	return DoctorCheck{
		ID:    CheckSQLPort,
		State: DoctorOK,
		Say:   fmt.Sprintf("SQL port 127.0.0.1:%d is accepting local connections.", port),
		Facts: facts,
	}
}

func evalSQLInstallRecord(env DoctorEnv, elevated bool, sqlSvc SvcState, cfgOK bool, cfgRes DoctorConfigResult) DoctorCheck {
	if !elevated {
		return skippedNeedsAdmin(CheckSQLInstallRecord)
	}
	if sqlSvc == SvcNotInstalled {
		return DoctorCheck{
			ID:     CheckSQLInstallRecord,
			State:  DoctorSkipped,
			Reason: DoctorReasonRecordMissing,
			Say:    "The SQL service is not installed, so no SQL install record is expected.",
			Fix:    []string{"Run as administrator: unravis-blackbox install-sql"},
		}
	}
	rec := env.SQLInstallRecord()
	if !rec.Present || rec.Unreadable {
		return checkFromRegistry(CheckSQLInstallRecord, DoctorFail, DoctorReasonRecordMissing, nil)
	}
	if cfgOK {
		folderMismatch := rec.Folder != "" && !strings.EqualFold(filepath.Clean(rec.Folder), filepath.Clean(cfgRes.Config.Folder))
		configMismatch := rec.ConfigPath != "" && cfgRes.ConfigPath != "" && !strings.EqualFold(filepath.Clean(rec.ConfigPath), filepath.Clean(cfgRes.ConfigPath))
		if folderMismatch || configMismatch {
			return checkFromRegistry(CheckSQLInstallRecord, DoctorFail, DoctorReasonSettingsMismatch, nil)
		}
	}
	if !rec.SettingsLocked {
		return checkFromRegistry(CheckSQLInstallRecord, DoctorFail, DoctorReasonSettingsNotLocked, nil)
	}
	return DoctorCheck{
		ID:    CheckSQLInstallRecord,
		State: DoctorOK,
		Say:   "The SQL install record is present, matches the active settings, and the settings file is locked.",
	}
}

func evalMongo(env DoctorEnv, cfgOK, cfgAdminSkipped bool, cfg Config, now time.Time) DoctorCheck {
	if !cfgOK {
		return skippedUnreadableSettings(CheckMongo, cfgAdminSkipped)
	}
	if !cfg.CollectorOn("mongo.status") {
		return checkFromRegistry(CheckMongo, DoctorSkipped, DoctorReasonNotConfigured, nil)
	}
	w := DescribeMongo(env.MongoStatus(cfg.Folder, now), now)
	switch w.State {
	case MongoOK, MongoWordNoCredentialNeeded:
		return DoctorCheck{ID: CheckMongo, State: DoctorOK, Say: w.Say}
	case MongoWordNotInstalled:
		return checkFromRegistry(CheckMongo, DoctorSkipped, w.State, nil)
	case MongoWordUnknown:
		return checkFromRegistry(CheckMongo, DoctorWarn, w.State, nil)
	default:
		return checkFromRegistry(CheckMongo, DoctorFail, w.State, nil)
	}
}

func evalRedis(env DoctorEnv, cfgOK, cfgAdminSkipped bool, cfg Config, now time.Time) DoctorCheck {
	if !cfgOK {
		return skippedUnreadableSettings(CheckRedis, cfgAdminSkipped)
	}
	if !cfg.CollectorOn("redis.info") {
		return checkFromRegistry(CheckRedis, DoctorSkipped, DoctorReasonNotConfigured, nil)
	}
	w := DescribeRedis(env.RedisStatus(cfg.Folder, now), now)
	switch w.State {
	case RedisOK, RedisWordNoPasswordNeeded:
		return DoctorCheck{ID: CheckRedis, State: DoctorOK, Say: w.Say}
	case RedisWordNotInstalled:
		return checkFromRegistry(CheckRedis, DoctorSkipped, w.State, nil)
	case RedisWordUnknown:
		return checkFromRegistry(CheckRedis, DoctorWarn, w.State, nil)
	default:
		return checkFromRegistry(CheckRedis, DoctorFail, w.State, nil)
	}
}

func evalProgramFolderRights(env DoctorEnv, elevated bool) DoctorCheck {
	if !elevated {
		return skippedNeedsAdmin(CheckProgramFolderRights)
	}
	accounts, err := env.ProgramFolderWriteAccounts()
	if err != nil {
		return DoctorCheck{
			ID:     CheckProgramFolderRights,
			State:  DoctorSkipped,
			Reason: DoctorReasonUnreadable,
			Say:    "Skipped because the program folder permissions could not be read.",
			Fix:    []string{fixRunElevated},
		}
	}
	if len(accounts) > 0 {
		c := checkFromRegistry(CheckProgramFolderRights, DoctorWarn, DoctorReasonNamedAccountCanWrite, map[string]any{
			"accounts": accounts,
		})
		c.Say = fmt.Sprintf("%s can change files in the recorder's program folder, so it could replace the recorder program", strings.Join(accounts, ", "))
		return c
	}
	return DoctorCheck{
		ID:    CheckProgramFolderRights,
		State: DoctorOK,
		Say:   "Only SYSTEM, Administrators, and TrustedInstaller can change files in the recorder's program folder.",
	}
}

func evalLeftovers(env DoctorEnv, hostSvc, sqlSvc SvcState) DoctorCheck {
	if hostSvc == SvcNotInstalled && sqlSvc != SvcNotInstalled {
		return checkFromRegistry(CheckLeftovers, DoctorWarn, DoctorReasonOrphanSQLService, nil)
	}
	if hostSvc == SvcNotInstalled && sqlSvc == SvcNotInstalled {
		lo := env.Leftovers()
		if lo.OrphanSQLRecord || lo.OrphanFiles {
			return checkFromRegistry(CheckLeftovers, DoctorWarn, DoctorReasonOrphanFiles, map[string]any{
				"orphanSqlRecord": lo.OrphanSQLRecord,
				"orphanFiles":     lo.OrphanFiles,
			})
		}
	}
	return DoctorCheck{
		ID:    CheckLeftovers,
		State: DoctorOK,
		Say:   "No leftover services or install records were found.",
	}
}
