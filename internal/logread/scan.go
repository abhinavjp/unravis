package logread

import (
	"bytes"
	"io"
	"os"
	"strings"
	"time"

	"api-audit-explorer/internal/ops/scrub"
	"api-audit-explorer/internal/secretscrub"
)

// scanLine is one scrubbed line, newest first as the scanner yields them.
type scanLine struct {
	File  int
	Text  string
	Cut   bool
	Time  time.Time
	Level string
}

// Cap names that end up in Result.Truncated.
const (
	CapBytesRead = "bytes-read"
	CapLines     = "lines"
	CapWall      = "wall"
	CapLongLine  = "line-too-long"
	CapBytesOut  = "bytes-out"
)

// scanner reads the files of one kind from the newest end, a block at a time, and yields scrubbed lines newest first.
type scanner struct {
	s      spec
	route  Route
	files  []File
	charge func(n int64) bool // false: the byte budget is gone
	done   func() bool        // true: the wall budget is gone or the caller went away
	strict bool               // an admin-only log: check the handle's final path

	bytesRead int64
	partial   bool
	caps      []string
}

func (sc *scanner) hit(name string) {
	sc.partial = true
	for _, c := range sc.caps {
		if c == name {
			return
		}
	}
	sc.caps = append(sc.caps, name)
}

// backward yields the lines of file `from` (and, for a rotated log, the older files after it) newest first until visit returns true or
// a budget ends the read.
func (sc *scanner) backward(from int, visit func(scanLine) bool) error {
	for i := from; i < len(sc.files); i++ {
		stop, err := sc.oneFile(sc.files[i], visit)
		if err != nil {
			if i == from {
				return err
			}
			return nil // a later file that vanished or cannot be read is a gap, not a failure
		}
		if stop || sc.partial || !sc.s.span {
			return nil
		}
	}
	return nil
}

// oneFile scans one file from its end. It returns true when visit asked to stop.
func (sc *scanner) oneFile(f File, visit func(scanLine) bool) (bool, error) {
	fh, size, err := openShared(f.path, sc.strict)
	if err != nil {
		return false, err
	}
	defer func() { _ = fh.Close() }()
	structured := sc.s.format == fmtOpsAudit || sc.s.format == fmtKeeperAudit
	end := size // always a line boundary
	// The end of a file that stops in the middle of a line (a write in progress, a torn tail): a structured log drops it.
	if structured && end > 0 {
		var last [1]byte
		if _, err := fh.ReadAt(last[:], end-1); err == nil && last[0] != '\n' {
			tail, ok := sc.lastLineStart(fh, end)
			if !ok {
				return false, nil
			}
			end = tail
		}
	}
	bs := int64(blockBytes)
	for end > 0 {
		if sc.done != nil && sc.done() {
			sc.hit(CapWall)
			return false, nil
		}
		start := end - bs
		if start < 0 {
			start = 0
		}
		lead := int64(leadInBytes)
		var buf []byte
		var rs int64
		var first int
		var lines [][]byte
		var offs []int64
		for {
			rs = start - lead
			if rs < 0 {
				rs = 0
			}
			n := end - rs
			if sc.charge != nil && !sc.charge(n) {
				sc.hit(CapBytesRead)
				return false, nil
			}
			buf = make([]byte, n)
			if _, err := fh.ReadAt(buf, rs); err != nil && err != io.EOF {
				return false, ErrDenied
			}
			sc.bytesRead += n
			first = 0
			if rs > 0 {
				i := bytes.IndexByte(buf, '\n')
				if i < 0 {
					first = -1
				} else {
					first = i + 1
				}
			}
			if first < 0 {
				break
			}
			lines, offs = splitLines(buf[first:], rs+int64(first))
			leadLines := 0
			for _, o := range offs {
				if o < start {
					leadLines++
				}
			}
			if leadLines >= leadInLines || rs == 0 || lead >= 1<<20 {
				break
			}
			lead *= 2 // not enough lines above the window for the scrubber's memory: read more of them
		}
		if first < 0 || len(lines) == 0 || offs[len(lines)-1] < start {
			// One line is longer than the block, or the block holds only the end of such a line: read a bigger block, up to the longest line
			// the reader will scrub; past that the line is withheld and the read of this file stops.
			if bs >= 2*MaxRawLine {
				sc.hit(CapLongLine)
				return visit(scanLine{File: f.Index, Text: scrub.Withheld}), nil
			}
			bs *= 2
			continue
		}
		bs = blockBytes
		// Scrub forward from the lead-in, show only the lines that start in [start, end).
		carry := &secretscrub.Carry{}
		shown := make([]scanLine, 0, len(lines))
		firstShown := end
		for i, ln := range lines {
			text, ok := sc.scrubLine(carry, ln)
			if offs[i] < start {
				continue
			}
			if offs[i] < firstShown {
				firstShown = offs[i]
			}
			if !ok {
				continue
			}
			sl := sc.parse(text)
			sl.File = f.Index
			shown = append(shown, sl)
		}
		for i := len(shown) - 1; i >= 0; i-- {
			if visit(shown[i]) {
				return true, nil
			}
		}
		end = firstShown
	}
	return false, nil
}

