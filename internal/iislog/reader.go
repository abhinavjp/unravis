// Package iislog tails daily IIS W3C request logs and returns numeric aggregates.
package iislog

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const (
	// RoundByteCap is the maximum file content read from one folder in a
	// round, including initial layout probes and any partial-line reread.
	RoundByteCap = 4 << 20
	maxLineBytes = 16 << 10
	probeBytes   = maxLineBytes + 1
	bufferBytes  = 64 << 10
	// IdentityBytes is how much of the start of a file the cursor remembers to
	// notice an in-place rewrite. The first lines of a W3C file hold the start
	// time to the second, so two different files rarely share them.
	IdentityBytes = 128
	// layoutSearchBytes is the most a new cursor reads backward from the tail
	// window to find the last #Fields: line of a large file. It is spent once,
	// at attach (never again), and is counted in BytesRead of that round.
	layoutSearchBytes = 1 << 20
)

type cursor struct {
	name string
	file os.FileInfo // File identity and size from the last open handle's Stat.
	cols layout

	offset     int64 // Committed through the last newline.
	checkedTo  int64 // Furthest byte inspected, including an incomplete line.
	discardTo  int64 // Progress through an oversized line awaiting its newline.
	initialEOF int64 // No request that began before this attach point is counted.

	// head is the start of the file (at most IdentityBytes bytes) as last seen.
	// A log only grows at its end, so a different start means it was rewritten.
	head    [IdentityBytes]byte
	headLen int

	// unverified: no #Fields: line could be found for the file's current layout
	// (the file is large and the declaration is out of reach). Requests count,
	// time-taken does not, until a declaration is read or the file rolls over.
	missing, unverified bool
}

func (c cursor) behind(size int64) uint64 {
	return uint64(max(0, size-max(c.offset, c.discardTo, c.initialEOF)))
}

// Reader is one in-memory cursor for one W3SVC site folder. Call ReadRound
// serially. An initial discovery attaches to the newest daily u_exYYMMDD.log
// at EOF. A folder that was initially empty reads subsequently created files
// from byte zero.
type Reader struct {
	folder  string
	started bool
	capped  bool
	opened  bool
	current cursor
	dailyDiscovery
	buffer []byte
	limit  uint64
	routes *RouteTable

	// beforeRestat is a test seam: it runs between the first look at a file
	// that is being left for its successor and the second one.
	beforeRestat func()
	// midRead is a test seam: it runs while a log file is open, before its
	// bytes are read.
	midRead func()
}

// New creates a cursor for folder. It opens files on ReadRound.
func New(folder string) *Reader { return NewWithBuffer(folder, nil) }

// NewWithBuffer is New for a caller that reads many folders one after the other
// and wants one read buffer for all of them. A buffer shorter than 64 KiB (or
// nil) is replaced by one of the reader's own. The reader clears the buffer
// after every round that read bytes. Readers that share a buffer must never
// run at the same time.
func NewWithBuffer(folder string, buffer []byte) *Reader {
	if len(buffer) < bufferBytes {
		buffer = make([]byte, bufferBytes)
	}
	return &Reader{folder: filepath.Clean(folder), buffer: buffer[:bufferBytes]}
}

// CountRoutes makes every later round also count its rows per route in t (nil
// stops it). It is the same single pass: a row that adds to Stats adds to t.
func (r *Reader) CountRoutes(t *RouteTable) { r.routes = t }

// Started says an earlier round already attached to the folder, so the next
// round counts requests. The round that attaches counts nothing.
func (r *Reader) Started() bool { return r.started }

// Capped says the last round stopped at its byte limit with bytes still unread
// (a backlog). A trailing partial line or a file waiting for its turn alone is
// not a cap.
func (r *Reader) Capped() bool { return r.capped }

// Attached says the cursor holds a log file of the folder (it attached to one,
// or found one later) and that file has not disappeared. Counts only mean
// something while it is true: a folder with no readable daily file, or one that
// vanished after attach, has nothing to count (silence, never zeros).
func (r *Reader) Attached() bool {
	return r.started && r.current.name != "" && !r.current.missing
}

// Opened says the last ReadRound opened a log file. Counts from a round are real
// only if it is true: when the open fails (a sharing violation, access denied)
// the cursor does not move and nothing was counted, which is not the same as a
// quiet site.
func (r *Reader) Opened() bool { return r.opened }

// Close forgets an unfinished directory listing. No handle is kept open between
// rounds: log files and the folder are opened and closed inside ReadRound.
func (r *Reader) Close() error {
	r.resetScan()
	return nil
}

// ReadRound reads up to RoundByteCap bytes. BehindBytes describes unread
// bytes in the active file's size snapshot and the next discovered file, if
// any. An I/O error can accompany partial results and committed progress.
func (r *Reader) ReadRound() (Stats, error) { return r.ReadRoundCap(RoundByteCap) }

