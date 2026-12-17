package blackbox

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Limits on the logs catalogue scan, so a huge log tree cannot slow a sample.
const (
	logMaxDepth = 4
	// logMaxVisited is the most directory entries (files and folders, of any
	// kind) one scan reads across ALL roots. It is enforced while reading, not
	// after: a folder of 200,000 files costs 5,000 entries, not 200,000
	// (SWP-1129-1; budget record docs/blackbox/SWP-1129-1-footprint.md).
	logMaxVisited = 5000
	// logReadBatch is how many entries one ReadDir call takes, so the budget
	// stops the scan between batches instead of after a whole folder listing.
	logReadBatch = 64
)

// logReadDir is the batched directory-read seam: tests wrap it to count how
// many entries a scan fetched.
var logReadDir = func(f *os.File, n int) ([]fs.DirEntry, error) { return f.ReadDir(n) }

// LogScanStatus says how much of the log folders a scan read, so a partly read
// scan is never presented as complete.
type LogScanStatus struct {
	// Visited is how many directory entries the scan read.
	Visited int
	// Truncated is true when the entry budget stopped the scan before every
	// folder was read: the newest logs of a very large folder may be missing.
	Truncated bool
	// Unreadable counts folders that could not be opened or were refused (a
	// link, junction or other reparse alias). A folder that does not exist is
	// normal and is not counted.
	Unreadable int
}

// CatalogueLogs lists the log files (*.log) under the given folders: path, size
// and time of last write. File content is never opened. The newest MaxLogEntries
// files are returned, newest first. A folder that does not exist is skipped.
func CatalogueLogs(roots []string) []LogEntry {
	all, _ := CatalogueLogsStatus(roots)
	return all
}

// CatalogueLogsStatus is CatalogueLogs with the scan status.
//
// The scan is a bounded, batched directory read, never filepath.WalkDir (which
// reads and sorts a whole folder before any limit can act). At most
// logMaxVisited entries are read in all, in batches of logReadBatch, to depth
// logMaxDepth; only the newest MaxLogEntries log files are kept in memory.
// Links, junctions and other reparse aliases are not followed or listed.
func CatalogueLogsStatus(roots []string) ([]LogEntry, LogScanStatus) {
	all, st, _ := catalogueLogsStatus(roots, nil)
	return all, st
}

// catalogueLogsStatus is CatalogueLogsStatus with a stop channel, for the walk
// that runs off the tick goroutine (SWP-1129-1). The scan stops at its next
// batch or folder boundary once stop is closed and then reports ok=false, so a
// cancelled walk never hands back a part-read catalogue. A nil stop never
// cancels: the budget, the newest-200 trimming, the depth and visit caps and the
// link handling are exactly those of the plain scan.
func catalogueLogsStatus(roots []string, stop <-chan struct{}) ([]LogEntry, LogScanStatus, bool) {
	var st LogScanStatus
	var all []LogEntry
	cancelled := false
	// halt is true once stop is closed; a nil stop never fires.
	halt := func() bool {
		select {
		case <-stop:
			cancelled = true
			return true
		default:
			return false
		}
	}
	// trim keeps the newest MaxLogEntries; called when the slice doubles so the
	// memory stays bounded however many log files a folder holds.
	trim := func() {
		sort.Slice(all, func(i, j int) bool { return logNewer(all[i], all[j]) })
		if len(all) > MaxLogEntries {
			all = all[:MaxLogEntries]
		}
	}
	var scan func(dir string, depth int)
	scan = func(dir string, depth int) {
		if halt() {
			return
		}
		f, err := os.Open(dir) //nolint:gosec // a directory handle, never a log's content
		if err != nil {
			if !os.IsNotExist(err) {
				st.Unreadable++
			}
			return
		}
		defer func() { _ = f.Close() }()
		var subs []string
		for {
			if halt() {
				return
			}
			room := logMaxVisited - st.Visited
			if room <= 0 {
				st.Truncated = true // there may be more here than the scan may read
				break
			}
			batch, rerr := logReadDir(f, min(logReadBatch, room))
			st.Visited += len(batch)
			for _, d := range batch {
				switch {
				case IsLinkAt(d.Type(), dir, d.Name()):
					// not followed, not listed (a junction is ModeIrregular on Windows)
				case d.IsDir():
					if depth+1 < logMaxDepth {
						subs = append(subs, d.Name())
					}
				case strings.EqualFold(filepath.Ext(d.Name()), ".log"):
					if info, ierr := d.Info(); ierr == nil {
						all = append(all, LogEntry{Path: filepath.Join(dir, d.Name()), Size: info.Size(), MTime: info.ModTime().UTC().Truncate(time.Second)})
					}
				}
			}
			if len(all) >= 2*MaxLogEntries {
				trim()
			}
			if rerr != nil || len(batch) == 0 {
				break
			}
		}
		sort.Strings(subs)
		for _, name := range subs {
			if halt() {
				return
			}
			if st.Visited >= logMaxVisited {
				st.Truncated = true
				return
			}
			scan(filepath.Join(dir, name), depth+1)
		}
	}
	for _, root := range roots {
		if halt() {
			break
		}
		// The budget is checked before the next root is opened: a spent scan
		// touches no other folder.
		if st.Visited >= logMaxVisited {
			st.Truncated = true
			break
		}
		root = filepath.Clean(root)
		li, err := os.Lstat(root)
		if err != nil {
			if !os.IsNotExist(err) {
				st.Unreadable++
			}
			continue
		}
		if !li.IsDir() || IsLinkAt(li.Mode(), root, "") {
			st.Unreadable++ // a link or reparse root is refused, not followed
			continue
		}
		scan(root, 0)
	}
	trim()
	return all, st, !cancelled
}

// logNewer orders log entries newest first, ties by path.
func logNewer(a, b LogEntry) bool {
	if !a.MTime.Equal(b.MTime) {
		return a.MTime.After(b.MTime)
	}
	return a.Path < b.Path
}

// MergeLogRoots adds the folders the sources manifest found (for example IIS sites logging outside the default folder) to
// the configured roots. A found folder is skipped when a configured one is the same or holds it, so nothing is walked
// twice. The result never has more than maxLogPaths folders; the configured ones always come first.
func MergeLogRoots(configured, found []string) []string {
	out := append([]string(nil), configured...)
	key := func(p string) string {
		return strings.ToLower(strings.TrimRight(filepath.Clean(p), `\/`))
	}
	covers := func(root, p string) bool {
		r, q := key(root), key(p)
		return q == r || strings.HasPrefix(q, r+`\`) || strings.HasPrefix(q, r+`/`)
	}
	for _, f := range found {
		if len(out) >= maxLogPaths {
			break
		}
		if strings.TrimSpace(f) == "" {
			continue
		}
		dup := false
		for _, r := range out {
			if covers(r, f) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, f)
		}
	}
	return out
}
