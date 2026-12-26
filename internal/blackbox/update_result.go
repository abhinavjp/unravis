package blackbox

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"api-audit-explorer/internal/update"
)

// BL-710: the helper that runs an update records what became of it, so a restart on the old version does not have to guess from the
// age of the pending marker. The file sits beside pending.json in the update folder, which only administrators and the system may
// write. It carries the marker's own from and to, the marker's word (markerToken), one word from a closed list and the time the word
// was written: no path, no error text, no hash of a program.

// What the helper records. "rolled-back" means the new program was put in place and did not stay: the previous program was put back
// or could not be put back. In every one of those cases the version must not be offered again. A swap that never happened leaves
// "never-started" behind: the new program never ran on this server, so the version keeps the one extra try the guard allows.
const (
	// UpdateNeverStarted says the helper was started for this marker and had not reached the swap when it last wrote.
	UpdateNeverStarted = "never-started"
	// UpdateRolledBack says the new program did not stay up and the previous program is the one in place.
	UpdateRolledBack = "rolled-back"
	// UpdateDone says the new program is in place.
	UpdateDone = "done"
)

const (
	updateResultName     = "result.json"
	updateResultMaxBytes = 1024
	pendingMaxBytes      = 4096
)

type updateResultDoc struct {
	From string `json:"from"`
	To   string `json:"to"`
	// Marker is the word of the marker the result was written for (markerToken). From, To and At alone cannot tell two attempts
	// of the same version apart when a new marker is written between the helper's check and its write. A file without it was
	// written by an earlier build of this item and is not read as a result.
	Marker  string    `json:"marker"`
	Outcome string    `json:"outcome"`
	At      time.Time `json:"at"`
}

func updateResultPath(dir string) string { return filepath.Join(dir, updateResultName) }

// markerToken is the one word that names a marker: the same from, to and time always give the same word and a different marker gives
// a different one. The updater passes it to the helper it starts, and the helper writes a result only while the marker on disk still
// has that word. It is a digest, so the word itself carries no version and no time.
func markerToken(p pending) string {
	sum := sha256.Sum256([]byte(p.From + "\x00" + p.To + "\x00" + p.At.UTC().Format(time.RFC3339Nano)))
	return hex.EncodeToString(sum[:])
}

func validUpdateOutcome(outcome string) bool {
	switch outcome {
	case UpdateNeverStarted, UpdateRolledBack, UpdateDone:
		return true
	}
	return false
}

// writeUpdateResult records an outcome for the marker the helper was started for.
func writeUpdateResult(dir string, p pending, outcome string, now time.Time) error {
	if !validUpdateOutcome(outcome) {
		return errors.New("blackbox: unknown update outcome")
	}
	b, err := json.Marshal(updateResultDoc{From: p.From, To: p.To, Marker: markerToken(p), Outcome: outcome, At: now.UTC()})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return writeFileAtomic(updateResultPath(dir), b, 0o600)
}

// readUpdateResult reads the helper's result for this marker. It answers false unless the file is a regular file of at most
// updateResultMaxBytes that holds exactly the known keys with a word from the closed list, names the marker's own from and to, carries
// the marker's own word, and has a time. Anything else, a file without the word included, is not a result for this attempt, and the
// caller falls back to the marker's age. The time is not compared with the marker's: the word already names the attempt, and a clock
// that went backwards between the two must not hide a rollback (BL-717).
func readUpdateResult(dir string, p pending) (string, bool) {
	path := updateResultPath(dir)
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > updateResultMaxBytes {
		return "", false
	}
	f, err := os.Open(path) // #nosec G304 -- the folder is the program's own update folder and the name is the constant updateResultName; the line above has just checked that it is a regular file of at most updateResultMaxBytes
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, updateResultMaxBytes+1))
	if err != nil || len(b) > updateResultMaxBytes {
		return "", false
	}
	var doc updateResultDoc
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(&doc) != nil || dec.Decode(new(json.RawMessage)) != io.EOF {
		return "", false
	}
	if !validUpdateOutcome(doc.Outcome) || doc.To == "" || doc.To != p.To || doc.From != p.From {
		return "", false
	}
	if doc.Marker == "" || doc.Marker != markerToken(p) {
		return "", false
	}
	if doc.At.IsZero() {
		return "", false
	}
	return doc.Outcome, true
}

// ForMarkerFlag is the update helper argument that names the pending marker an update was started for. The recorder's own updater
// passes it (UpdateHelperArgs) and cmd/unravis-blackbox parses it into Manager.ForMarker; both use this constant so the two cannot
// drift apart. The name is also a contract between versions: an old recorder starts the new program with it.
const ForMarkerFlag = "--for-marker"

// UpdateHelperArgs is the command line the recorder's own updater starts the verified update program with, for the program whose
// SHA-256 is sha. When the pending marker in dir can be read it adds ForMarkerFlag with that marker's word, so the helper's result
// can only ever judge that attempt; a marker that cannot be read means the helper records nothing and the age rule decides.
func UpdateHelperArgs(dir, sha string) []string {
	args := []string{"update", "--expect-sha256", sha}
	if p, ok := readPendingMarker(dir); ok {
		args = append(args, ForMarkerFlag, markerToken(p))
	}
	return args
}

// readPendingMarker reads pending.json the way Reconcile does, for the helper that has to name the marker it was started for.
func readPendingMarker(dir string) (pending, bool) {
	var p pending
	data, err := os.ReadFile(filepath.Join(dir, pendingName)) // #nosec G304 -- the folder is the program's own update folder and pendingName is a constant; nothing a person typed reaches this path
	if err != nil || len(data) > pendingMaxBytes || json.Unmarshal(data, &p) != nil {
		return p, false
	}
	return p, true
}

// noteOutcome records what became of this update attempt. It is best effort: a helper that cannot write leaves no result, and the
// service then judges the marker by its age exactly as before. Only a rollback that cannot be recorded goes on the skip list at once.
//
// A result is written only for the attempt this helper was started for: the updater passes the word of the marker it wrote, and
// nothing is written unless the marker on disk still has that word. An update started from the app's own button carries no word
// and writes nothing, and a marker that was replaced while this helper ran (another attempt of the same version) is not judged by
// this helper's outcome.
func (m *Manager) noteOutcome(outcome string) {
	if m.ForMarker == "" {
		return
	}
	progDir, err := m.Env.ProgramDir()
	if err != nil {
		return
	}
	dir := filepath.Join(progDir, "updates")
	p, ok := readPendingMarker(dir)
	if !ok || markerToken(p) != m.ForMarker {
		return
	}
	if err := writeUpdateResult(dir, p, outcome, time.Now()); err != nil && outcome == UpdateRolledBack {
		// BL-717: without this word the next start could read the old "never-started", or only the marker's age, and install the
		// version again. The skip list is another file, so it can still say it.
		(&update.Tracker{StateDir: dir}).Skip(p.To)
	}
}