// ReadRoundCap is ReadRound with a byte limit for this call; a limit above
// RoundByteCap is cut to it. The attach probe of a new cursor is not part of
// the limit. The IdentityBytes read of a file's start that checks for an
// in-place rewrite is made on every round and is not counted in BytesRead.
func (r *Reader) ReadRoundCap(limit uint64) (stats Stats, err error) {
	r.limit = min(limit, RoundByteCap)
	r.capped, r.opened = false, false
	defer func() {
		if stats.BytesRead != 0 {
			clear(r.buffer)
		}
		stats.P50Ms = stats.percentile(50)
		stats.P95Ms = stats.percentile(95)
		stats.P99Ms = stats.percentile(99)
	}()

	pending, discoverErr := r.discover()
	if errors.Is(discoverErr, errFolderIsLink) {
		// The open log would be read through the link too: read nothing. On
		// Windows each file open also checks its folder again (openShared), so a
		// link swapped in after this check is refused there.
		return stats, discoverErr
	}
	if pending {
		stats.Markers |= DiscoveryPending
	}
	if !r.started {
		if discoverErr != nil || pending {
			return stats, discoverErr
		}
		if r.next != "" {
			if err := r.attach(&stats); err != nil {
				return stats, err
			}
		}
		r.started = true
		return stats, nil
	}

	if r.current.name != "" {
		drained, err := r.readCurrent(&stats)
		if err == nil && drained && !pending && discoverErr == nil && r.next != "" {
			// IIS can still be writing the old file when the new one appears.
			// Look at its size once more before leaving it (same byte limit),
			// so rows written since the first look are counted.
			stats.BehindBytes = 0
			if r.beforeRestat != nil {
				r.beforeRestat()
			}
			drained, err = r.readCurrent(&stats)
		}
		if err != nil || !drained || pending || discoverErr != nil {
			return stats, errors.Join(err, discoverErr, r.addNextBehind(&stats))
		}
	}
	if discoverErr != nil || pending || r.next == "" {
		return stats, discoverErr
	}
	f, info, err := r.openLog(r.next)
	if os.IsNotExist(err) {
		r.next, r.scanned = "", false
		return stats, nil
	}
	if err != nil {
		return stats, err
	}
	defer func() { _ = f.Close() }() // read-only: nothing to flush
	if r.current.name != "" {
		stats.Markers |= Rollover
		if r.current.initialEOF == 0 && r.current.checkedTo > r.current.offset {
			stats.LinesSkipped++ // The old file ended in a fragment.
		}
		stats.BehindBytes = 0
	}
	r.advance(cursor{name: r.next})
	_, err = r.readOpened(f, info, &stats)
	return stats, err
}

func (r *Reader) addNextBehind(stats *Stats) error {
	if r.next == "" {
		return nil
	}
	info, err := os.Lstat(filepath.Join(r.folder, r.next))
	if os.IsNotExist(err) {
		r.scanned = false
		return nil
	}
	if err == nil && info.Mode().IsRegular() {
		stats.BehindBytes += uint64(info.Size()) //nolint:gosec // the size of a regular file is never negative
	}
	return err
}

func (r *Reader) advance(c cursor) {
	r.current = c
	r.next, r.tomorrow = "", nextDayName(c.name)
	// The first daily successor is known. Rediscover any later successors
	// on the following round, even if the directory timestamp is unchanged.
	r.scanned = false
}

func (r *Reader) openLog(name string) (*os.File, os.FileInfo, error) {
	path := filepath.Join(r.folder, name)
	entry, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !entry.Mode().IsRegular() {
		return nil, nil, os.ErrInvalid
	}
	f, err := openShared(path)
	if err != nil {
		return nil, nil, err
	}
	r.opened = true
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = os.ErrInvalid
	}
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	return f, info, nil
}

func (r *Reader) attach(stats *Stats) error {
	f, info, err := r.openLog(r.next)
	if err != nil {
		r.scanned = false
		return err
	}
	defer func() { _ = f.Close() }() // read-only: nothing to flush
	size := info.Size()
	c := cursor{name: r.next, file: info, offset: size, checkedTo: size}
	if size != 0 {
		if err := r.probeLayout(f, &c, size, stats); err != nil {
			return err
		}
		if _, err := r.readIdentity(f, &c, size); err != nil {
			return err
		}
	}
	r.current = c
	r.next, r.tomorrow = "", nextDayName(c.name)
	c.reportMarkers(stats)
	return nil
}

