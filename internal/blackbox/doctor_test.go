package blackbox

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

type fakeDoctorEnv struct {
	admin         bool
	svcState      map[string]SvcState
	svcErr        map[string]error
	svcDetail     map[string]ServiceDetail
	svcDetailErr  map[string]error
	stoppedMarker bool
	settings      DoctorConfigResult
	recording     DoctorRecordingFacts
	sqlStatus     SQLStatus
	sqlFacts      SQLFacts
	sqlAge        time.Duration
	sqlFound      bool
	sqlAutoOff    bool
	sqlAutoOffErr error
	mongoStatus   MongoStatus
	redisStatus   RedisStatus
	dialErr       error
	dialedPort    int
	installRec    DoctorSQLInstallRecord
	progRights    []string
	progRightsErr error
	leftovers     DoctorLeftovers
}

func healthyFakeDoctorEnv(now time.Time) *fakeDoctorEnv {
	cfg := Default()
	cfg.Name = "prod-box"
	cfg.Folder = `D:\UnravisBlackbox`
	cfg.Probe.Port = 1655
	last := now.Add(-5 * time.Second)
	return &fakeDoctorEnv{
		admin: true,
		svcState: map[string]SvcState{
			ServiceName:    SvcRunning,
			SQLServiceName: SvcRunning,
		},
		svcDetail: map[string]ServiceDetail{
			ServiceName:    {StartType: "auto", HasRecovery: true, NonCrashFailures: true},
			SQLServiceName: {StartType: "auto", HasRecovery: true, NonCrashFailures: true},
		},
		settings: DoctorConfigResult{
			Config:     cfg,
			ConfigPath: `C:\Program Files\Unravis Blackbox\blackbox.json`,
		},
		recording: DoctorRecordingFacts{
			FolderExists:        true,
			FolderWritable:      true,
			FolderWritableKnown: true,
			FreePercent:         50,
			FreeKnown:           true,
			Samples:             100,
			Gaps:                0,
			CadenceSeconds:      15,
			LastSample:          &last,
		},
		sqlStatus: SQLStatus{
			Enabled: true,
			State:   "on",
			LastOK:  &last,
		},
		sqlAge:   time.Minute,
		sqlFound: true,
		mongoStatus: MongoStatus{
			State:         MongoOK,
			HasCredential: true,
		},
		redisStatus: RedisStatus{
			State:         RedisOK,
			HasCredential: true,
		},
		installRec: DoctorSQLInstallRecord{
			Present:        true,
			Folder:         cfg.Folder,
			ConfigPath:     `C:\Program Files\Unravis Blackbox\blackbox.json`,
			SettingsLocked: true,
		},
	}
}

func (f *fakeDoctorEnv) IsAdmin() bool { return f.admin }
func (f *fakeDoctorEnv) ServiceState(name string) (SvcState, error) {
	if err := f.svcErr[name]; err != nil {
		return SvcNotInstalled, err
	}
	return f.svcState[name], nil
}
func (f *fakeDoctorEnv) ServiceDetail(name string) (ServiceDetail, error) {
	if err := f.svcDetailErr[name]; err != nil {
		return ServiceDetail{}, err
	}
	return f.svcDetail[name], nil
}
func (f *fakeDoctorEnv) HasStoppedByPersonMarker() bool   { return f.stoppedMarker }
func (f *fakeDoctorEnv) LoadSettings() DoctorConfigResult { return f.settings }
func (f *fakeDoctorEnv) RecordingFacts(string) DoctorRecordingFacts {
	return f.recording
}
func (f *fakeDoctorEnv) SQLStatus(string, time.Time) (SQLStatus, SQLFacts, time.Duration, bool) {
	return f.sqlStatus, f.sqlFacts, f.sqlAge, f.sqlFound
}
func (f *fakeDoctorEnv) SQLLatchAutoOff(string) (bool, error) {
	return f.sqlAutoOff, f.sqlAutoOffErr
}
func (f *fakeDoctorEnv) MongoStatus(string, time.Time) MongoStatus { return f.mongoStatus }
func (f *fakeDoctorEnv) RedisStatus(string, time.Time) RedisStatus { return f.redisStatus }
func (f *fakeDoctorEnv) DialLocalTCP(port int, _ time.Duration) error {
	f.dialedPort = port
	return f.dialErr
}
func (f *fakeDoctorEnv) SQLInstallRecord() DoctorSQLInstallRecord { return f.installRec }
func (f *fakeDoctorEnv) ProgramFolderWriteAccounts() ([]string, error) {
	return f.progRights, f.progRightsErr
}
func (f *fakeDoctorEnv) Leftovers() DoctorLeftovers { return f.leftovers }

