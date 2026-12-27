//go:build windows

package blackbox

import (
	"errors"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/eventlog"
	"golang.org/x/sys/windows/svc/mgr"
)

// WinService is the real ServiceControl: the Windows service manager. It is
// never used by tests; it needs an elevated process and changes the machine.
type WinService struct{}

// IsAdmin says whether this process runs elevated.
func (OSEnv) IsAdmin() bool { return windows.GetCurrentProcessToken().IsElevated() }

func (OSEnv) writeAdminEvent(message string) error {
	log, err := eventlog.Open(ServiceName)
	if err != nil {
		return err
	}
	defer func() { _ = log.Close() }()
	return log.Info(1, message)
}

// secureSDDL is the permission list SecureDir sets: protected (nothing
// inherited), full control for SYSTEM and Administrators, and with usersRead
// read and list for ordinary users.
func secureSDDL(usersRead bool) string {
	sddl := "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	if usersRead {
		sddl += "(A;OICI;GRGX;;;BU)"
	}
	return sddl
}

// SecureDir makes Administrators the owner of dir, gives SYSTEM and
// Administrators full control, removes every inherited permission, and, with
// usersRead, lets ordinary users read and list it. What is already inside gets the
// same rights. The folder is opened once without following a link and everything
// is applied through that handle (SEC-FIX-06); a folder owned by another account
// is refused (SEC-FIX-05).
//
// This is the lock on folders the PRODUCT creates and owns (public config,
// credential folders, config-changes folder, recordings). It is never additive:
// the "warn, never block" rule is about the folders the user already owns, and
// those go through SecureExistingDir only.
func (OSEnv) SecureDir(dir string, usersRead bool) error {
	return secureDirHandle(dir, usersRead, true)
}

// SecureExistingDir is the additive path for the install-time PROGRAM folder only,
// which the owner may already have customised (for example an extra full-control
// entry for another administrator account). It adds the missing recorder entries,
// keeps every existing permission and reports the extra ones as warnings. It
// refuses, changing nothing, an object owned by an account other than SYSTEM,
// Administrators or TrustedInstaller. It is not used for any other folder.
func (OSEnv) SecureExistingDir(dir string, usersRead bool) ([]SetupWarning, error) {
	return extendDirAccess(dir, secureSDDL(usersRead), "")
}

func connect() (*mgr.Mgr, error) { return mgr.Connect() }

func mapState(s svc.State) SvcState {
	switch s {
	case svc.Stopped:
		return SvcStopped
	case svc.StartPending:
		return SvcStartPending
	case svc.Running, svc.ContinuePending, svc.PausePending, svc.Paused:
		return SvcRunning
	case svc.StopPending:
		return SvcStopPending
	}
	return SvcStopped
}

// State reports the service state, or SvcNotInstalled when there is none.
// State asks for the state with read-only handles, so it works without administrator rights. mgr.Connect and mgr.OpenService ask for full
// access, which a normal user is refused, so the Where step could never tell whether a Blackbox is installed.
func (WinService) State(name string) (SvcState, error) {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return SvcNotInstalled, err
	}
	defer windows.CloseServiceHandle(m)
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return SvcNotInstalled, err
	}
	s, err := windows.OpenService(m, n, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return SvcNotInstalled, nil
		}
		return SvcNotInstalled, err
	}
	defer windows.CloseServiceHandle(s)
	var st windows.SERVICE_STATUS
	if err := windows.QueryServiceStatus(s, &st); err != nil {
		return SvcNotInstalled, err
	}
	return mapState(svc.State(st.CurrentState)), nil
}

// recoverySetter is the part of a Windows service handle setRecovery uses.
type recoverySetter interface {
	SetRecoveryActions([]mgr.RecoveryAction, uint32) error
	SetRecoveryActionsOnNonCrashFailures(bool) error
}

// recoveryActions restart the service after a failure: quickly the first two
// times, then after a minute; the count resets after a day.
var recoveryActions = []mgr.RecoveryAction{
	{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
	{Type: mgr.ServiceRestart, Delay: 15 * time.Second},
	{Type: mgr.ServiceRestart, Delay: 60 * time.Second},
}

// setRecovery makes Windows restart the service after a crash and also after it
// exits with an error (a clean exit with a non-zero code, such as a failed
// start-up, counts as a non-crash failure and is ignored without the flag).
func setRecovery(s recoverySetter) error {
	if err := s.SetRecoveryActions(recoveryActions, 86400); err != nil {
		return err
	}
	return s.SetRecoveryActionsOnNonCrashFailures(true)
}

// Create registers the service to start automatically and to restart itself
// after a crash (the recorder must keep recording). It runs as LocalSystem
// unless spec.Account names another account; no password is ever set.
func (WinService) Create(spec ServiceSpec) error {
	m, err := connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	c := mgr.Config{
		DisplayName:      spec.DisplayName,
		Description:      spec.Description,
		StartType:        mgr.StartAutomatic,
		ServiceStartName: spec.Account, // empty: LocalSystem, as before
	}
	if spec.SIDUnrestricted {
		c.SidType = windows.SERVICE_SID_TYPE_UNRESTRICTED
	}
	s, err := m.CreateService(spec.Name, spec.ExePath, c, spec.Args...)
	if err != nil {
		return err
	}
	defer s.Close()
	_ = setRecovery(s) // best effort: the service still installs without it
	return nil
}

func (WinService) open(name string, f func(s *mgr.Service) error) error {
	m, err := connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(name)
	if err != nil {
		return err
	}
	defer s.Close()
	return f(s)
}

// Start starts the service.
func (w WinService) Start(name string) error {
	return w.open(name, func(s *mgr.Service) error { return s.Start() })
}

// Stop asks the service to stop.
func (w WinService) Stop(name string) error {
	return w.open(name, func(s *mgr.Service) error {
		_, err := s.Control(svc.Stop)
		if errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE) {
			return nil
		}
		return err
	})
}

