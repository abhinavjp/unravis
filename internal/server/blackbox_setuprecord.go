package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"api-audit-explorer/internal/sealedfile"
)

// The app's own record of what this person set up for the recorder on this PC: how the SQL service signs in, the server and the login name,
// and the Mongo user. The recorder keeps the secret and reports only a method and a time (it must never learn a name), so the name the person
// typed is the one thing only this app can show. The record is sealed for the current user, like the saved Redis list, in the app's own
// data folder and never in the key keeper. It holds no password, ever. It is a memory aid and not a source of truth: the this-PC block
// uses a name from it only while the recorder's own time still equals the time written here (see fillSignIn and fillMongo).

const (
	bbSetupFileName = "blackbox-setup.sealed"
	bbSetupMaxFile  = 16 << 10
	bbSetupMaxText  = 200
	bbSetupVersion  = 1

	// bbSQLWindowsLogin is the account the SQL service runs as. With Windows sign-in this constant is the login name, so nothing is read
	// from the record and nothing is exposed.
	bbSQLWindowsLogin = `NT SERVICE\UnravisBlackboxSql`
)

// bbSetupDoc is the file's content. A part is empty when it was never set up or has been cleared.
type bbSetupDoc struct {
	Version         int    `json:"v"`
	SQLSignIn       string `json:"sqlSignIn,omitempty"`
	SQLServer       string `json:"sqlServer,omitempty"`
	SQLLogin        string `json:"sqlLogin,omitempty"`
	SQLSavedID      string `json:"sqlSavedID,omitempty"`
	SQLLoginSavedAt string `json:"sqlLoginSavedAt,omitempty"`
	MongoUser       string `json:"mongoUser,omitempty"`
	MongoAuthDB     string `json:"mongoAuthDb,omitempty"`
	MongoSavedAt    string `json:"mongoSavedAt,omitempty"`
	// MongoTLSMode is the encryption mode of the saved login (off, system, custom, insecure), kept for the other-server status line.
	MongoTLSMode string `json:"mongoTlsMode,omitempty"`
}

// bbSetupRecord is the sealed file. A nil record keeps nothing and answers "no record", so a build with no data folder (and the demo)
// still works.
type bbSetupRecord struct {
	path      string
	protector sealedfile.Protector
}

// newBBSetupRecord opens the record at path. No path means no record. No protector means the current user's own sealing, which is not
// available off Windows: then there is no record, and the page shows no name (it never writes the record in the clear).
func newBBSetupRecord(path string, protector sealedfile.Protector) *bbSetupRecord {
	if path == "" {
		return nil
	}
	if protector == nil {
		var err error
		if protector, err = sealedfile.CurrentUser(); err != nil || protector == nil {
			return nil
		}
	}
	return &bbSetupRecord{path: path, protector: protector}
}

// DefaultBlackboxSetupPath is where the record lives: beside the saved connections, in the same folder the Redis list uses.
func DefaultBlackboxSetupPath(getenv func(string) string) string {
	base := ""
	if getenv != nil {
		base = getenv("AUDIT_CONFIG_DIR")
	}
	if base == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return ""
		}
		base = filepath.Join(dir, "APIAuditExplorer")
	}
	return filepath.Join(base, bbSetupFileName)
}

// read answers the record, or an empty one when there is none, it is damaged, it is too large, or it cannot be opened by this account. It
// never fails: a missing or broken record means "no name to show", not an error page.
func (r *bbSetupRecord) read() bbSetupDoc {
	if r == nil {
		return bbSetupDoc{}
	}
	unlock, err := sealedfile.Lock(r.path)
	if err != nil {
		return bbSetupDoc{}
	}
	defer unlock()
	return r.readLocked()
}

func (r *bbSetupRecord) readLocked() bbSetupDoc {
	file, err := os.Open(r.path)
	if err != nil {
		return bbSetupDoc{}
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, bbSetupMaxFile+1))
	if err != nil || len(data) == 0 || len(data) > bbSetupMaxFile {
		return bbSetupDoc{}
	}
	plain, err := r.protector.Unprotect(data)
	if err != nil || len(plain) == 0 || len(plain) > bbSetupMaxFile {
		return bbSetupDoc{}
	}
	var d bbSetupDoc
	if json.NewDecoder(bytes.NewReader(plain)).Decode(&d) != nil || d.Version != bbSetupVersion {
		return bbSetupDoc{}
	}
	return d.cleaned()
}