func findCheck(t *testing.T, rep DoctorReport, id string) DoctorCheck {
	t.Helper()
	for _, c := range rep.Checks {
		if c.ID == id {
			return c
		}
	}
	t.Fatalf("missing check %q in report", id)
	return DoctorCheck{}
}

func TestDoctorHealthyReport(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	env := healthyFakeDoctorEnv(now)
	rep := RunDoctor(env, now)
	if rep.Verdict != VerdictHealthy {
		t.Fatalf("verdict = %q, want %q", rep.Verdict, VerdictHealthy)
	}
	if len(rep.Checks) != 12 {
		t.Fatalf("checks len = %d, want 12", len(rep.Checks))
	}
	for _, c := range rep.Checks {
		if c.State != DoctorOK {
			t.Errorf("check %s state = %q (%s), want ok", c.ID, c.State, c.Reason)
		}
	}
}

func TestDoctorClosedReasonRegistryRules(t *testing.T) {
	// Every reason constant per check must appear in doctorReasonRegistry.
	expected := map[string][]string{
		CheckElevation: {DoctorReasonNotElevated},
		CheckHostService: {
			DoctorReasonNotInstalled, DoctorReasonStopped, DoctorReasonStoppedByPerson,
			DoctorReasonStartDisabled, DoctorReasonNoRestartOnFailure, DoctorReasonStateUnreadable,
		},
		CheckRecording: {
			DoctorReasonNoSamples, DoctorReasonLate, DoctorReasonFolderMissing,
			DoctorReasonFolderNotWritable, DoctorReasonDiskLow, DoctorReasonGaps,
		},
		CheckSettings: {
			DoctorReasonUnreadable, DoctorReasonInvalid, DoctorReasonNewerFormat, DoctorReasonMissing,
		},
		CheckSQLService: {
			DoctorReasonNotInstalled, DoctorReasonStopped, DoctorReasonStartDisabled,
			DoctorReasonNoRestartOnFailure, DoctorReasonStateUnreadable,
		},
		CheckSQLReader: {
			DoctorReasonTurnedOff, DoctorReasonDenied, DoctorReasonWaiting, DoctorReasonStatusStale,
			DoctorReasonConnect, DoctorReasonTLS, DoctorReasonLogin, DoctorReasonTimeout,
			DoctorReasonQuery, DoctorReasonRights, DoctorReasonDiskLow, DoctorReasonOther,
		},
		CheckSQLPort: {
			DoctorReasonPortNotSet, DoctorReasonNothingListening, DoctorReasonInstanceNamed,
		},
		CheckSQLInstallRecord: {
			DoctorReasonRecordMissing, DoctorReasonSettingsMismatch, DoctorReasonSettingsNotLocked,
		},
		CheckMongo: {
			DoctorReasonNotConfigured, MongoCredentialNeeded, MongoAuthRefused, MongoDown,
			MongoNotTrusted, MongoWide, MongoDenied, MongoWordNotInstalled, MongoWordUnknown,
		},
		CheckRedis: {
			DoctorReasonNotConfigured, RedisPasswordNeeded, RedisPasswordRefused, RedisDown,
			RedisNotTrusted, RedisDenied, RedisWordTooOldForUser, RedisWordNotInstalled, RedisWordUnknown,
		},
		CheckProgramFolderRights: {DoctorReasonNamedAccountCanWrite},
		CheckLeftovers:           {DoctorReasonOrphanSQLService, DoctorReasonOrphanFiles},
	}

	seen := map[string]bool{}
	for _, e := range doctorReasonRegistry {
		key := e.CheckID + ":" + e.Reason
		if seen[key] {
			t.Errorf("duplicate registry entry %s", key)
		}
		seen[key] = true
		if strings.TrimSpace(e.Say) == "" {
			t.Errorf("%s has empty Say", key)
		}
		if strings.Contains(strings.ToLower(e.Say), "could not be completed") {
			t.Errorf("%s Say contains forbidden generic phrase: %q", key, e.Say)
		}
		if len(e.Fix) == 0 {
			t.Errorf("%s has no Fix steps", key)
		}
		for _, step := range e.Fix {
			if strings.Contains(step, "sc.exe") || strings.Contains(step, "install-sql") ||
				strings.Contains(step, "enable-sql") || strings.Contains(step, "remove-sql") ||
				strings.Contains(step, "config set") || strings.Contains(step, "unravis-blackbox") {
				if !strings.HasPrefix(step, "unravis-blackbox ") && !strings.Contains(step, "Run as administrator:") {
					t.Errorf("%s command fix step %q must start with 'unravis-blackbox ' or say 'Run as administrator:'", key, step)
				}
			}
		}
	}

	for checkID, reasons := range expected {
		for _, r := range reasons {
			if !seen[checkID+":"+r] {
				t.Errorf("reason %s:%s is missing from doctorReasonRegistry", checkID, r)
			}
		}
	}
}

