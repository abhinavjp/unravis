package blackbox

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/querytext"
)

// BL-1211 H10: the reader's bounds and its refusals of anything that is not exactly what the recorder writes. Synthetic lines only.

var textT0 = time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

func textLine(t *testing.T, at time.Time, v int, kind string, rows ...bbsql.QText) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"v": v, "t": at, "kind": kind, "rows": rows})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func textDir(t *testing.T, content string) (string, SQLTextSource) {
	t.Helper()
	dir := t.TempDir()
	sqlDir := filepath.Join(dir, SQLDataSubdir)
	if err := os.MkdirAll(sqlDir, 0o700); err != nil {
		t.Fatal(err)
	}
	name := bbsql.TextSamplePrefix + textT0.Format(bbsql.SampleHourLayout) + bbsql.SampleSuffix
	if err := os.WriteFile(filepath.Join(sqlDir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	src, ok := LocalSQLText(NewFolderSource(Location{Kind: LocFolder, Path: dir}))
	if !ok {
		t.Fatal("a local folder must be a text source")
	}
	return dir, src
}

var textLimits = SQLTextLimits{MaxItems: 100, MaxTextBytes: 32 << 10, MaxBytes: 32 << 20}

func qh(i int) string { return fmt.Sprintf("0x%016x", i) }

func readText(src SQLTextSource, lim SQLTextLimits) ([]SQLText, SQLTextReport) {
	return ReadSQLText(context.Background(), src, textT0, textT0.Add(time.Hour), lim)
}

func TestReadSQLTextTakesOnlyTheRecordersOwnShapeInTheRange(t *testing.T) {
	ok := bbsql.QText{QHash: qh(0xab), Text: "SELECT a FROM Good"}
	other := func(i int) bbsql.QText { return bbsql.QText{QHash: qh(i), Text: "SELECT a FROM Refused"} }
	content := strings.Join([]string{
		textLine(t, textT0.Add(time.Minute), 1, "qtext", ok),
		textLine(t, textT0.Add(time.Minute), 2, "qtext", other(2)),
		textLine(t, textT0.Add(time.Minute), 1, "waits", other(3)),
		textLine(t, textT0.Add(-time.Second), 1, "qtext", other(4)),
		textLine(t, textT0.Add(time.Hour), 1, "qtext", other(5)),
		textLine(t, textT0.Add(time.Minute), 1, "qtext", bbsql.QText{QHash: "0x1; DROP", Text: "SELECT a FROM Refused"}),
		`{"v":1,"t":"2026-12-01T10:01:00Z","kind":"qtext","rows":[],"extra":1}`,
		`not json Refused`,
		textLine(t, textT0.Add(time.Minute), 1, "qtext", bbsql.QText{QHash: qh(6), Text: "SELECT a FROM Refused " + strings.Repeat("x", maxTextLineBytes)}),
		textLine(t, textT0.Add(2*time.Minute), 1, "qtext", bbsql.QText{QHash: "0x" + strings.ToUpper(qh(0xab)[2:]), Text: "SELECT b FROM Newer"}),
		// A last line still being written is never decoded.
		textLine(t, textT0.Add(time.Minute), 1, "qtext", other(7)),
	}, "\n")
	_, src := textDir(t, content)
	got, rep := readText(src, textLimits)
	if len(got) != 1 || got[0].Text != "SELECT b FROM Newer" || got[0].Hash != "0x"+strings.ToUpper(qh(0xab)[2:]) {
		t.Fatalf("%+v %+v", got, rep)
	}
	if rep.BadLines < 5 {
		t.Errorf("bad lines must be counted: %+v", rep)
	}
}

func TestReadSQLTextBounds(t *testing.T) {
	var lines []string
	for i := 0; i < 10; i++ {
		var rows []bbsql.QText
		for j := 0; j < 20; j++ {
			rows = append(rows, bbsql.QText{QHash: qh(i*20 + j), Text: "SELECT " + strings.Repeat("abcdefgh, ", 50) + "z FROM T"})
		}
		lines = append(lines, textLine(t, textT0.Add(time.Duration(i)*time.Minute), 1, "qtext", rows...))
	}
	_, src := textDir(t, strings.Join(lines, "\n")+"\n")
	for name, lim := range map[string]SQLTextLimits{
		"items":       {MaxItems: 7, MaxTextBytes: 32 << 10, MaxBytes: 32 << 20},
		"text bytes":  {MaxItems: 100, MaxTextBytes: 2000, MaxBytes: 32 << 20},
		"file bytes":  {MaxItems: 100, MaxTextBytes: 32 << 10, MaxBytes: 3000},
		"read budget": {MaxItems: 100, MaxTextBytes: 32 << 10, MaxBytes: 32 << 20, OnRead: func(int64) bool { return false }},
	} {
		got, rep := readText(src, lim)
		size := 0
		for _, x := range got {
			size += len(x.Text)
		}
		if !rep.Truncated || len(got) > lim.MaxItems || size > lim.MaxTextBytes || rep.BytesRead > lim.MaxBytes+maxTextLineBytes {
			t.Errorf("%s: %d items %d bytes %+v", name, len(got), size, rep)
		}
	}
}

// The item bound keeps the newest statements of an hour, whose lines are written oldest first.
func TestReadSQLTextKeepsTheNewestOfAnHour(t *testing.T) {
	var lines []string
	for i := 1; i <= 5; i++ {
		lines = append(lines, textLine(t, textT0.Add(time.Duration(i)*time.Minute), 1, "qtext", bbsql.QText{QHash: qh(i), Text: "SELECT a FROM T"}))
	}
	_, src := textDir(t, strings.Join(lines, "\n")+"\n")
	got, rep := readText(src, SQLTextLimits{MaxItems: 2, MaxTextBytes: 32 << 10, MaxBytes: 32 << 20})
	if len(got) != 2 || !rep.Truncated || !got[0].Seen.Equal(textT0.Add(5*time.Minute)) || !got[1].Seen.Equal(textT0.Add(4*time.Minute)) {
		t.Fatalf("%+v %+v", got, rep)
	}
}

func TestLocalSQLTextRefusesEverythingButALocalFolder(t *testing.T) {
	for name, src := range map[string]Source{
		"url":   NewHTTPSource(Location{Kind: LocURL}, "k", nil),
		"share": NewFolderSource(Location{Kind: LocFolder, Path: `\\server\share\rec`}),
		"nil":   nil,
	} {
		if _, ok := LocalSQLText(src); ok {
			t.Errorf("%s is a text source", name)
		}
	}
	dir, src := textDir(t, "")
	for _, name := range []string{"manifest.json", "..\\x", "../bb-sqlq-20261201-10.ndjson", "bb-sql-20261201-10.ndjson"} {
		if rc, err := src.OpenSQLTextFile(context.Background(), name); err == nil {
			_ = rc.Close()
			t.Errorf("%s opened under %s", name, dir)
		}
	}
}

// Text a recorder before the hex continuation fix wrote kept the tail after "?\"; the reader cannot tell it from a value, so it withholds it.
func TestBL1211ReaderWithholdsAnOldContinuedHexTail(t *testing.T) {
	if got := scrubStatement("SELECT c FROM t WHERE h = ?\\ DEADBEEF"); got != querytext.Withheld {
		t.Errorf("scrubStatement = %q", got)
	}
}
