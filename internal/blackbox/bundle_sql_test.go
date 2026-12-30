package blackbox_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/synth"
)

func bundleFiles(t *testing.T, path string) map[string][]byte {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	out := map[string][]byte{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		out[f.Name], err = io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func readSQL(t *testing.T, dir string, from, to time.Time) ([]blackbox.SQLSample, blackbox.SQLReadReport) {
	t.Helper()
	all := map[string]bool{}
	for _, sel := range blackbox.SQLExtraSelectors() {
		for _, k := range blackbox.SQLExtraKindsOf(sel) {
			all[k] = true
		}
	}
	samples, rep, err := blackbox.ReadSQLSamplesFor(context.Background(), blackbox.NewFolderSource(blackbox.Location{Kind: blackbox.LocFolder, Path: dir}), from, to, all)
	if err != nil {
		t.Fatal(err)
	}
	return samples, rep
}

// Every reading the SQL service wrote comes out of the bundle as it went in, and a planted secret does not: not in an extra or a
// repeated key, a value, a kind, a damaged line, a query text file or the service's own status, state and login files (BL-697).
func TestBundleSQLFilesAreAllowListed(t *testing.T) {
	dir := t.TempDir()
	rec, err := synth.Write(dir, synth.Options{Duration: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	now := rec.Start.Add(time.Hour)
	want, rep := readSQL(t, dir, rec.Start, now)
	if len(want) == 0 || rep.Corrupt != 0 {
		t.Fatalf("synthetic recording: %d samples, %+v", len(want), rep)
	}

	const secret = "Hunter2Planted"
	sqlDir := blackbox.SQLDataDir(dir)
	at := rec.Start.UTC().Add(time.Second).Format(time.RFC3339)
	hour := rec.Start.UTC().Format("20060102-15")
	planted := strings.Join([]string{
		`{"v":1,"t":"` + at + `","kind":"waits","rows":[{"waitType":"Password=` + secret + `;","deltaMs":1,"deltaTasks":1}]}`,
		`{"v":1,"t":"` + at + `","kind":"waits","note":"` + secret + `","rows":[]}`,
		`{"v":1,"t":"` + at + `","kind":"qtext","rows":[{"qHash":"0x1111111111111111","qText":"SELECT '` + secret + `'"}]}`,
		`{"v":1,"t":"` + at + `","kind":"` + secret + `","rows":[]}`,
		`Server=db;Password=` + secret,
		// Accepted by the reader, which keeps the last of a repeated key: only the decoded value may come out.
		`{"v":1,"t":"` + at + `","kind":"` + secret + `","kind":"waits","rows":[{"waitType":"Password=` + secret + `","waitType":"CXPACKET","deltaMs":1,"deltaTasks":1}]}`,
		"",
	}, "\n")
	appendTo := func(name, body string) {
		f, err := os.OpenFile(filepath.Join(sqlDir, name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600) //nolint:gosec // test file
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		if _, err := f.WriteString(body); err != nil {
			t.Fatal(err)
		}
	}
	appendTo("bb-sql-"+hour+".ndjson", planted)
	appendTo("bb-sqlstate-"+hour+".ndjson", `{"v":1,"t":"`+at+`","kind":"checkstate","rows":[{"check":"`+secret+`","state":"on"}]}`+"\n")
	for _, name := range []string{"bb-sqlq-" + hour + ".ndjson", "status.json", "state.json", "login.json", "bb-sql-" + hour + ".ndjson.bak"} {
		appendTo(name, secret+"\n")
	}

	res, err := blackbox.MakeBundle(blackbox.Config{Name: "web-b", Folder: dir}, now, blackbox.BundleOptions{Since: time.Hour, Out: "case-sql"})
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	if err := os.MkdirAll(blackbox.SQLDataDir(out), 0o750); err != nil {
		t.Fatal(err)
	}
	var got []string
	for name, body := range bundleFiles(t, res.Path) {
		if bytes.Contains(body, []byte(secret)) {
			t.Errorf("the planted secret is in %s", name)
		}
		if rest, ok := strings.CutPrefix(name, "sql/"); ok {
			got = append(got, rest)
			if err := os.WriteFile(filepath.Join(blackbox.SQLDataDir(out), rest), body, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if len(got) < 2 {
		t.Fatalf("SQL files in the bundle: %v", got)
	}
	for _, name := range got {
		if !blackbox.ValidSQLFileName(name) {
			t.Errorf("%s is not on the allow-list", name)
		}
	}
	back, rep := readSQL(t, out, rec.Start, now)
	if rep.Corrupt != 0 || rep.NotServed != 0 {
		t.Errorf("the bundled files read back with %+v", rep)
	}
	// The one planted line the reader accepts is the only addition.
	if len(back) != len(want)+1 {
		t.Fatalf("%d samples came back, want %d", len(back), len(want)+1)
	}
	original, _ := readSQL(t, dir, rec.Start, now)
	if !reflect.DeepEqual(back, original) {
		t.Error("a reading changed on the way through the bundle")
	}
	if !strings.Contains(strings.Join(res.Notes, "\n"), "6 lines that did not pass the check were left out") {
		t.Errorf("notes: %v", res.Notes)
	}
}