func TestDoctorNotElevatedSkipsAdminChecksAndUsesPublicSettings(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	env := healthyFakeDoctorEnv(now)
	env.admin = false
	env.settings.FromPublic = true

	rep := RunDoctor(env, now)
	if rep.Elevated {
		t.Fatal("expected elevated=false")
	}
	if rep.Verdict != VerdictDegraded {
		t.Fatalf("verdict = %q, want degraded", rep.Verdict)
	}
	elev := findCheck(t, rep, CheckElevation)
	if elev.State != DoctorWarn || elev.Reason != DoctorReasonNotElevated {
		t.Fatalf("elevation = %+v", elev)
	}
	for _, id := range []string{CheckSQLInstallRecord, CheckProgramFolderRights} {
		c := findCheck(t, rep, id)
		if c.State != DoctorSkipped || c.Reason != DoctorReasonNeedsAdmin {
			t.Errorf("%s = %+v, want skipped/needs-admin", id, c)
		}
	}
	// Public settings copy worked, so settings and sql-port still ran.
	if c := findCheck(t, rep, CheckSettings); c.State != DoctorOK {
		t.Errorf("settings = %+v, want ok via public copy", c)
	}
	if c := findCheck(t, rep, CheckSQLPort); c.State != DoctorOK {
		t.Errorf("sql-port = %+v, want ok", c)
	}

	// When settings cannot be read at all while non-elevated, settings is skipped/needs-admin.
	env.settings = DoctorConfigResult{Err: os.ErrPermission}
	rep2 := RunDoctor(env, now)
	if c := findCheck(t, rep2, CheckSettings); c.State != DoctorSkipped || c.Reason != DoctorReasonNeedsAdmin {
		t.Errorf("unreadable settings non-admin = %+v, want skipped/needs-admin", c)
	}
}

