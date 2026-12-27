package coverage

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"
)

const recordName = "pull-record.json"
const maxRecord = 1 << 20

// copySlack is how far the clocks of the server and of the PC that pulled the copy may differ. It is also the stale limit of Judge.
const copySlack = 5 * time.Minute

// Copy says that a recording is a saved copy pulled from a server (REQ-016, BL-1185): when the pull finished, and the sentence every door says.
type Copy struct {
	PulledThrough time.Time `json:"pulledThrough"`
	Say           string    `json:"say"`
}

// CopyOf reads the pull record of a recording folder. nil means it is not a copy, or that nothing certain can be said: the ordinary rules
// apply then. newest is the newest sample of the recording.
func CopyOf(dir string, newest *time.Time, now time.Time) *Copy {
	pulled, ok := PulledThrough(dir, now)
	if !ok {
		return nil
	}
	return NewCopy(&pulled, newest, now)
}

// NewCopy checks a pull time against the recording and says the sentence. A pull that finished in the future, or before the newest sample was
// written, cannot have made this copy, so it is not believed: judged against such a time any recording would look fresh. A recording with no
// sample has nothing to judge.
func NewCopy(pulled, newest *time.Time, now time.Time) *Copy {
	if pulled == nil || newest == nil || pulled.IsZero() || pulled.Sub(now) > copySlack || newest.Sub(*pulled) > copySlack {
		return nil
	}
	at := pulled.UTC()
	layout := "2 Jan 15:04"
	if at.Year() != now.UTC().Year() {
		layout = "2 Jan 2006 15:04" // without the year a copy of last December would read as this one
	}
	say := "Saved copy. Last pulled " + at.Format(layout) + " UTC."
	if at.Sub(*newest) > copySlack {
		say += " The recorder had stopped."
	}
	return &Copy{PulledThrough: at, Say: say}
}

// AsOf is the time freshness is judged against: the end of the pull for a copy, now for a live recording.
func (c *Copy) AsOf(now time.Time) time.Time {
	if c == nil {
		return now
	}
	return c.PulledThrough
}

// PulledThrough is when the pull that made this folder finished, from its pull record. A missing, damaged, oversized or linked record, or one
// that names no time or a future time, gives false.
func PulledThrough(dir string, now time.Time) (time.Time, bool) {
	path := filepath.Join(dir, recordName)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxRecord {
		return time.Time{}, false
	}
	f, err := os.Open(path) //nolint:gosec // path is the pulled-record file; Lstat above checked it is a regular file under 1 MiB and SameFile below re-checks it
	if err != nil {
		return time.Time{}, false
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return time.Time{}, false
	}
	b, err := io.ReadAll(io.LimitReader(f, maxRecord+1))
	if err != nil || len(b) > maxRecord {
		return time.Time{}, false
	}
	var rec struct {
		Finished time.Time `json:"finished"`
	}
	if json.Unmarshal(b, &rec) != nil || rec.Finished.IsZero() || rec.Finished.Sub(now) > copySlack {
		return time.Time{}, false
	}
	return rec.Finished.UTC(), true
}
