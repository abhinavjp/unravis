package bbsql

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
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
// A key it does not know is ignored (BL-630 review round 3): a status file a
// newer SQL service wrote must not make this build drop the cumulative report.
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
	f, err := os.Open(path) //nolint:gosec // the status file of the service's own locked data folder, checked by Lstat above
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
	if dec.Decode(&doc) != nil || dec.Decode(new(json.RawMessage)) != io.EOF || !crashReportShape(doc.CrashReport) {
		return nil
	}
	return doc.CrashReport
}

// ReportCrashes publishes ONE summary of the verified files from this start and
// acknowledges them. A failed durable write leaves the files unmarked;
// subsequent status writes retry.
//
// What the summary means (review round 2): Count is CUMULATIVE - how many crashes
// of this service have been reported so far - and NewestUTC is the time of the
// newest of them. It is bounded by the retention every reader enforces
// (crashReportShape: at most crashlog.DefaultMaxFiles), so it saturates there:
// a count of DefaultMaxFiles means "at least that many".
//
// The summary can only ever move forward, and no crash is counted twice. The
// durable report is read first and the files are split by its newest time:
//   - a file whose crash time is not after the durable newest time is a leftover
//     of a batch the durable report already counted (a start that died after the
//     durable write but before every MarkReported call). It is acknowledged
//     again but never counted a second time, and it never steps the report back;
//   - a file whose crash time is after it is a genuinely new crash: a crash
//     always happens after the start that reported the previous ones, so its
//     time is later than every time that start counted. It is added to the count.
//
// Files already marked reported are never passed in (crashlog.Unreported skips
// them), so they are never counted again either.
//
// A dump whose modification time is ahead of the clock (the clock stepped back
// after the crash) is clamped to now before it is used as the newest time, so the
// report is written and readers can answer it. Residual limit of the time rule,
// only after a clock step back: a leftover of such a clamped batch can be counted
// once more, and a new crash dated before the durable time is acknowledged but
// not counted. The count still never goes down and never leaves its bound.
func (r *Runner) ReportCrashes(files []crashlog.Finished) error {
	if len(files) == 0 {
		return nil
	}
	// More unreported files than are kept (a prune failed, or a crash loop
	// outran it): the newest DefaultMaxFiles are counted - the count saturates
	// there anyway, and every new crash is newer than every leftover, so no
	// new crash is lost from the count - and ALL of them are acknowledged
	// below. Refusing the batch instead wrote and marked nothing, so every
	// start met the same pile and the crashes were never reported.
	all := files
	if len(files) > crashlog.DefaultMaxFiles {
		files = slices.Clone(files)
		slices.SortStableFunc(files, func(a, b crashlog.Finished) int { return a.Time.Compare(b.Time) })
		files = files[len(files)-crashlog.DefaultMaxFiles:]
	}
	now := r.now()
	p := ReadCrashReport(r.Dir)
	if p == nil {
		p = &CrashReport{}
	} else {
		p = &CrashReport{Count: p.Count, NewestUTC: p.NewestUTC}
	}
	durableNewest := p.NewestUTC
	for _, f := range files {
		t := f.Time.UTC()
		if p.Count > 0 && !t.After(durableNewest) {
			continue // a leftover the durable report already counted
		}
		p.Count++
		if t.After(now) {
			t = now.UTC()
		}
		if t.After(p.NewestUTC) {
			p.NewestUTC = t
		}
	}
	p.Count = min(p.Count, crashlog.DefaultMaxFiles)
	if !crashReportShape(p) {
		return errWriteFailed
	}
	r.crashReport = p
	r.crashLoaded = true
	r.pendingCrashes = append([]crashlog.Finished(nil), all...)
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
