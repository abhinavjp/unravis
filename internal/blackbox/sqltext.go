// The protected reader of SQL statement text (BL-1211 H10, docs/blackbox/STATEMENT-TEXT-PROTECTION.md). It is the only code that decodes a
// bb-sqlq file for a reader. It decides nothing about who may ask: the caller has checked the gate (internal/bbtextgate) before it calls.
package blackbox

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/querytext"
)

// SQLTextSource is a source whose statement text files may be opened. Only a recording folder on this PC is one: the recorder's HTTP
// interface and the /sql/files route never serve these files.
type SQLTextSource interface {
	OpenSQLTextFile(ctx context.Context, name string) (io.ReadCloser, error)
}

// LocalSQLText returns the text opener of src when its recording is a folder on this PC. A URL, a network share or any other source is not.
func LocalSQLText(src Source) (SQLTextSource, bool) {
	s, ok := src.(*FolderSource)
	if !ok {
		return nil, false
	}
	da, ok := s.Access.(DirAccess)
	if !ok || strings.HasPrefix(da.Dir, `\\`) || strings.HasPrefix(da.Dir, "//") {
		return nil, false
	}
	return s, true
}

// OpenSQLTextFile opens one hourly statement text file of the folder, with the same containment as the other SQL files.
func (s *FolderSource) OpenSQLTextFile(ctx context.Context, name string) (io.ReadCloser, error) {
	if !IsSQLQueryTextFile(name) {
		return nil, fs.ErrNotExist
	}
	da, ok := s.Access.(DirAccess)
	if !ok {
		return nil, fs.ErrNotExist
	}
	return openFileCtx(ctx, DirAccess{Dir: filepath.Join(da.Dir, SQLDataSubdir), Trusted: da.Trusted, OpenFile: da.OpenFile}, name, s.sourceSlots())
}

// Bounds of one statement text read. Every one stops the read (the byte bound to within one line).
const (
	maxTextHours     = 31 * 24 // the newest hours of the range that are looked at
	maxTextLineBytes = 256 << 10
	maxTextReadBytes = 32 << 20
)

// SQLText is one distinct statement: the scrubbed text of one query hash, as last seen in the range.
type SQLText struct {
	Hash string
	Text string
	Seen time.Time
}

// SQLTextLimits bounds the answer. MaxBytes and OnRead take part in the request's byte budget.
type SQLTextLimits struct {
	MaxItems     int
	MaxTextBytes int
	MaxBytes     int64
	OnRead       func(n int64) bool
}

// SQLTextReport is what a read did. Truncated means statements or hours of the range were left out.
type SQLTextReport struct {
	Files, Unreadable, BadLines int
	BytesRead                   int64
	Truncated                   bool
}

var (
	textHashRe = regexp.MustCompile(`^0x[0-9A-Fa-f]{16}$`)
	// textEmailRe masks an address that survives as part of a bracketed or bare identifier.
	textEmailRe = regexp.MustCompile(`[\p{L}\p{N}._%+-]+@[\p{L}\p{N}-]+(\.[\p{L}\p{N}-]+)+`)
)

