package blackbox

// RestoreSQLLaunchAfterReplace restores the SQL service account's read
// permissions on the installed recorder program and its settings after the
// program file has been replaced (for example by an installer upgrade). It
// reports whether a grant was applied.
func (m *Manager) RestoreSQLLaunchAfterReplace(progDir string) (granted bool, err error) {
	return m.restoreSQLLaunchAccess(progDir)
}
