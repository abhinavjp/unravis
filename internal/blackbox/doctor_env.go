package blackbox

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// ServiceDetail is the read-only configuration of a Windows service needed by the doctor.
type ServiceDetail struct {
	StartType        string // "auto", "manual", "disabled", "other"
	HasRecovery      bool   // true if at least one restart recovery action is configured
	NonCrashFailures bool   // true if recovery actions also trigger on non-crash failures
}

// ServiceDetailReader is a small interface implemented by WinService without widening ServiceControl.
type ServiceDetailReader interface {
	ServiceDetail(name string) (ServiceDetail, error)
}

// DoctorConfigResult is the outcome of loading the recorder settings for the doctor.
type DoctorConfigResult struct {
	Config     Config
	ConfigPath string
	FromPublic bool
	Err        error
}

// DoctorRecordingFacts holds the recording folder and manifest facts for the doctor.
type DoctorRecordingFacts struct {
	FolderExists        bool
	FolderWritable      bool
	FolderWritableKnown bool
	FreePercent         float64
	FreeKnown           bool
	Samples             int64
	Gaps                int
	CadenceSeconds      int
	LastSample          *time.Time
	ManifestErr         error
}

// DoctorSQLInstallRecord holds the persisted SQL install record facts for the doctor.
type DoctorSQLInstallRecord struct {
	Present        bool
	Unreadable     bool
	Folder         string
	ConfigPath     string
	SettingsLocked bool
}

// DoctorLeftovers holds leftover artifacts found when the services are not installed.
type DoctorLeftovers struct {
	OrphanSQLRecord bool
	OrphanFiles     bool
}

// DoctorEnv is everything RunDoctor reads from the machine, so tests can use a fake.
// Maximum footprint per RunDoctor call:
//   - 2 service state queries + 2 service detail queries (UnravisBlackbox, UnravisBlackboxSql)
//   - at most 8 file reads (settings or public copy, stopped-by-user marker, manifest, sql-status, sql state.json, mongo-status, redis-status, sql install record)
//   - at most 2 folder/ACL reads (recordings folder stat/free/write-probe, program folder DACL)
//   - at most 1 local TCP dial to 127.0.0.1 with a 1 s timeout
//   - zero loops, zero goroutines left running.
type DoctorEnv interface {
	IsAdmin() bool
	ServiceState(name string) (SvcState, error)
	ServiceDetail(name string) (ServiceDetail, error)
	HasStoppedByPersonMarker() bool
	LoadSettings() DoctorConfigResult
	RecordingFacts(folder string) DoctorRecordingFacts
	SQLStatus(folder string, now time.Time) (SQLStatus, SQLFacts, time.Duration, bool)
	SQLLatchAutoOff(folder string) (bool, error)
	MongoStatus(folder string, now time.Time) MongoStatus
	RedisStatus(folder string, now time.Time) RedisStatus
	DialLocalTCP(port int, timeout time.Duration) error
	SQLInstallRecord() DoctorSQLInstallRecord
	ProgramFolderWriteAccounts() ([]string, error)
	Leftovers() DoctorLeftovers
}

// OSDoctorEnv is the real machine implementation of DoctorEnv.
// Platform-specific methods (IsAdmin, ServiceState, ServiceDetail, ProgramFolderWriteAccounts)
// live in doctor_env_windows.go and doctor_env_other.go.
type OSDoctorEnv struct {
	ConfigPath string
	Svc        ServiceControl
	DetailSvc  ServiceDetailReader
	Disk       DiskSpace
}

// NewOSDoctorEnv constructs an OSDoctorEnv for the given optional configPath.
func NewOSDoctorEnv(configPath string) *OSDoctorEnv {
	return &OSDoctorEnv{
		ConfigPath: configPath,
		Svc:        WinService{},
		DetailSvc:  WinService{},
		Disk:       OSDisk{},
	}
}

func (e *OSDoctorEnv) progDir() string {
	dir, err := OSEnv{}.ProgramDir()
	if err != nil {
		return ""
	}
	return dir
}

// HasStoppedByPersonMarker reports whether the stopped-by-user marker exists in the program folder.
func (e *OSDoctorEnv) HasStoppedByPersonMarker() bool {
	dir := e.progDir()
	if dir == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(dir, StoppedByUserMarkerName))
	return err == nil
}

// LoadSettings reads the active blackbox.json, falling back to the public settings copy when
// the admin-only file is unreadable to a non-administrator.
func (e *OSDoctorEnv) LoadSettings() DoctorConfigResult {
	path := e.ConfigPath
	if path == "" {
		if dir := e.progDir(); dir != "" {
			path = filepath.Join(dir, ConfigFileName)
		} else {
			path = ConfigFileName
		}
	}
	cfg, err := LoadConfig(path)
	if err == nil {
		return DoctorConfigResult{Config: cfg, ConfigPath: path}
	}
	if !e.IsAdmin() {
		if pub := PublicConfigPath(); pub != "" {
			if pcfg, perr := LoadConfig(pub); perr == nil {
				return DoctorConfigResult{Config: pcfg, ConfigPath: path, FromPublic: true}
			}
		}
	}
	return DoctorConfigResult{ConfigPath: path, Err: err}
}

