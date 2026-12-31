package blackbox

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox/state"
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

// DoctorCheckIDs returns the closed set of doctor check IDs in report order.
func DoctorCheckIDs() []string {
	return []string{
		CheckElevation,
		CheckHostService,
		CheckRecording,
		CheckSettings,
		CheckSQLService,
		CheckSQLReader,
		CheckSQLPort,
		CheckSQLInstallRecord,
		CheckMongo,
		CheckRedis,
		CheckProgramFolderRights,
		CheckLeftovers,
	}
}

// IsValidDoctorCheckID reports whether id is in the closed set of doctor check IDs.
func IsValidDoctorCheckID(id string) bool {
	switch id {
	case CheckElevation,
		CheckHostService,
		CheckRecording,
		CheckSettings,
		CheckSQLService,
		CheckSQLReader,
		CheckSQLPort,
		CheckSQLInstallRecord,
		CheckMongo,
		CheckRedis,
		CheckProgramFolderRights,
		CheckLeftovers:
		return true
	default:
		return false
	}
}

// Closed reason constants across all doctor checks.
const (
	DoctorReasonNeedsAdmin  = "needs-admin"
	DoctorReasonNotElevated = "not-elevated"

	DoctorReasonNotInstalled       = "not-installed"
	DoctorReasonStopped            = "stopped"
	DoctorReasonStoppedByPerson    = "stopped-by-person"
	DoctorReasonStartPending       = "start-pending"
	DoctorReasonStartDisabled      = "start-disabled"
	DoctorReasonNoRestartOnFailure = "no-restart-on-failure"
	DoctorReasonMarkedForDelete    = "marked-for-delete"
	DoctorReasonStateUnreadable    = "state-unreadable"

	DoctorReasonNoSamples        = "no-samples"
	DoctorReasonLate             = "late"
	DoctorReasonSettingsFallback = "settings-fallback"
	DoctorReasonFolderMissing    = "folder-missing"
	DoctorReasonDiskLow          = "disk-low"
	DoctorReasonGaps             = "gaps"
	DoctorReasonCorrupt          = "corrupt"

	DoctorReasonUnreadable  = "unreadable"
	DoctorReasonInvalid     = "invalid"
	DoctorReasonNewerFormat = "newer-format"
	DoctorReasonMissing     = "missing"
	DoctorReasonTimedOut    = "timed-out"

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
	DoctorReasonUnclassifiedACE      = "unclassified-ace"

	DoctorReasonOrphanSQLService = "orphan-sql-service"
	// DoctorReasonRedisNotSecured: a Redis on another server over a plain or unchecked connection.
	DoctorReasonRedisNotSecured = "redis-remote-not-secured"
	DoctorReasonOrphanFiles     = "orphan-files"
)

// DoctorCheck is one dependency check in a DoctorReport.
type DoctorCheck struct {
	ID     string         `json:"id"`
	State  DoctorState    `json:"state"`
	Reason string         `json:"reason,omitempty"`
	Say    string         `json:"say"`
	Fix    []string       `json:"fix,omitempty"`
	Facts  map[string]any `json:"facts,omitempty"`
	// Answer is the shared internal/blackbox/state word for this check, built from the closed doctor reason
	// registry (see answerForCheck). It is additive: nil for a healthy check and for a reason the mapping does
	// not know, so an older caller that ignores unknown fields reads exactly as before.
	Answer *state.Answer `json:"answer,omitempty"`
}

// DoctorReport is the full read-only health report of `unravis-blackbox doctor`.
type DoctorReport struct {
	Version  string        `json:"version"`
	At       time.Time     `json:"at"`
	Verdict  string        `json:"verdict"`
	Elevated bool          `json:"elevated"`
	Partial  bool          `json:"partial,omitempty"`
	Checks   []DoctorCheck `json:"checks"`
	// Collections is one entry per recorded collection with its recovery lines (doctor_collections.go). Only a full run
	// has it; it never changes Verdict.
	Collections []DoctorCollection `json:"collections,omitempty"`
	// AutoSnapshots is there on a full run when a trigger of the automatic snapshots is on (doctor_autosnapshot.go). It never
	// changes Verdict.
	AutoSnapshots *DoctorAutoSnapshots `json:"autoSnapshots,omitempty"`
}

// DoctorReasonEntry is one entry in the closed reason registry.
type DoctorReasonEntry struct {
	CheckID string
	Reason  string
	Say     string
	Fix     []string
}

const fixRunElevated = "Run this command from an elevated (Run as administrator) prompt"

// DoctorReasonRegistryEntries returns a copy of the closed reason registry for CLI validation tests.
func DoctorReasonRegistryEntries() []DoctorReasonEntry {
	out := make([]DoctorReasonEntry, len(doctorReasonRegistry))
	for i, e := range doctorReasonRegistry {
		out[i] = DoctorReasonEntry{
			CheckID: e.CheckID,
			Reason:  e.Reason,
			Say:     e.Say,
			Fix:     append([]string(nil), e.Fix...),
		}
	}
	return out
}

