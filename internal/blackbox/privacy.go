package blackbox

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Names and addresses of the dependencies an administrator configured are recorded as keyed hashes: equal values hash
// the same on one installation, so a change or a match shows, and the value cannot be guessed without the key. An
// administrator can turn readable names on (Config.Privacy, or per probe request). Nothing about clients, users or
// hosts that were not configured is recorded either way.

// PrivacySettings is the "privacy" block of blackbox.json.
type PrivacySettings struct {
	ShowNames bool `json:"showNames,omitempty"`
}

// ShowNamesNotice is shown wherever a hashed name is offered and wherever readable names are turned on.
const ShowNamesNotice = `Names and addresses are hidden. To see them, set "privacy": {"showNames": true} in blackbox.json, ` +
	`or ask for this one read with --show-names. Readable names are then kept in recordings, exports and support ` +
	`bundles, so anyone who gets those files learns which servers this one depends on.`

// CapPrivacyShowNames is the capability of a recorder that reads "privacy" from blackbox.json. An older recorder refuses the key.
const CapPrivacyShowNames = "privacy.showNames"

// SupportsPrivacy says whether a recorder that reported these capabilities reads "privacy".
func SupportsPrivacy(capabilities []string) bool {
	return slices.Contains(capabilities, CapPrivacyShowNames)
}

const scrubKeyFile = "scrub.key"

// Scrubber hashes or passes through one installation's dependency names.
type Scrubber struct {
	key  []byte
	show bool
}

// LoadScrubber reads the installation's key from dir, making a random one the first time.
func LoadScrubber(dir string, show bool) (*Scrubber, error) {
	path := filepath.Join(dir, scrubKeyFile)
	key, err := os.ReadFile(path) //nolint:gosec // the key file in the recorder's own folder
	if errors.Is(err, fs.ErrNotExist) {
		key = make([]byte, 32)
		if _, err = rand.Read(key); err != nil {
			return nil, err
		}
		var f *os.File
		f, err = os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // the key file in the recorder's own folder
		if errors.Is(err, fs.ErrExist) {
			key, err = os.ReadFile(path) //nolint:gosec // the key file in the recorder's own folder
		} else if err == nil {
			_, err = f.Write(key)
			err = errors.Join(err, f.Close())
		}
	}
	if err != nil {
		return nil, err
	}
	if len(key) < 32 {
		return nil, errors.New("the scrub key file is too short")
	}
	return &Scrubber{key: key, show: show}, nil
}

// Name returns the value itself when readable names are on, otherwise "h:" and 16 hex characters. A nil Scrubber
// (no key could be read) hides the value altogether: it never falls back to the readable one.
func (s *Scrubber) Name(v string) string {
	if v == "" {
		return ""
	}
	if s == nil {
		return "hidden"
	}
	if s.show {
		return clip(v)
	}
	m := hmac.New(sha256.New, s.key)
	m.Write([]byte(strings.ToLower(v)))
	return "h:" + hex.EncodeToString(m.Sum(nil)[:8])
}
