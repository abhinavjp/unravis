package blackbox

import (
	"errors"
	"os"
	"path/filepath"
)

// The settings file sits in the program folder, which only administrators may read (SecureDir(progDir, false)). "Scan this PC" runs as
// the person, so it could see that the recorder was installed but not what it runs with (BL-166). The recorder therefore keeps a copy
// of its settings (name, folder, port, listening address and the rest of blackbox.json: no key, no secret) in a folder anyone may read
// and only administrators and SYSTEM may change. Install, Apply and every start of the service write it; Remove deletes it.

// PublicConfigName is the copy's file name.
const PublicConfigName = "this-pc.json"

// PublicConfigDir is where the copy lives: %ProgramData%\Unravis Blackbox. A variable so tests can point it at a temporary folder.
var PublicConfigDir = func() string {
	pd := os.Getenv("ProgramData")
	if pd == "" {
		return ""
	}
	return filepath.Join(pd, "Unravis Blackbox")
}

// PublicConfigPath is the copy's full path ("" when the PC has no ProgramData folder).
func PublicConfigPath() string {
	dir := PublicConfigDir()
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, PublicConfigName)
}

// PublicConfigTrustCheck decides whether the copy may be believed, given its full path. Its folder must be one that only the PC's
// administrators, the system and services control and add files to, and the file itself must be owned by them and writable by nobody
// else (owner and access list, no link): a stricter form of the rule the log reader applies to this folder (BL-1022 review F2,
// internal/logread). ProgramData lets any person create a folder, so a person who made %ProgramData%\Unravis Blackbox before the first
// install would otherwise own it, PublishThisPC would fail on its owner check and leave their file in place, and the recorder, the scan
// and the doctor fixes would take their settings (SWP-1213-1). The check also holds against a system-owned folder that a person renamed
// into place, because a file they planted there is theirs. A variable so tests can point the copy at a temporary folder.
var PublicConfigTrustCheck = publicConfigCheck

// TrustedPublicConfigPath is the copy's full path when PublicConfigTrustCheck passes, and "" when the PC has no ProgramData folder or
// the copy may not be trusted. Every reader of the copy goes through it; PublishThisPC and RemovePublicThisPC use PublicConfigPath,
// because writing locks the folder first. The check and the read are two opens of the same path: nobody but an administrator can
// add, delete or replace a file in a folder that passed, but a PC whose C:\ProgramData itself lets everyone delete what is in it (some
// third-party installers widen it) could have the folder renamed away between the two. Reading the bytes from the checked handle would
// close that; it is left as a follow-up on SWP-1213-1.
func TrustedPublicConfigPath() string {
	p := PublicConfigPath()
	if p == "" || PublicConfigTrustCheck == nil || PublicConfigTrustCheck(p) != nil {
		return ""
	}
	return p
}

// ensurePublicDir makes the public folder when it is missing and locks it (administrators and SYSTEM write, everyone reads). It
// returns the folder. The settings copy and the capture results (capture_store.go) share it.
func ensurePublicDir(env interface {
	SecureDir(dir string, usersRead bool) error
}) (string, error) {
	return ensureSecureDir(env, PublicConfigDir(), true)
}

// ensureSecureDir makes dir when it is missing, already locked, and locks it again when it is there. usersRead lets every account read it.
func ensureSecureDir(env interface {
	SecureDir(dir string, usersRead bool) error
}, dir string, usersRead bool) (string, error) {
	if dir == "" {
		return "", errors.New("this PC has no ProgramData folder")
	}
	if _, err := os.Lstat(dir); errors.Is(err, os.ErrNotExist) {
		if creator, ok := env.(SecureCreator); ok {
			if err := creator.CreateSecureDir(dir, usersRead); err != nil && !errors.Is(err, os.ErrExist) {
				return "", err
			}
		} else if err := os.MkdirAll(dir, 0o750); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	if err := env.SecureDir(dir, usersRead); err != nil {
		return "", err
	}
	return dir, nil
}

// PublishThisPC writes the copy. The folder is locked first (administrators and SYSTEM write, everyone reads), so a person cannot put a
// file of their own there for the scan to trust. It is best effort for the caller: the recorder works without the copy.
func PublishThisPC(env interface {
	SecureDir(dir string, usersRead bool) error
}, cfg Config) error {
	dir, err := ensurePublicDir(env)
	if err != nil {
		return err
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	data, err := cfg.Marshal()
	if err != nil {
		return err
	}
	// The readers believe the copy only when the administrators or the system own it (SWP-1213-1): it is written owned by them.
	p := filepath.Join(dir, PublicConfigName)
	removePublicCopyLeftovers(p)
	return writePublicCopyFn(p, data)
}

// removePublicCopyLeftovers deletes temporary files that a write of the copy cut short (a crash or power loss between create and
// rename) left beside it, so they do not pile up and the folder can be removed. Best effort.
func removePublicCopyLeftovers(path string) {
	matches, err := filepath.Glob(path + ".tmp-*")
	if err != nil {
		return
	}
	for _, m := range matches {
		_ = os.Remove(m) //nolint:gosec // G703: a leftover temporary file the Glob of the copy's own name found in its own folder
	}
}

// writePublicCopyFn is writePublicCopy; a variable so a test that writes the copy into its own temporary folder, without an elevated
// run, can use the ordinary atomic write.
var writePublicCopyFn = writePublicCopy

// RemovePublicThisPC deletes the copy (and its folder when it is empty). Best effort.
func RemovePublicThisPC() {
	if p := PublicConfigPath(); p != "" {
		removePublicCopyLeftovers(p)
		_ = os.Remove(p)
		_ = os.Remove(filepath.Dir(p))
	}
}