// ReadSQLText reads the statement text recorded in [from, to), newest hour first, and answers the newest statements the item and text
// bounds allow (the byte budget, which stops inside a file, can cost the later lines of that hour). Every text is
// scrubbed again here (querytext.Scrub), whatever the recorder did: the file is recorded data and is not trusted.
func ReadSQLText(ctx context.Context, src SQLTextSource, from, to time.Time, lim SQLTextLimits) ([]SQLText, SQLTextReport) {
	var rep SQLTextReport
	found := map[string]SQLText{}
	left := int64(maxTextReadBytes)
	if lim.MaxBytes < left {
		left = lim.MaxBytes
	}
	start := from.UTC().Truncate(time.Hour)
	hours := 0
	for hs := to.UTC().Add(-time.Nanosecond).Truncate(time.Hour); !hs.Before(start); hs = hs.Add(-time.Hour) {
		if hours++; hours > maxTextHours || left <= 0 || ctx.Err() != nil || len(found) >= lim.MaxItems {
			rep.Truncated = true
			break
		}
		rc, err := src.OpenSQLTextFile(ctx, bbsql.TextSamplePrefix+hs.Format("20060102-15")+bbsql.SampleSuffix)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				rep.Unreadable++
			}
			continue
		}
		rep.Files++
		if !readTextFile(ctx, rc, from, to, lim.OnRead, &left, &rep, found) {
			rep.Truncated = true
		}
		_ = rc.Close()
	}
	out := make([]SQLText, 0, len(found))
	for _, t := range found {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Seen.Equal(out[j].Seen) {
			return out[i].Seen.After(out[j].Seen)
		}
		return out[i].Hash < out[j].Hash
	})
	size := 0
	for i := range out {
		if size += len(out[i].Text); i >= lim.MaxItems || size > lim.MaxTextBytes {
			out, rep.Truncated = out[:i], true
			break
		}
	}
	return out, rep
}

// readTextFile adds one file's statements to found; false means a bound stopped it inside the file.
func readTextFile(ctx context.Context, rc io.Reader, from, to time.Time, onRead func(int64) bool, left *int64, rep *SQLTextReport, found map[string]SQLText) bool {
	br := bufio.NewReaderSize(rc, 64<<10)
	for {
		if ctx.Err() != nil || *left <= 0 {
			return false
		}
		before := *left
		line, tooLong, terminated, err := readBoundedLine(br, maxTextLineBytes, left)
		n := before - *left
		rep.BytesRead += n
		if onRead != nil && n > 0 && !onRead(n) {
			return false
		}
		switch {
		case !terminated:
			// A line still being written, or cut by the byte budget: never decoded.
			if err != nil && !errors.Is(err, io.EOF) {
				rep.Unreadable++
				return true
			}
			return *left >= 0
		case tooLong:
			rep.BadLines++
		default:
			addTextLine(line, from, to, rep, found)
		}
	}
}

// addTextLine decodes one line strictly. A line that is not exactly what the recorder writes gives nothing.
func addTextLine(b []byte, from, to time.Time, rep *SQLTextReport, found map[string]SQLText) {
	var l sqlLine
	var rows []bbsql.QText
	if !strictJSON(b, &l) || l.V != 1 || l.Kind != textKind || l.T.IsZero() {
		rep.BadLines++
		return
	}
	if l.T.Before(from) || !l.T.Before(to) {
		return
	}
	raw := bytes.TrimSpace(l.Rows)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return
	}
	if !strictJSON(raw, &rows) || len(rows) > bbsql.CapQText {
		rep.BadLines++
		return
	}
	for _, r := range rows {
		if !textHashRe.MatchString(r.QHash) {
			rep.BadLines++
			continue
		}
		hash := "0x" + strings.ToUpper(r.QHash[2:])
		text := scrubStatement(r.Text)
		if text == "" {
			continue
		}
		// Lines are oldest first in a file, so the item bound is applied to the sorted whole, not here; the read budget bounds found.
		if old, seen := found[hash]; !seen || l.T.After(old.Seen) {
			found[hash] = SQLText{Hash: hash, Text: text, Seen: l.T.UTC()}
		}
	}
}

// textKind is the kind of a statement text line (a key of bbsql.NotServedKinds).
const textKind = "qtext"

// scrubStatement is the reader's own cleaning of one recorded statement.
func scrubStatement(s string) string {
	s = querytext.Scrub(s, querytext.DefaultMaxChars)
	// An older recorder masked only the first line of a hex value continued with a backslash, and kept the tail after "?\".
	if strings.Contains(s, `?\`) {
		return querytext.Withheld
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) {
			return ' '
		}
		return r
	}, s)
	s = textEmailRe.ReplaceAllString(s, "***")
	return strings.Join(strings.Fields(s), " ")
}
