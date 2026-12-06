package blackbox

import (
	"errors"
	"strings"
	"sync"
	"time"
)

// diskshare.go: reading network shares and folders for the Disk space card (FID-22).
//
// LOAD NOT DURATION (owner rule, 29 Nov). A share can be slow for a good reason: a server under load, a VPN, a sleeping disk.
// Cutting the read off after N seconds would call a healthy but slow server broken. So:
//   - The tick never reads a share and never waits for one. poll only STARTS a read, on its own goroutine, and returns.
//   - Each share has at most one read outstanding. While it runs the next minute's poll starts nothing: no goroutine pile-up,
//     no extra load on a server that is already slow.
//   - A read has no timeout. While it is outstanding (past shareGrace) the row says "waiting" and keeps the last good value and
//     its time. It never turns into an error by being slow.
//   - A row is "unreachable" only when Windows itself answered path not found, network unavailable, access denied or not ready
//     (classifyDiskErr: the closed set of errno values listed there, including invalid name/path, credential conflict, policy
//     block and locked-out account). Any other error keeps the row "waiting".
//   - The reading goroutine runs at background priority (runLowPriority), so a share read never competes with the server's own work.
//
// A share is read at most once a minute, like the local drives (volumesEvery). Shares are not written into the sample line (that
// line holds drive letters only, never a path): they live in /status "disks" only.
//
// A read that Windows never answers keeps its goroutine and thread until it does; there is no way to cancel the system call.
// That is one goroutine per stuck share, bounded by MaxDiskEntries. A settings change restarts the recorder, which leaves such a
// goroutine behind until Windows answers; it holds no lock and writes nothing but its own result. So that restarts do not pile
// up such goroutines, a package-level guard (shareReads) allows one outstanding read per path across all watchers: a new
// watcher whose path is still being read by an old one starts nothing and keeps the row "waiting" until the old read ends.

// ShareReader reads the free space of a share or folder path. Tests use a fake. Read may block for as long as Windows takes.
type ShareReader interface {
	Read(path string) (DiskInfo, error)
}

// shareGrace is how long an outstanding read may run before its row says "waiting". A quick read (the normal case) finishes well
// inside it, so a status call that lands during the read still sees the answer of the minute before, not a flicker.
var shareGrace = 2 * time.Second

// shareReads holds the lower-cased paths that have a read outstanding, across every shareWatch of the process. Entries are
// removed when the read returns.
var (
	shareReadsMu sync.Mutex
	shareReads   = map[string]struct{}{}
)

// acquireShareRead marks a read of path as outstanding. It reports false when another read of exactly this path already is.
func acquireShareRead(path string) bool {
	k := strings.ToLower(path)
	shareReadsMu.Lock()
	defer shareReadsMu.Unlock()
	if _, busy := shareReads[k]; busy {
		return false
	}
	shareReads[k] = struct{}{}
	return true
}

func releaseShareRead(path string) {
	shareReadsMu.Lock()
	delete(shareReads, strings.ToLower(path))
	shareReadsMu.Unlock()
}

// shareItem is one share. All fields are guarded by shareWatch.mu.
type shareItem struct {
	path      string
	inflight  bool      // a read is outstanding
	startedAt time.Time // when it started (the recorder's clock)
	lastStart time.Time
	started   bool
	have      bool // a read has succeeded at least once
	info      DiskInfo
	lastGood  time.Time
	gone      bool   // the last finished read ended with a definite Windows answer
	reason    string // its closed reason
	soft      bool   // the last finished read ended without a definite answer: still waiting
}

// shareWatch reads the shares of one recorder run.
type shareWatch struct {
	reader ShareReader
	now    func() time.Time // the recorder's clock, for the time of a finished read
	mu     sync.Mutex
	items  []*shareItem
}

func newShareWatch(r ShareReader, paths []string, now func() time.Time) *shareWatch {
	w := &shareWatch{reader: r, now: now}
	for _, p := range paths {
		if len(w.items) == MaxDiskEntries {
			break
		}
		w.items = append(w.items, &shareItem{path: p})
	}
	return w
}

// poll starts the read of every share that is due and has none outstanding. It never blocks and never reads.
func (w *shareWatch) poll(now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, it := range w.items {
		if it.inflight {
			continue
		}
		if it.started && !now.Before(it.lastStart) && now.Sub(it.lastStart) < volumesEvery {
			continue
		}
		if !acquireShareRead(it.path) {
			// An older watcher's read of this path is still hung: start nothing (a share never read shows "waiting"),
			// and try again at the next poll.
			continue
		}
		it.inflight, it.started, it.startedAt, it.lastStart = true, true, now, now
		go w.run(it)
	}
}

// run is the one outstanding read of a share, at background priority.
func (w *shareWatch) run(it *shareItem) {
	defer releaseShareRead(it.path)
	runLowPriority(func() {
		defer func() {
			if p := recover(); p != nil {
				// A panic in one read is a soft answer (waiting); it must not crash the recorder.
				w.finish(it, DiskInfo{}, errors.New("share read panicked"))
			}
		}()
		info, err := w.reader.Read(it.path)
		w.finish(it, info, err)
	})
}

// finish records the answer. Whenever it comes, however late, it is taken.
func (w *shareWatch) finish(it *shareItem, info DiskInfo, err error) {
	at := w.now()
	w.mu.Lock()
	defer w.mu.Unlock()
	it.inflight = false
	switch {
	case err == nil && info.Total > 0:
		it.have, it.info, it.lastGood = true, info, at
		it.gone, it.soft, it.reason = false, false, ""
	case err != nil:
		if reason, definite := classifyDiskErr(err); definite {
			it.gone, it.soft, it.reason = true, false, reason
		} else {
			it.gone, it.soft, it.reason = false, true, ""
		}
	default: // answered, but with no size: not an error, not a reading
		it.gone, it.soft, it.reason = false, true, ""
	}
}

// rows is the state of every share at now.
func (w *shareWatch) rows(now time.Time) []DiskRow {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := make([]DiskRow, 0, len(w.items))
	for _, it := range w.items {
		row := DiskRow{Path: it.path, Type: diskPathType(it.path)}
		outstandingLong := it.inflight && (now.Before(it.startedAt) || now.Sub(it.startedAt) >= shareGrace)
		switch {
		case outstandingLong, it.soft, !it.have && !it.gone:
			row.State = DiskWaiting
		case it.gone:
			row.State, row.Reason = DiskUnreachable, it.reason
		default:
			row.State = DiskOK
		}
		if it.have && row.State != DiskUnreachable {
			row.setValues(it.info, it.lastGood)
		} else if it.have {
			a := it.lastGood.UTC()
			row.LastGoodAt = &a
		}
		out = append(out, row)
	}
	return out
}
