package bbmongo

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"api-audit-explorer/internal/sealedfile"
)

// CredentialFile is the sealed Mongo credential inside the Blackbox's locked mongo folder. The folder's access list is
// what keeps other accounts away from it; the seal keeps it unreadable off this PC. The user name, password and the
// server address live only inside the sealed document, so a hand-edited blackbox.json can never send the password to
// another host.
const CredentialFile = "credential.sealed" //nolint:gosec // a file name, not a credential

const maxCredentialFile = 4 << 10

// DefaultAuthDB is the authentication database used when none is given.
const DefaultAuthDB = "admin"

// ErrCredential is the one error of the store. It never carries a secret, a path or the cause.
var ErrCredential = errors.New("bbmongo: the Mongo credential could not be saved or read")

// Credential is what the sealed file holds: who to log in as and the one server to send it to.
type Credential struct {
	User       string
	Password   string
	Host       string
	Port       int
	AuthDB     string // empty is stored as "admin"
	TLS        bool
	Mech       string // "" lets the driver choose
	AcceptWide bool   // the owner accepted a user with more rights than read-only
}

// credentialDoc is version 1 of the sealed document.
type credentialDoc struct {
	V          int    `json:"v"`
	User       string `json:"user"`
	Pass       string `json:"password"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	AuthDB     string `json:"authDb"`
	TLS        bool   `json:"tls"`
	Mech       string `json:"mech"`
	AcceptWide bool   `json:"acceptWide"`
}

func credentialPath(dir string) string { return filepath.Join(dir, CredentialFile) }

func hasControl(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f })
}

// ValidUser says whether user can be stored: 1 to 128 bytes of valid UTF-8, no control character (C0 or C1), no space, no DEL.
func ValidUser(user string) bool {
	if user == "" || len(user) > 128 {
		return false
	}
	return utf8.ValidString(user) && !strings.ContainsFunc(user, func(r rune) bool { return r <= 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) })
}

// ValidPassword says whether pw can be stored: 1 to 256 bytes and no control character.
func ValidPassword(pw string) bool {
	return pw != "" && len(pw) <= 256 && !hasControl(pw)
}

// ValidAuthDB says whether name can be an authentication database: 1 to 64 bytes, none of / \ . $ NUL or space.
// An empty name means the default (admin) and is handled by the caller, not here.
func ValidAuthDB(name string) bool {
	if name == "" || len(name) > 64 || !utf8.ValidString(name) {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool { return r <= 0x20 || r == 0x7f || strings.ContainsRune(`/\.$`, r) })
}

func validMech(m string) bool {
	return m == "" || m == "SCRAM-SHA-1" || m == "SCRAM-SHA-256"
}

func validCredential(d credentialDoc) bool {
	if !ValidUser(d.User) || !ValidPassword(d.Pass) || !ValidAuthDB(d.AuthDB) || !validMech(d.Mech) {
		return false
	}
	// the address must pass the parser too, so a damaged or planted document cannot name an odd host
	addr := d.Host
	if strings.Contains(addr, ":") {
		addr = "[" + addr + "]"
	}
	h, p, err := ParseAddress(addr + ":" + strconv.Itoa(d.Port))
	return err == nil && h == d.Host && p == d.Port
}

// SaveCredential seals c into dir. The folder must already exist (the caller creates and locks it); this never creates
// one, so a password is never written into a folder that was not locked first.
func SaveCredential(dir string, c Credential, p sealedfile.Protector) error {
	if c.AuthDB == "" {
		c.AuthDB = DefaultAuthDB
	}
	doc := credentialDoc{V: 1, User: c.User, Pass: c.Password, Host: c.Host, Port: c.Port, AuthDB: c.AuthDB, TLS: c.TLS, Mech: c.Mech, AcceptWide: c.AcceptWide}
	if p == nil || !validCredential(doc) {
		return ErrCredential
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || fi.Mode()&os.ModeSymlink != 0 {
		return ErrCredential
	}
	raw, err := json.Marshal(doc) //nolint:gosec // the document is sealed before it is stored
	if err != nil {
		return ErrCredential
	}
	sealed, err := p.Protect(raw)
	wipe(raw)
	if err != nil {
		return ErrCredential
	}
	if err := sealedfile.WriteAtomic(credentialPath(dir), "credential-*.tmp", sealed); err != nil {
		return ErrCredential
	}
	return nil
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// LoadCredential reads the sealed credential. found is false (and err nil) when none is saved. A file that is there but
// cannot be read is an error, never a silent fall back to "no credential".
func LoadCredential(dir string, p sealedfile.Protector) (c Credential, found bool, err error) {
	path := credentialPath(dir)
	fi, serr := os.Lstat(path)
	if errors.Is(serr, os.ErrNotExist) {
		return Credential{}, false, nil
	}
	if serr != nil || !fi.Mode().IsRegular() || fi.Size() > maxCredentialFile || p == nil {
		return Credential{}, true, ErrCredential
	}
	sealed, rerr := os.ReadFile(path) //nolint:gosec // a fixed name inside the locked mongo folder
	if rerr != nil {
		return Credential{}, true, ErrCredential
	}
	raw, uerr := p.Unprotect(sealed)
	if uerr != nil {
		return Credential{}, true, ErrCredential
	}
	defer wipe(raw)
	var d credentialDoc
	if json.Unmarshal(raw, &d) != nil || d.V != 1 || !validCredential(d) {
		return Credential{}, true, ErrCredential
	}
	return Credential{User: d.User, Password: d.Pass, Host: d.Host, Port: d.Port, AuthDB: d.AuthDB, TLS: d.TLS, Mech: d.Mech, AcceptWide: d.AcceptWide}, true, nil
}

// HasCredential reports whether a credential file exists in dir (no secret is read).
func HasCredential(dir string) bool {
	_, err := os.Lstat(credentialPath(dir))
	return err == nil
}

// RemoveCredential deletes the sealed credential. Missing is fine.
func RemoveCredential(dir string) error {
	err := os.Remove(credentialPath(dir))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return ErrCredential
	}
	return nil
}

// CredentialModTime is the time of the sealed file, or the zero time when there is none. The collector uses it to see
// that the owner saved or removed a credential, and only then tries a refused one again.
func CredentialModTime(dir string) time.Time {
	fi, err := os.Stat(credentialPath(dir))
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}
