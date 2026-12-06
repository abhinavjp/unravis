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
	current cursor
	dailyDiscovery
	buffer []byte
	limit  uint64

	// beforeRestat is a test seam: it runs between the first look at a file
	// that is being left for its successor and the second one.
	beforeRestat func()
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

// Started says an earlier round already attached to the folder, so the next
// round counts requests. The round that attaches counts nothing.
func (r *Reader) Started() bool { return r.started }

// Capped says the last round stopped at its byte limit with bytes still unread
// (a backlog). A trailing partial line or a file waiting for its turn alone is
// not a cap.
func (r *Reader) Capped() bool { return r.capped }

// Close releases any in-progress directory enumeration. Log handles are
// closed by ReadRound before it returns.
func (r *Reader) Close() error { return r.closeScan() }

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
	r.capped = false
	defer func() {
		if stats.BytesRead != 0 {
			clear(r.buffer)
		}
		stats.P50Ms = stats.percentile(50)
		stats.P95Ms = stats.percentile(95)
		stats.P99Ms = stats.percentile(99)
	}()

	pending, discoverErr := r.discover()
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
	defer f.Close()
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
		stats.BehindBytes += uint64(info.Size())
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
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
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
	defer f.Close()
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
// has a declaration, it supersedes the layout from the prefix. Otherwise a
// declaration in the historical gap could have changed that layout.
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
		if first := bytes.IndexByte(data, '\n'); first >= 0 {
			var declared bool
			partial, declared = c.scanDirectives(data[first+1:], false)
			c.unverified = !declared
		} else {
			// The line crossing EOF began before the probe window.
			c.discardTo, c.initialEOF = size, size
			c.unverified = true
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
	defer f.Close()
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
		length := min(int64(len(r.buffer)-carry), size-pos, int64(r.limit-stats.BytesRead))
		n, err := readAt(f, r.buffer[carry:int64(carry)+length], pos, stats)
		pos += int64(n)
		c.checkedTo = pos
		data := r.buffer[:carry+n]
		for {
			line, rest, complete := bytes.Cut(data, []byte{'\n'})
			if !complete {
				break
			}
			c.consumeLine(line, stats)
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

func (c *cursor) consumeLine(line []byte, stats *Stats) {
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
	if !historical && (c.unverified || !c.cols.readRow(line, stats)) {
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
	stats.BytesRead += uint64(n)
	if err == io.EOF {
		err = io.ErrUnexpectedEOF // The snapshot shrank while it was being read.
	}
	return n, err
}