func TestDoctorSQLNotInstalledNeverOffersGrantAndOrdersFixes(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	env := healthyFakeDoctorEnv(now)
	env.svcState[SQLServiceName] = SvcNotInstalled
	env.installRec = DoctorSQLInstallRecord{Present: false}

	rep := RunDoctor(env, now)
	if rep.Verdict != VerdictFailing {
		t.Fatalf("verdict = %q, want failing", rep.Verdict)
	}
	sqlSvc := findCheck(t, rep, CheckSQLService)
	if sqlSvc.State != DoctorFail || sqlSvc.Reason != DoctorReasonNotInstalled {
		t.Fatalf("sql-service = %+v", sqlSvc)
	}
	if len(sqlSvc.Fix) != 3 ||
		!strings.Contains(sqlSvc.Fix[0], "install-sql") ||
		!strings.Contains(sqlSvc.Fix[1], "grant") ||
		!strings.Contains(sqlSvc.Fix[2], "enable-sql") {
		t.Fatalf("sql-service fix order = %v", sqlSvc.Fix)
	}
	sqlReader := findCheck(t, rep, CheckSQLReader)
	if sqlReader.State != DoctorSkipped {
		t.Fatalf("sql-reader = %+v, want skipped", sqlReader)
	}
	if strings.Contains(strings.ToLower(sqlReader.Say+strings.Join(sqlReader.Fix, " ")), "grant") {
		t.Fatalf("sql-reader must not offer grant when service is not installed: %+v", sqlReader)
	}
}