// lastLineStart finds where the last (unterminated) line of a file starts, looking back at most MaxRawLine bytes.
func (sc *scanner) lastLineStart(fh *os.File, end int64) (int64, bool) {
	n := int64(MaxRawLine)
	if n > end {
		n = end
	}
	if sc.charge != nil && !sc.charge(n) { // charged before the read: a read past the budget is never made (BL-1022 review F6)
		sc.hit(CapBytesRead)
		return 0, false
	}
	sc.bytesRead += n // counted only once charged, as in oneFile: a refused read is not reported as read (WO14-F03)
	buf := make([]byte, n)
	if _, err := fh.ReadAt(buf, end-n); err != nil && err != io.EOF {
		return 0, false
	}
	i := bytes.LastIndexByte(buf, '\n')
	if i < 0 {
		if n == end {
			return 0, true
		}
		return 0, false
	}
	return end - n + int64(i) + 1, true
}

// splitLines splits buf at newlines. base is the file offset of buf[0]. A final piece with no newline is a line too. Carriage returns
// before the newline are dropped.
func splitLines(buf []byte, base int64) ([][]byte, []int64) {
	var lines [][]byte
	var offs []int64
	pos := 0
	for pos < len(buf) {
		i := bytes.IndexByte(buf[pos:], '\n')
		var ln []byte
		next := len(buf)
		if i < 0 {
			ln = buf[pos:]
		} else {
			ln = buf[pos : pos+i]
			next = pos + i + 1
		}
		ln = bytes.TrimSuffix(ln, []byte("\r"))
		lines = append(lines, ln)
		offs = append(offs, base+int64(pos))
		pos = next
	}
	return lines, offs
}

// scrubLine turns a raw line into the text the reader may show. ok is false for a line a structured log cannot give (not valid JSON).
func (sc *scanner) scrubLine(carry *secretscrub.Carry, raw []byte) (string, bool) {
	if len(raw) > MaxRawLine {
		return scrub.Withheld, true // never cut before scrubbing
	}
	line := string(raw)
	switch sc.s.format {
	case fmtOpsAudit, fmtKeeperAudit:
		exposed, ok := exposeLine(sc.s.format, raw)
		if !ok {
			return "", false
		}
		return scrub.CleanLine(&secretscrub.Carry{}, exposed, MaxLineBytes), true
	}
	return scrub.CleanLine(carry, line, MaxLineBytes), true
}

// parse reads the time and the level from a scrubbed line. They come from the text of the line, so they are only as true as that text.
func (sc *scanner) parse(text string) scanLine {
	sl := scanLine{Text: text, Cut: strings.HasSuffix(text, scrub.CutMarker)}
	switch sc.s.format {
	case fmtSlog:
		sl.Time, sl.Level = parseSlog(text)
	case fmtDiag:
		sl.Time = parseLeadingTime(text)
	case fmtOpsAudit, fmtKeeperAudit:
		sl.Time = parseJSONTime(text)
	}
	return sl
}
