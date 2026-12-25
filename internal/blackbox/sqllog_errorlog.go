package blackbox

import (
	"bytes"
	"io/fs"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

// The ERRORLOG reader. See sqllog.go for the rules: numbers and fixed words only.

// logRead is the result of one forward read of one ERRORLOG.
type logRead struct {
	events     []SQLLogEvent
	cur        sqlLogCursor
	truncated  bool
	unreadable bool
	lost       uint64
}

var (
	// A line: "2026-11-23 10:15:32.12 spid53      <message>". The source word is skipped.
	logLineRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2})(?:\.\d+)?\s+\S+\s+(.*)$`)
	// "Error: 18456, Severity: 14, State: 8."
	logErrorRe = regexp.MustCompile(`^Error: (\d{1,10}), Severity: (\d{1,3}), State: (\d{1,3})\.?\s*$`)
	// "SQL Server has encountered 3 occurrence(s) of I/O requests taking longer than
	// 15 seconds to complete on file [...] in database [...] (5)."
	//
	// Message 833. SQL Server 2005-2014 wrote "in database [name] (5)."; the current template
	// (Microsoft Learn, errors 0 to 999, message 833) is "... on file [%ls] in database id %d.
	// The OS file handle is ...". Both shapes are matched; only the database id is kept.
	// https://learn.microsoft.com/en-us/sql/relational-databases/errors-events/database-engine-events-and-errors-0-to-999
	logSlowIORe = regexp.MustCompile(`^SQL Server has encountered (\d{1,9}) occurrence\(s\) of I/O requests taking longer than (\d{1,6}) seconds to complete on file \[.*\] in database (?:id (\d{1,5})|.*\((\d{1,5})\))\.`)
)

// sqlLogMessage is one ERRORLOG message of the fixed allowlist (research C10). These are severity 10
// (informational) messages, which SQL Server writes to the ERRORLOG as text only, with no "Error: N,
// Severity: S, State: T." line before them, so the error pattern above never sees them. Each is matched
// by the fixed words at the START of the message (anchored, so text inside another message cannot
// forge one) and only its number is kept: no text, no database, file, login or host name, no figure.
//
// Numbers, severities and templates checked on Microsoft Learn, "Database Engine events and errors"
// (SQL Server 2017 table, read 2026-12-13); not checked against a live ERRORLOG (unverified on a host):
//
//	3197, 3198: https://learn.microsoft.com/en-us/sql/relational-databases/errors-events/database-engine-events-and-errors-3000-to-3999
//	5144, 5145: https://learn.microsoft.com/en-us/sql/relational-databases/errors-events/database-engine-events-and-errors-5000-to-5999
//	844:        https://learn.microsoft.com/en-us/sql/relational-databases/errors-events/database-engine-events-and-errors-0-to-999
//	17883, 17884, 17887, 17888, 17890, 17891:
//	            https://learn.microsoft.com/en-us/sql/relational-databases/errors-events/database-engine-events-and-errors-16000-to-17999
//	18264, 18265: https://learn.microsoft.com/en-us/sql/relational-databases/errors-events/database-engine-events-and-errors-18000-to-18999
//
// Not here, on purpose: 17885 (a WSDL message) and 17886 (a client-driver error, severity 20) are not
// scheduler messages; the non-yielding Resource Monitor is 17891, not 1788x. 845 (severity 17), 9002
// (17), 701 (19) and 18456 (14) are written with their "Error: N, Severity: S, State: T." line and are
// already recorded by the error pattern (number, severity, state, count; 18456 as a count only, never
// the login or client). 833 is the slow I/O pattern above.
type sqlLogMessage struct {
	number uint32
	re     *regexp.Regexp
}

var sqlLogMessages = []sqlLogMessage{
	{17890, regexp.MustCompile(`^A significant part of sql server process memory has been paged out\.`)},
	{3197, regexp.MustCompile(`^I/O is frozen on database `)},
	{3198, regexp.MustCompile(`^I/O was resumed on database `)},
	{17883, regexp.MustCompile(`^Process \d+:\d+:\d+ \(0x[0-9A-Fa-f]+\) Worker 0x[0-9A-Fa-f]+ appears to be non-yielding on Scheduler \d+\.`)},
	{17884, regexp.MustCompile(`^New queries assigned to process on Node \d+ have not been picked up by a worker thread in the last \d+ seconds\.`)},
	{17887, regexp.MustCompile(`^IO Completion Listener \(0x[0-9A-Fa-f]+\) Worker 0x[0-9A-Fa-f]+ appears to be non-yielding on Node \d+\.`)},
	{17888, regexp.MustCompile(`^All schedulers on Node \d+ appear deadlocked due to a large number of worker threads waiting on `)},
	{17891, regexp.MustCompile(`^Resource Monitor \(0x[0-9A-Fa-f]+\) Worker 0x[0-9A-Fa-f]+ appears to be non-yielding on Node \d+\.`)},
	{844, regexp.MustCompile(`^Time out occurred while waiting for buffer latch -- type \d+, `)},
	{5144, regexp.MustCompile(`^Autogrow of file '.*' in database '.*' was cancelled by user or timed out after \d+ milliseconds\.`)},
	{5145, regexp.MustCompile(`^Autogrow of file '.*' in database '.*' took \d+ milliseconds\.`)},
	{18264, regexp.MustCompile(`^Database backed up\. Database: `)},
	{18265, regexp.MustCompile(`^Log was backed up\. Database: `)},
}

// SQLLogMessageNumbers is every message number the recorder writes as kind "message", in table order. Readers that check
// the number against their own list (the importer, review R-15) are tested against it.
func SQLLogMessageNumbers() []uint32 {
	out := make([]uint32, len(sqlLogMessages))
	for i, m := range sqlLogMessages {
		out[i] = m.number
	}
	return out
}

// sqlLogMessageNumber is the allowlisted message number a message starts as, or 0.
func sqlLogMessageNumber(msg string) uint32 {
	for i := range sqlLogMessages {
		if sqlLogMessages[i].re.MatchString(msg) {
			return sqlLogMessages[i].number
		}
	}
	return 0
}

// classifyLogLine turns one ERRORLOG line into at most one event. Only digits are
// copied out of the text; the kind is chosen from a fixed list.
func classifyLogLine(line string, loc *time.Location) (SQLLogEvent, bool) {
	return classifyLogLineAfter(line, loc, time.Time{})
}

// resolveWallTime reads an ERRORLOG wall-clock stamp in the SQL host's zone. When the zone changes
// clock at that time, the same stamp can name two instants (the hour repeated at the end of daylight
// saving): the log is written in time order, so the earliest instant that is not before "after" (the
// last time seen in this log) is the right one, and the stamp is marked repeated. With no earlier line
// to go by the first pass is taken. A stamp in the skipped hour at spring forward names no instant:
// Go's reading is kept (the host does not write such stamps).
func resolveWallTime(wall string, loc *time.Location, after time.Time) (t time.Time, repeated bool, err error) {
	t, err = time.ParseInLocation("2006-01-02 15:04:05", wall, loc)
	if err != nil {
		return t, false, err
	}
	w := t.In(loc)
	asUTC := time.Date(w.Year(), w.Month(), w.Day(), w.Hour(), w.Minute(), w.Second(), 0, time.UTC)
	var cands []time.Time
	for _, probe := range []time.Time{t.Add(-26 * time.Hour), t, t.Add(26 * time.Hour)} {
		_, off := probe.In(loc).Zone()
		c := asUTC.Add(-time.Duration(off) * time.Second)
		cw := c.In(loc)
		if cw.Hour() != w.Hour() || cw.Minute() != w.Minute() || cw.Second() != w.Second() || cw.Day() != w.Day() {
			continue
		}
		dup := false
		for _, o := range cands {
			dup = dup || o.Equal(c)
		}
		if !dup {
			cands = append(cands, c)
		}
	}
	if len(cands) < 2 {
		return t, false, nil
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].Before(cands[j]) })
	for _, c := range cands {
		if after.IsZero() || !c.Before(after) {
			return c, true, nil
		}
	}
	return cands[len(cands)-1], true, nil
}

// classifyLogLineAfter is classifyLogLine knowing the last time seen earlier in the same log.
func classifyLogLineAfter(line string, loc *time.Location, after time.Time) (SQLLogEvent, bool) {
	m := logLineRe.FindStringSubmatch(line)
	if m == nil {
		return SQLLogEvent{}, false // a continuation line, a banner, anything else: ignored
	}
	t, repeated, err := resolveWallTime(m[1], loc, after)
	if err != nil {
		return SQLLogEvent{}, false
	}
	ev := SQLLogEvent{T: t.UTC(), Count: 1, RepeatedHour: repeated}
	msg := m[2]
	switch {
	case logErrorRe.MatchString(msg):
		e := logErrorRe.FindStringSubmatch(msg)
		num, e1 := strconv.ParseUint(e[1], 10, 32)
		sev, e2 := strconv.ParseUint(e[2], 10, 8)
		st, e3 := strconv.ParseUint(e[3], 10, 8)
		if e1 != nil || e2 != nil || e3 != nil || sev > 25 {
			return SQLLogEvent{}, false
		}
		ev.Kind, ev.Number, ev.Severity, ev.State = SQLLogKindError, uint32(num), uint8(sev), uint8(st)
	case strings.HasPrefix(msg, "SQL Server is starting"):
		ev.Kind = SQLLogKindStartup
	case strings.HasPrefix(msg, "SQL Server is terminating"):
		ev.Kind = SQLLogKindShutdown
	case logSlowIORe.MatchString(msg):
		e := logSlowIORe.FindStringSubmatch(msg)
		n, e1 := strconv.ParseUint(e[1], 10, 32)
		secs, e2 := strconv.ParseUint(e[2], 10, 32)
		dbDigits := e[3] // "in database id 5" (current) or "in database [name] (5)" (older)
		if dbDigits == "" {
			dbDigits = e[4]
		}
		db, e3 := strconv.ParseUint(dbDigits, 10, 32)
		if e1 != nil || e2 != nil || e3 != nil {
			return SQLLogEvent{}, false
		}
		ev.Kind, ev.Count, ev.Seconds, ev.Database = SQLLogKindSlowIO, uint32(n), uint32(secs), uint32(db)
	default:
		num := sqlLogMessageNumber(msg)
		if num == 0 {
			return SQLLogEvent{}, false
		}
		ev.Kind, ev.Number = SQLLogKindMessage, num
	}
	return ev, true
}

// parseLogText classifies every line of a decoded chunk. An allowlisted message line that comes right
// after an "Error:" line of the same number and second is the text of that error, already counted:
// it is not counted twice (a safety net; the allowlist holds informational messages, which SQL Server
// writes without that line).
func parseLogText(text string, loc *time.Location, after time.Time) ([]SQLLogEvent, time.Time) {
	var out []SQLLogEvent
	var prev SQLLogEvent
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		if m := logLineRe.FindStringSubmatch(line); m != nil {
			if t, _, err := resolveWallTime(m[1], loc, after); err == nil && t.After(after) {
				after = t // every dated line moves the clock, matched or not
			}
		}
		ev, ok := classifyLogLineAfter(line, loc, after)
		if ok && ev.Kind == SQLLogKindMessage && prev.Kind == SQLLogKindError && prev.Number == ev.Number && prev.T.Equal(ev.T) {
			ok = false
		}
		if ok {
			out = append(out, ev)
		}
		if logLineRe.MatchString(line) {
			prev = ev // a dated line that matched nothing resets it
		}
	}
	return out, after.UTC()
}

// openPlainLog opens a log file for reading: a regular file only (a link, junction
// or device is refused), read only, opened so SQL Server can still rename or delete
// it while it is open (log cycling). It returns the size and the first bytes. The
// check is made on the OPEN handle (openLogHandle), so a file swapped in after a
// path check cannot be read by mistake.
func openPlainLog(path string) (f *os.File, size int64, head []byte, err error) {
	f, err = openLogHandle(path)
	if err != nil {
		return nil, 0, nil, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, 0, nil, fs.ErrInvalid
	}
	buf := make([]byte, sqlLogHeadBytes)
	n, _ := f.ReadAt(buf, 0)
	return f, st.Size(), buf[:n], nil
}

// isUTF16 says the file is UTF-16 little endian (a BOM, or ASCII text with a zero
// high byte). SQL Server on Windows writes the ERRORLOG that way.
func isUTF16(head []byte) bool {
	if len(head) >= 2 && head[0] == 0xFF && head[1] == 0xFE {
		return true
	}
	return len(head) >= 4 && head[0] != 0 && head[1] == 0 && head[2] != 0 && head[3] == 0
}

// headMatches says the file still begins with the bytes the cursor saw. A file that
// was cycled (a new ERRORLOG) starts with a different first line.
func headMatches(head []byte, c sqlLogCursor) bool {
	n := min(len(head), c.HeadLen)
	return bytes.Equal(head[:n], c.Head[:n])
}

func newHead(head []byte) (h [sqlLogHeadBytes]byte, n int) {
	n = copy(h[:], head)
	return h, n
}

// endPosition is where a first look starts: the end of the file, on a character
// boundary (no backfill).
func endPosition(size int64, head []byte) int64 {
	if isUTF16(head) {
		return size &^ 1
	}
	return size
}

// readChunk reads from off up to budget bytes and returns the text of the complete
// lines in it plus how many bytes those lines took. A last line that is still being
// written is left for the next poll.
func readChunk(f *os.File, off, size, budget int64, utf bool) (text string, consumed int64, more bool) {
	n := min(size-off, budget)
	if utf {
		n &^= 1
	}
	if n <= 0 {
		return "", 0, false
	}
	more = off+n < size
	if utf && off+n+2 > size {
		more = false // only half a character is left: it is still being written, not backlog
	}
	buf := make([]byte, n)
	got, _ := f.ReadAt(buf, off)
	buf = buf[:got]
	if utf {
		buf = buf[:len(buf)&^1]
	}
	cut := -1
	if utf {
		for i := len(buf) - 2; i >= 0; i -= 2 {
			if buf[i] == 0x0A && buf[i+1] == 0 {
				cut = i + 2
				break
			}
		}
	} else if i := bytes.LastIndexByte(buf, '\n'); i >= 0 {
		cut = i + 1
	}
	if cut < 0 {
		if more { // one line longer than the whole budget: skip it, never stall on it
			cut = len(buf)
		} else {
			return "", 0, false // an unfinished line: wait
		}
	}
	buf = buf[:cut]
	if utf {
		u := make([]uint16, 0, len(buf)/2)
		for i := 0; i+1 < len(buf); i += 2 {
			u = append(u, uint16(buf[i])|uint16(buf[i+1])<<8)
		}
		if len(u) > 0 && u[0] == 0xFEFF {
			u = u[1:]
		}
		return string(utf16.Decode(u)), int64(cut), more
	}
	return string(bytes.ToValidUTF8(buf, []byte("?"))), int64(cut), more
}

// readErrorLog reads the new complete lines of one ERRORLOG, at most budget bytes.
// It never writes the file. See sqllog.go for what happens at a first look and when
// SQL Server cycles the log (ERRORLOG becomes ERRORLOG.1).
func readErrorLog(path string, cur sqlLogCursor, budget int64, loc *time.Location) (out logRead) {
	out.cur = cur
	f, size, head, err := openPlainLog(path)
	if err != nil {
		out.unreadable = true
		return out
	}
	defer func() { _ = f.Close() }()
	if !cur.Seen {
		h, n := newHead(head)
		out.cur = sqlLogCursor{Seen: true, Offset: endPosition(size, head), Head: h, HeadLen: n}
		return out
	}
	utf := isUTF16(head)
	cycled := size < cur.Offset || (cur.HeadLen > 0 && len(head) > 0 && !headMatches(head, cur))
	if cycled {
		// SQL Server renamed the log we were reading to ERRORLOG.1: finish its tail first.
		old, osize, ohead, oerr := openPlainLog(path + ".1")
		if oerr == nil && osize >= cur.Offset && headMatches(ohead, cur) {
			text, _, more := readChunk(old, cur.Offset, osize, budget, isUTF16(ohead))
			evs, _ := parseLogText(text, loc, cur.LastT)
			out.events = append(out.events, evs...)
			if more {
				out.lost++ // the rest of the old file did not fit this poll: it is skipped
			}
		} else {
			out.lost++
		}
		if old != nil {
			_ = old.Close()
		}
		cur = sqlLogCursor{Seen: true}
	}
	text, consumed, more := readChunk(f, cur.Offset, size, budget, utf)
	evs, last := parseLogText(text, loc, cur.LastT)
	out.events = append(out.events, evs...)
	h, n := newHead(head)
	out.cur = sqlLogCursor{Seen: true, Offset: cur.Offset + consumed, Head: h, HeadLen: n, LastT: last}
	out.truncated = more
	return out
}
