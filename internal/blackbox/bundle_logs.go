package blackbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Row 107 (BL-697): the end of the SQL Server ERRORLOG and of the Redis and MongoDB logs, for a bundle.
//
// A log line can hold statement text, a login, an address or a password, and no pattern finds them all, so nothing is scrubbed:
// a line is REDUCED to an allow-list. What can come out is a time, one word of a closed set and numbers (error, severity, state,
// a count, a numeric database id). A line the recognisers do not know becomes a count and nothing else. The recognisers are the
// recorder's own (sqllog_errorlog.go and dblog.go), so the bundle and the recordings agree on what a line is.
//
// Bounds: bundleLogBytes read of one log (the live file and, for SQL Server, the one before it), bundleLogLines kept of it,
// bundleLogMax logs of one kind. A log that could not be read is listed with a fixed reason; its path is never written.

const (
	bundleLogBytes int64 = 512 << 10
	bundleLogLines       = 500
	bundleLogMax         = 8
)

// Log kinds of BundleLog.Kind.
const (
	BundleLogSQL   = "sql-errorlog"
	BundleLogRedis = "redis-log"
	BundleLogMongo = "mongo-log"
)

// Reasons a log has no lines in the bundle (a closed set).
const (
	BundleLogNotFound     = "not-found-on-this-server" // no such server here, or its settings name no log file
	BundleLogMissing      = "file-missing"             // the log should be there and is not (just rotated, or never written)
	BundleLogNoPermission = "no-permission"
	BundleLogLocked       = "locked-by-another-program"
	BundleLogNotPlain     = "not-a-plain-local-file" // a link, a device or a network path: refused
	BundleLogTurnedOff    = "turned-off-in-settings"
	BundleLogUnreadable   = "could-not-be-read"
)

// BundleLog is one log in the bundle's file list: what was read of it, or why nothing was. Never a path.
type BundleLog struct {
	Kind   string `json:"kind"`
	Source string `json:"source,omitempty"` // the SQL Server instance name, or "1", "2" for the logs of the other servers
	File   string `json:"file,omitempty"`   // its name inside the zip; absent when nothing was read
	Reason string `json:"reason,omitempty"` // why nothing was read
	Lines  int    `json:"lines"`            // recognised lines in File
	Other  int    `json:"other"`            // lines read and not recognised: counted, never copied
	// Truncated says older lines exist that were not read, or recognised lines over the limit were left out.
	Truncated bool `json:"truncated,omitempty"`
}

// BundleLogLine is everything that is kept of one log line.
type BundleLogLine struct {
	T    *time.Time `json:"t,omitempty"` // UTC; absent when the line has no time that can be read or believed
	Kind string     `json:"kind"`
	// Level is fatal, error or warning, for the logs that mark a line with one.
	Level    string `json:"level,omitempty"`
	Number   uint32 `json:"number,omitempty"` // SQL Server error or message number, or MongoDB log message id
	Severity *uint8 `json:"severity,omitempty"`
	State    *uint8 `json:"state,omitempty"`
	Count    uint32 `json:"count,omitempty"`    // slowio: how many requests the line names
	Seconds  uint32 `json:"seconds,omitempty"`  // slowio: the limit the line names
	Database uint32 `json:"database,omitempty"` // slowio: the numeric database id
	// YearInferred: the line has no year (Redis for Windows), so it is the newest one that is not after the file's last write.
	YearInferred bool `json:"yearInferred,omitempty"`
}

// bundleLogDoc is the file of one log inside the zip.
type bundleLogDoc struct {
	Kind          string          `json:"kind"`
	Source        string          `json:"source"`
	Note          string          `json:"note"`
	BytesRead     int64           `json:"bytesRead"`
	OtherLines    int             `json:"otherLines"`
	OtherWarnings int             `json:"otherWarnings,omitempty"` // of otherLines, those Redis marked as a warning
	Truncated     bool            `json:"truncated"`
	Previous      string          `json:"previous,omitempty"` // SQL Server: the log before this one: "read", or a reason
	Lines         []BundleLogLine `json:"lines"`
}

const bundleLogNote = "Each line is reduced to its time, a fixed kind and numbers. A line of any other kind is only counted in otherLines. No text of the log is in this file."

// logTailText is the end of one log file, decoded, whole lines only.
type logTailText struct {
	text  string
	read  int64
	cut   bool // older text exists that was not read
	mtime time.Time
}

// bundleLogOpenErr maps a failed open to its fixed reason. The error text can hold a path, so it is never written.
func bundleLogOpenErr(err error) string {
	var no syscall.Errno
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return BundleLogMissing
	case errors.Is(err, fs.ErrPermission):
		return BundleLogNoPermission
	case errors.Is(err, fs.ErrInvalid):
		return BundleLogNotPlain
	case errors.As(err, &no) && (no == 32 || no == 33): // ERROR_SHARING_VIOLATION, ERROR_LOCK_VIOLATION
		return BundleLogLocked
	}
	return BundleLogUnreadable
}