func TestDoctorEveryCheckAndReason(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)

	tests := []struct {
		name    string
		mutate  func(e *fakeDoctorEnv)
		checkID string
		state   DoctorState
		reason  string
	}{
		// host-service
		{"host not-installed", func(e *fakeDoctorEnv) { e.svcState[ServiceName] = SvcNotInstalled }, CheckHostService, DoctorFail, DoctorReasonNotInstalled},
		{"host stopped", func(e *fakeDoctorEnv) { e.svcState[ServiceName] = SvcStopped }, CheckHostService, DoctorFail, DoctorReasonStopped},
		{"host stopped-by-person", func(e *fakeDoctorEnv) {
			e.svcState[ServiceName] = SvcStopped
			e.stoppedMarker = true
		}, CheckHostService, DoctorWarn, DoctorReasonStoppedByPerson},
		{"host start-disabled", func(e *fakeDoctorEnv) {
			e.svcDetail[ServiceName] = ServiceDetail{StartType: "disabled", HasRecovery: true, NonCrashFailures: true}
		}, CheckHostService, DoctorFail, DoctorReasonStartDisabled},
		{"host no-restart-on-failure", func(e *fakeDoctorEnv) {
			e.svcDetail[ServiceName] = ServiceDetail{StartType: "auto", HasRecovery: true, NonCrashFailures: false}
		}, CheckHostService, DoctorWarn, DoctorReasonNoRestartOnFailure},
		{"host state-unreadable", func(e *fakeDoctorEnv) { e.svcErr[ServiceName] = errors.New("denied") }, CheckHostService, DoctorUnknown, DoctorReasonStateUnreadable},

		// recording
		{"recording folder-missing", func(e *fakeDoctorEnv) { e.recording.FolderExists = false }, CheckRecording, DoctorFail, DoctorReasonFolderMissing},
		{"recording folder-not-writable", func(e *fakeDoctorEnv) { e.recording.FolderWritable = false }, CheckRecording, DoctorFail, DoctorReasonFolderNotWritable},
		{"recording disk-low", func(e *fakeDoctorEnv) { e.recording.FreePercent = 2 }, CheckRecording, DoctorWarn, DoctorReasonDiskLow},
		{"recording no-samples", func(e *fakeDoctorEnv) { e.recording.Samples = 0 }, CheckRecording, DoctorFail, DoctorReasonNoSamples},
		{"recording late", func(e *fakeDoctorEnv) {
			old := now.Add(-10 * time.Minute)
			e.recording.LastSample = &old
		}, CheckRecording, DoctorFail, DoctorReasonLate},
		{"recording gaps", func(e *fakeDoctorEnv) { e.recording.Gaps = 3 }, CheckRecording, DoctorWarn, DoctorReasonGaps},

		// settings
		{"settings missing", func(e *fakeDoctorEnv) { e.settings.Err = os.ErrNotExist }, CheckSettings, DoctorFail, DoctorReasonMissing},
		{"settings unreadable", func(e *fakeDoctorEnv) { e.settings.Err = os.ErrPermission }, CheckSettings, DoctorFail, DoctorReasonUnreadable},
		{"settings invalid", func(e *fakeDoctorEnv) { e.settings.Err = ErrInvalidConfig }, CheckSettings, DoctorFail, DoctorReasonInvalid},
		{"settings newer-format", func(e *fakeDoctorEnv) { e.settings.Err = ErrNewerFormat }, CheckSettings, DoctorFail, DoctorReasonNewerFormat},

		// sql-service
		{"sql-service stopped", func(e *fakeDoctorEnv) { e.svcState[SQLServiceName] = SvcStopped }, CheckSQLService, DoctorFail, DoctorReasonStopped},
		{"sql-service start-disabled", func(e *fakeDoctorEnv) {
			e.svcDetail[SQLServiceName] = ServiceDetail{StartType: "disabled", HasRecovery: true, NonCrashFailures: true}
		}, CheckSQLService, DoctorFail, DoctorReasonStartDisabled},
		{"sql-service no-restart-on-failure", func(e *fakeDoctorEnv) {
			e.svcDetail[SQLServiceName] = ServiceDetail{StartType: "auto", HasRecovery: false, NonCrashFailures: false}
		}, CheckSQLService, DoctorWarn, DoctorReasonNoRestartOnFailure},
		{"sql-service state-unreadable", func(e *fakeDoctorEnv) { e.svcErr[SQLServiceName] = errors.New("denied") }, CheckSQLService, DoctorUnknown, DoctorReasonStateUnreadable},

		// sql-reader
		{"sql-reader turned-off", func(e *fakeDoctorEnv) {
			failedAt := now.Add(-15 * time.Minute)
			e.sqlStatus = SQLStatus{State: "auto-off", Reason: bbsql.ReasonConnect, Code: bbsql.CodeNetwork, FailedAt: &failedAt}
		}, CheckSQLReader, DoctorFail, DoctorReasonTurnedOff},
		{"sql-reader status-stale", func(e *fakeDoctorEnv) { e.sqlAge = 25 * time.Minute }, CheckSQLReader, DoctorWarn, DoctorReasonStatusStale},
		{"sql-reader denied", func(e *fakeDoctorEnv) { e.sqlStatus = SQLStatus{State: "denied"} }, CheckSQLReader, DoctorFail, DoctorReasonDenied},
		{"sql-reader login", func(e *fakeDoctorEnv) {
			e.sqlStatus = SQLStatus{State: "denied", Reason: bbsql.ReasonLogin, Code: bbsql.CodeLoginFailed}
		}, CheckSQLReader, DoctorFail, DoctorReasonLogin},
		{"sql-reader rights", func(e *fakeDoctorEnv) {
			e.sqlStatus = SQLStatus{State: "denied", Reason: bbsql.ReasonRights, Code: bbsql.CodePermission}
		}, CheckSQLReader, DoctorFail, DoctorReasonRights},
		{"sql-reader connect", func(e *fakeDoctorEnv) {
			e.sqlStatus = SQLStatus{State: "backing-off", Reason: bbsql.ReasonConnect}
		}, CheckSQLReader, DoctorWarn, DoctorReasonConnect},
		{"sql-reader tls", func(e *fakeDoctorEnv) {
			e.sqlStatus = SQLStatus{State: "backing-off", Reason: bbsql.ReasonTLS}
		}, CheckSQLReader, DoctorWarn, DoctorReasonTLS},
		{"sql-reader timeout", func(e *fakeDoctorEnv) {
			e.sqlStatus = SQLStatus{State: "backing-off", Reason: bbsql.ReasonTimeout}
		}, CheckSQLReader, DoctorWarn, DoctorReasonTimeout},
		{"sql-reader query", func(e *fakeDoctorEnv) {
			e.sqlStatus = SQLStatus{State: "backing-off", Reason: bbsql.ReasonQuery}
		}, CheckSQLReader, DoctorWarn, DoctorReasonQuery},
		{"sql-reader other", func(e *fakeDoctorEnv) {
			e.sqlStatus = SQLStatus{State: "backing-off", Reason: bbsql.ReasonOther}
		}, CheckSQLReader, DoctorWarn, DoctorReasonOther},
		{"sql-reader disk-low", func(e *fakeDoctorEnv) {
			e.sqlStatus = SQLStatus{State: "backing-off", Code: bbsql.CodeDiskLow}
		}, CheckSQLReader, DoctorWarn, DoctorReasonDiskLow},
		{"sql-reader waiting", func(e *fakeDoctorEnv) {
			e.sqlStatus = SQLStatus{State: "on", LastOK: nil}
		}, CheckSQLReader, DoctorWarn, DoctorReasonWaiting},

		// sql-port
		{"sql-port port-not-set", func(e *fakeDoctorEnv) {
			e.settings.Config.Probe.Port = 0
			e.settings.Config.Probe.Instance = ""
			e.dialErr = errors.New("connection refused")
		}, CheckSQLPort, DoctorFail, DoctorReasonPortNotSet},
		{"sql-port nothing-listening", func(e *fakeDoctorEnv) {
			e.dialErr = errors.New("connection refused")
		}, CheckSQLPort, DoctorFail, DoctorReasonNothingListening},
		{"sql-port instance-named", func(e *fakeDoctorEnv) {
			e.settings.Config.Probe.Port = 0
			e.settings.Config.Probe.Instance = "SQL2022"
		}, CheckSQLPort, DoctorWarn, DoctorReasonInstanceNamed},

		// sql-install-record
		{"sql-install-record missing", func(e *fakeDoctorEnv) { e.installRec.Present = false }, CheckSQLInstallRecord, DoctorFail, DoctorReasonRecordMissing},
		{"sql-install-record mismatch", func(e *fakeDoctorEnv) { e.installRec.Folder = `E:\Other` }, CheckSQLInstallRecord, DoctorFail, DoctorReasonSettingsMismatch},
		{"sql-install-record not-locked", func(e *fakeDoctorEnv) { e.installRec.SettingsLocked = false }, CheckSQLInstallRecord, DoctorFail, DoctorReasonSettingsNotLocked},

		// mongo
		{"mongo not-configured", func(e *fakeDoctorEnv) {
			off := false
			e.settings.Config.Collectors = map[string]CollectorSetting{"mongo.status": {On: &off}}
		}, CheckMongo, DoctorSkipped, DoctorReasonNotConfigured},
		{"mongo down", func(e *fakeDoctorEnv) { e.mongoStatus.State = MongoDown }, CheckMongo, DoctorFail, MongoDown},

		// redis
		{"redis not-configured", func(e *fakeDoctorEnv) {
			off := false
			e.settings.Config.Collectors = map[string]CollectorSetting{"redis.info": {On: &off}}
		}, CheckRedis, DoctorSkipped, DoctorReasonNotConfigured},
		{"redis password-needed", func(e *fakeDoctorEnv) { e.redisStatus.State = RedisPasswordNeeded }, CheckRedis, DoctorFail, RedisPasswordNeeded},

		// program-folder-rights
		{"program-folder-rights named-account", func(e *fakeDoctorEnv) { e.progRights = []string{`SERVER\OpsUser`} }, CheckProgramFolderRights, DoctorWarn, DoctorReasonNamedAccountCanWrite},

		// leftovers
		{"leftovers orphan-sql-service", func(e *fakeDoctorEnv) {
			e.svcState[ServiceName] = SvcNotInstalled
			e.svcState[SQLServiceName] = SvcStopped
		}, CheckLeftovers, DoctorWarn, DoctorReasonOrphanSQLService},
		{"leftovers orphan-files", func(e *fakeDoctorEnv) {
			e.svcState[ServiceName] = SvcNotInstalled
			e.svcState[SQLServiceName] = SvcNotInstalled
			e.leftovers.OrphanFiles = true
		}, CheckLeftovers, DoctorWarn, DoctorReasonOrphanFiles},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			env := healthyFakeDoctorEnv(now)
			env.svcErr = map[string]error{}
			env.svcDetailErr = map[string]error{}
			tc.mutate(env)
			rep := RunDoctor(env, now)
			c := findCheck(t, rep, tc.checkID)
			if c.State != tc.state || c.Reason != tc.reason {
				t.Fatalf("got %+v, want state=%q reason=%q", c, tc.state, tc.reason)
			}
			if c.Say == "" || len(c.Fix) == 0 {
				t.Fatalf("non-ok check must have Say and Fix: %+v", c)
			}
		})
	}
}