func (w WinService) waitForUpdateService(name string, want SvcState, within time.Duration, sleep func(time.Duration)) error {
	return w.open(name, func(s *mgr.Service) error {
		return waitForService(want, within, sleep, func() (SvcState, error) {
			st, err := s.Query()
			return mapState(st.State), err
		})
	})
}

// prepareSelfRestart reports an error unless the service has exactly the recovery
// actions Install sets (BL-1550). It changes nothing: recovery actions an
// administrator changed are neither relied on nor put back here (Repair does that).
func (w WinService) prepareSelfRestart(name string) error {
	return w.open(name, func(s *mgr.Service) error {
		ok, err := recoveryMatches(s)
		if err == nil && !ok {
			err = errors.New("the recovery actions are not the ones the install sets")
		}
		return err
	})
}

// askSelfRestart sends ControlProgramReplaced to the service.
func (w WinService) askSelfRestart(name string) error {
	return w.open(name, func(s *mgr.Service) error {
		_, err := s.Control(svc.Cmd(ControlProgramReplaced))
		return err
	})
}

// Delete marks the service for deletion.
func (w WinService) Delete(name string) error {
	return w.open(name, func(s *mgr.Service) error { return s.Delete() })
}

// needsStartChange reports whether Repair should change the service start type
// to Automatic. Only Disabled is changed; Manual is left alone.
func needsStartChange(startType uint32) bool {
	return startType == mgr.StartDisabled
}

// Repair opens the fixed-name service with query, change-config and start
// rights (Windows requires SERVICE_START to set restart failure actions), sets
// the standard recovery actions if they do not already match, and then sets
// start type to Automatic (only when currently Disabled; Manual is left alone)
// using ChangeServiceConfig with SERVICE_NO_CHANGE for every other field.
// Recovery is changed first so a failure leaves the start type untouched.
// It never starts or stops the service.
func (WinService) Repair(name string) (RepairResult, error) {
	var res RepairResult
	if name != ServiceName && name != SQLServiceName {
		return res, errors.New("unknown service name")
	}
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return res, err
	}
	defer windows.CloseServiceHandle(m)
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return res, err
	}
	// windows.SERVICE_START is required by Windows to set restart actions via
	// ChangeServiceConfig2 with SERVICE_CONFIG_FAILURE_ACTIONS. The repair
	// NEVER starts the service.
	access := uint32(windows.SERVICE_QUERY_CONFIG | windows.SERVICE_CHANGE_CONFIG | windows.SERVICE_START)
	h, err := windows.OpenService(m, n, access)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			if name == SQLServiceName {
				return res, ErrNotSQLInstalled
			}
			return res, ErrNotInstalled
		}
		return res, err
	}
	s := &mgr.Service{Name: name, Handle: h}
	defer s.Close()

	// Set recovery actions first so a failure here leaves the start type untouched.
	ok, err := recoveryMatches(s)
	if err != nil {
		return res, err
	}
	if !ok {
		if err := setRecovery(s); err != nil {
			return res, err
		}
		res.RecoveryChanged = true
	}

	cfg, err := s.Config()
	if err != nil {
		return res, err
	}
	if needsStartChange(cfg.StartType) {
		if err := windows.ChangeServiceConfig(
			h,
			windows.SERVICE_NO_CHANGE,
			windows.SERVICE_AUTO_START,
			windows.SERVICE_NO_CHANGE,
			nil,
			nil,
			nil,
			nil,
			nil,
			nil,
			nil,
		); err != nil {
			return res, err
		}
		res.StartChanged = true
	}
	return res, nil
}

// recoveryMatches reports whether the service already has the exact reset period,
// restart actions and non-crash failure flag that setRecovery applies.
func recoveryMatches(s *mgr.Service) (bool, error) {
	reset, err := s.ResetPeriod()
	if err != nil {
		return false, err
	}
	if reset != 86400 {
		return false, nil
	}
	actions, err := s.RecoveryActions()
	if err != nil {
		return false, err
	}
	if len(actions) != len(recoveryActions) {
		return false, nil
	}
	for i, want := range recoveryActions {
		if actions[i].Type != want.Type || actions[i].Delay != want.Delay {
			return false, nil
		}
	}
	return s.RecoveryActionsOnNonCrashFailures()
}
