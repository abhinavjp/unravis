//go:build windows

package blackbox

import (
	"errors"
	"sort"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"
)

// ServiceDetail reads the start type and failure-recovery settings of name using
// read-only SERVICE_QUERY_CONFIG access.
func (WinService) ServiceDetail(name string) (ServiceDetail, error) {
	m, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return ServiceDetail{}, err
	}
	defer windows.CloseServiceHandle(m)
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return ServiceDetail{}, err
	}
	sh, err := windows.OpenService(m, n, windows.SERVICE_QUERY_CONFIG)
	if err != nil {
		if errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
			return ServiceDetail{}, windows.ERROR_SERVICE_DOES_NOT_EXIST
		}
		return ServiceDetail{}, err
	}
	s := &mgr.Service{Name: name, Handle: sh}
	defer s.Close()

	var detail ServiceDetail
	cfg, err := s.Config()
	if err != nil {
		return ServiceDetail{}, err
	}
	detail.StartType = startWord(cfg.StartType)

	if actions, rerr := s.RecoveryActions(); rerr == nil {
		for _, a := range actions {
			if a.Type == mgr.ServiceRestart {
				detail.HasRecovery = true
				break
			}
		}
	}
	if flag, ferr := s.RecoveryActionsOnNonCrashFailures(); ferr == nil {
		detail.NonCrashFailures = flag
	}
	return detail, nil
}

// IsAdmin reports whether this process is elevated.
func (e *OSDoctorEnv) IsAdmin() bool {
	return OSEnv{}.IsAdmin()
}

// ServiceState queries the service state.
func (e *OSDoctorEnv) ServiceState(name string) (SvcState, error) {
	svc := e.Svc
	if svc == nil {
		svc = WinService{}
	}
	return svc.State(name)
}

// ServiceDetail queries the service start type and recovery configuration.
func (e *OSDoctorEnv) ServiceDetail(name string) (ServiceDetail, error) {
	ds := e.DetailSvc
	if ds == nil {
		ds = WinService{}
	}
	return ds.ServiceDetail(name)
}

// ProgramFolderWriteAccounts lists Windows accounts other than SYSTEM, Administrators,
// TrustedInstaller and the SQL service SID that hold write/modify/full rights on the
// recorder's program folder.
func (e *OSDoctorEnv) ProgramFolderWriteAccounts() ([]string, error) {
	dir := e.progDir()
	if dir == "" {
		return nil, errors.New("program folder unknown")
	}
	present, aces, err := describeFileDACL(dir, "the program folder")
	if err != nil {
		return nil, err
	}
	if !present {
		return nil, errors.New("the program folder has no access list")
	}
	sqlSID, _ := sqlServiceSID(SQLServiceName)
	seen := map[string]bool{}
	var accounts []string
	for _, a := range aces {
		switch a.Type {
		case 0x0, 0x5, 0x9, 0xB: // access-allowed (plain, object, callback)
			if a.Flags&aceInheritOnly != 0 || a.Mask&adminOnlyDirChangeMask == 0 {
				continue
			}
			if trustedChainTrustee(a.Trustee) {
				continue
			}
			if sqlSID != "" && strings.EqualFold(a.Trustee, sqlSID) {
				continue
			}
			name := lookupAccountName(a.Trustee)
			if !seen[name] {
				seen[name] = true
				accounts = append(accounts, name)
			}
		}
	}
	sort.Strings(accounts)
	return accounts, nil
}

func lookupAccountName(sidStr string) string {
	sid, err := windows.StringToSid(sidStr)
	if err != nil {
		return sidStr
	}
	acc, dom, _, err := sid.LookupAccount("")
	if err != nil || acc == "" {
		return sidStr
	}
	if dom != "" {
		return dom + `\` + acc
	}
	return acc
}