// doctorReasonRegistry is the single source of truth for every non-ok check reason,
// its default plain-English sentence and its ordered fix steps.
var doctorReasonRegistry = withNeedsAdmin([]DoctorReasonEntry{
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
		CheckID: CheckHostService, Reason: DoctorReasonStartPending,
		Say: "The UnravisBlackbox service is starting.",
		Fix: []string{"unravis-blackbox doctor (wait a few seconds and check again)"},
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
		CheckID: CheckHostService, Reason: DoctorReasonMarkedForDelete,
		Say: "The recorder's Windows service was deleted while it was running (Windows now shows it as disabled but still running), so it keeps running but cannot be changed or restarted until it stops.",
		Fix: []string{
			"Run as administrator: net stop " + ServiceName,
			"Run as administrator: unravis-blackbox install",
		},
	},
	{
		CheckID: CheckHostService, Reason: DoctorReasonStateUnreadable,
		Say: "The UnravisBlackbox service state could not be read.",
		Fix: []string{fixRunElevated},
	},
	{
		CheckID: CheckHostService, Reason: DoctorReasonTimedOut,
		Say: "Skipped because reading the UnravisBlackbox service state timed out.",
		Fix: []string{"unravis-blackbox doctor (check again)"},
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
		CheckID: CheckRecording, Reason: DoctorReasonUnreadable,
		Say: "The recordings folder or manifest could not be read.",
		Fix: []string{"Check permissions on the recordings folder.", "unravis-blackbox doctor"},
	},
	{
		CheckID: CheckRecording, Reason: DoctorReasonCorrupt,
		Say: "The recording manifest is corrupt and could not be read.",
		Fix: []string{"unravis-blackbox status", "Run as administrator: unravis-blackbox apply"},
	},
	{
		CheckID: CheckRecording, Reason: DoctorReasonNewerFormat,
		Say: "The recording manifest was written by a newer version of Unravis Blackbox.",
		Fix: []string{"Run as administrator: unravis-blackbox update"},
	},
	{
		CheckID: CheckRecording, Reason: DoctorReasonStateUnreadable,
		Say: "Skipped because the UnravisBlackbox service state could not be read.",
		Fix: []string{fixRunElevated},
	},
	{
		CheckID: CheckRecording, Reason: DoctorReasonTimedOut,
		Say: "Skipped because reading the recordings folder or manifest timed out.",
		Fix: []string{"unravis-blackbox doctor (check again)"},
	},
	{
		CheckID: CheckRecording, Reason: DoctorReasonDiskLow,
		Say: "Free space on the recordings drive is below the configured minimum.",
		Fix: []string{
			"Free disk space on the recordings drive.",
			"Or reduce retention to a value you choose (warning: lowering retention may delete older recordings). Run as administrator: unravis-blackbox config set keep.maxGB <value>",
			"Or set a shorter day limit (warning: lowering retention may delete older recordings). Run as administrator: unravis-blackbox config set keep.days <value>",
		},
	},
	{
		CheckID: CheckRecording, Reason: DoctorReasonGaps,
		Say: "The recording history contains gaps where samples were missed.",
		Fix: []string{"unravis-blackbox status"},
	},
	{
		CheckID: CheckRecording, Reason: DoctorReasonSettingsFallback,
		Say: "The recorder is running on the last settings that worked, because its settings file is damaged. Recording continues, but changes you save are not used until the file is repaired.",
		Fix: []string{"Check permissions on the settings file, or recreate it. Run as administrator: unravis-blackbox apply"},
	},
	// settings
	{
		CheckID: CheckSettings, Reason: DoctorReasonUnreadable,
		Say: "The settings file could not be read.",
		Fix: []string{"Check permissions on the settings file, or recreate it. Run as administrator: unravis-blackbox apply"},
	},
	{
		CheckID: CheckSettings, Reason: DoctorReasonTimedOut,
		Say: "Skipped because reading the settings file timed out.",
		Fix: []string{"unravis-blackbox doctor (check again)"},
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
		Fix: []string{
			"Restore blackbox.json from your backup copy, or recreate it: Run as administrator: unravis-blackbox apply",
			"If no backup exists and the service is installed, remove it first (keeps recordings): Run as administrator: unravis-blackbox remove",
			"Then reinstall: Run as administrator: unravis-blackbox install",
		},
	},
	// sql-service
	{
		CheckID: CheckSQLService, Reason: DoctorReasonNotConfigured,
		Say: "SQL Server recording is not configured on this machine.",
		Fix: []string{"Optional: to record SQL Server. Run as administrator: unravis-blackbox install-sql"},
	},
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
		CheckID: CheckSQLService, Reason: DoctorReasonStartPending,
		Say: "The SQL recording service is starting.",
		Fix: []string{"unravis-blackbox doctor (wait a few seconds and check again)"},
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
		CheckID: CheckSQLService, Reason: DoctorReasonMarkedForDelete,
		Say: "The recorder's SQL service was deleted while it was running (Windows now shows it as disabled but still running), so it keeps running but cannot be changed or restarted until it stops.",
		Fix: []string{
			"Run as administrator: net stop " + SQLServiceName,
			"Run as administrator: unravis-blackbox install-sql",
		},
	},
	{
		CheckID: CheckSQLService, Reason: DoctorReasonStateUnreadable,
		Say: "The SQL recording service state could not be read.",
		Fix: []string{fixRunElevated},
	},
	{
		CheckID: CheckSQLService, Reason: DoctorReasonTimedOut,
		Say: "Skipped because reading the SQL recording service state timed out.",
		Fix: []string{"unravis-blackbox doctor (check again)"},
	},
	// sql-reader
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonNotConfigured,
		Say: "SQL Server recording is not configured on this machine.",
		Fix: []string{"Optional: to record SQL Server. Run as administrator: unravis-blackbox install-sql"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonStateUnreadable,
		Say: "Skipped because the SQL service state could not be read.",
		Fix: []string{fixRunElevated},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonNotInstalled,
		Say: "The SQL reader cannot run because the SQL service is not installed.",
		Fix: []string{"Run as administrator: unravis-blackbox install-sql"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonStopped,
		Say: "The SQL reader is not sampling because the SQL service is stopped.",
		Fix: []string{"Run as administrator: unravis-blackbox enable-sql"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonStartPending,
		Say: "The SQL reader is not sampling yet because the SQL service is starting.",
		Fix: []string{"unravis-blackbox doctor (wait a few seconds and check again)"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonUnreadable,
		Say: "The SQL reader latch state could not be read.",
		Fix: []string{"unravis-blackbox sql-status"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonTimedOut,
		Say: "Skipped because reading the SQL reader status timed out.",
		Fix: []string{"unravis-blackbox doctor (check again)"},
	},
	{
		CheckID: CheckSQLReader, Reason: DoctorReasonSettingsFallback,
		Say: "The SQL reader started on the last settings that worked, because its settings file was damaged. It keeps no query text while it runs like this. Changes you save are not used until the file is repaired and the SQL service is restarted.",
		Fix: []string{
			"Check permissions on the settings file, or recreate it. Run as administrator: unravis-blackbox apply",
			"Run as administrator: net stop " + SQLServiceName,
			"Run as administrator: net start " + SQLServiceName,
		},
	},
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
		CheckID: CheckSQLPort, Reason: DoctorReasonNotConfigured,
		Say: "SQL Server recording is not configured on this machine.",
		Fix: []string{"Optional: to record SQL Server. Run as administrator: unravis-blackbox install-sql"},
	},
	{
		CheckID: CheckSQLPort, Reason: DoctorReasonTimedOut,
		Say: "Skipped because probing the SQL port timed out.",
		Fix: []string{"unravis-blackbox doctor (check again)"},
	},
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
		CheckID: CheckSQLInstallRecord, Reason: DoctorReasonNotConfigured,
		Say: "SQL Server recording is not configured on this machine.",
		Fix: []string{"Optional: to record SQL Server. Run as administrator: unravis-blackbox install-sql"},
	},
	{
		CheckID: CheckSQLInstallRecord, Reason: DoctorReasonStateUnreadable,
		Say: "Skipped because the SQL service state could not be read.",
		Fix: []string{fixRunElevated},
	},
	{
		CheckID: CheckSQLInstallRecord, Reason: DoctorReasonTimedOut,
		Say: "Skipped because reading the SQL install record timed out.",
		Fix: []string{"unravis-blackbox doctor (check again)"},
	},
	{
		CheckID: CheckSQLInstallRecord, Reason: DoctorReasonUnreadable,
		Say: "Skipped because the SQL install record or its settings lock could not be read.",
		Fix: []string{"Check permissions on the SQL install record and settings file.", "unravis-blackbox doctor"},
	},
	{
		CheckID: CheckSQLInstallRecord, Reason: DoctorReasonRecordMissing,
		Say: "The SQL install record is missing.",
		Fix: []string{"Run as administrator: unravis-blackbox remove-sql --confirm-name <name>", "Run as administrator: unravis-blackbox install-sql"},
	},
	{
		CheckID: CheckSQLInstallRecord, Reason: DoctorReasonSettingsMismatch,
		Say: "The SQL install record points to different settings than the active recorder.",
		Fix: []string{"Run as administrator: unravis-blackbox remove-sql --confirm-name <name>", "Run as administrator: unravis-blackbox install-sql"},
	},
	{
		CheckID: CheckSQLInstallRecord, Reason: DoctorReasonSettingsNotLocked,
		Say: "The settings file is not locked to administrators, so the SQL service will refuse to start.",
		Fix: []string{"Run as administrator: unravis-blackbox apply"},
	},
	// mongo
	{
		CheckID: CheckMongo, Reason: DoctorReasonNotConfigured,
		Say: "MongoDB recording is not configured.",
		Fix: []string{"Optional: to record MongoDB. Run as administrator: unravis-blackbox config set mongo.status on"},
	},
	{
		CheckID: CheckMongo, Reason: DoctorReasonTimedOut,
		Say: "Skipped because reading the MongoDB status timed out.",
		Fix: []string{"unravis-blackbox doctor (check again)"},
	},
	{
		CheckID: CheckMongo, Reason: DoctorReasonStateUnreadable,
		Say: "Skipped because the MongoDB status file could not be read.",
		Fix: []string{"unravis-blackbox mongo-status", "unravis-blackbox doctor"},
	},
	{
		CheckID: CheckMongo, Reason: MongoCredentialNeeded,
		Say: mongoSay[MongoCredentialNeeded],
		Fix: []string{"unravis-blackbox mongo-status", "Run as administrator: unravis-blackbox set-mongo-credentials --mongo-address <host:port>"},
	},
	{
		CheckID: CheckMongo, Reason: MongoAuthRefused,
		Say: mongoSay[MongoAuthRefused],
		Fix: []string{"unravis-blackbox mongo-status", "Run as administrator: unravis-blackbox set-mongo-credentials --mongo-address <host:port>"},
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
		Fix: []string{"unravis-blackbox mongo-status", "Run as administrator: unravis-blackbox set-mongo-credentials --mongo-address <host:port>"},
	},
	{
		CheckID: CheckMongo, Reason: MongoDenied,
		Say: mongoSay[MongoDenied],
		Fix: []string{"unravis-blackbox mongo-status", "Run as administrator: unravis-blackbox set-mongo-credentials --mongo-address <host:port>"},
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
		CheckID: CheckRedis, Reason: DoctorReasonRedisNotSecured,
		Say: RedisRemoteNotice,
		Fix: []string{"unravis-blackbox redis-status", "Run as administrator: unravis-blackbox set-redis-password"},
	},
	{
		CheckID: CheckRedis, Reason: DoctorReasonNotConfigured,
		Say: "Redis recording is not configured.",
		Fix: []string{"Optional: to record Redis. Run as administrator: unravis-blackbox config set redis.info on"},
	},
	{
		CheckID: CheckRedis, Reason: DoctorReasonTimedOut,
		Say: "Skipped because reading the Redis status timed out.",
		Fix: []string{"unravis-blackbox doctor (check again)"},
	},
	{
		CheckID: CheckRedis, Reason: DoctorReasonStateUnreadable,
		Say: "Skipped because the Redis status file could not be read.",
		Fix: []string{"unravis-blackbox redis-status", "unravis-blackbox doctor"},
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
		Fix: []string{"No action is required for the recorder to work (warning only: the named account can change files in the program folder, so it could replace the recorder program)."},
	},
	{
		CheckID: CheckProgramFolderRights, Reason: DoctorReasonUnclassifiedACE,
		Say: "The program folder has access control entries that could not be classified.",
		Fix: []string{"Check the Security tab on the recorder's program folder in File Explorer.", "unravis-blackbox doctor"},
	},
	{
		CheckID: CheckProgramFolderRights, Reason: DoctorReasonUnreadable,
		Say: "Skipped because the program folder permissions could not be read.",
		Fix: []string{"Check the Security tab on the recorder's program folder in File Explorer.", "unravis-blackbox doctor"},
	},
	{
		CheckID: CheckProgramFolderRights, Reason: DoctorReasonTimedOut,
		Say: "Skipped because reading the program folder permissions timed out.",
		Fix: []string{"unravis-blackbox doctor (check again)"},
	},
	// leftovers
	{
		CheckID: CheckLeftovers, Reason: DoctorReasonStateUnreadable,
		Say: "Skipped because service state could not be read.",
		Fix: []string{fixRunElevated},
	},
	{
		CheckID: CheckLeftovers, Reason: DoctorReasonTimedOut,
		Say: "Skipped because checking for leftover files timed out.",
		Fix: []string{"unravis-blackbox doctor (check again)"},
	},
	{
		CheckID: CheckLeftovers, Reason: DoctorReasonOrphanSQLService,
		Say: "The UnravisBlackboxSql service is still installed even though the main UnravisBlackbox service is not.",
		Fix: []string{
			"Find the recorder name <name>: it is in blackbox.json, or in the service's program path (Services app, Unravis Blackbox SQL, Properties).",
			"Run as administrator: unravis-blackbox remove-sql --confirm-name <name>",
			"If blackbox.json is gone instead. Run as administrator: sc.exe delete " + SQLServiceName,
		},
	},
	{
		CheckID: CheckLeftovers, Reason: DoctorReasonOrphanFiles,
		Say: "Leftover Blackbox install files remain even though the services are not installed.",
		Fix: []string{"Run as administrator: unravis-blackbox remove"},
	},
})