// RecordingFacts reads the recordings folder existence, writability, free space and manifest.
func (e *OSDoctorEnv) RecordingFacts(folder string) DoctorRecordingFacts {
	var f DoctorRecordingFacts
	if folder == "" {
		return f
	}
	info, err := os.Stat(folder)
	if err != nil || !info.IsDir() {
		return f
	}
	f.FolderExists = true
	if e.IsAdmin() {
		f.FolderWritableKnown = true
		f.FolderWritable = OSEnv{}.FolderWritable(folder) == nil
	}
	if e.Disk != nil {
		if di, derr := e.Disk.Free(folder); derr == nil && di.Total > 0 {
			f.FreePercent, f.FreeKnown = di.FreePercent(), true
		}
	}
	mr, merr := NewFolderSource(Location{Kind: LocFolder, Path: folder}).Manifest(context.Background())
	if merr != nil {
		f.ManifestErr = merr
		return f
	}
	f.Samples = int64(mr.Manifest.SampleCount())
	f.Gaps = len(mr.Manifest.Gaps)
	f.CadenceSeconds = mr.Manifest.CadenceSeconds()
	f.LastSample = mr.Manifest.LastSample
	return f
}

// SQLStatus reads the public SQL status file (and runner file fallback) and reports its age.
func (e *OSDoctorEnv) SQLStatus(folder string, now time.Time) (SQLStatus, SQLFacts, time.Duration, bool) {
	if folder == "" {
		return SQLStatus{}, SQLFacts{}, 0, false
	}
	if pub, ok := ReadSQLPublic(folder, now); ok {
		age := now.Sub(pub.WrittenAt)
		if age < 0 {
			age = 0
		}
		st := SQLStatus{
			Enabled:  pub.State == "on" || pub.State == "backing-off",
			State:    pub.State,
			LastOK:   pub.LastOK,
			Failures: pub.Failures,
			Reason:   pub.Reason,
			Code:     pub.Code,
			FailedAt: pub.FailedAt,
		}
		return st, SQLFacts{SignIn: pub.SignIn, LoginSavedAt: pub.LoginSavedAt}, age, true
	}
	st, facts := ReadSQLStatusFacts(folder, now)
	return st, facts, 0, st.State != "" && st.State != "off"
}

// SQLLatchAutoOff reads the persisted SQL latch state file when accessible.
func (e *OSDoctorEnv) SQLLatchAutoOff(folder string) (bool, error) {
	if folder == "" {
		return false, os.ErrNotExist
	}
	st, err := bbsql.Load(bbsql.StatePath(folder))
	if err != nil {
		return false, err
	}
	return st.AutoOff, nil
}

// MongoStatus reads the public Mongo status file.
func (e *OSDoctorEnv) MongoStatus(folder string, now time.Time) MongoStatus {
	if folder == "" {
		return MongoStatus{State: MongoWordUnknown}
	}
	return ReadMongoStatus(folder, now)
}

// RedisStatus reads the public Redis status file.
func (e *OSDoctorEnv) RedisStatus(folder string, now time.Time) RedisStatus {
	if folder == "" {
		return RedisStatus{State: RedisWordUnknown}
	}
	return ReadRedisStatus(folder, now)
}

// DialLocalTCP performs a single loopback TCP dial to 127.0.0.1:port with the given timeout.
func (e *OSDoctorEnv) DialLocalTCP(port int, timeout time.Duration) error {
	if port <= 0 || port > 65535 {
		return errors.New("invalid port")
	}
	if timeout <= 0 || timeout > time.Second {
		timeout = time.Second
	}
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), timeout)
	if err != nil {
		return err
	}
	_ = conn.Close()
	return nil
}

// SQLInstallRecord reads the SQL install record and checks whether the settings file is admin-locked.
func (e *OSDoctorEnv) SQLInstallRecord() DoctorSQLInstallRecord {
	dir := e.progDir()
	if dir == "" {
		return DoctorSQLInstallRecord{Unreadable: true}
	}
	rec, err := readSQLInstallRecord(sqlInstallMarkerPath(dir))
	if err != nil {
		if os.IsNotExist(err) {
			return DoctorSQLInstallRecord{Present: false}
		}
		return DoctorSQLInstallRecord{Unreadable: true}
	}
	locked := true
	if rec.Config != "" {
		if verr := (OSEnv{}).VerifySettingsFileForStart(rec.Config); verr != nil {
			locked = false
		}
	}
	return DoctorSQLInstallRecord{
		Present:        true,
		Folder:         rec.Folder,
		ConfigPath:     rec.Config,
		SettingsLocked: locked,
	}
}

// Leftovers checks for an orphan SQL install record or leftover files when services are absent.
func (e *OSDoctorEnv) Leftovers() DoctorLeftovers {
	var out DoctorLeftovers
	dir := e.progDir()
	if dir == "" {
		return out
	}
	if _, err := os.Stat(sqlInstallMarkerPath(dir)); err == nil {
		out.OrphanSQLRecord = true
	}
	if _, err := os.Stat(filepath.Join(dir, ConfigFileName)); err == nil {
		out.OrphanFiles = true
	}
	return out
}
