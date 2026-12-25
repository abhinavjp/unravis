package blackbox

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// ServiceDetail is the read-only configuration of a Windows service needed by the doctor.
type ServiceDetail struct {
	StartType        string // "auto", "manual", "disabled", "other"
	HasRecovery      bool   // true if at least one restart recovery action is configured
	NonCrashFailures bool   // true if recovery actions also trigger on non-crash failures
	MarkedForDelete  bool   // true if Windows returned ERROR_SERVICE_MARKED_FOR_DELETE (1072)
}

const errServiceMarkedForDelete = syscall.Errno(1072)

// LooksDeleted says whether the service was deleted while it was running. Windows answers a read of such a service either with error 1072 or,
// as the hosted reliability run showed (R07b), with a normal read whose start type is Disabled while the service is still Running.
// A running service that is Disabled is not a state the installer ever makes, so it is reported as deleted-while-running.
func (d ServiceDetail) LooksDeleted(st SvcState) bool {
	return d.MarkedForDelete || (st == SvcRunning && d.StartType == "disabled")
}

// detailFromConfigErr maps Windows ERROR_SERVICE_MARKED_FOR_DELETE (1072) from
// QueryServiceConfig or recovery-actions reads to MarkedForDelete.
func detailFromConfigErr(err error) (ServiceDetail, error) {
	if errors.Is(err, errServiceMarkedForDelete) {
		return ServiceDetail{MarkedForDelete: true}, nil
	}
	return ServiceDetail{}, err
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
	FolderExists         bool
	FolderErr            error
	FreePercent          float64
	FreeKnown            bool
	Samples              int64
	Gaps                 int
	CadenceSeconds       int
	LastSample           *time.Time
	LastRunEnd           *time.Time
	LastRunReason        string
	SettingsFallback     bool
	SettingsFallbackKind string
	ManifestErr          error
	TimedOut             bool
}

// DoctorProgramFolderRights holds the classified write accounts and unknown-ACE flag for the program folder.
type DoctorProgramFolderRights struct {
	Accounts   []string
	UnknownACE bool
}

// DoctorSQLInstallRecord holds the persisted SQL install record facts for the doctor.
type DoctorSQLInstallRecord struct {
	Present              bool
	Unreadable           bool
	TimedOut             bool
	Folder               string
	ConfigPath           string
	SettingsLocked       bool
	SettingsUnverifiable bool
}

// DoctorLeftovers holds leftover artifacts found when the services are not installed.
type DoctorLeftovers struct {
	OrphanSQLRecord bool
	OrphanFiles     bool
	TimedOut        bool
}

// DoctorEnv is everything RunDoctor reads from the machine, so tests can use a fake.
// Maximum footprint per RunDoctor call:
//   - 2 service state queries + 2 service detail queries (UnravisBlackbox, UnravisBlackboxSql)
//   - at most 8 file reads (settings or public copy, stopped-by-user marker, manifest, sql-status, sql state.json, mongo-status, redis-status, sql install record)
//   - at most 2 folder/ACL reads (recordings folder stat/free, program folder DACL)
//   - at most 1 local TCP dial to 127.0.0.1 with a 1 s timeout
//   - zero loops, zero goroutines left running.
type DoctorEnv interface {
	IsAdmin() bool
	ServiceState(name string) (SvcState, error)
	ServiceDetail(name string) (ServiceDetail, error)
	HasStoppedByPersonMarker() (bool, error)
	LoadSettings() DoctorConfigResult
	RecordingFacts(folder string) DoctorRecordingFacts
	SQLStatus(folder string, now time.Time) (SQLStatus, SQLFacts, time.Duration, bool)
	SQLLatchAutoOff(folder string) (bool, error)
	MongoStatus(folder string, now time.Time) (MongoStatus, error)
	RedisStatus(folder string, now time.Time) (RedisStatus, error)
	DialLocalTCP(port int, timeout time.Duration) error
	SQLInstallRecord() DoctorSQLInstallRecord
	ProgramFolderRights() (DoctorProgramFolderRights, error)
	Leftovers() DoctorLeftovers
}