// readLogTail reads at most budget bytes from the end of a plain local log (UTF-16 or UTF-8) and drops the cut first line and an
// unfinished last one. reason is "" when the file was read, even when it is empty.
func readLogTail(path string, budget int64) (t logTailText, reason string) {
	if strings.HasPrefix(path, `\\`) || strings.HasPrefix(path, "//") || !filepath.IsAbs(path) {
		return t, BundleLogNotPlain // a share would make this PC sign in to another machine
	}
	f, size, head, err := openPlainLog(path)
	if err != nil {
		return t, bundleLogOpenErr(err)
	}
	defer func() { _ = f.Close() }()
	if st, serr := f.Stat(); serr == nil {
		t.mtime = st.ModTime()
	}
	utf := isUTF16(head)
	start := max(0, size-budget)
	if utf {
		start &^= 1
	}
	// On Windows a lock on part of the file shows only when it is read, not when it is opened.
	if size > 0 {
		var one [1]byte
		if _, rerr := f.ReadAt(one[:], start); rerr != nil && !errors.Is(rerr, io.EOF) {
			return t, bundleLogOpenErr(rerr)
		}
	}
	text, read, _ := readChunk(f, start, size, budget+2, utf)
	t.read, t.cut = read, start > 0
	if t.cut {
		_, text, _ = strings.Cut(text, "\n") // starts in the middle of a line
	}
	t.text = text
	return t, ""
}

func countLines(text string) int {
	n := 0
	for _, l := range strings.Split(text, "\n") {
		if strings.TrimRight(l, "\r") != "" {
			n++
		}
	}
	return n
}

// keepNewest cuts the lines to the newest bundleLogLines.
func (d *bundleLogDoc) keepNewest() {
	if n := len(d.Lines) - bundleLogLines; n > 0 {
		d.Lines, d.Truncated = d.Lines[n:], true
	}
}

func bundleSQLLines(d *bundleLogDoc, text string, loc *time.Location, now time.Time) {
	evs, _ := parseLogText(text, loc, time.Time{})
	kept := 0
	for _, e := range evs {
		if e.T.After(now.Add(sqlLogFutureSlack)) {
			continue // not believed (sqllog.go), so counted only
		}
		kept++
		at := e.T
		l := BundleLogLine{T: &at, Kind: e.Kind, Number: e.Number, Seconds: e.Seconds, Database: e.Database}
		if e.Kind == SQLLogKindError {
			sev, st := e.Severity, e.State
			l.Severity, l.State = &sev, &st
		}
		if e.Kind == SQLLogKindSlowIO {
			l.Count = e.Count
		}
		d.Lines = append(d.Lines, l)
	}
	d.OtherLines += countLines(text) - kept
}

// readSQLTail reduces the end of one ERRORLOG. When the live file is shorter than the budget (SQL Server starts a new one at
// every start), the rest of the budget is read from the file before it.
func readSQLTail(in sqlLogInstance, loc *time.Location, now time.Time) (bundleLogDoc, string) {
	d := bundleLogDoc{Kind: BundleLogSQL, Source: in.Label, Lines: []BundleLogLine{}}
	live, reason := readLogTail(in.LogPath, bundleLogBytes)
	if reason != "" && reason != BundleLogMissing {
		return d, reason
	}
	if left := bundleLogBytes - live.read; !live.cut && left > 0 {
		prev, why := readLogTail(in.LogPath+".1", left)
		if d.Previous = "read"; why != "" {
			d.Previous = why
		}
		if why != "" && reason != "" {
			return d, reason // neither the live log nor the one before it
		}
		d.BytesRead, d.Truncated = prev.read, prev.cut
		bundleSQLLines(&d, prev.text, loc, now)
	}
	d.BytesRead += live.read
	d.Truncated = d.Truncated || live.cut
	bundleSQLLines(&d, live.text, loc, now)
	d.keepNewest()
	return d, ""
}

// redisLineTime reads "DD Mon YYYY HH:MM:SS.mmm" (or without the year) that ends just before the mark. Redis writes local time.
func redisLineTime(f [][]byte, mark int, loc *time.Location, mtime time.Time) (at *time.Time, inferred bool) {
	if mark < 3 {
		return nil, false
	}
	clock := string(f[mark-1])
	if mark >= 4 {
		if t, err := time.ParseInLocation("2 Jan 2006 15:04:05", string(bytes.Join(f[mark-4:mark-1], []byte(" ")))+" "+clock, loc); err == nil {
			u := t.UTC()
			return &u, false
		}
	}
	if mtime.IsZero() {
		return nil, false
	}
	dayMonth := string(bytes.Join(f[mark-3:mark-1], []byte(" ")))
	year := mtime.In(loc).Year()
	for y := year; y >= year-4; y-- { // 29 Feb exists only every fourth year
		t, err := time.ParseInLocation("2 Jan 2006 15:04:05", dayMonth+" "+strconv.Itoa(y)+" "+clock, loc)
		if err == nil && !t.After(mtime.Add(time.Minute)) {
			u := t.UTC()
			return &u, true
		}
	}
	return nil, false
}