// Read only two small windows on a large pre-existing file. If the suffix
// has a declaration, it supersedes the layout from the prefix. Otherwise the
// last declaration before the suffix is looked for backward, a bounded
// distance (layoutSearchBytes), once. If that finds nothing and does not reach
// the start of the file, a declaration in the historical gap could have changed
// the layout from the prefix: the cursor then counts requests and status
// classes from rows that validate but records no durations, and says so
// (LayoutUnverified), until a declaration is read.
func (r *Reader) probeLayout(f *os.File, c *cursor, size int64, stats *Stats) error {
	length := size
	if size > 2*probeBytes {
		length = probeBytes
	}
	data := r.buffer[:length]
	if _, err := readAt(f, data, 0, stats); err != nil {
		return err
	}
	partial, _ := c.scanDirectives(data, true)
	if length != size {
		data = r.buffer[:probeBytes]
		if _, err := readAt(f, data, size-probeBytes, stats); err != nil {
			return err
		}
		searchEnd := size - probeBytes
		declared := false
		first := bytes.IndexByte(data, '\n')
		if first >= 0 {
			partial, declared = c.scanDirectives(data[first+1:], false)
			searchEnd += int64(first) + 1
		}
		if !declared {
			// The search reuses the buffer that holds the partial last line, so
			// only its length is used below. That line is shorter than
			// maxLineBytes here (it lies inside the 16 KiB tail window), so it
			// is never a directive too long to read.
			verified, err := r.searchLayoutBackward(f, c, searchEnd, stats)
			if err != nil {
				return err
			}
			c.unverified = !verified
		}
		if first < 0 {
			// The line crossing EOF began before the probe window.
			c.discardTo, c.initialEOF = size, size
			return nil
		}
	}
	if len(partial) != 0 {
		c.initialEOF = size
		if len(partial) > maxLineBytes {
			c.discardTo = size
			c.invalidateOversized(partial, size-int64(len(partial)))
		} else {
			c.offset -= int64(len(partial))
		}
	}
	return nil
}

// searchLayoutBackward looks for the last #Fields: line that ends at or before
// end (a line start or an arbitrary byte), reading buffer-sized chunks
// backward, at most layoutSearchBytes in all. If it finds one it becomes the
// cursor's layout and verified is true. verified is also true when the search
// reached the start of the file with nothing found (then the layout from the
// prefix, already in the cursor, is the last one before the tail). It is false
// only when the cap was hit first.
func (r *Reader) searchLayoutBackward(f *os.File, c *cursor, end int64, stats *Stats) (verified bool, err error) {
	floor := max(0, end-layoutSearchBytes)
	for end > floor {
		start := max(floor, end-int64(len(r.buffer)))
		data := r.buffer[:end-start]
		if _, err := readAt(f, data, start, stats); err != nil {
			return false, err
		}
		body, next := data, start
		if start != 0 {
			// The first line of the chunk may have begun before it: leave it
			// to the next chunk, which reads it whole.
			if nl := bytes.IndexByte(data, '\n'); nl >= 0 && nl+1 < len(data) {
				body, next = data[nl+1:], start+int64(nl)+1
			} else {
				body = nil // one line longer than the chunk
			}
		}
		var found layout
		var ok bool
		for first := start == 0; len(body) != 0; first = false {
			line, rest, complete := bytes.Cut(body, []byte{'\n'})
			if !complete {
				break // the start of a line that ends after this chunk
			}
			if first {
				line = stripBOM(line)
			}
			if isFields(line) {
				found, ok = layout{}, true
				if len(line) <= maxLineBytes {
					found = fieldLayout(bytes.TrimSuffix(line, []byte{'\r'}))
				}
			}
			body = rest
		}
		if ok {
			c.cols = found
			return true, nil
		}
		if start == 0 {
			return true, nil
		}
		if start == floor {
			return false, nil
		}
		end = next
	}
	return floor == 0, nil
}

func (c *cursor) scanDirectives(data []byte, start bool) (partial []byte, declared bool) {
	for {
		line, rest, complete := bytes.Cut(data, []byte{'\n'})
		if !complete {
			return data, declared
		}
		if start {
			line = stripBOM(line)
			start = false
		}
		if isFields(line) {
			c.cols = layout{}
			if len(line) <= maxLineBytes {
				c.cols = fieldLayout(bytes.TrimSuffix(line, []byte{'\r'}))
			}
			declared = true
		}
		data = rest
	}
}

func (r *Reader) readCurrent(stats *Stats) (drained bool, err error) {
	c := &r.current
	f, info, err := r.openLog(c.name)
	if os.IsNotExist(err) {
		if !c.missing {
			stats.Markers |= Reset
		}
		c.missing = true
		return true, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = f.Close() }() // read-only: nothing to flush
	return r.readOpened(f, info, stats)
}

