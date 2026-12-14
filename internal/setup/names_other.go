//go:build !windows

package setup

// The installer's record only exists on Windows (datadir defines its names in trust_windows.go, and setup never keeps a copy of them).
// Elsewhere setup refuses to run (preflight's Windows check), so no program ever reads these. They are stand-ins, not the real names:
// distinct, so the tests can write the record to the fake registry and read it back through datadir.TrustSharedFolder as on Windows.
// The tests that need the real record (the AI reader record) skip.
const (
	AnchorKey          = `SOFTWARE\Unravis setup tests (not Windows)`
	AnchorRootValue    = "StandInRoot"
	AnchorRootIDValue  = "StandInRootID"
	AnchorCasesIDValue = "StandInCasesID"
)
