package datadir

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// The installer's record of the AI reader (OPS-R4b-3). Next to the shared-folder record, under the same HKLM key, the installer writes where
// the reader program is, its SHA-256, and the SHA-256 thumbprints of the certificates it may be signed with. The key keeper reads them (never
// writes) and serves ops.read only to a SYSTEM process that is that program. Only an administrator can set them, so the record is trusted
// only while the key itself is owned and writable by the PC's administrators and services alone (the same test as the shared-folder record).

// ErrNoReaderPin means the installer wrote no record of the reader: nothing is served.
var ErrNoReaderPin = errors.New("no installer record of the AI reader")

// Value names under AnchorKey.
const (
	ReaderPathValue    = "OpsReaderPath"
	ReaderSHA256Value  = "OpsReaderSHA256"
	ReaderSignersValue = "OpsReaderSigners"
)

// ReaderPin is the installer's record of the reader program, and the record's own owner and access list.
type ReaderPin struct {
	Path     string
	SHA256   string   // lower-case hex of the file's SHA-256
	Signers  []string // lower-case hex SHA-256 thumbprints of the allowed signing (leaf) certificates
	Security FolderSecurity
}

var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Validate refuses a record that is not whole, whose key an unprivileged account can change, or that names no absolute program path. It
// returns the record with its hashes in lower case.
func (p ReaderPin) Validate() (ReaderPin, error) {
	if err := checkSecurity("the installer's record of the AI reader", p.Security, keyControl); err != nil {
		return ReaderPin{}, err
	}
	if !windowsAbs(p.Path) || !strings.HasSuffix(strings.ToLower(p.Path), ".exe") {
		return ReaderPin{}, fmt.Errorf("the installer's record names no reader program")
	}
	out := ReaderPin{Path: filepath.Clean(p.Path), SHA256: strings.ToLower(strings.TrimSpace(p.SHA256)), Security: p.Security}
	if !hex64.MatchString(out.SHA256) {
		return ReaderPin{}, fmt.Errorf("the installer's record has no valid hash of the reader")
	}
	if len(p.Signers) == 0 {
		return ReaderPin{}, fmt.Errorf("the installer's record names no signer of the reader")
	}
	for _, s := range p.Signers {
		s = strings.ToLower(strings.TrimSpace(s))
		if !hex64.MatchString(s) {
			return ReaderPin{}, fmt.Errorf("the installer's record has an invalid signer thumbprint")
		}
		out.Signers = append(out.Signers, s)
	}
	return out, nil
}

// windowsAbs reports whether p is a full Windows path (a drive letter and a separator, or a UNC share). It does not use filepath.IsAbs, so the
// answer is the same on every host the tests run on: the installer's record names a Windows program whatever machine reads it.
func windowsAbs(p string) bool {
	if len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') && (p[0]|0x20 >= 'a' && p[0]|0x20 <= 'z') {
		return true
	}
	return strings.HasPrefix(p, `\\`)
}
