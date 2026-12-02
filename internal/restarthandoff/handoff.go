// Package restarthandoff lets the app that launches an update hand its address and session to the copy that starts after the update, so
// the browser page that pressed Update now can reload onto the new version instead of being left behind (docs/ui/update-restart-flow.md).
//
// The old app writes {port, token, expires} just before it starts the setup program. The next copy of the app takes the record once, at
// startup, and deletes it: if the port is still free it listens there with the same session, so the old page's session is still valid and a
// second browser tab is not needed. A record that is old, malformed or oversized is deleted and ignored, and the new copy then starts as it
// always did (a random port, a new session).
//
// The record holds the session token, so it is written like the session file next to it: owner-only, atomically, and removed as soon as it
// has been read or has failed to launch. Its life is short and the same token already sits in session.json while the app runs.
package restarthandoff

import (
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

// Life is how long a record stays good: long enough for a download-free setup and a slow disk, short enough that a record left by a
// failed update is gone before it could surprise a later start.
const Life = 10 * time.Minute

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
	return os.Rename(name, path)
}

// Remove deletes the record. A record that is not there is fine.
func Remove(path string) { _ = os.Remove(path) }

// Take reads the record at path and always deletes it, whatever it held: a handoff is used at most once. ok is true only for a record that
// is well formed, has not expired (and does not claim to outlive Life, which a hand-edited file might), and names a usable port and token.
func Take(path string, now time.Time) (rec Record, ok bool) {
	file, err := os.Open(path)
	if err != nil {
		return Record{}, false
	}
	data, readErr := io.ReadAll(io.LimitReader(file, maxRecordBytes+1))
	file.Close()
	Remove(path)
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
