package server

import (
	"errors"
	"math"
	"net/http"
	"strings"
	"sync"
	"syscall"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// The path "Test" of the Disk space picker (FID-22): check one share or folder without ever holding the request on it.
//
// LOAD NOT DURATION (owner rule, 29 Nov). A slow share is never an error and never times out:
//   - The read starts on its own goroutine and the route answers "waiting" at once. The caller asks the same route again until the
//     state is ok or unreachable.
//   - At most one read is outstanding per path. Asking again while it runs starts nothing and answers "waiting".
//   - There is no timeout. A read that Windows never answers keeps its goroutine until Windows does.
//   - "unreachable" is said only when Windows itself said path not found, network unavailable, access denied or not ready. Any other
//     error is not an answer, so the state stays "waiting" and the next ask (after bbPathKeep) reads again.
//
// The numbers of one finished read are kept for bbPathKeep so that polling callers all see the same answer. At most bbPathBusy reads run
// at once; a path asked about while all of them are taken answers "waiting" and is started by a later ask.

// bbPathReader reads one path. Tests replace it with a fake; the program reads with Windows.
var bbPathReader blackbox.ShareReader = blackbox.OSShares{}

const (
	// bbPathKeep is how long a finished answer is served again before the next ask reads afresh.
	bbPathKeep = 15 * time.Second
	// bbPathBusy bounds the reads outstanding at once (the recorder's own bound: one per entry, 16 entries).
	bbPathBusy = blackbox.MaxDiskEntries
	// bbPathMemory bounds the finished answers kept.
	bbPathMemory = 64
)

// The states of a path check. They are the recorder's row states that a single check can reach.
const (
	bbPathWaiting     = "waiting"
	bbPathOK          = "ok"
	bbPathUnreachable = "unreachable"
)

// bbPathCheck is the answer for one path. Reason is the recorder's closed set (notFound, accessDenied, unavailable, notReady), never
// raw error text.
type bbPathCheck struct {
	Path        string     `json:"path"`
	Type        string     `json:"type"`
	State       string     `json:"state"`
	Reason      string     `json:"reason,omitempty"`
	FreePercent *float64   `json:"freePercent,omitempty"`
	FreeBytes   *uint64    `json:"freeBytes,omitempty"`
	TotalBytes  *uint64    `json:"totalBytes,omitempty"`
	CheckedAt   *time.Time `json:"checkedAt,omitempty"`
}

type bbPathItem struct {
	inflight bool
	done     bool
	res      bbPathCheck
	at       time.Time
}

type bbPathTests struct {
	mu    sync.Mutex
	items map[string]*bbPathItem
}

// bbPaths is the one set of checks of this program.
var bbPaths = &bbPathTests{items: map[string]*bbPathItem{}}

// bbPathKind is "share" for \\server\share and "folder" for a folder on a drive letter, the recorder's two path types.
func bbPathKind(p string) string {
	if strings.HasPrefix(p, `\\`) {
		return blackbox.DiskTypeShare
	}
	return blackbox.DiskTypeFolder
}

// check answers for a path that NormalizeDiskPath has already accepted. It never reads on the caller's goroutine and never waits for a read.
func (t *bbPathTests) check(path string, now time.Time) bbPathCheck {
	key := strings.ToLower(path)
	waiting := bbPathCheck{Path: path, Type: bbPathKind(path), State: bbPathWaiting}
	t.mu.Lock()
	defer t.mu.Unlock()
	it := t.items[key]
	if it != nil {
		if it.inflight {
			return waiting
		}
		if it.done && now.Sub(it.at) < bbPathKeep && !now.Before(it.at) {
			return it.res
		}
	}
	busy := 0
	for _, o := range t.items {
		if o.inflight {
			busy++
		}
	}
	if busy >= bbPathBusy {
		return waiting
	}
	if it == nil {
		t.evictLocked()
		it = &bbPathItem{}
		t.items[key] = it
	}
	it.inflight = true
	reader := bbPathReader
	go t.run(key, it, path, reader)
	return waiting
}

// run is the one outstanding read of a path. It has no timeout.
func (t *bbPathTests) run(key string, it *bbPathItem, path string, reader blackbox.ShareReader) {
	info, err := reader.Read(path)
	at := time.Now().UTC()
	res := bbPathCheck{Path: path, Type: bbPathKind(path), State: bbPathWaiting}
	switch {
	case err == nil && info.Total > 0:
		pct := math.Round(info.FreePercent()*10) / 10
		free, total := info.Free, info.Total
		res.State, res.FreePercent, res.FreeBytes, res.TotalBytes, res.CheckedAt = bbPathOK, &pct, &free, &total, &at
	case err != nil:
		if reason, definite := bbDiskReason(err); definite {
			res.State, res.Reason, res.CheckedAt = bbPathUnreachable, reason, &at
		}
	}
	t.mu.Lock()
	it.inflight, it.done, it.res, it.at = false, true, res, at
	t.mu.Unlock()
}

// evictLocked drops the oldest finished answers while there are more than bbPathMemory entries. A running read is never dropped.
func (t *bbPathTests) evictLocked() {
	for len(t.items) >= bbPathMemory {
		oldestKey, found := "", false
		var oldest time.Time
		for k, it := range t.items {
			if it.inflight {
				continue
			}
			if !found || it.at.Before(oldest) {
				oldestKey, oldest, found = k, it.at, true
			}
		}
		if !found {
			return
		}
		delete(t.items, oldestKey)
	}
}

// reset forgets every answer. Tests only.
func (t *bbPathTests) reset() {
	t.mu.Lock()
	t.items = map[string]*bbPathItem{}
	t.mu.Unlock()
}

// bbDiskReason turns a Windows error into the recorder's closed reason. definite is false for an error that does not say the path is gone.
// It is the same table as classifyDiskErr in internal/blackbox (unexported there): keep them equal.
func bbDiskReason(err error) (reason string, definite bool) {
	var no syscall.Errno
	if !errors.As(err, &no) {
		return "", false
	}
	switch no {
	case 2, 3, 53, 67, 123, 161, 206: // file not found, path not found, bad net path, bad net name, invalid name, bad path name, name too long
		return blackbox.ReasonNotFound, true
	case 5, 65, 1219, 1260, 1326, 1909: // access denied, network access denied, credential conflict, blocked by policy, logon failure, account locked out
		return blackbox.ReasonAccessDenied, true
	case 21: // not ready
		return blackbox.ReasonNotReady, true
	case 51, 55, 59, 64, 1201, 1203, 1222, 1231, 1232: // the network or the server is not there
		return blackbox.ReasonUnavailable, true
	}
	return "", false
}

/* --------------------------------------------------------------- the route */

type bbDiskTestRequest struct {
	Path string `json:"path"`
}

// bbDiskTest is POST /api/blackbox/this-pc/disks/test. It answers at once; ask again with the same path to see the result.
func (h *handler) bbDiskTest(w http.ResponseWriter, r *http.Request) {
	if !h.bbReady(w) {
		return
	}
	var req bbDiskTestRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	path, err := blackbox.NormalizeDiskPath(req.Path)
	if err != nil {
		msg := err.Error()
		writeJSON(w, http.StatusUnprocessableEntity, bbDisksRefused{
			bbFailure: bbFailure{Error: msg, Reason: bbReasonBadDisks, What: msg},
			Problems:  []bbDiskProblem{{Field: "path", Value: req.Path, Message: msg}},
		}, 8192)
		return
	}
	writeJSON(w, http.StatusOK, bbPaths.check(path, time.Now().UTC()), 4096)
}