// update reads the record (an empty one when damaged), lets change edit it, and writes it back atomically. The two parts are separate:
// a change to one never touches the other. An error means nothing was written; callers treat the record as best effort.
func (r *bbSetupRecord) update(change func(*bbSetupDoc)) error {
	if r == nil {
		return nil
	}
	unlock, err := sealedfile.Lock(r.path)
	if err != nil {
		return err
	}
	defer unlock()
	d := r.readLocked()
	change(&d)
	d = d.cleaned()
	d.Version = bbSetupVersion
	plain, err := json.Marshal(d)
	if err != nil || len(plain) > bbSetupMaxFile {
		return errors.New("the set-up record is too large")
	}
	sealed, err := r.protector.Protect(plain)
	if err != nil || len(sealed) == 0 || len(sealed) > bbSetupMaxFile {
		return errors.New("the set-up record could not be sealed")
	}
	return sealedfile.WriteAtomic(r.path, ".blackbox-setup-*.tmp", sealed)
}

// saveSQL remembers what the person set up. The method is "windows" or "sql"; with Windows sign-in no server, name or time is kept.
func (r *bbSetupRecord) saveSQL(method, server, login, savedID string, savedAt time.Time) error {
	return r.update(func(d *bbSetupDoc) {
		d.clearSQL()
		d.SQLSignIn = method
		if method != "sql" {
			return
		}
		d.SQLServer, d.SQLLogin, d.SQLSavedID = server, login, savedID
		if !savedAt.IsZero() {
			d.SQLLoginSavedAt = savedAt.UTC().Format(time.RFC3339)
		}
	})
}

// saveMongo remembers the Mongo user and login database the person saved, with the time the recorder reports for the sealed login.
func (r *bbSetupRecord) saveMongo(user, authDB, tlsMode string, savedAt time.Time) error {
	return r.update(func(d *bbSetupDoc) {
		d.clearMongo()
		d.MongoUser, d.MongoAuthDB, d.MongoTLSMode = user, authDB, tlsMode
		if !savedAt.IsZero() {
			d.MongoSavedAt = savedAt.UTC().Format(time.RFC3339)
		}
	})
}

func (r *bbSetupRecord) clearSQL() error {
	return r.update(func(d *bbSetupDoc) { d.clearSQL() })
}

func (r *bbSetupRecord) clearMongo() error {
	return r.update(func(d *bbSetupDoc) { d.clearMongo() })
}

func (d *bbSetupDoc) clearSQL() {
	d.SQLSignIn, d.SQLServer, d.SQLLogin, d.SQLSavedID, d.SQLLoginSavedAt = "", "", "", "", ""
}

func (d *bbSetupDoc) clearMongo() {
	d.MongoUser, d.MongoAuthDB, d.MongoSavedAt, d.MongoTLSMode = "", "", "", ""
}

// cleaned drops control characters and caps every text, so a record that was edited or damaged cannot put anything odd on the page.
func (d bbSetupDoc) cleaned() bbSetupDoc {
	c := func(s string) string {
		return capRunes(strings.TrimSpace(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, s)), bbSetupMaxText)
	}
	if d.SQLSignIn != "sql" && d.SQLSignIn != "windows" {
		d.clearSQL()
	}
	d.SQLServer, d.SQLLogin, d.SQLSavedID = c(d.SQLServer), c(d.SQLLogin), c(d.SQLSavedID)
	d.SQLLoginSavedAt, d.MongoSavedAt = c(d.SQLLoginSavedAt), c(d.MongoSavedAt)
	d.MongoUser, d.MongoAuthDB, d.MongoTLSMode = c(d.MongoUser), c(d.MongoAuthDB), c(d.MongoTLSMode)
	return d
}

// sameSecond says whether two RFC3339 times are the same moment at one-second precision, in UTC. A time that does not parse never matches,
// and neither does an empty one, so "no time on either side" is never a match.
func sameSecond(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339, strings.TrimSpace(a))
	tb, errB := time.Parse(time.RFC3339, strings.TrimSpace(b))
	if errA != nil || errB != nil || ta.IsZero() || tb.IsZero() {
		return false
	}
	return ta.UTC().Truncate(time.Second).Equal(tb.UTC().Truncate(time.Second))
}
