//go:build !windows

package blackbox

import "errors"

var errDoctorUnsupported = errors.New("blackbox doctor OS checks require Windows")

// IsAdmin reports false on non-Windows platforms.
func (e *OSDoctorEnv) IsAdmin() bool {
	return false
}

// ServiceState delegates to e.Svc when injected (for tests) or returns SvcNotInstalled on non-Windows.
func (e *OSDoctorEnv) ServiceState(name string) (SvcState, error) {
	if e.Svc != nil {
		return e.Svc.State(name)
	}
	return SvcNotInstalled, errDoctorUnsupported
}

// ServiceDetail delegates to e.DetailSvc when injected or returns an error on non-Windows.
func (e *OSDoctorEnv) ServiceDetail(name string) (ServiceDetail, error) {
	if e.DetailSvc != nil {
		return e.DetailSvc.ServiceDetail(name)
	}
	return ServiceDetail{}, errDoctorUnsupported
}

// ProgramFolderWriteAccounts returns an unreadable error on non-Windows platforms.
func (e *OSDoctorEnv) ProgramFolderWriteAccounts() ([]string, error) {
	return nil, errDoctorUnsupported
}
