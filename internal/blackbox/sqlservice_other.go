//go:build !windows

package blackbox

// SecureSQLDir is not available off Windows: the SQL service only exists there.
func (OSEnv) SecureSQLDir(string, string) error { return errNoService }

// secureSQLDir is not available off Windows.
func secureSQLDir(string, string) error { return errNoService }

// GrantSQLLaunchAccess is not available off Windows: the SQL service only
// exists there.
func (OSEnv) GrantSQLLaunchAccess(string, string, string) error { return errNoService }

// grantSQLLaunchAccess is not available off Windows.
func grantSQLLaunchAccess(string, string, string) error { return errNoService }

// GrantSQLLastGoodRead is not available off Windows, like GrantSQLLaunchAccess.
func (OSEnv) GrantSQLLastGoodRead(string, string) error { return errNoService }

// RevokeSQLLaunchAccess is not available off Windows: there are no Windows ACLs
// to take back, so the revoke fails closed (BL-1105, SEC-6).
func (OSEnv) RevokeSQLLaunchAccess(string, string, string) error { return errNoService }

// RevokeSQLLaunchGrants is not available off Windows: there are no Windows ACLs
// to take back, so the revoke fails closed (SEC-6) rather than reporting a
// removal that never happened. The plan and the equality rule that decide what
// would go are pure Go in sqlservice.go and are tested on every platform.
func (OSEnv) RevokeSQLLaunchGrants([]sqlLaunchGrant) error { return errNoService }

// revokeSQLLaunchGrants is not available off Windows.
func revokeSQLLaunchGrants([]sqlLaunchGrant) error { return errNoService }

// VerifyAdminOnlyFile is not available off Windows: there are no Windows ACLs
// to prove, so the proof fails closed (SEC-1). The pure rule (adminOnlyDACL)
// still lives in sqlservice.go and is tested on every platform.
func (OSEnv) VerifyAdminOnlyFile(string) error { return errNoService }

// VerifySettingsFileForStart is not available off Windows (fails closed).
func (OSEnv) VerifySettingsFileForStart(string) error { return errNoService }

// verifyAdminOnlyFile is not available off Windows.
func verifyAdminOnlyFile(string) error { return errNoService }

// LockSQLInstallMarker is not available off Windows: there are no Windows ACLs
// to apply, so the lock fails closed (SEC-3). The record write/read helpers
// stay pure Go in sqlservice.go and are tested on every platform.
func (OSEnv) LockSQLInstallMarker(string) error { return errNoService }

// lockSQLInstallMarker is not available off Windows.
func lockSQLInstallMarker(string) error { return errNoService }

// LockSQLSettingsFile is not available off Windows: there are no Windows ACLs
// to apply, so the lock fails closed (REG-1) exactly as the proof does. The
// install order that needs it stays pure Go in sqlservice.go and is tested on
// every platform.
func (OSEnv) LockSQLSettingsFile(string) error { return errNoService }

// lockSQLSettingsFile is not available off Windows.
func lockSQLSettingsFile(string) error { return errNoService }

// ReadVerifiedSettings is not available off Windows (fails closed).
func (OSEnv) ReadVerifiedSettings(string) ([]byte, error) { return nil, errNoService }

func (OSEnv) VerifySQLSettings(string) ([]SetupWarning, error) { return nil, errNoService }
func (OSEnv) ReadVerifiedSettingsWithWarnings(string, func(SetupWarning)) ([]byte, error) {
	return nil, errNoService
}

// VerifyAdminOnlyFileWithWarnings is not available off Windows (fails closed).
func (OSEnv) VerifyAdminOnlyFileWithWarnings(string) ([]SetupWarning, error) {
	return nil, errNoService
}

// SecureSQLDirWithWarnings is not available off Windows: the SQL service only exists there.
func (OSEnv) SecureSQLDirWithWarnings(string, string, bool) ([]SetupWarning, error) {
	return nil, errNoService
}