func TestDoctorTurnedOffIncludesReasonCodeAndAge(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	env := healthyFakeDoctorEnv(now)
	failedAt := now.Add(-12 * time.Minute)
	env.sqlStatus = SQLStatus{
		State:    "auto-off",
		Reason:   bbsql.ReasonConnect,
		Code:     bbsql.CodeNetwork,
		FailedAt: &failedAt,
	}
	rep := RunDoctor(env, now)
	c := findCheck(t, rep, CheckSQLReader)
	if c.State != DoctorFail || c.Reason != DoctorReasonTurnedOff {
		t.Fatalf("got %+v", c)
	}
	for _, want := range []string{"connect", "network", "12m ago"} {
		if !strings.Contains(c.Say, want) {
			t.Errorf("Say %q missing %q", c.Say, want)
		}
	}
}

func TestDoctorProgramFolderRightsWarnsNeverBlocksAndNamesAccount(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	env := healthyFakeDoctorEnv(now)
	env.progRights = []string{`CORP\BuildBot`}
	rep := RunDoctor(env, now)
	if rep.Verdict != VerdictDegraded {
		t.Fatalf("verdict = %q, want degraded (never failing)", rep.Verdict)
	}
	c := findCheck(t, rep, CheckProgramFolderRights)
	wantSay := `CORP\BuildBot can change files in the recorder's program folder, so it could replace the recorder program`
	if c.State != DoctorWarn || c.Reason != DoctorReasonNamedAccountCanWrite || c.Say != wantSay {
		t.Fatalf("got %+v", c)
	}
}

