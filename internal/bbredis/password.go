package bbredis

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"api-audit-explorer/internal/sealedfile"
)

// PasswordFile is the sealed Redis password inside the Blackbox's locked redis folder. The folder's access list (SYSTEM
// and Administrators only) is what keeps other accounts away from it; the machine-wide seal keeps it unreadable off
// this PC. A remote Redis (remote.go) keeps its address in the same sealed document. The password never goes into blackbox.json, a pack, a log line or an answer.
const PasswordFile = "password.sealed"

const maxPasswordFile = 4 << 10

// ErrPassword is the one error of the store. It never carries the password, a path or the cause.
var ErrPassword = errors.New("bbredis: the Redis password could not be saved or read")

// passwordDoc is version 1 (no user) or version 2 (user and password).
type passwordDoc struct {
	V    int    `json:"v"`
	User string `json:"user,omitempty"`
	Pass string `json:"password"`
}

// ValidUser says whether user can be stored: 1 to 64 bytes of valid UTF-8, no control character (C0 or C1), no space, no DEL.
// The key keeper applies the same rule, so a name is never valid for one and refused by the other.
func ValidUser(user string) bool {
	if user == "" || len(user) > 64 {
		return false
	}
	return utf8.ValidString(user) && !strings.ContainsFunc(user, func(r rune) bool { return r <= 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) })
}

func passwordPath(dir string) string { return filepath.Join(dir, PasswordFile) }

// ValidPassword says whether pw can be stored: 1 to 256 bytes and no control character.
func ValidPassword(pw string) bool {
	if pw == "" || len(pw) > 256 {
		return false
	}
	return !strings.ContainsFunc(pw, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// SavePassword seals pw (default user) into dir.
func SavePassword(dir, pw string, p sealedfile.Protector) error {
	return SaveCredential(dir, "", pw, p)
}

// SaveCredential seals user (empty means the default user) and pw into dir. The folder must already exist (the caller
// creates and locks it); this never creates one, so a password is never written into a folder that was not locked first.
func SaveCredential(dir, user, pw string, p sealedfile.Protector) error {
	if p == nil || !ValidPassword(pw) || (user != "" && !ValidUser(user)) {
		return ErrPassword
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return ErrPassword
	}
	doc := passwordDoc{V: 1, Pass: pw} // no user: stay version 1 so an older recorder can still read it
	if user != "" {
		doc = passwordDoc{V: 2, User: user, Pass: pw}
	}
	raw, err := json.Marshal(doc) //nolint:gosec // the document is sealed before it is stored
	if err != nil {
		return ErrPassword
	}
	sealed, err := p.Protect(raw)
	for i := range raw {
		raw[i] = 0
	}
	if err != nil {
		return ErrPassword
	}
	if err := sealedfile.WriteAtomic(passwordPath(dir), "password-*.tmp", sealed); err != nil {
		return ErrPassword
	}
	return nil
}

// LoadPassword reads the sealed password (the user name, if one is stored, is ignored). found is false (and err nil)
// when none is saved. A file that is there but cannot be read is an error, never a silent fall back to "no password".
func LoadPassword(dir string, p sealedfile.Protector) (pw string, found bool, err error) {
	_, pw, found, err = loadCredential(dir, p)
	return pw, found, err
}

// LoadCredential reads the sealed user name (empty for the default user) and password, with the same found and error
// rules as LoadPassword. A version 1 file loads with an empty user.
func LoadCredential(dir string, p sealedfile.Protector) (user, pw string, found bool, err error) {
	return loadCredential(dir, p)
}

func loadCredential(dir string, p sealedfile.Protector) (user, pw string, found bool, err error) {
	path := passwordPath(dir)
	fi, serr := os.Lstat(path)
	if errors.Is(serr, os.ErrNotExist) {
		return "", "", false, nil
	}
	if serr != nil || !fi.Mode().IsRegular() || fi.Size() > maxPasswordFile || p == nil {
		return "", "", true, ErrPassword
	}
	sealed, rerr := os.ReadFile(path) //nolint:gosec // a fixed name inside the locked redis folder
	if rerr != nil {
		return "", "", true, ErrPassword
	}
	raw, uerr := p.Unprotect(sealed)
	if uerr != nil {
		return "", "", true, ErrPassword
	}
	defer func() {
		for i := range raw {
			raw[i] = 0
		}
	}()
	var d passwordDoc
	if json.Unmarshal(raw, &d) != nil || !validDoc(d) {
		return "", "", true, ErrPassword
	}
	return d.User, d.Pass, true, nil
}

func validDoc(d passwordDoc) bool {
	switch d.V {
	case 1:
		return d.User == "" && ValidPassword(d.Pass)
	case 2:
		return (d.User == "" || ValidUser(d.User)) && ValidPassword(d.Pass)
	}
	return false
}

// HasCredential reports whether a credential file exists in dir (no secret is read).
func HasCredential(dir string) bool { return HasPassword(dir) }

// HasPassword reports whether a password file exists in dir (no secret is read).
func HasPassword(dir string) bool {
	_, err := os.Lstat(passwordPath(dir))
	return err == nil
}

// RemovePassword deletes the sealed password. Missing is fine.
func RemovePassword(dir string) error {
	err := os.Remove(passwordPath(dir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return ErrPassword
	}
	return nil
}

// PasswordModTime is the time of the sealed file, or the zero time when there is none. The collector uses it to see
// that the owner saved or removed a password, and only then tries a refused one again.
func PasswordModTime(dir string) time.Time {
	fi, err := os.Stat(passwordPath(dir))
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}
