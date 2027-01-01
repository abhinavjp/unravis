package blackbox

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// The SQL service's files in a bundle (BL-697). The allow-list has two names: the hourly numbers (bb-sql-<hour>) and the hourly
// check states (bb-sqlstate-<hour>). The folder also holds query text (bb-sqlq-<hour>), the service's status and state, and its
// sealed login: none of them is ever opened here.
//
// A file is never copied. Each line goes through the same strict decoder the charts use and is written again from the decoded
// values, so a line it refuses, and any spare or repeated key of a line it accepts, never reaches the zip.

const sqlLockedNote = "SQL service files not read: the folder is locked to administrators; run the bundle as an administrator to include them"

// bundleSQLFiles lists the allow-listed files of the window, their size, and why none could be listed.
func bundleSQLFiles(folder string, from, to time.Time) (names []string, size int64, note string) {
	dir := SQLDataDir(folder)
	fi, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, 0, ""
	case errors.Is(err, fs.ErrPermission):
		return nil, 0, sqlLockedNote
	case err != nil || fi.Mode().Type() != os.ModeDir:
		return nil, 0, "SQL service files not read: the sql folder cannot be read or is a link"
	}
	ents, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrPermission) {
		return nil, 0, sqlLockedNote
	} else if err != nil {
		return nil, 0, "SQL service files not read: the sql folder cannot be read"
	}
	for _, e := range ents {
		rest := e.Name()
		if tail, ok := strings.CutPrefix(rest, bbsql.StateSamplePrefix); ok {
			rest = bbsql.SamplePrefix + tail
		}
		h, ok := SQLHourOfName(rest)
		if !ok || !e.Type().IsRegular() || !h.Add(time.Hour).After(from) || h.After(to) {
			continue
		}
		if info, ierr := e.Info(); ierr == nil {
			names = append(names, e.Name())
			size += info.Size()
		}
	}
	sort.Strings(names)
	return names, size, ""
}

// addBundleSQL writes the listed files into the bundle and says what was done with them.
func addBundleSQL(folder string, names []string, o *BundleOptions, add func(string, io.Reader) error) (string, error) {
	left, files := 0, 0
	for _, n := range names {
		f, err := os.Open(filepath.Join(SQLDataDir(folder), n)) //nolint:gosec // a file chosen by the two name rules
		if errors.Is(err, fs.ErrPermission) {
			return sqlLockedNote, nil
		} else if err != nil {
			return "", &openErr{err}
		}
		unread := int64(maxSQLReadBytes)
		r := &sqlBundleReader{br: bufio.NewReader(bundleReader{f, o}), state: strings.HasPrefix(n, bbsql.StateSamplePrefix), unread: &unread}
		err = add("sql/"+n, r)
		_ = f.Close()
		if err != nil {
			return "", err
		}
		files++
		left += r.left
		if unread < 0 {
			left++ // the rest of an oversized file
		}
	}
	if files == 0 {
		return "no SQL service files in this window", nil
	}
	return fmt.Sprintf("SQL service files: %d, numbers and check states only, no query text; %d lines that did not pass the check were left out", files, left), nil
}

// sqlBundleReader reads one SQL service file and gives back only the checked lines, written anew.
type sqlBundleReader struct {
	br      *bufio.Reader
	state   bool
	unread  *int64 // bytes of the source still allowed
	pending []byte
	left    int // lines left out
	end     error
}

func (r *sqlBundleReader) Read(p []byte) (int, error) {
	for len(r.pending) == 0 {
		if r.end != nil {
			return 0, r.end
		}
		line, tooLong, _, err := readBoundedLine(r.br, maxSQLLineBytes, r.unread)
		if len(bytes.TrimSpace(line)) > 0 || tooLong {
			if out, ok := rewriteSQLLine(line, r.state); ok && !tooLong {
				r.pending = append(out, '\n')
			} else {
				r.left++
			}
		}
		if err != nil {
			r.end = err
		} else if *r.unread < 0 {
			r.end = io.EOF
		}
	}
	n := copy(p, r.pending)
	r.pending = r.pending[n:]
	return n, nil
}

// rewriteSQLLine checks one line and writes it again from the decoded values. false: the line is left out.
func rewriteSQLLine(line []byte, state bool) ([]byte, bool) {
	var doc bbsql.SampleDoc
	if state {
		l, rows, ok := decodeSQLStateLine(line)
		if !ok {
			return nil, false
		}
		doc = bbsql.SampleDoc{V: l.V, T: l.T.UTC(), Kind: l.Kind, Rows: rows}
	} else {
		s, res := decodeSQLLine(line)
		switch res {
		case sqlLineOK:
			for i := range s.Objects {
				s.Objects[i].Name = "" // a bundle is sent to others: the ids stay, the customer's names do not (BL-1175)
			}
			doc = bbsql.SampleDoc{V: 1, T: s.T, Kind: s.Kind, Truncated: s.Truncated, Rows: decodedRows(s)}
		case sqlLineMore:
			doc = bbsql.SampleDoc{V: bbsql.MoreVersion, T: s.T, Kind: s.Kind, Rows: firstSet(reflect.ValueOf(s.More))}
		default:
			return nil, false
		}
	}
	b, err := json.Marshal(doc)
	return b, err == nil
}

// decodedRows is the payload of a decoded reading, nil when the sampler had nothing to say.
func decodedRows(s SQLSample) any {
	if s.Blocking != nil { // the chain position is worked out on reading and is not part of the stored row
		rows := make([]bbsql.Blocking, len(s.Blocking))
		for i, c := range s.Blocking {
			rows[i] = c.Blocking
		}
		return rows
	}
	s.T, s.Kind, s.Truncated, s.More = time.Time{}, "", false, SQLMore{}
	return firstSet(reflect.ValueOf(s))
}

// firstSet is the one field of v that the decoder filled.
func firstSet(v reflect.Value) any {
	for i := range v.NumField() {
		if f := v.Field(i); !f.IsZero() {
			return f.Interface()
		}
	}
	return nil
}