func (r *Reader) readOpened(f *os.File, info os.FileInfo, stats *Stats) (drained bool, err error) {
	c := &r.current
	size := info.Size()
	if c.file != nil && (size < c.file.Size() || !os.SameFile(c.file, info)) {
		*c = cursor{name: c.name}
		stats.Markers |= Reset
	}
	// A log only grows at its end. If its first bytes are not what they were,
	// the file was rewritten in place, even when it is as large as before.
	if rewritten, err := r.readIdentity(f, c, size); err != nil {
		return false, err
	} else if rewritten {
		*c = cursor{name: c.name}
		stats.Markers |= Reset
		if _, err := r.readIdentity(f, c, size); err != nil {
			return false, err
		}
	}
	c.file, c.missing = info, false
	c.reportMarkers(stats)
	if r.midRead != nil {
		r.midRead()
	}
	if c.checkedTo < size {
		err = r.tail(f, c, size, stats)
	}
	stats.BehindBytes += c.behind(size)
	drained = c.checkedTo >= size
	r.capped = r.capped || (err == nil && !drained)
	return drained, err
}

// readIdentity compares the start of the file with the one remembered in the
// cursor and then remembers the start it sees (up to IdentityBytes). It reads
// no more than IdentityBytes and keeps nothing but those bytes in the cursor.
// rewritten says the part that was remembered is no longer there. Bytes that
// were not there before (a file that has grown past a short start) only extend
// what is remembered.
func (r *Reader) readIdentity(f *os.File, c *cursor, size int64) (rewritten bool, err error) {
	want := int(min(size, IdentityBytes))
	var seen [IdentityBytes]byte
	n, err := f.ReadAt(seen[:want], 0)
	if err != nil && err != io.EOF {
		return false, err
	}
	if n < c.headLen || !bytes.Equal(seen[:c.headLen], c.head[:c.headLen]) {
		return true, nil
	}
	if n > c.headLen {
		c.headLen = copy(c.head[:], seen[:n])
	}
	return false, nil
}

func (c cursor) reportMarkers(stats *Stats) {
	if c.unverified {
		stats.Markers |= LayoutUnverified
	} else if c.cols.noTimeTaken() {
		stats.Markers |= NoTimeTaken
	}
}

func (r *Reader) tail(f *os.File, c *cursor, size int64, stats *Stats) error {
	pos := max(c.offset, c.discardTo)
	var carry int
	for pos < size && stats.BytesRead < r.limit {
		length := min(int64(len(r.buffer)-carry), size-pos, int64(r.limit-stats.BytesRead)) //nolint:gosec // limit is capped at RoundByteCap, far below MaxInt64
		n, err := readAt(f, r.buffer[carry:int64(carry)+length], pos, stats)
		pos += int64(n)
		c.checkedTo = pos
		data := r.buffer[:carry+n]
		for {
			line, rest, complete := bytes.Cut(data, []byte{'\n'})
			if !complete {
				break
			}
			c.consumeLine(line, stats, r.routes)
			c.offset = pos - int64(len(rest))
			c.discardTo, c.initialEOF = 0, 0
			data = rest
		}
		if c.discardTo != 0 || len(data) > maxLineBytes {
			if c.discardTo == 0 {
				c.invalidateOversized(data, c.offset)
			}
			c.discardTo, carry = pos, 0
		} else {
			carry = copy(r.buffer, data)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (c *cursor) consumeLine(line []byte, stats *Stats, routes *RouteTable) {
	historical := c.offset < c.initialEOF || (c.discardTo != 0 && c.initialEOF != 0)
	if c.discardTo != 0 || len(line) > maxLineBytes {
		if c.discardTo == 0 {
			c.invalidateOversized(line, c.offset)
		}
		if !historical {
			stats.LinesSkipped++
		}
		return
	}
	if c.offset == 0 {
		line = stripBOM(line)
	}
	line = bytes.TrimSuffix(line, []byte{'\r'})
	if len(line) == 0 {
		return
	}
	if line[0] == '#' {
		if isFields(line) {
			c.cols = fieldLayout(line)
			c.unverified = false
			c.reportMarkers(stats)
			if c.cols.width == 0 && !historical {
				stats.LinesSkipped++
			}
		}
		return
	}
	if !historical && !c.cols.readRowWith(line, stats, !c.unverified, routes) {
		stats.LinesSkipped++
	}
}

func (c *cursor) invalidateOversized(line []byte, offset int64) {
	if offset == 0 {
		line = stripBOM(line)
	}
	if isFields(line) {
		c.cols = layout{}
		c.unverified = false
	}
}

func readAt(f *os.File, dst []byte, offset int64, stats *Stats) (int, error) {
	n, err := f.ReadAt(dst, offset)
	stats.BytesRead += uint64(n) //nolint:gosec // n is a byte count, never negative
	if err == io.EOF {
		err = io.ErrUnexpectedEOF // The snapshot shrank while it was being read.
	}
	return n, err
}

// OpenShared opens a log file for reading without blocking the writer from renaming or deleting it; links are refused.
func OpenShared(path string) (*os.File, error) { return openShared(path) }