// OSDoctorEnv is the real machine implementation of DoctorEnv.
// Platform-specific methods (IsAdmin, ServiceState, ServiceDetail, ProgramFolderWriteAccounts)
// live in doctor_env_windows.go and doctor_env_other.go.
type OSDoctorEnv struct {
	// ProgramFolder, when set, is used in place of %ProgramFiles%\Unravis Blackbox, so a reader need not trust its environment.
	ProgramFolder string
	ConfigPath    string
	Svc           ServiceControl
	DetailSvc     ServiceDetailReader
	Disk          DiskSpace
	Timeout       time.Duration
}

const defaultDoctorCallTimeout = 2 * time.Second

func (e *OSDoctorEnv) callTimeout() time.Duration {
	if e != nil && e.Timeout > 0 {
		return e.Timeout
	}
	return defaultDoctorCallTimeout
}

// withDeadline runs fn in a goroutine and waits up to d for its result.
// The buffered channel ensures fn never blocks if it finishes after d.
func withDeadline[T any](d time.Duration, fn func() T) (T, bool) {
	if d <= 0 {
		d = defaultDoctorCallTimeout
	}
	ch := make(chan T, 1)
	go func() {
		ch <- fn()
	}()
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case v := <-ch:
		return v, true
	case <-timer.C:
		var zero T
		return zero, false
	}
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
	if e.ProgramFolder != "" {
		return e.ProgramFolder
	}
	dir, err := OSEnv{}.ProgramDir()
	if err != nil {
		return ""
	}
	return dir
}

// HasStoppedByPersonMarker reports whether the stopped-by-user marker exists in the program folder.
func (e *OSDoctorEnv) HasStoppedByPersonMarker() (bool, error) {
	dir := e.progDir()
	if dir == "" {
		return false, errors.New("program folder unknown")
	}
	type markerRes struct {
		found bool
		err   error
	}
	res, completed := withDeadline(e.callTimeout(), func() markerRes {
		_, err := os.Stat(filepath.Join(dir, StoppedByUserMarkerName))
		if err == nil {
			return markerRes{found: true}
		}
		if errors.Is(err, fs.ErrNotExist) {
			return markerRes{found: false}
		}
		return markerRes{err: err}
	})
	if !completed {
		return false, context.DeadlineExceeded
	}
	return res.found, res.err
}

// LoadSettings reads the active blackbox.json, falling back to the public settings copy when
// the admin-only file is unreadable to a non-administrator.
func (e *OSDoctorEnv) LoadSettings() DoctorConfigResult {
	path := e.ConfigPath
	if path == "" {
		if dir := e.progDir(); dir != "" {
			path = filepath.Join(dir, ConfigFileName)
		} else {
			return DoctorConfigResult{Err: os.ErrNotExist}
		}
	}
	res, completed := withDeadline(e.callTimeout(), func() DoctorConfigResult {
		cfg, err := LoadConfig(path)
		if err == nil {
			return DoctorConfigResult{Config: cfg, ConfigPath: path}
		}
		if !e.IsAdmin() && !errors.Is(err, fs.ErrNotExist) {
			if pub := TrustedPublicConfigPath(); pub != "" {
				if pcfg, perr := LoadConfig(pub); perr == nil {
					return DoctorConfigResult{Config: pcfg, ConfigPath: path, FromPublic: true}
				}
			}
		}
		return DoctorConfigResult{ConfigPath: path, Err: err}
	})
	if !completed {
		return DoctorConfigResult{ConfigPath: path, Err: context.DeadlineExceeded}
	}
	return res
}

