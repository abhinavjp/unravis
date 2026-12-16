package bbsql

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"

	"api-audit-explorer/internal/crashlog"
)

// CrashReport is a bounded LOCAL diagnostic, not part of the C11 HTTP contract.
// No dump text, filename, path or driver message belongs here.
type CrashReport struct {
	Count     int       `json:"count"`
	NewestUTC time.Time `json:"newestUTC"`
}

// ValidCrashReport accepts only the retained crash count and a nonzero UTC time
// not in the future (with the same one-minute tolerance as local failures).
func ValidCrashReport(p *CrashReport, now time.Time) bool {
	if p == nil {
		return true
	}
	_, offset := p.NewestUTC.Zone()
	return p.Count > 0 && p.Count <= crashlog.DefaultMaxFiles && !p.NewestUTC.IsZero() && offset == 0 && !p.NewestUTC.After(now.Add(time.Minute))
}

// ReadCrashReport preserves the last durable report across restarts/clean stops.
// Strict, bounded and best effort; malformed optional data never becomes text.
func ReadCrashReport(dir string, now time.Time) *CrashReport {
	path := StatusPath(dir)
	fi, err := os.Lstat(path)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 4096 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, 4097))
	if err != nil || len(b) > 4096 {
		return nil
	}
	var doc StatusDoc
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(&doc) != nil || dec.Decode(new(json.RawMessage)) != io.EOF || !ValidCrashReport(doc.CrashReport, now) {
		return nil
	}
	return doc.CrashReport
}

// ReportCrashes publishes ONE summary of the verified files from this start.
// A failed durable write leaves the files unmarked; subsequent status writes retry.
func (r *Runner) ReportCrashes(files []crashlog.Finished) error {
	if len(files) == 0 {
		return nil
	}
	if len(files) > crashlog.DefaultMaxFiles {
		return errWriteFailed
	}
	newest := files[0].Time.UTC()
	for _, f := range files {
		if f.Time.After(newest) {
			newest = f.Time.UTC()
		}
	}
	p := &CrashReport{Count: len(files), NewestUTC: newest}
	if !ValidCrashReport(p, r.now()) {
		return errWriteFailed
	}
	r.crashReport = p
	r.pendingCrashes = append([]crashlog.Finished(nil), files...)
	return r.writeStatus()
}

// WriteStatus is the single durable local SQL status writer, also used by stop.
// Sync data before the atomic replacement; Windows replacement is write-through.
func WriteStatus(dir string, doc StatusDoc) error {
	return writeStatusWithSync(dir, doc, nil)
}

func writeStatusWithSync(dir string, doc StatusDoc, syncFile func(*os.File) error) error {
	if syncFile == nil {
		syncFile = (*os.File).Sync
	}
	data, err := json.Marshal(doc)
	if err != nil {
		return errWriteFailed
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return errWriteFailed
	}
	tmp, err := os.CreateTemp(dir, "status-*.tmp")
	if err != nil {
		return errWriteFailed
	}
	name := tmp.Name()
	defer func() { _ = tmp.Close(); _ = os.Remove(name) }()
	if err := tmp.Chmod(0o600); err != nil {
		return errWriteFailed
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		return errWriteFailed
	}
	if err := syncFile(tmp); err != nil {
		return errWriteFailed
	}
	if err := tmp.Close(); err != nil {
		return errWriteFailed
	}
	if err := replaceStatus(name, filepath.Join(dir, "status.json")); err != nil {
		return errWriteFailed
	}
	return nil
}