func bundleRedisLines(d *bundleLogDoc, t logTailText, loc *time.Location) {
	for _, line := range bytes.Split([]byte(t.text), []byte("\n")) {
		if line = bytes.TrimRight(line, "\r"); len(line) == 0 {
			continue
		}
		f := bytes.Fields(line)
		warning, kind, mark := redisLogLine(f, line)
		if kind == "" {
			d.OtherLines++
			if warning {
				d.OtherWarnings++
			}
			continue
		}
		l := BundleLogLine{Kind: kind}
		if warning {
			l.Level = "warning"
		}
		l.T, l.YearInferred = redisLineTime(f, mark, loc, t.mtime)
		d.Lines = append(d.Lines, l)
	}
}

func bundleMongoLines(d *bundleLogDoc, t logTailText, _ *time.Location) {
	for _, line := range strings.Split(t.text, "\n") {
		if line = strings.TrimRight(line, "\r"); line == "" {
			continue
		}
		var m mongoLine
		if json.Unmarshal([]byte(line), &m) != nil {
			d.OtherLines++
			continue
		}
		level := map[string]string{"F": "fatal", "E": "error", "W": "warning"}[m.S]
		kind := m.kind()
		if kind == "" {
			if level == "" {
				d.OtherLines++
				continue
			}
			kind = "message" // of a known severity, told apart by its number only
		}
		l := BundleLogLine{Kind: kind, Level: level, Number: m.ID}
		if !m.T.Date.IsZero() {
			u := m.T.Date.UTC()
			l.T = &u
		}
		d.Lines = append(d.Lines, l)
	}
}

func readDBTail(kind, source, path string, now time.Time, reduce func(*bundleLogDoc, logTailText, *time.Location)) (bundleLogDoc, string) {
	d := bundleLogDoc{Kind: kind, Source: source, Lines: []BundleLogLine{}}
	t, reason := readLogTail(path, bundleLogBytes)
	if reason != "" {
		return d, reason
	}
	d.BytesRead, d.Truncated = t.read, t.cut
	reduce(&d, t, time.Local)
	for i := range d.Lines {
		if at := d.Lines[i].T; at != nil && at.After(now.Add(sqlLogFutureSlack)) {
			d.Lines[i].T, d.Lines[i].YearInferred = nil, false // a time in the future is not believed
		}
	}
	d.keepNewest()
	return d, ""
}

// collectorTurnedOff says the person switched this collector off by name; a default that is off is not that.
func collectorTurnedOff(cfg Config, id string) bool {
	s, ok := cfg.Collectors[id]
	return ok && s.On != nil && !*s.On
}

// bundleLogTails reads every log and hands each reduced file to add. A log that cannot be read never fails the bundle.
func bundleLogTails(cfg Config, now time.Time, add func(name string, data []byte) error) ([]BundleLog, error) {
	var out []BundleLog
	put := func(d bundleLogDoc, reason, file string) error {
		b := BundleLog{Kind: d.Kind, Source: d.Source, Reason: reason}
		if reason == "" {
			d.Note = bundleLogNote
			data, err := json.MarshalIndent(d, "", "  ")
			if err != nil {
				return err
			}
			if err := add(file, append(data, '\n')); err != nil {
				return err
			}
			b.File, b.Lines, b.Other, b.Truncated = file, len(d.Lines), d.OtherLines, d.Truncated
		}
		out = append(out, b)
		return nil
	}

	var insts []sqlLogInstance
	if sqlLogInstancesPlatform != nil {
		insts = (&sqlLogGroup{discover: sqlLogInstancesPlatform}).found()
	}
	switch {
	case collectorTurnedOff(cfg, "sql.errlog"):
		out = append(out, BundleLog{Kind: BundleLogSQL, Reason: BundleLogTurnedOff})
	case len(insts) == 0:
		out = append(out, BundleLog{Kind: BundleLogSQL, Reason: BundleLogNotFound})
	default:
		for _, in := range insts {
			d, reason := readSQLTail(in, time.Local, now)
			if err := put(d, reason, "logs/"+BundleLogSQL+"-"+in.Label+".json"); err != nil {
				return out, err
			}
		}
	}
	for _, db := range []struct {
		kind, collector string
		paths           func() []string
		reduce          func(*bundleLogDoc, logTailText, *time.Location)
	}{
		{BundleLogRedis, "redis.log", redisLogPaths, bundleRedisLines},
		{BundleLogMongo, "mongo.log", mongoLogPaths, bundleMongoLines},
	} {
		if collectorTurnedOff(cfg, db.collector) {
			out = append(out, BundleLog{Kind: db.kind, Reason: BundleLogTurnedOff})
			continue
		}
		seen := map[string]bool{}
		for _, p := range db.paths() {
			if seen[strings.ToLower(p)] || len(seen) >= bundleLogMax {
				continue
			}
			seen[strings.ToLower(p)] = true
			n := strconv.Itoa(len(seen))
			d, reason := readDBTail(db.kind, n, p, now, db.reduce)
			if err := put(d, reason, "logs/"+db.kind+"-"+n+".json"); err != nil {
				return out, err
			}
		}
		if len(seen) == 0 {
			out = append(out, BundleLog{Kind: db.kind, Reason: BundleLogNotFound})
		}
	}
	return out, nil
}