const sayNeedsAdmin = "Skipped because this command is not running as administrator."

// withNeedsAdmin adds the needs-admin reason for every check: any of them can be skipped that way, and the tools
// describe only reasons that are in the registry.
func withNeedsAdmin(entries []DoctorReasonEntry) []DoctorReasonEntry {
	for _, id := range []string{
		CheckHostService, CheckRecording, CheckSettings, CheckSQLService, CheckSQLReader, CheckSQLPort,
		CheckSQLInstallRecord, CheckMongo, CheckRedis, CheckProgramFolderRights, CheckLeftovers,
	} {
		entries = append(entries, DoctorReasonEntry{CheckID: id, Reason: DoctorReasonNeedsAdmin, Say: sayNeedsAdmin, Fix: []string{fixRunElevated}})
	}
	return entries
}

func lookupReason(checkID, reason string) DoctorReasonEntry {
	for _, e := range doctorReasonRegistry {
		if e.CheckID == checkID && e.Reason == reason {
			return e
		}
	}
	return DoctorReasonEntry{}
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

// doctorCallTimeout bounds each DoctorEnv call so a hung OS/file/network probe cannot hang doctor.
// Tests may override this to a short duration.
var doctorCallTimeout = 3 * time.Second

func stateUnreadableFix(elevated bool) []string {
	if !elevated {
		return []string{fixRunElevated}
	}
	return []string{"unravis-blackbox doctor (check that the Windows Service Control Manager is reachable and try again)"}
}

func timedOutCheck(checkID string) DoctorCheck {
	return checkFromRegistry(checkID, DoctorSkipped, DoctorReasonTimedOut, nil)
}

func unknownOrSkipped(elevated bool, checkID, reason string, facts map[string]any) DoctorCheck {
	state := DoctorSkipped
	if elevated {
		state = DoctorUnknown
	}
	return checkFromRegistry(checkID, state, reason, facts)
}

func skippedNeedsAdmin(checkID string) DoctorCheck {
	return checkFromRegistry(checkID, DoctorSkipped, DoctorReasonNeedsAdmin, nil)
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
	return runDoctor(env, now, nil)
}

// RunDoctorOnly inspects only the checks named in only (ignoring unknown IDs).
// An empty slice runs all checks (identical to RunDoctor). When only is non-empty,
// Partial is true and Verdict is computed over the returned checks only.
func RunDoctorOnly(env DoctorEnv, now time.Time, only []string) DoctorReport {
	return runDoctor(env, now, only)
}

func runDoctor(env DoctorEnv, now time.Time, only []string) DoctorReport {
	nowUTC := now.UTC().Truncate(time.Second)
	elevated := env.IsAdmin()

	filtered := len(only) > 0
	var want map[string]bool
	if filtered {
		want = make(map[string]bool, len(only))
		for _, id := range only {
			want[id] = true
		}
	}
	need := func(id string) bool {
		return !filtered || want[id]
	}

	capChecks := 12
	if filtered && len(want) < capChecks {
		capChecks = len(want)
	}
	rep := DoctorReport{
		At:       nowUTC,
		Elevated: elevated,
		Partial:  filtered,
		Checks:   make([]DoctorCheck, 0, capChecks),
	}

	type svcStateRes struct {
		st  SvcState
		err error
	}
	type svcDetailRes struct {
		d   ServiceDetail
		err error
	}

	// Lazy shared dependencies so filtered runs skip unrelated env calls.
	var (
		hostSvcLoaded, hostDetailLoaded bool
		hostSvc                         SvcState
		hostErr                         error
		hostCompleted                   bool
		hostDetail                      ServiceDetail
		hostDetailErr                   error
	)
	ensureHostSvc := func() {
		if hostSvcLoaded {
			return
		}
		hostSvcLoaded = true
		hostRes, ok := withDeadline(doctorCallTimeout, func() svcStateRes {
			st, err := env.ServiceState(ServiceName)
			return svcStateRes{st: st, err: err}
		})
		hostCompleted = ok
		hostSvc, hostErr = hostRes.st, hostRes.err
		if !hostCompleted {
			hostErr = context.DeadlineExceeded
		}
	}
	ensureHostDetail := func() {
		ensureHostSvc()
		if hostDetailLoaded {
			return
		}
		hostDetailLoaded = true
		if hostCompleted && hostErr == nil && hostSvc != SvcNotInstalled {
			dres, dok := withDeadline(doctorCallTimeout, func() svcDetailRes {
				d, err := env.ServiceDetail(ServiceName)
				return svcDetailRes{d: d, err: err}
			})
			if !dok {
				hostDetailErr = context.DeadlineExceeded
			} else {
				hostDetail, hostDetailErr = dres.d, dres.err
			}
		}
	}

	var (
		settingsLoaded  bool
		cfgRes          DoctorConfigResult
		cfgCompleted    bool
		settingsCheck   DoctorCheck
		cfgOK           bool
		cfgAdminSkipped bool
	)
	ensureSettings := func() {
		if settingsLoaded {
			return
		}
		settingsLoaded = true
		cfgRes, cfgCompleted = withDeadline(doctorCallTimeout, func() DoctorConfigResult {
			return env.LoadSettings()
		})
		if !cfgCompleted {
			settingsCheck = timedOutCheck(CheckSettings)
		} else {
			settingsCheck, cfgOK = evalSettings(elevated, cfgRes)
		}
		cfgAdminSkipped = settingsCheck.State == DoctorSkipped && settingsCheck.Reason == DoctorReasonNeedsAdmin
	}

	var (
		sqlSvcLoaded, sqlDetailLoaded bool
		sqlSvc                        SvcState
		sqlErr                        error
		sqlCompleted                  bool
		sqlDetail                     ServiceDetail
		sqlDetailErr                  error
	)
	ensureSQLSvc := func() {
		if sqlSvcLoaded {
			return
		}
		sqlSvcLoaded = true
		sqlRes, ok := withDeadline(doctorCallTimeout, func() svcStateRes {
			st, err := env.ServiceState(SQLServiceName)
			return svcStateRes{st: st, err: err}
		})
		sqlCompleted = ok
		sqlSvc, sqlErr = sqlRes.st, sqlRes.err
		if !sqlCompleted {
			sqlErr = context.DeadlineExceeded
		}
	}
	ensureSQLDetail := func() {
		ensureSQLSvc()
		if sqlDetailLoaded {
			return
		}
		sqlDetailLoaded = true
		if sqlCompleted && sqlErr == nil && sqlSvc != SvcNotInstalled {
			dres, dok := withDeadline(doctorCallTimeout, func() svcDetailRes {
				d, err := env.ServiceDetail(SQLServiceName)
				return svcDetailRes{d: d, err: err}
			})
			if !dok {
				sqlDetailErr = context.DeadlineExceeded
			} else {
				sqlDetail, sqlDetailErr = dres.d, dres.err
			}
		}
	}

	var (
		sqlConfigLoaded    bool
		sqlRun             SQLStatus
		sqlFacts           SQLFacts
		sqlAge             time.Duration
		sqlFound           bool
		sqlStatusTimedOut  bool
		installRec         DoctorSQLInstallRecord
		installRecTimedOut bool
		sqlConfigured      bool
	)
	ensureSQLConfigured := func() {
		if sqlConfigLoaded {
			return
		}
		sqlConfigLoaded = true
		ensureSettings()
		ensureSQLSvc()
		if cfgOK {
			type sqlStatusOut struct {
				st    SQLStatus
				facts SQLFacts
				age   time.Duration
				found bool
			}
			sres, sok := withDeadline(doctorCallTimeout, func() sqlStatusOut {
				st, facts, age, found := env.SQLStatus(cfgRes.Config.Folder, nowUTC)
				return sqlStatusOut{st: st, facts: facts, age: age, found: found}
			})
			if !sok {
				sqlStatusTimedOut = true
			} else {
				sqlRun, sqlFacts, sqlAge, sqlFound = sres.st, sres.facts, sres.age, sres.found
			}
		}
		if elevated && sqlCompleted && sqlErr == nil {
			var ok bool
			installRec, ok = withDeadline(doctorCallTimeout, func() DoctorSQLInstallRecord {
				return env.SQLInstallRecord()
			})
			if !ok {
				installRecTimedOut = true
			}
			// BL-1104: a damaged settings file names no folder, so the marker of a SQL service that started on the last settings that
			// worked is looked for in the folder of the administrator-only install record. Nothing else is taken from there.
			if ok && !cfgOK && sqlSvc == SvcRunning && installRec.Present && installRec.Folder != "" {
				fell, fok := withDeadline(doctorCallTimeout, func() bool {
					st, _, _, _ := env.SQLStatus(installRec.Folder, nowUTC)
					return st.SettingsFallback
				})
				sqlRun.SettingsFallback = fok && fell
			}
		}
		sqlConfigured = isSQLConfigured(sqlSvc, installRec, cfgOK, cfgRes.Config, sqlRun, sqlFacts, sqlFound)
	}

	var (
		recFactsLoaded bool
		recFacts       DoctorRecordingFacts
		recCompleted   bool
	)
	ensureRecordingFacts := func() {
		if recFactsLoaded {
			return
		}
		recFactsLoaded = true
		recFacts, recCompleted = withDeadline(doctorCallTimeout, func() DoctorRecordingFacts {
			return env.RecordingFacts(cfgRes.Config.Folder)
		})
	}

	// 1. elevation
	if need(CheckElevation) {
		if elevated {
			rep.Checks = append(rep.Checks, DoctorCheck{
				ID:    CheckElevation,
				State: DoctorOK,
				Say:   "Running as administrator.",
			})
		} else {
			rep.Checks = append(rep.Checks, checkFromRegistry(CheckElevation, DoctorWarn, DoctorReasonNotElevated, nil))
		}
	}

	// 2. host-service
	if need(CheckHostService) {
		ensureHostDetail()
		if !hostCompleted {
			rep.Checks = append(rep.Checks, checkFromRegistry(CheckHostService, DoctorUnknown, DoctorReasonTimedOut, map[string]any{"service": ServiceName}))
		} else {
			hc := evalHostService(env, elevated, hostSvc, hostErr, hostDetail, hostDetailErr)
			if hc.Reason == DoctorReasonStopped || hc.Reason == DoctorReasonStoppedByPerson {
				// BL-1103: attach stoppedAt/stoppedReason from the manifest without altering state, reason, Say, or Fix.
				ensureSettings()
				if cfgCompleted && cfgOK {
					ensureRecordingFacts()
					if recCompleted && !recFacts.TimedOut && recFacts.FolderExists && recFacts.FolderErr == nil && recFacts.ManifestErr == nil {
						attachStoppedFacts(&hc, recFacts)
					}
				}
			}
			rep.Checks = append(rep.Checks, hc)
		}
	}

	// 3 & 4. recording, then settings (preserving full-pass report order)
	if need(CheckRecording) {
		ensureSettings()
		var recCheck DoctorCheck
		if !cfgCompleted {
			recCheck = unknownOrSkipped(elevated, CheckRecording, DoctorReasonTimedOut, nil)
		} else if !cfgOK {
			recCheck = skippedUnreadableSettings(CheckRecording, cfgAdminSkipped)
		} else {
			ensureHostSvc()
			ensureRecordingFacts()
			recCheck = evalRecordingFromFacts(recFacts, recCompleted, elevated, cfgRes.Config, hostSvc, hostErr, nowUTC)
		}
		rep.Checks = append(rep.Checks, recCheck)
	}
	if need(CheckSettings) {
		ensureSettings()
		rep.Checks = append(rep.Checks, settingsCheck)
	}

	// 5. sql-service
	if need(CheckSQLService) {
		ensureSQLDetail()
		ensureSQLConfigured()
		if !sqlCompleted {
			rep.Checks = append(rep.Checks, timedOutCheck(CheckSQLService))
		} else if sqlErr == nil && !sqlConfigured {
			if elevated || cfgOK {
				rep.Checks = append(rep.Checks, checkFromRegistry(CheckSQLService, DoctorSkipped, DoctorReasonNotConfigured, nil))
			} else {
				rep.Checks = append(rep.Checks, skippedUnreadableSettings(CheckSQLService, cfgAdminSkipped))
			}
		} else {
			rep.Checks = append(rep.Checks, evalSQLService(elevated, sqlSvc, sqlErr, sqlDetail, sqlDetailErr, sqlRun))
		}
	}

	// 6. sql-reader
	if need(CheckSQLReader) {
		ensureSQLConfigured()
		if sqlStatusTimedOut {
			rep.Checks = append(rep.Checks, timedOutCheck(CheckSQLReader))
		} else if sqlErr == nil && !sqlConfigured {
			if elevated || cfgOK {
				rep.Checks = append(rep.Checks, checkFromRegistry(CheckSQLReader, DoctorSkipped, DoctorReasonNotConfigured, nil))
			} else {
				rep.Checks = append(rep.Checks, skippedUnreadableSettings(CheckSQLReader, cfgAdminSkipped))
			}
		} else {
			rep.Checks = append(rep.Checks, evalSQLReader(env, elevated, cfgOK, cfgAdminSkipped, cfgRes.Config.Folder, sqlSvc, sqlErr, sqlRun, sqlFacts, sqlAge, sqlFound, nowUTC))
		}
	}

	// 7. sql-port
	if need(CheckSQLPort) {
		ensureSQLConfigured()
		if !cfgCompleted {
			rep.Checks = append(rep.Checks, timedOutCheck(CheckSQLPort))
		} else if sqlErr == nil && !sqlConfigured {
			if elevated || cfgOK {
				rep.Checks = append(rep.Checks, checkFromRegistry(CheckSQLPort, DoctorSkipped, DoctorReasonNotConfigured, nil))
			} else {
				rep.Checks = append(rep.Checks, skippedUnreadableSettings(CheckSQLPort, cfgAdminSkipped))
			}
		} else {
			everSignedIn := sqlRun.LastOK != nil || sqlFacts.LoginSavedAt != nil
			rep.Checks = append(rep.Checks, evalSQLPort(env, cfgOK, cfgAdminSkipped, cfgRes.Config, everSignedIn))
		}
	}

	// 8. sql-install-record
	if need(CheckSQLInstallRecord) {
		ensureSQLConfigured()
		if installRecTimedOut {
			rep.Checks = append(rep.Checks, timedOutCheck(CheckSQLInstallRecord))
		} else if sqlErr == nil && !sqlConfigured && (elevated || cfgOK) {
			rep.Checks = append(rep.Checks, checkFromRegistry(CheckSQLInstallRecord, DoctorSkipped, DoctorReasonNotConfigured, nil))
		} else {
			rep.Checks = append(rep.Checks, evalSQLInstallRecord(installRec, elevated, sqlSvc, sqlErr, cfgOK, cfgRes))
		}
	}

	// 9. mongo
	if need(CheckMongo) {
		ensureSettings()
		if !cfgCompleted {
			rep.Checks = append(rep.Checks, timedOutCheck(CheckMongo))
		} else {
			rep.Checks = append(rep.Checks, evalMongo(env, cfgOK, cfgAdminSkipped, cfgRes.Config, nowUTC))
		}
	}

	// 10. redis
	if need(CheckRedis) {
		ensureSettings()
		if !cfgCompleted {
			rep.Checks = append(rep.Checks, timedOutCheck(CheckRedis))
		} else {
			rep.Checks = append(rep.Checks, evalRedis(env, cfgOK, cfgAdminSkipped, cfgRes.Config, nowUTC))
		}
	}

	// 11. program-folder-rights
	if need(CheckProgramFolderRights) {
		rep.Checks = append(rep.Checks, evalProgramFolderRights(env, elevated))
	}

	// 12. leftovers
	if need(CheckLeftovers) {
		ensureHostSvc()
		ensureSQLSvc()
		rep.Checks = append(rep.Checks, evalLeftovers(env, elevated, hostSvc, hostErr, sqlSvc, sqlErr))
	}

	for i := range rep.Checks {
		rep.Checks[i].Answer = answerForCheck(rep.Checks[i])
	}
	rep.Verdict = computeVerdict(rep.Checks)

	if sampler, ok := env.(collectionSampleReader); ok && !filtered {
		ensureSettings()
		ci := collectionInput{cfg: cfgRes.Config, cfgOK: cfgCompleted && cfgOK, unconfigured: map[string]bool{}, absent: map[string]bool{}, now: nowUTC}
		for _, c := range rep.Checks {
			notSetUp := c.Reason == DoctorReasonNotConfigured
			switch {
			case c.ID == CheckSQLService && notSetUp:
				ci.unconfigured[ClassSQLService] = true
			case (c.ID == CheckRedis || c.ID == CheckMongo) && c.Reason == MongoWordNotInstalled:
				ci.absent[c.ID] = true
			case c.ID == CheckRedis && notSetUp:
				ci.unconfigured[CheckRedis] = true
			case c.ID == CheckMongo && notSetUp:
				ci.unconfigured[CheckMongo] = true
			case c.ID == CheckHostService && c.Reason == DoctorReasonNotInstalled:
				ci.recorderDown = CollectionNotInstalled
			case c.ID == CheckHostService && (c.Reason == DoctorReasonStopped || c.Reason == DoctorReasonStoppedByPerson):
				ci.recorderDown = CollectionRecorderDown
			case c.ID == CheckRecording && ci.recorderDown == "" && (c.Reason == DoctorReasonNoSamples || c.Reason == DoctorReasonLate || c.Reason == DoctorReasonFolderMissing):
				ci.recorderDown = CollectionNotWriting
			}
		}
		if ci.cfgOK && ci.recorderDown == "" {
			type sampleRes struct {
				s   CollectionEvidence
				err error
			}
			sr, done := withDeadline(doctorCallTimeout, func() sampleRes {
				s, err := sampler.RecentSamples(cfgRes.Config.Folder, nowUTC.Add(-collectionLookback), nowUTC.Add(time.Second))
				return sampleRes{s, err}
			})
			ci.evidence, ci.samplesOK = sr.s, done && sr.err == nil
		}
		rep.Collections = evalCollections(ci)
		if ci.cfgOK {
			if s, done := withDeadline(doctorCallTimeout, func() *AutoSnapshotStatus { return ReadAutoSnapshots(cfgRes.Config) }); done {
				rep.AutoSnapshots = judgeAutoSnapshots(s)
			} else if len(cfgRes.Config.AutoSnapshotOn()) > 0 {
				rep.AutoSnapshots = RebuildAutoDoctor(&DoctorAutoSnapshots{Reason: autoDoctorUnreadable})
			}
		}
	}
	return rep
}

// answerForCheck is the single place a DoctorCheck gets its shared state.Answer. It only suggests a state from
// state.FromDoctorCheck, then builds it with that state's evidence-checked constructor; when the constructor
// refuses for lack of evidence it falls back to state.StaleOrFailed, never to state.Observed. nil means the check
// is healthy or its reason is not one the mapping knows (see FromDoctorCheck for the closed list).
func answerForCheck(c DoctorCheck) *state.Answer {
	s, reason, ok := state.FromDoctorCheck(c.ID, string(c.State), c.Reason)
	if !ok {
		return nil
	}
	var (
		ans state.Answer
		err error
	)
	switch s {
	case state.StateServiceUnavailable:
		ans, err = state.ServiceUnavailable(reason)
	case state.StateInsufficientPermissions:
		// The doctor's own Say/Fix text never names the grant (it points at SSMS or a script to run), so a closed word per
		// dependency stands in, as the SQL coverage entry does; a refused permission must stay insufficient_permissions.
		ans, err = state.InsufficientPermissions(doctorGrantName(c))
	case state.StateDisabled:
		ans, err = state.Disabled(doctorDisabledSetting(c))
	case state.StateStaleOrFailed:
		ans, err = state.StaleOrFailed(doctorAgeSeconds(c), reason)
	default:
		return nil
	}
	if err != nil {
		// Lack of evidence for the suggested state: fall back to stale_or_failed, which only needs a reason.
		ans, err = state.StaleOrFailed(-1, "error")
		if err != nil {
			return nil
		}
	}
	return &ans
}

// doctorGrantName returns the grant name named in this reason's own Say or Fix text, or "" when none is named
// (never a secret, never a password); no entry names one, so a closed word per dependency stands in for it.
func doctorGrantName(c DoctorCheck) string {
	switch c.ID {
	case CheckMongo:
		return "mongo_access"
	case CheckRedis:
		return "redis_access"
	}
	return "sql_grant" // the same closed word the SQL coverage entry uses when it cannot name the grant
}

// doctorDisabledSetting names the setting or self-latch that is off, for the checks state.FromDoctorCheck
// suggests the disabled state for.
func doctorDisabledSetting(c DoctorCheck) string {
	switch c.ID {
	case CheckMongo:
		return "mongo.status"
	case CheckRedis:
		return "redis.info"
	case CheckSQLReader:
		if c.Reason == DoctorReasonTurnedOff {
			return "sql.autoOff"
		}
	}
	return "sql"
}

// doctorAgeSeconds reads the age the check already measured (recording's ageSeconds fact, or the SQL reader's
// status-stale ageMinutes fact) so stale_or_failed carries real evidence when it has it. -1 means no age is known.
func doctorAgeSeconds(c DoctorCheck) int64 {
	if c.Facts == nil {
		return -1
	}
	if v, ok := c.Facts["ageSeconds"].(int); ok {
		return int64(v)
	}
	if v, ok := c.Facts["ageMinutes"].(int); ok {
		return int64(v) * 60
	}
	return -1
}

func isSQLConfigured(sqlSvc SvcState, rec DoctorSQLInstallRecord, cfgOK bool, cfg Config, sqlRun SQLStatus, sqlFacts SQLFacts, sqlFound bool) bool {
	if sqlSvc != SvcNotInstalled || rec.Present || rec.Unreadable || rec.TimedOut {
		return true
	}
	if cfgOK && (cfg.Probe.Port > 0 || cfg.Probe.Instance != "") {
		return true
	}
	if (sqlFound && sqlRun.State != "" && sqlRun.State != "off") || sqlFacts.LoginSavedAt != nil || sqlFacts.SignIn != "" {
		return true
	}
	return false
}

func computeVerdict(checks []DoctorCheck) string {
	hasFail := false
	hasWarn := false
	hasUnknown := false
	for _, c := range checks {
		switch c.State {
		case DoctorFail:
			hasFail = true
		case DoctorWarn:
			hasWarn = true
		case DoctorUnknown:
			hasUnknown = true
		case DoctorSkipped:
			if c.Reason != DoctorReasonNotConfigured && c.Reason != DoctorReasonNeedsAdmin {
				hasUnknown = true
			}
		}
	}
	if hasFail {
		return VerdictFailing
	}
	if hasUnknown {
		return VerdictUnknown
	}
	if hasWarn {
		return VerdictDegraded
	}
	return VerdictHealthy
}

func evalHostService(env DoctorEnv, elevated bool, st SvcState, err error, detail ServiceDetail, detailErr error) DoctorCheck {
	facts := map[string]any{"service": ServiceName}
	if err != nil {
		c := checkFromRegistry(CheckHostService, DoctorUnknown, DoctorReasonStateUnreadable, facts)
		c.Fix = stateUnreadableFix(elevated)
		return c
	}
	facts["state"] = st.String()
	if st == SvcNotInstalled {
		return checkFromRegistry(CheckHostService, DoctorFail, DoctorReasonNotInstalled, facts)
	}
	if detailErr == nil && detail.LooksDeleted(st) {
		facts["markedForDelete"] = true
		return checkFromRegistry(CheckHostService, DoctorWarn, DoctorReasonMarkedForDelete, facts)
	}
	if st == SvcStopped || st == SvcStopPending {
		if detailErr == nil && detail.StartType == "disabled" {
			facts["startType"] = detail.StartType
			return checkFromRegistry(CheckHostService, DoctorFail, DoctorReasonStartDisabled, facts)
		}
		type markerRes struct {
			found bool
			err   error
		}
		mr, completed := withDeadline(doctorCallTimeout, func() markerRes {
			found, merr := env.HasStoppedByPersonMarker()
			return markerRes{found: found, err: merr}
		})
		if !completed || errors.Is(mr.err, context.DeadlineExceeded) {
			return checkFromRegistry(CheckHostService, DoctorUnknown, DoctorReasonTimedOut, facts)
		}
		if mr.found {
			return checkFromRegistry(CheckHostService, DoctorWarn, DoctorReasonStoppedByPerson, facts)
		}
		return checkFromRegistry(CheckHostService, DoctorFail, DoctorReasonStopped, facts)
	}
	if st == SvcStartPending {
		return checkFromRegistry(CheckHostService, DoctorWarn, DoctorReasonStartPending, facts)
	}
	if detailErr != nil {
		if !elevated {
			c := skippedNeedsAdmin(CheckHostService)
			c.Facts = facts
			return c
		}
		c := checkFromRegistry(CheckHostService, DoctorWarn, DoctorReasonStateUnreadable, facts)
		c.Fix = stateUnreadableFix(elevated)
		return c
	}
	facts["startType"] = detail.StartType
	facts["recoveryActions"] = detail.HasRecovery
	facts["nonCrashFailures"] = detail.NonCrashFailures
	if detail.StartType == "disabled" {
		return checkFromRegistry(CheckHostService, DoctorFail, DoctorReasonStartDisabled, facts)
	}
	if !detail.HasRecovery || !detail.NonCrashFailures {
		return checkFromRegistry(CheckHostService, DoctorWarn, DoctorReasonNoRestartOnFailure, facts)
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
		say := "The settings file is present and valid."
		if res.FromPublic {
			say = "The settings file could not be read directly (not running as administrator); using the public settings copy, which is valid."
		}
		return DoctorCheck{
			ID:    CheckSettings,
			State: DoctorOK,
			Say:   say,
			Facts: facts,
		}, true
	}
	switch {
	case errors.Is(res.Err, context.DeadlineExceeded):
		return timedOutCheck(CheckSettings), false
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

func attachStoppedFacts(c *DoctorCheck, f DoctorRecordingFacts) {
	if f.LastRunEnd == nil || f.LastRunEnd.IsZero() {
		return
	}
	if c.Facts == nil {
		c.Facts = map[string]any{}
	}
	c.Facts["stoppedAt"] = f.LastRunEnd.UTC().Format(time.RFC3339)
	if f.LastRunReason != "" {
		c.Facts["stoppedReason"] = f.LastRunReason
	}
}

func evalRecording(env DoctorEnv, elevated bool, cfg Config, hostSvc SvcState, hostErr error, now time.Time) DoctorCheck {
	f, completed := withDeadline(doctorCallTimeout, func() DoctorRecordingFacts {
		return env.RecordingFacts(cfg.Folder)
	})
	return evalRecordingFromFacts(f, completed, elevated, cfg, hostSvc, hostErr, now)
}

func evalRecordingFromFacts(f DoctorRecordingFacts, completed bool, elevated bool, cfg Config, hostSvc SvcState, hostErr error, now time.Time) DoctorCheck {
	if !completed || f.TimedOut {
		return unknownOrSkipped(elevated, CheckRecording, DoctorReasonTimedOut, nil)
	}
	if f.FolderErr != nil {
		if !elevated {
			return skippedNeedsAdmin(CheckRecording)
		}
		return checkFromRegistry(CheckRecording, DoctorSkipped, DoctorReasonUnreadable, nil)
	}
	if !f.FolderExists {
		return checkFromRegistry(CheckRecording, DoctorFail, DoctorReasonFolderMissing, nil)
	}
	if f.ManifestErr != nil {
		var re *ReadError
		switch {
		case errors.Is(f.ManifestErr, context.DeadlineExceeded) || errors.Is(f.ManifestErr, errReadCancelled):
			return unknownOrSkipped(elevated, CheckRecording, DoctorReasonTimedOut, nil)
		case errors.Is(f.ManifestErr, fs.ErrPermission):
			if !elevated {
				return skippedNeedsAdmin(CheckRecording)
			}
			return checkFromRegistry(CheckRecording, DoctorSkipped, DoctorReasonUnreadable, nil)
		case errors.Is(f.ManifestErr, ErrNewerFormat):
			return checkFromRegistry(CheckRecording, DoctorFail, DoctorReasonNewerFormat, nil)
		case errors.Is(f.ManifestErr, fs.ErrNotExist) || (errors.As(f.ManifestErr, &re) && re.Kind == ReadNotFound):
			// No manifest yet -> handled as no-samples below.
		case errors.As(f.ManifestErr, &re) && re.Kind == ReadUnreachable:
			return checkFromRegistry(CheckRecording, DoctorSkipped, DoctorReasonUnreadable, nil)
		default:
			return checkFromRegistry(CheckRecording, DoctorFail, DoctorReasonCorrupt, nil)
		}
	}
	if hostErr != nil {
		c := unknownOrSkipped(elevated, CheckRecording, DoctorReasonStateUnreadable, nil)
		c.Fix = stateUnreadableFix(elevated)
		return c
	}
	if f.Samples == 0 || f.LastSample == nil {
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
	if f.SettingsFallback {
		var facts map[string]any
		if f.SettingsFallbackKind != "" {
			facts = map[string]any{"kind": f.SettingsFallbackKind}
		}
		return checkFromRegistry(CheckRecording, DoctorWarn, DoctorReasonSettingsFallback, facts)
	}
	if f.FreeKnown && f.FreePercent < float64(cfg.MinFreePercent) {
		return checkFromRegistry(CheckRecording, DoctorWarn, DoctorReasonDiskLow, map[string]any{
			"freePercent": f.FreePercent,
			"minPercent":  cfg.MinFreePercent,
		})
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

func evalSQLService(elevated bool, st SvcState, err error, detail ServiceDetail, detailErr error, run SQLStatus) DoctorCheck {
	facts := map[string]any{"service": SQLServiceName}
	if err != nil {
		c := checkFromRegistry(CheckSQLService, DoctorUnknown, DoctorReasonStateUnreadable, facts)
		c.Fix = stateUnreadableFix(elevated)
		return c
	}
	facts["state"] = st.String()
	if st == SvcNotInstalled {
		return checkFromRegistry(CheckSQLService, DoctorFail, DoctorReasonNotInstalled, facts)
	}
	if detailErr == nil && detail.LooksDeleted(st) {
		facts["markedForDelete"] = true
		return checkFromRegistry(CheckSQLService, DoctorWarn, DoctorReasonMarkedForDelete, facts)
	}
	if st == SvcStopped || st == SvcStopPending {
		needsGrant := run.State == "denied" || run.Reason == bbsql.ReasonLogin || run.Reason == bbsql.ReasonRights
		if detailErr == nil && detail.StartType == "disabled" {
			facts["startType"] = detail.StartType
			c := checkFromRegistry(CheckSQLService, DoctorFail, DoctorReasonStartDisabled, facts)
			if needsGrant {
				const grantStep = "Run the grant in SQL Server Management Studio"
				if len(c.Fix) > 0 && strings.Contains(c.Fix[len(c.Fix)-1], "enable-sql") {
					last := c.Fix[len(c.Fix)-1]
					c.Fix = append(append([]string(nil), c.Fix[:len(c.Fix)-1]...), grantStep, last)
				} else {
					c.Fix = append(c.Fix, grantStep, "Run as administrator: unravis-blackbox enable-sql")
				}
			}
			return c
		}
		c := checkFromRegistry(CheckSQLService, DoctorFail, DoctorReasonStopped, facts)
		if needsGrant {
			c.Fix = []string{
				"Run the grant in SQL Server Management Studio",
				"Run as administrator: unravis-blackbox enable-sql",
			}
		}
		return c
	}
	if st == SvcStartPending {
		return checkFromRegistry(CheckSQLService, DoctorWarn, DoctorReasonStartPending, facts)
	}
	if detailErr != nil {
		if !elevated {
			c := skippedNeedsAdmin(CheckSQLService)
			c.Facts = facts
			return c
		}
		c := checkFromRegistry(CheckSQLService, DoctorWarn, DoctorReasonStateUnreadable, facts)
		c.Fix = stateUnreadableFix(elevated)
		return c
	}
	facts["startType"] = detail.StartType
	facts["recoveryActions"] = detail.HasRecovery
	facts["nonCrashFailures"] = detail.NonCrashFailures
	if detail.StartType == "disabled" {
		return checkFromRegistry(CheckSQLService, DoctorFail, DoctorReasonStartDisabled, facts)
	}
	if !detail.HasRecovery || !detail.NonCrashFailures {
		return checkFromRegistry(CheckSQLService, DoctorWarn, DoctorReasonNoRestartOnFailure, facts)
	}
	return DoctorCheck{
		ID:    CheckSQLService,
		State: DoctorOK,
		Say:   "The UnravisBlackboxSql service is installed, running, and configured to restart on failure.",
		Facts: facts,
	}
}

func evalSQLReader(env DoctorEnv, elevated, cfgOK, cfgAdminSkipped bool, folder string, sqlSvc SvcState, sqlErr error, run SQLStatus, _ SQLFacts, age time.Duration, found bool, now time.Time) DoctorCheck {
	if sqlErr != nil {
		c := checkFromRegistry(CheckSQLReader, DoctorSkipped, DoctorReasonStateUnreadable, nil)
		c.Fix = stateUnreadableFix(elevated)
		return c
	}
	if sqlSvc == SvcNotInstalled {
		// Never offer the grant while the SQL service is not installed.
		return checkFromRegistry(CheckSQLReader, DoctorSkipped, DoctorReasonNotInstalled, nil)
	}
	if sqlSvc == SvcStartPending {
		return checkFromRegistry(CheckSQLReader, DoctorWarn, DoctorReasonStartPending, nil)
	}
	if sqlSvc != SvcRunning {
		return checkFromRegistry(CheckSQLReader, DoctorSkipped, DoctorReasonStopped, nil)
	}
	if !cfgOK {
		if run.SettingsFallback {
			return checkFromRegistry(CheckSQLReader, DoctorWarn, DoctorReasonSettingsFallback, map[string]any{"kind": "lkg"})
		}
		return skippedUnreadableSettings(CheckSQLReader, cfgAdminSkipped)
	}

	// Consult persisted latch before the stale check so a latched-off reader reports turned-off.
	if run.State != "auto-off" && run.State != "denied" && run.State != bbsql.StateWaitingGrant {
		type latchRes struct {
			autoOff bool
			err     error
		}
		lres, lok := withDeadline(doctorCallTimeout, func() latchRes {
			autoOff, lerr := env.SQLLatchAutoOff(folder)
			return latchRes{autoOff: autoOff, err: lerr}
		})
		if !lok {
			return timedOutCheck(CheckSQLReader)
		}
		if lres.err != nil && !errors.Is(lres.err, os.ErrNotExist) {
			if errors.Is(lres.err, context.DeadlineExceeded) {
				return timedOutCheck(CheckSQLReader)
			}
			return checkFromRegistry(CheckSQLReader, DoctorUnknown, DoctorReasonUnreadable, nil)
		}
		if lres.err == nil && lres.autoOff {
			run.State = "auto-off"
		}
	}

	if run.State != "auto-off" && run.State != "denied" && (!found || age > 20*time.Minute) {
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

	w := DescribeSQL(sqlSvc, sqlErr, run)
	switch w.State {
	case SQLWordWorking:
		if run.SettingsFallback {
			return checkFromRegistry(CheckSQLReader, DoctorWarn, DoctorReasonSettingsFallback, map[string]any{"kind": "lkg"})
		}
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
		if run.State == "backing-off" {
			reason := DoctorReasonWaiting
			var facts map[string]any
			if run.Reason != "" {
				reason = mapSQLReasonToDoctor(run.Reason, DoctorReasonWaiting)
				facts = map[string]any{"reason": run.Reason}
				if run.Code != "" {
					facts["code"] = run.Code
				}
			}
			if run.Failures >= bbsql.AutoOffFailures {
				if facts == nil {
					facts = map[string]any{}
				}
				facts["failures"] = run.Failures
			}
			c := checkFromRegistry(CheckSQLReader, DoctorWarn, reason, facts)
			if run.Failures >= bbsql.AutoOffFailures {
				c.Say = w.Say
			}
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

// sqlInstanceLister is the part of a DoctorEnv that can say which SQL Server instances this PC has registered.
type sqlInstanceLister interface{ SQLInstances() ([]SQLInstance, error) }

// noLocalSQLServer is true only when the list of instances was read and is empty. Anything else (no way to read it, an error, too slow)
// is false, so the port check still fails.
func noLocalSQLServer(env DoctorEnv) bool {
	l, ok := env.(sqlInstanceLister)
	if !ok {
		return false
	}
	type out struct {
		n   int
		err error
	}
	r, done := withDeadline(doctorCallTimeout, func() out {
		in, err := l.SQLInstances()
		return out{len(in), err}
	})
	return done && r.err == nil && r.n == 0
}

// evalSQLPort checks the port the SQL reader dials. everSignedIn says the reader has worked or had a sign-in saved here before: then a
// silent default port is a failure even when no instance is registered any more.
func evalSQLPort(env DoctorEnv, cfgOK, cfgAdminSkipped bool, cfg Config, everSignedIn bool) DoctorCheck {
	if !cfgOK {
		return skippedUnreadableSettings(CheckSQLPort, cfgAdminSkipped)
	}
	if cfg.Probe.Instance != "" && cfg.Probe.Port == 0 {
		return DoctorCheck{
			ID:    CheckSQLPort,
			State: DoctorOK,
			Say:   "The SQL reader is set to a named SQL Server instance; local port probing is not used.",
			Facts: map[string]any{"instance": cfg.Probe.Instance},
		}
	}
	port := cfg.Probe.Port
	isDefault := port == 0
	if isDefault {
		port = 1433
	}
	facts := map[string]any{"port": port, "default": isDefault}
	dialErr, completed := withDeadline(doctorCallTimeout, func() error {
		return env.DialLocalTCP(port, time.Second)
	})
	if !completed {
		return timedOutCheck(CheckSQLPort)
	}
	if dialErr != nil {
		if isDefault {
			if !everSignedIn && noLocalSQLServer(env) {
				c := checkFromRegistry(CheckSQLPort, DoctorSkipped, DoctorReasonNotConfigured, nil)
				c.Say = "No SQL Server is installed on this PC, so there is no SQL Server to record."
				c.Fix = nil
				return c
			}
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

func evalSQLInstallRecord(rec DoctorSQLInstallRecord, elevated bool, sqlSvc SvcState, sqlErr error, cfgOK bool, cfgRes DoctorConfigResult) DoctorCheck {
	if !elevated {
		return skippedNeedsAdmin(CheckSQLInstallRecord)
	}
	if sqlErr != nil {
		c := checkFromRegistry(CheckSQLInstallRecord, DoctorSkipped, DoctorReasonStateUnreadable, nil)
		c.Fix = stateUnreadableFix(elevated)
		return c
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
	if rec.TimedOut {
		return timedOutCheck(CheckSQLInstallRecord)
	}
	if rec.Unreadable {
		return checkFromRegistry(CheckSQLInstallRecord, DoctorSkipped, DoctorReasonUnreadable, nil)
	}
	if !rec.Present {
		return checkFromRegistry(CheckSQLInstallRecord, DoctorFail, DoctorReasonRecordMissing, nil)
	}
	if cfgOK {
		folderMismatch := rec.Folder != "" && !strings.EqualFold(filepath.Clean(rec.Folder), filepath.Clean(cfgRes.Config.Folder))
		recCfg := filepath.Clean(rec.ConfigPath)
		if abs, err := filepath.Abs(rec.ConfigPath); err == nil {
			recCfg = abs
		}
		resCfg := filepath.Clean(cfgRes.ConfigPath)
		if abs, err := filepath.Abs(cfgRes.ConfigPath); err == nil {
			resCfg = abs
		}
		configMismatch := rec.ConfigPath != "" && cfgRes.ConfigPath != "" && !strings.EqualFold(recCfg, resCfg)
		if folderMismatch || configMismatch {
			return checkFromRegistry(CheckSQLInstallRecord, DoctorFail, DoctorReasonSettingsMismatch, nil)
		}
	}
	if rec.SettingsUnverifiable {
		return checkFromRegistry(CheckSQLInstallRecord, DoctorSkipped, DoctorReasonUnreadable, nil)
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
	cs, explicit := cfg.Collectors["mongo.status"]
	if explicit && cs.On != nil && !*cs.On {
		return checkFromRegistry(CheckMongo, DoctorSkipped, DoctorReasonNotConfigured, nil)
	}
	explicitOn := explicit && cs.On != nil && *cs.On
	type mongoRes struct {
		st  MongoStatus
		err error
	}
	mres, completed := withDeadline(doctorCallTimeout, func() mongoRes {
		st, err := env.MongoStatus(cfg.Folder, now)
		return mongoRes{st: st, err: err}
	})
	if !completed || errors.Is(mres.err, context.DeadlineExceeded) {
		return timedOutCheck(CheckMongo)
	}
	if mres.err != nil {
		return checkFromRegistry(CheckMongo, DoctorSkipped, DoctorReasonStateUnreadable, nil)
	}
	st := mres.st
	w := DescribeMongo(st, now)
	if !explicitOn && (w.State == MongoWordNotInstalled || (w.State == MongoWordUnknown && !st.HasCredential)) {
		return checkFromRegistry(CheckMongo, DoctorSkipped, DoctorReasonNotConfigured, nil)
	}
	switch w.State {
	case MongoOK, MongoWordNoCredentialNeeded:
		return DoctorCheck{ID: CheckMongo, State: DoctorOK, Say: w.Say}
	case MongoWordNotInstalled:
		return checkFromRegistry(CheckMongo, DoctorSkipped, w.State, nil)
	case MongoWordUnknown, MongoWide:
		return checkFromRegistry(CheckMongo, DoctorWarn, w.State, nil)
	default:
		return checkFromRegistry(CheckMongo, DoctorFail, w.State, nil)
	}
}

func evalRedis(env DoctorEnv, cfgOK, cfgAdminSkipped bool, cfg Config, now time.Time) DoctorCheck {
	if !cfgOK {
		return skippedUnreadableSettings(CheckRedis, cfgAdminSkipped)
	}
	cs, explicit := cfg.Collectors["redis.info"]
	if explicit && cs.On != nil && !*cs.On {
		return checkFromRegistry(CheckRedis, DoctorSkipped, DoctorReasonNotConfigured, nil)
	}
	explicitOn := explicit && cs.On != nil && *cs.On
	type redisRes struct {
		st  RedisStatus
		err error
	}
	rres, completed := withDeadline(doctorCallTimeout, func() redisRes {
		st, err := env.RedisStatus(cfg.Folder, now)
		return redisRes{st: st, err: err}
	})
	if !completed || errors.Is(rres.err, context.DeadlineExceeded) {
		return timedOutCheck(CheckRedis)
	}
	if rres.err != nil {
		return checkFromRegistry(CheckRedis, DoctorSkipped, DoctorReasonStateUnreadable, nil)
	}
	st := rres.st
	w := DescribeRedis(st, now)
	if !explicitOn && (w.State == RedisWordNotInstalled || (w.State == RedisWordUnknown && !st.HasCredential)) {
		return checkFromRegistry(CheckRedis, DoctorSkipped, DoctorReasonNotConfigured, nil)
	}
	switch w.State {
	case RedisOK, RedisWordNoPasswordNeeded:
		if w.Encryption == bbredis.TLSModeOff || w.Encryption == bbredis.TLSModeInsecure {
			c := checkFromRegistry(CheckRedis, DoctorWarn, DoctorReasonRedisNotSecured, nil)
			c.Say = w.Say // names the server and what is not protected
			return c
		}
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
	type rightsRes struct {
		res DoctorProgramFolderRights
		err error
	}
	rr, completed := withDeadline(doctorCallTimeout, func() rightsRes {
		res, err := env.ProgramFolderRights()
		return rightsRes{res: res, err: err}
	})
	if !completed {
		return timedOutCheck(CheckProgramFolderRights)
	}
	if rr.err != nil {
		return checkFromRegistry(CheckProgramFolderRights, DoctorSkipped, DoctorReasonUnreadable, nil)
	}
	if len(rr.res.Accounts) > 0 {
		facts := map[string]any{"accounts": rr.res.Accounts}
		if rr.res.UnknownACE {
			facts["unknownACEs"] = true
		}
		c := checkFromRegistry(CheckProgramFolderRights, DoctorWarn, DoctorReasonNamedAccountCanWrite, facts)
		c.Say = fmt.Sprintf("%s can change files in the recorder's program folder, so it could replace the recorder program", strings.Join(rr.res.Accounts, ", "))
		return c
	}
	if rr.res.UnknownACE {
		return checkFromRegistry(CheckProgramFolderRights, DoctorWarn, DoctorReasonUnclassifiedACE, map[string]any{"unknownACEs": true})
	}
	return DoctorCheck{
		ID:    CheckProgramFolderRights,
		State: DoctorOK,
		Say:   "Only SYSTEM, Administrators, and TrustedInstaller can change files in the recorder's program folder.",
	}
}

func evalLeftovers(env DoctorEnv, elevated bool, hostSvc SvcState, hostErr error, sqlSvc SvcState, sqlErr error) DoctorCheck {
	if hostErr != nil || sqlErr != nil {
		c := checkFromRegistry(CheckLeftovers, DoctorSkipped, DoctorReasonStateUnreadable, nil)
		c.Fix = stateUnreadableFix(elevated)
		return c
	}
	if hostSvc == SvcNotInstalled && sqlSvc != SvcNotInstalled {
		return checkFromRegistry(CheckLeftovers, DoctorWarn, DoctorReasonOrphanSQLService, nil)
	}
	if hostSvc == SvcNotInstalled && sqlSvc == SvcNotInstalled {
		lo, completed := withDeadline(doctorCallTimeout, func() DoctorLeftovers {
			return env.Leftovers()
		})
		if !completed || lo.TimedOut {
			return timedOutCheck(CheckLeftovers)
		}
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