// RecordingFacts reads the recordings folder existence, free space and manifest without writing.
func (e *OSDoctorEnv) RecordingFacts(folder string) DoctorRecordingFacts {
	var f DoctorRecordingFacts
	if folder == "" {
		return f
	}
	type statRes struct {
		info os.FileInfo
		err  error
	}
	sr, completed := withDeadline(e.callTimeout(), func() statRes {
		info, err := os.Stat(folder)
		return statRes{info: info, err: err}
	})
	if !completed {
		f.TimedOut = true
		return f
	}
	if sr.err != nil {
		if !errors.Is(sr.err, fs.ErrNotExist) {
			f.FolderErr = sr.err
		}
		return f
	}
	if !sr.info.IsDir() {
		return f
	}
	f.FolderExists = true
	if e.Disk != nil {
		type diskRes struct {
			di  DiskInfo
			err error
		}
		dr, dok := withDeadline(e.callTimeout(), func() diskRes {
			di, derr := e.Disk.Free(folder)
			return diskRes{di: di, err: derr}
		})
		if !dok {
			f.TimedOut = true
			return f
		}
		if dr.err == nil && dr.di.Total > 0 {
			f.FreePercent, f.FreeKnown = dr.di.FreePercent(), true
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), e.callTimeout())
	defer cancel()
	mr, merr := NewFolderSource(Location{Kind: LocFolder, Path: folder}).Manifest(ctx)
	if merr != nil {
		if errors.Is(merr, context.DeadlineExceeded) || errors.Is(merr, errReadCancelled) {
			f.TimedOut = true
		}
		f.ManifestErr = merr
		return f
	}
	f.Samples = int64(mr.Manifest.SampleCount())
	f.Gaps = len(mr.Manifest.Gaps)
	f.CadenceSeconds = mr.Manifest.CadenceSeconds()
	f.LastSample = mr.Manifest.LastSample
	f.SettingsFallback, f.SettingsFallbackKind = activeSettingsFallback(mr.Manifest)
	if run, ok := mr.Manifest.LatestRun(); ok {
		if run.Stop != nil && !run.Stop.IsZero() {
			t := run.Stop.UTC()
			f.LastRunEnd = &t
		}
		f.LastRunReason = run.Reason
	}
	return f
}

var knownSettingsFallbackKinds = []string{"lkg", "bak", "this-pc", "defaults"}

// activeSettingsFallback reports whether the manifest has a settings-fallback
// event at or after the latest run entry's start time (BL-1104).
func activeSettingsFallback(m Manifest) (bool, string) {
	var latestRunStart time.Time
	for _, r := range m.Runs {
		if r.Start.After(latestRunStart) {
			latestRunStart = r.Start
		}
	}
	for i := len(m.Events) - 1; i >= 0; i-- {
		ev := m.Events[i]
		if ev.Kind != EventSettingsFallback {
			continue
		}
		if !latestRunStart.IsZero() && ev.T.Before(latestRunStart) {
			continue
		}
		return true, settingsFallbackKindFromDetail(ev.Detail)
	}
	return false, ""
}

func settingsFallbackKindFromDetail(detail string) string {
	if detail == "" {
		return ""
	}
	for _, k := range knownSettingsFallbackKinds {
		if detail == SettingsFallbackDetail(k) {
			return k
		}
	}
	return ""
}

// SQLStatus reads the public SQL status file (and runner file fallback) and reports its age.
func (e *OSDoctorEnv) SQLStatus(folder string, now time.Time) (SQLStatus, SQLFacts, time.Duration, bool) {
	if folder == "" {
		return SQLStatus{}, SQLFacts{}, 0, false
	}
	type sqlRes struct {
		st    SQLStatus
		facts SQLFacts
		age   time.Duration
		found bool
	}
	res, completed := withDeadline(e.callTimeout(), func() sqlRes {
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

				SettingsFallback: SQLSettingsFellBack(folder),
			}
			return sqlRes{st: st, facts: SQLFacts{SignIn: pub.SignIn, LoginSavedAt: pub.LoginSavedAt}, age: age, found: true}
		}
		st, facts := ReadSQLStatusFacts(folder, now)
		return sqlRes{st: st, facts: facts, found: st.State != "" && st.State != "off"}
	})
	if !completed {
		return SQLStatus{}, SQLFacts{}, 0, false
	}
	return res.st, res.facts, res.age, res.found
}

