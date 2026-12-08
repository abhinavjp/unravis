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

func PulledThrough(dir string) (time.Time, bool) {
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
	if json.Unmarshal(b, &rec) != nil || rec.Finished.IsZero() || rec.Finished.After(time.Now().Add(5*time.Minute)) {
		return time.Time{}, false
	}
	return rec.Finished.UTC(), true
}
