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

// crashReportShape is the part of the rule that does not depend on a reader's
// clock: a retained count and a real UTC instant. It is what a DURABLE report
// already on disk must still satisfy to be carried over to the next write.
func crashReportShape(p *CrashReport) bool {
	if p == nil {
		return true
	}
	_, offset := p.NewestUTC.Zone()
	return p.Count > 0 && p.Count <= crashlog.DefaultMaxFiles && !p.NewestUTC.IsZero() && offset == 0
}

// ValidCrashReport accepts only the retained crash count and a nonzero UTC time
// not in the future (with the same one-minute tolerance as local failures). It
// is the gate every READER uses, so a report a clock step back left dated in the
// reader's future is never answered - see ReadCrashReport for the writer side.
func ValidCrashReport(p *CrashReport, now time.Time) bool {
	if !crashReportShape(p) {
		return false
	}
	return p == nil || !p.NewestUTC.After(now.Add(time.Minute))
}

// ReadCrashReport preserves the last durable report across restarts/clean stops.
// Strict, bounded and best effort; malformed optional data never becomes text.
//
// The reader's clock is deliberately NOT part of this rule. A clock that stepped
// back after a crash leaves the durable time ahead of "now"; dropping the report
// here would make the next writeStatus write a status with no report at all and
// lose the count for good. So a report already on disk is kept whenever its count
// is in range and its time is a real UTC instant. Readers still apply
// ValidCrashReport, so nothing ahead of the clock is ever answered.
func ReadCrashReport(dir string) *CrashReport {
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
	if dec.Decode(&doc) != nil || dec.Decode(new(json.RawMessage)) != io.EOF || !crashReportShape(doc.CrashReport) {
		return nil
	}
	return doc.CrashReport
}

// ReportCrashes publishes ONE summary of the verified files from this start and
// acknowledges them. A failed durable write leaves the files unmarked;
// subsequent status writes retry.
//
// The summary can only ever move forward. The durable report is read first and
// is never replaced by a smaller count or an older time: a process that died
// after the durable write but after only some MarkReported calls leaves leftover
// files behind, and rebuilding the summary from those alone would step the count
// and the newest time BACK and lose crashes that were already reported. The
// leftovers are still marked (they were counted in the durable report), they are
// simply not counted a second time.
//
// A dump whose modification time is ahead of the clock (the clock stepped back
// after the crash) is clamped to now before it is validated, so the report is
// written instead of failing on every start forever.
func (r *Runner) ReportCrashes(files []crashlog.Finished) error {
	if len(files) == 0 {
		return nil
	}
	if len(files) > crashlog.DefaultMaxFiles {
		return errWriteFailed
	}
	now := r.now()
	newest := files[0].Time.UTC()
	for _, f := range files {
		if f.Time.After(newest) {
			newest = f.Time.UTC()
		}
	}
	if newest.After(now) {
		newest = now.UTC()
	}
	p := &CrashReport{Count: len(files), NewestUTC: newest}
	if durable := ReadCrashReport(r.Dir); durable != nil {
		if durable.Count > p.Count {
			p.Count = durable.Count
		}
		if durable.NewestUTC.After(p.NewestUTC) {
			p.NewestUTC = durable.NewestUTC
		}
	}
	if !crashReportShape(p) {
		return errWriteFailed
	}
	r.crashReport = p
	r.crashLoaded = true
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