func TestDoctorFailingJSONGoldenAndNoSecrets(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	env := healthyFakeDoctorEnv(now)
	env.svcState[SQLServiceName] = SvcNotInstalled
	env.installRec = DoctorSQLInstallRecord{Present: false}

	rep := RunDoctor(env, now)
	rep.Version = "1.2.3"
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	for _, secret := range []string{`C:\Program Files`, `D:\UnravisBlackbox`, "password", "Server="} {
		if strings.Contains(s, secret) {
			t.Errorf("JSON output leaked %q: %s", secret, s)
		}
	}
	var decoded DoctorReport
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Version != "1.2.3" || decoded.Verdict != VerdictFailing || !decoded.Elevated || len(decoded.Checks) != 12 {
		t.Fatalf("decoded = %+v", decoded)
	}
}

func TestDoctorSQLPortUnsetButDefaultListeningIsOK(t *testing.T) {
	now := time.Date(2026, 12, 11, 15, 0, 0, 0, time.UTC)
	env := healthyFakeDoctorEnv(now)
	env.settings.Config.Probe.Port = 0
	env.settings.Config.Probe.Instance = ""
	c := findCheck(t, RunDoctor(env, now), CheckSQLPort)
	if c.State != DoctorOK {
		t.Fatalf("default port listening should be ok, got %+v", c)
	}
}
