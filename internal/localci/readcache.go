package localci

import (
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// A bounded cache of parsed request files for the read-only dashboards (ListRequests). The Releases app asks for the
// whole queue every few seconds; with it, a request file that has not changed (same size and modified time) is not
// read and parsed again. The queue itself (claim, finish, cancel) never uses it: those paths read the files directly.

// reqCacheMax bounds the cache. Done requests are kept 14 days, so a busy store stays well under this; when it is
// still exceeded the cache is dropped whole and filled again by the next poll.
const reqCacheMax = 8192

// reqCacheRacy is how recent a modified time must be to be trusted. A file written within this window could be
// written again with the same size and the same (coarse) timestamp, so it is read again on the next poll.
const reqCacheRacy = 2 * time.Second

type reqCacheKey struct {
	size int64
	mod  int64 // UnixNano
}

type reqCacheEntry struct {
	key reqCacheKey
	req Request // the file as parsed, before the folder sets the state
}

var (
	reqCacheMu    sync.Mutex
	reqCacheFiles = map[string]reqCacheEntry{}
	// reqFileReads counts the request files really read and parsed (tests read it to see that a poll skipped a file).
	reqFileReads atomic.Int64
)

// readCached returns the parsed request at path, from the cache when the file is unchanged since it was parsed.
func (q *Queue) readCached(path string, info fs.FileInfo) (Request, error) {
	key := reqCacheKey{size: info.Size(), mod: info.ModTime().UnixNano()}
	reqCacheMu.Lock()
	e, ok := reqCacheFiles[path]
	reqCacheMu.Unlock()
	if ok && e.key == key {
		return cloneRequest(e.req), nil
	}
	reqFileReads.Add(1)
	r, err := q.read(path)
	if err != nil {
		return r, err
	}
	if time.Since(info.ModTime()) > reqCacheRacy {
		reqCacheMu.Lock()
		if len(reqCacheFiles) >= reqCacheMax {
			clear(reqCacheFiles)
		}
		reqCacheFiles[path] = reqCacheEntry{key: key, req: cloneRequest(r)}
		reqCacheMu.Unlock()
	}
	return r, nil
}

// forgetUnseen drops the cached files of one queue folder that the listing no longer found (finished, moved or
// deleted), so the cache follows the folders and cannot grow past them.
func forgetUnseen(dir string, seen map[string]bool) {
	prefix := dir + string(filepath.Separator)
	reqCacheMu.Lock()
	defer reqCacheMu.Unlock()
	for p := range reqCacheFiles {
		if strings.HasPrefix(p, prefix) && !seen[p] {
			delete(reqCacheFiles, p)
		}
	}
}

// cloneRequest copies the slices of a request so a caller that changes one cannot change the cached copy.
func cloneRequest(r Request) Request {
	r.Covers = slices.Clone(r.Covers)
	r.Labels = slices.Clone(r.Labels)
	return r
}
