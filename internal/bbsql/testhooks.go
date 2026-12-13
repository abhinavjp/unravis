package bbsql

// SetThisMachineHostForTest replaces the "is this host this PC" rule used by CheckLocalTarget, ThisPCServer and the sealed-login Validate,
// and returns the function that puts the real rule back. For tests in other packages that fake this PC's name: faking only the server's
// own rule leaves the sealed login (StoredLogin.Validate) judging by the real host name.
func SetThisMachineHostForTest(fn func(host string) bool) (restore func()) {
	old := thisMachineHost
	thisMachineHost = fn
	return func() { thisMachineHost = old }
}
