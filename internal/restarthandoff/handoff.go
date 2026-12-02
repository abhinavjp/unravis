// Package restarthandoff lets the app that launches an update hand its address and session to the copy that starts after the update, so
// the browser page that pressed Update now can reload onto the new version instead of being left behind (docs/ui/update-restart-flow.md).
//
// The old app writes {port, token, expires} just before it starts the setup program. The next copy of the app takes the record once, at
// startup, and deletes it: if the port is still free it listens there with the same session, so the old page's session is still valid and a
// second browser tab is not needed. A record that is old, malformed or oversized is deleted and ignored, and the new copy then starts as it
// always did (a random port, a new session).
//
// The record holds the session token, so it is written like the session file next to it: owner-only, atomically, and removed as soon as it
// has been claimed or has failed to launch. Its life is short (two minutes) and the same token already sits in session.json while the app
// runs. It is claimed by renaming it to a name nobody else looks for, so a record that cannot be deleted can never be adopted by a later start.
package restarthandoff

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"api-audit-explorer/internal/mcp"
)

// FileName is the record's name inside the session folder (mcp.SessionDir).
const FileName = "update-restart.json"

// Life is how long a record stays good: long enough for a setup program and a slow disk, short enough that a record left by a cancelled
// or failed update is gone before it could surprise a later start. A setup that waits longer than this (a slow administrator prompt)
// only costs the page its reload: the new copy then starts on a new address and opens its own page, as it always did.
const Life = 2 * time.Minute

// claimPrefix names a record being claimed. Anything left under this name by a crash is swept at the next Take.
const claimPrefix = ".restart-claim-"

// The file operations, replaceable in tests (a locked file or a failed delete is not easy to make portably).
var (
	renameFile = os.Rename
	removeFile = os.Remove
)

// maxRecordBytes caps what Take reads, so a replaced file cannot make the start read a huge one.
const maxRecordBytes = 16 << 10

// Record is what one app hands to the next.
type Record struct {
	Port    int       `json:"port"`
	Token   string    `json:"token"`
	Expires time.Time `json:"expires"`
}

// Path is the record's file inside dir.
func Path(dir string) string { return filepath.Join(dir, FileName) }

// Write stores the handoff at path, owner-only: the temporary file is restricted by secure before the token is written to it, then renamed
// into place so a reader never sees half a file. It writes nothing when the port or token is not usable or secure fails.
func Write(path string, port int, token string, now time.Time, secure func(file string) error) error {
	if port < 1 || port > 65535 || !mcp.ValidToken(token) {
		return errors.New("invalid restart handoff")
	}
	data, err := json.Marshal(Record{Port: port, Token: token, Expires: now.Add(Life).UTC()})
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	// An older record must not survive a write that fails (on Windows a rename onto a locked file fails and would leave the old one in place
	// for the new copy to adopt), so it goes first and again if the rename fails.
	if err := removeFile(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("an older restart handoff could not be removed")
	}
	temp, err := os.CreateTemp(dir, ".restart-*.tmp")
	if err != nil {
		return err
	}
	name := temp.Name()
	defer os.Remove(name) // no-op after a successful rename
	if secure != nil {
		if err := secure(name); err != nil {
			temp.Close()
			return errors.New("restart handoff could not be restricted to this user")
		}
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := renameFile(name, path); err != nil {
		_ = removeFile(path)
		return err
	}
	return nil
}

// Remove deletes the record. A record that is not there is fine.
func Remove(path string) { _ = removeFile(path) }

// RemoveExpired deletes the record when it is past its life or cannot be read as one. The app that launched a setup calls it once the life
// is over, for the case where the setup never took the app down (cancelled, or failed after it started).
func RemoveExpired(path string, now time.Time) {
	data, err := readLimited(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var rec Record
	if err != nil || len(data) > maxRecordBytes || json.Unmarshal(data, &rec) != nil || !now.Before(rec.Expires) {
		Remove(path)
	}
}

func readLimited(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(io.LimitReader(file, maxRecordBytes+1))
}

// claim moves the record to a name of its own and returns it. A start that loses the race, or cannot rename, gets nothing: the record is
// never read in place, so one that cannot be deleted afterwards is not left where another start would find it.
func claim(path string) (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	claimed := filepath.Join(filepath.Dir(path), claimPrefix+hex.EncodeToString(raw[:])+".json")
	if err := renameFile(path, claimed); err != nil {
		return "", err
	}
	return claimed, nil
}

// Take claims the record at path (a rename to a unique name), reads it and deletes it, whatever it held: a handoff is used at most once.
// If the claim fails there is no record, and the original is deleted if that can be done. ok is true only for a record that is well
// formed, has not expired (and does not claim to outlive Life, which a hand-edited file might), and names a usable port and token.
func Take(path string, now time.Time) (rec Record, ok bool) {
	sweepClaims(filepath.Dir(path))
	claimed, err := claim(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			Remove(path)
		}
		return Record{}, false
	}
	data, readErr := readLimited(claimed)
	Remove(claimed)
	if readErr != nil || len(data) > maxRecordBytes {
		return Record{}, false
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		return Record{}, false
	}
	if rec.Port < 1 || rec.Port > 65535 || !mcp.ValidToken(rec.Token) {
		return Record{}, false
	}
	if !now.Before(rec.Expires) || rec.Expires.After(now.Add(Life+time.Minute)) {
		return Record{}, false
	}
	return rec, true
}

// sweepClaims removes claimed records a crashed start left behind.
func sweepClaims(dir string) {
	old, _ := filepath.Glob(filepath.Join(dir, claimPrefix+"*.json"))
	for _, name := range old {
		Remove(name)
	}
}