// SQLLatchAutoOff reads the persisted SQL latch state file when accessible.
func (e *OSDoctorEnv) SQLLatchAutoOff(folder string) (bool, error) {
	if folder == "" {
		return false, os.ErrNotExist
	}
	type latchRes struct {
		autoOff bool
		err     error
	}
	res, completed := withDeadline(e.callTimeout(), func() latchRes {
		st, err := bbsql.Load(bbsql.StatePath(folder))
		if err != nil {
			return latchRes{err: err}
		}
		return latchRes{autoOff: st.AutoOff}
	})
	if !completed {
		return false, context.DeadlineExceeded
	}
	return res.autoOff, res.err
}

// MongoStatus reads the public Mongo status file.
func (e *OSDoctorEnv) MongoStatus(folder string, now time.Time) (MongoStatus, error) {
	if folder == "" {
		return MongoStatus{State: MongoWordUnknown}, nil
	}
	st, completed := withDeadline(e.callTimeout(), func() MongoStatus {
		return ReadMongoStatus(folder, now)
	})
	if !completed {
		return MongoStatus{State: MongoWordUnknown}, context.DeadlineExceeded
	}
	return st, nil
}

// RedisStatus reads the public Redis status file.
func (e *OSDoctorEnv) RedisStatus(folder string, now time.Time) (RedisStatus, error) {
	if folder == "" {
		return RedisStatus{State: RedisWordUnknown}, nil
	}
	st, completed := withDeadline(e.callTimeout(), func() RedisStatus {
		return ReadRedisStatus(folder, now)
	})
	if !completed {
		return RedisStatus{State: RedisWordUnknown}, context.DeadlineExceeded
	}
	return st, nil
}

// SQLInstances lists the SQL Server instances registered on this PC (the Windows registry; empty elsewhere).
func (e *OSDoctorEnv) SQLInstances() ([]SQLInstance, error) { return NewSQLPortSource().Instances() }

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
	res, completed := withDeadline(e.callTimeout(), func() DoctorSQLInstallRecord {
		rec, err := readSQLInstallRecord(sqlInstallMarkerPath(dir))
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return DoctorSQLInstallRecord{Present: false}
			}
			return DoctorSQLInstallRecord{Unreadable: true}
		}
		locked := true
		unverifiable := false
		if rec.Config == "" {
			locked = false
			unverifiable = true
		} else if verr := (OSEnv{}).VerifySettingsFileForStart(rec.Config); verr != nil {
			if errors.Is(verr, fs.ErrNotExist) || errors.Is(verr, fs.ErrPermission) {
				locked = false
				unverifiable = true
			} else {
				locked = false
			}
		}
		return DoctorSQLInstallRecord{
			Present:              true,
			Folder:               rec.Folder,
			ConfigPath:           rec.Config,
			SettingsLocked:       locked,
			SettingsUnverifiable: unverifiable,
		}
	})
	if !completed {
		return DoctorSQLInstallRecord{TimedOut: true}
	}
	return res
}

// Leftovers checks for an orphan SQL install record or leftover files when services are absent.
func (e *OSDoctorEnv) Leftovers() DoctorLeftovers {
	dir := e.progDir()
	if dir == "" {
		return DoctorLeftovers{}
	}
	res, completed := withDeadline(e.callTimeout(), func() DoctorLeftovers {
		var out DoctorLeftovers
		if _, err := os.Stat(sqlInstallMarkerPath(dir)); err == nil {
			out.OrphanSQLRecord = true
		}
		if _, err := os.Stat(filepath.Join(dir, ConfigFileName)); err == nil {
			out.OrphanFiles = true
		}
		return out
	})
	if !completed {
		return DoctorLeftovers{TimedOut: true}
	}
	return res
}
