package cmdtree

import (
	"errors"
	"path/filepath"

	"api-audit-explorer/internal/datadir"
)

// The shared install is the only place `ops case` reads (owner ruling 2026-12-06): the cases folder the installer set up for the shared
// install of Unravis on this PC. The caller never gives a path, a user or an environment variable. The folder is found the way the app
// and the key keeper find it (internal/datadir): C:\ProgramData\Unravis counts only when it is the very folder the installer recorded under
// HKLM\SOFTWARE\Unravis and its owner and access list are trusted. No record, or a folder that is not trusted, means the reader reads
// nothing: it never falls back to a user's own cases folder.
var (
	errNoSharedInstall = errors.New("no shared install record")
	errSharedUntrusted = errors.New("shared folder not trusted")
)

// opsCaseNoEnv is the environment of the lookup: empty on purpose. datadir.Resolve reads UNRAVIS_DATA_DIR, AUDIT_CONFIG_DIR and the keeper
// variables from it; none of them may move what a one-shot SYSTEM reader reads.
func opsCaseNoEnv(string) string { return "" }

// sharedCasesRoot is the default of casesRoot: <shared data folder>\cases, from the installer's record and the trust check.
func sharedCasesRoot() (string, error) {
	return sharedCasesRootFrom(opsProgramData(), datadir.TrustInstalled)
}

// sharedCasesRootFrom is sharedCasesRoot with the ProgramData folder and the trust check given (a test gives fakes).
func sharedCasesRootFrom(programData string, trust func(string) error) (string, error) {
	l := datadir.Resolve(opsCaseNoEnv, programData, "", trust)
	switch {
	case l.Shared() && l.Cases != "":
		return filepath.Clean(l.Cases), nil
	case l.SharedRefused != "":
		return "", errSharedUntrusted
	}
	return "", errNoSharedInstall
}
