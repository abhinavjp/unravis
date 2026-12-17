package blackbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/querytext"
)

// secretLogin is what a sealed login file could hold. The public file must never carry any of it. The login file is only Lstat'd.
const secretLoginBody = `{"server":"db.internal.example","user":"P@ssw0rd-hunter2","password":"P@ssw0rd-hunter2"}` //nolint:gosec // a fake password the test checks never leaks

var secretBits = []string{"hunter2", "P@ss", "db.internal", "internal.example"}

func sqlTestFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(SQLDataDir(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func putLogin(t *testing.T, folder string) {
	t.Helper()
	if err := os.WriteFile(sqlLoginPath(folder), []byte(secretLoginBody), 0o600); err != nil {
		t.Fatal(err)
	}
}

func putRunStatus(t *testing.T, folder, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(SQLDataDir(folder), "status.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func readSidecarBytes(t *testing.T, folder string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(folder, SQLPublicFile)) //nolint:gosec // the test's own temp folder
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestSQLPublicNeverHoldsNameServerOrPassword(t *testing.T) {
	folder := sqlTestFolder(t)
	putLogin(t, folder)
	now := time.Now().UTC()
	// the runner's file also carries an odd reason and an odd code: they must be dropped, not copied
	putRunStatus(t, folder, `{"enabled":false,"state":"denied","failures":3,"reason":"P@ssw0rd-hunter2","code":"db.internal.example","failedAt":"`+now.Format(time.RFC3339)+`"}`)
	saved, err := PublishSQLSignIn(folder, SQLSignInSQL, now)
	if err != nil || saved == nil {
		t.Fatalf("publish: %v %v", saved, err)
	}
	pub := NewSQLPublisher(folder)
	pub.Tick(now)
	// The closed key set of the v:1 sidecar, exactly as develop's reader knows it. Every reader of an older build decodes
	// the file with DisallowUnknownFields and refuses the WHOLE file when it meets a key it does not know, so nothing may
	// join this set while the version stays 1 (BL-630 review round 3: crashReport is kept out of it).
	allowedKeys := map[string]bool{"v": true, "state": true, "lastOK": true, "failures": true, "reason": true, "code": true, "failedAt": true, "signIn": true, "loginSavedAt": true, "writtenAt": true}
	for _, b := range [][]byte{readSidecarBytes(t, folder)} {
		for _, bit := range append([]string{folder}, secretBits...) {
			if bytes.Contains(b, []byte(bit)) {
				t.Fatalf("the public file holds %q: %s", bit, b)
			}
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		for k := range m {
			if !allowedKeys[k] {
				t.Fatalf("unexpected key %q in the public file", k)
			}
		}
	}
	// BL-630: with a report in the runner's own file the sidecar still holds nothing but the fixed words and no secret bit,
	// and (review round 3) it does not carry the report at all.
	putRunStatus(t, folder, `{"enabled":true,"state":"on","failures":0,"crashReport":{"count":2,"newestUTC":"`+now.Add(-time.Hour).Format(time.RFC3339)+`"}}`)
	NewSQLPublisher(folder).Tick(now)
	b := readSidecarBytes(t, folder)
	for _, bit := range append([]string{folder}, secretBits...) {
		if bytes.Contains(b, []byte(bit)) {
			t.Fatalf("the public file with a crash report holds %q: %s", bit, b)
		}
	}
	var withReport map[string]any
	if err := json.Unmarshal(b, &withReport); err != nil {
		t.Fatal(err)
	}
	for k := range withReport {
		if !allowedKeys[k] {
			t.Fatalf("unexpected key %q in the public file with a crash report", k)
		}
	}
	if _, ok := withReport["crashReport"]; ok {
		t.Fatalf("the v:1 sidecar carries the crash report: %s", b)
	}
	// built straight from a hostile runner record: nothing outside the closed sets survives
	p := buildSQLPublic(SQLStatus{State: "denied", Reason: "P@ssw0rd-hunter2", Code: "db.internal.example"}, SQLSignInSQL, saved, now)
	if p.Reason != "" || p.Code != "" {
		t.Fatalf("a word outside the closed set was kept: %+v", p)
	}
	if p2 := buildSQLPublic(SQLStatus{State: "P@ssw0rd-hunter2"}, SQLSignInWindows, nil, now); p2.State != "off" {
		t.Fatalf("an unknown state was kept: %+v", p2)
	}
}

func TestSQLPublicLoginFileIsNeverOpened(t *testing.T) {
	// a folder where the login "file" is a directory: nothing is read from it, and it is not counted as a saved login
	folder := sqlTestFolder(t)
	if err := os.Mkdir(sqlLoginPath(folder), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, ok := SQLLoginSavedAt(folder); ok {
		t.Fatal("a folder was taken for a saved login")
	}
}

func validSidecar(now time.Time) map[string]any {
	return map[string]any{"v": 1, "state": "on", "failures": 0, "signIn": "windows", "writtenAt": now.Format(time.RFC3339Nano)}
}

func writeSidecar(t *testing.T, folder string, m map[string]any) {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, SQLPublicFile), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReadSQLPublicRefusals(t *testing.T) {
	now := time.Now().UTC()
	ts := now.Add(-time.Minute).Format(time.RFC3339)
	cases := map[string]func(m map[string]any){
		"unknown field":        func(m map[string]any) { m["server"] = "db" },
		"missing v":            func(m map[string]any) { delete(m, "v") },
		"wrong v":              func(m map[string]any) { m["v"] = 2 },
		"missing signIn":       func(m map[string]any) { delete(m, "signIn") },
		"unknown signIn":       func(m map[string]any) { m["signIn"] = "kerberos" },
		"unknown state":        func(m map[string]any) { m["state"] = "wide-open" },
		"negative failures":    func(m map[string]any) { m["failures"] = -1 },
		"stale":                func(m map[string]any) { m["writtenAt"] = now.Add(-31 * time.Minute).Format(time.RFC3339) },
		"from the future":      func(m map[string]any) { m["writtenAt"] = now.Add(10 * time.Minute).Format(time.RFC3339) },
		"lastOK in the future": func(m map[string]any) { m["lastOK"] = now.Add(time.Hour).Format(time.RFC3339) },
		"sql without a time":   func(m map[string]any) { m["signIn"] = "sql" },
		"time with windows":    func(m map[string]any) { m["loginSavedAt"] = ts },
		"time in the future": func(m map[string]any) {
			m["signIn"], m["loginSavedAt"] = "sql", now.Add(time.Hour).Format(time.RFC3339)
		},
		"none but running":         func(m map[string]any) { m["signIn"] = "none" },
		"padded over 4 KiB":        func(m map[string]any) { m["reason"] = strings.Repeat("a", 5000) },
		"unreadable number string": func(m map[string]any) { m["failures"] = "3" },
	}
	for name, mod := range cases {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			m := validSidecar(now)
			mod(m)
			writeSidecar(t, folder, m)
			if _, ok := ReadSQLPublic(folder, now); ok {
				t.Fatalf("%s was accepted", name)
			}
		})
	}
	t.Run("two JSON values", func(t *testing.T) {
		folder := t.TempDir()
		b, _ := json.Marshal(validSidecar(now))
		if err := os.WriteFile(filepath.Join(folder, SQLPublicFile), append(append(b, '\n'), b...), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, ok := ReadSQLPublic(folder, now); ok {
			t.Fatal("trailing data was accepted")
		}
	})
	t.Run("missing", func(t *testing.T) {
		if _, ok := ReadSQLPublic(t.TempDir(), now); ok {
			t.Fatal("a missing file was accepted")
		}
	})
	t.Run("a link", func(t *testing.T) {
		folder := t.TempDir()
		target := filepath.Join(t.TempDir(), "x.json")
		b, _ := json.Marshal(validSidecar(now))
		if err := os.WriteFile(target, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(folder, SQLPublicFile)); err != nil {
			t.Skip("cannot make a link here")
		}
		if _, ok := ReadSQLPublic(folder, now); ok {
			t.Fatal("a link was followed")
		}
	})
	t.Run("a valid file is read", func(t *testing.T) {
		folder := t.TempDir()
		writeSidecar(t, folder, validSidecar(now))
		p, ok := ReadSQLPublic(folder, now)
		if !ok || p.State != "on" || p.SignIn != SQLSignInWindows || p.LoginSavedAt != nil {
			t.Fatalf("got %+v %v", p, ok)
		}
	})
}

func TestReadSQLPublicDropsOddReasonKeepsRest(t *testing.T) {
	now := time.Now().UTC()
	folder := t.TempDir()
	m := validSidecar(now)
	m["state"], m["failures"], m["reason"], m["code"] = "denied", 2, "not-a-word", "not-a-code"
	writeSidecar(t, folder, m)
	p, ok := ReadSQLPublic(folder, now)
	if !ok || p.State != "denied" || p.Failures != 2 || p.Reason != "" || p.Code != "" {
		t.Fatalf("got %+v %v", p, ok)
	}
}

func TestPublishSQLSignInWords(t *testing.T) {
	now := time.Now().UTC()
	folder := sqlTestFolder(t)

	// Windows sign-in: the word, and no time
	if saved, err := PublishSQLSignIn(folder, SQLSignInWindows, now); err != nil || saved != nil {
		t.Fatalf("windows: %v %v", saved, err)
	}
	p, ok := ReadSQLPublic(folder, now)
	if !ok || p.SignIn != SQLSignInWindows || p.LoginSavedAt != nil {
		t.Fatalf("windows: %+v %v", p, ok)
	}

	// SQL login: the word, and the same time the caller gets back (what setup-sql prints)
	putLogin(t, folder)
	saved, err := PublishSQLSignIn(folder, SQLSignInSQL, now)
	if err != nil || saved == nil {
		t.Fatalf("sql: %v %v", saved, err)
	}
	p, ok = ReadSQLPublic(folder, now)
	if !ok || p.SignIn != SQLSignInSQL || p.LoginSavedAt == nil || !p.LoginSavedAt.Equal(*saved) {
		t.Fatalf("sql: %+v %v saved=%v", p, ok, saved)
	}
	if saved.Location() != time.UTC || saved.Nanosecond() != 0 {
		t.Fatalf("the login time is not whole seconds in UTC: %v", saved)
	}

	// clear-sql-login: back to Windows sign-in
	if err := os.Remove(sqlLoginPath(folder)); err != nil {
		t.Fatal(err)
	}
	if saved, err := PublishSQLSignIn(folder, SQLSignInWindows, now); err != nil || saved != nil {
		t.Fatalf("clear: %v %v", saved, err)
	}
	if p, ok = ReadSQLPublic(folder, now); !ok || p.SignIn != SQLSignInWindows || p.LoginSavedAt != nil {
		t.Fatalf("clear: %+v %v", p, ok)
	}

	// remove-sql: none, and the off record whatever the runner's file said
	putRunStatus(t, folder, `{"enabled":true,"state":"on","failures":0}`)
	if _, err := PublishSQLSignIn(folder, SQLSignInNone, now); err != nil {
		t.Fatal(err)
	}
	if p, ok = ReadSQLPublic(folder, now); !ok || p.SignIn != SQLSignInNone || p.State != "off" || p.LastOK != nil {
		t.Fatalf("remove: %+v %v", p, ok)
	}

	// "sql" with no login file writes nothing new
	before := readSidecarBytes(t, folder)
	if _, err := PublishSQLSignIn(folder, SQLSignInSQL, now); !errors.Is(err, ErrNoSQLLogin) {
		t.Fatalf("got %v", err)
	}
	if !bytes.Equal(before, readSidecarBytes(t, folder)) {
		t.Fatal("a failed publish changed the file")
	}
	if _, err := PublishSQLSignIn(folder, "kerberos", now); err == nil {
		t.Fatal("an unknown word was accepted")
	}
}

func TestReadSQLStatusFactsFallsBack(t *testing.T) {
	now := time.Now().UTC()
	folder := sqlTestFolder(t)
	putRunStatus(t, folder, `{"enabled":true,"state":"on","failures":0}`)

	// no public file: the runner's own file is read, and there are no facts
	st, facts := ReadSQLStatusFacts(folder, now)
	if facts.SignIn != "" || facts.LoginSavedAt != nil || st.State != "on" {
		t.Fatalf("fallback: %+v %+v", st, facts)
	}
	// a stale or doubtful public file: the same fallback
	m := validSidecar(now)
	m["writtenAt"] = now.Add(-time.Hour).Format(time.RFC3339)
	writeSidecar(t, folder, m)
	if _, facts = ReadSQLStatusFacts(folder, now); facts.SignIn != "" {
		t.Fatalf("a stale file gave facts: %+v", facts)
	}
	// a good public file wins
	m["writtenAt"] = now.Format(time.RFC3339)
	m["state"] = "off"
	writeSidecar(t, folder, m)
	st, facts = ReadSQLStatusFacts(folder, now)
	if facts.SignIn != SQLSignInWindows || st.State != "off" || st.Enabled {
		t.Fatalf("sidecar: %+v %+v", st, facts)
	}
}

func TestSQLPublisherFootprint(t *testing.T) {
	folder := sqlTestFolder(t)
	putLogin(t, folder)
	var lstats, reads, writes int
	run := SQLStatus{Enabled: true, State: "on"}
	pub := &SQLPublisher{
		Folder:  folder,
		lstat:   func(p string) (os.FileInfo, error) { lstats++; return os.Lstat(p) },
		readRun: func(string, time.Time) SQLStatus { reads++; return run },
		readPub: func(string, time.Time) (SQLPublic, bool) { return SQLPublic{}, false },
		write:   func(string, SQLPublic) error { writes++; return nil },
	}
	start := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	// 25 minutes, a tick every 10 seconds: the files are looked at once a minute, written at 0, 10 and 20 minutes
	for i := 0; i < 150; i++ {
		pub.Tick(start.Add(time.Duration(i) * 10 * time.Second))
	}
	if lstats != 25 || reads != 25 {
		t.Fatalf("looked at the files %d and %d times in 25 minutes, want 25 each", lstats, reads)
	}
	if writes != 3 {
		t.Fatalf("wrote %d times with nothing changed, want 3 (start, then every 10 minutes)", writes)
	}
	// a change is written at the next minute
	run = SQLStatus{State: "denied"}
	pub.Tick(start.Add(25 * time.Minute))
	if writes != 4 {
		t.Fatalf("a change was not written: %d", writes)
	}
	// a failed write is tried again on the next minute
	run = SQLStatus{Enabled: true, State: "on"}
	pub.write = func(string, SQLPublic) error { writes++; return errors.New("disk full") }
	pub.Tick(start.Add(26 * time.Minute))
	pub.Tick(start.Add(27 * time.Minute))
	if writes != 6 {
		t.Fatalf("a failed write was not retried: %d", writes)
	}
	// a clock that moved back is not a reason to go silent
	before := reads
	pub.Tick(start)
	if reads != before+1 {
		t.Fatal("the publisher stopped after the clock moved back")
	}
}

func TestSQLPublisherWords(t *testing.T) {
	now := time.Now().UTC()
	t.Run("a saved login", func(t *testing.T) {
		folder := sqlTestFolder(t)
		putLogin(t, folder)
		NewSQLPublisher(folder).Tick(now)
		p, ok := ReadSQLPublic(folder, now)
		if !ok || p.SignIn != SQLSignInSQL || p.LoginSavedAt == nil {
			t.Fatalf("%+v %v", p, ok)
		}
	})
	t.Run("running with no login is windows", func(t *testing.T) {
		folder := sqlTestFolder(t)
		putRunStatus(t, folder, `{"enabled":true,"state":"on","failures":0}`)
		NewSQLPublisher(folder).Tick(now)
		if p, ok := ReadSQLPublic(folder, now); !ok || p.SignIn != SQLSignInWindows {
			t.Fatalf("%+v %v", p, ok)
		}
	})
	t.Run("no folder and nothing running is none", func(t *testing.T) {
		folder := t.TempDir()
		NewSQLPublisher(folder).Tick(now)
		if p, ok := ReadSQLPublic(folder, now); !ok || p.SignIn != SQLSignInNone || p.State != "off" {
			t.Fatalf("%+v %v", p, ok)
		}
	})
	t.Run("a folder and nothing running is windows", func(t *testing.T) {
		folder := sqlTestFolder(t)
		NewSQLPublisher(folder).Tick(now)
		if p, ok := ReadSQLPublic(folder, now); !ok || p.SignIn != SQLSignInWindows {
			t.Fatalf("%+v %v", p, ok)
		}
	})
	t.Run("remove-sql's none survives the minute check", func(t *testing.T) {
		folder := sqlTestFolder(t)
		if _, err := PublishSQLSignIn(folder, SQLSignInNone, now); err != nil {
			t.Fatal(err)
		}
		NewSQLPublisher(folder).Tick(now)
		if p, ok := ReadSQLPublic(folder, now); !ok || p.SignIn != SQLSignInNone {
			t.Fatalf("%+v %v", p, ok)
		}
	})
}

// recordingName finds a file name of the hour that ValidFileName and HourOfName take as a recording.
func recordingName(t *testing.T, hour time.Time) string {
	t.Helper()
	for _, prefix := range []string{"bb-", "unravis-", ""} {
		for _, layout := range []string{"20060102-15", "2006010215", "2006-01-02-15", "2006-01-02T15", "20060102T15"} {
			n := prefix + hour.Format(layout) + ".ndjson"
			if h, ok := HourOfName(n); ok && ValidFileName(n) && h.Equal(hour) {
				return n
			}
		}
	}
	t.Fatal("this test does not know the recording file name format: add it to recordingName")
	return ""
}

func TestSQLPublicIsNotServedListedOrCopied(t *testing.T) {
	needWindows(t)
	for _, n := range []string{SQLPublicFile, MongoStatusFile, "sql-status-1234.tmp"} {
		if ValidFileName(n) {
			t.Fatalf("%s is a valid recording name", n)
		}
		if _, ok := HourOfName(n); ok {
			t.Fatalf("%s is read as an hour", n)
		}
		if ValidSQLFileName(n) {
			t.Fatalf("%s is a valid SQL sample name", n)
		}
	}

	// GET /files/sql-status.json and /sql/files/sql-status.json answer 404 before any file is opened
	s := NewServer(ServerOptions{})
	for _, path := range []string{"/files/" + SQLPublicFile, "/sql/files/" + SQLPublicFile} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		if strings.HasPrefix(path, "/sql/") {
			s.handleSQLFile(rec, req)
		} else {
			s.handleFile(rec, req)
		}
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s answered %d, want 404", path, rec.Code)
		}
		if strings.Contains(rec.Body.String(), "writtenAt") {
			t.Fatalf("%s served the file", path)
		}
	}

	// a snapshot and a bundle copy recordings and the manifest only; a pack holds the program, the settings and a readme
	now := time.Now().UTC()
	folder := sqlTestFolder(t)
	hour := now.Truncate(time.Hour)
	if err := os.WriteFile(filepath.Join(folder, recordingName(t, hour)), []byte(`{"t":1}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writeSidecar(t, folder, validSidecar(now))
	if err := os.WriteFile(filepath.Join(folder, MongoStatusFile), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := Default()
	cfg.Folder = folder

	snap, err := Snapshot(cfg, now, SnapshotOptions{})
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	assertNoSidecar(t, snap.Dir)

	b, err := MakeBundle(cfg, now, BundleOptions{Since: 2 * time.Hour, Out: "w1-test"})
	if err != nil {
		t.Fatalf("bundle: %v", err)
	}
	zip, err := os.ReadFile(b.Path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(zip, []byte(SQLPublicFile)) {
		t.Fatal("the bundle holds sql-status.json")
	}
	man, err := os.ReadFile(b.ManifestPath)
	if err == nil && bytes.Contains(man, []byte(SQLPublicFile)) {
		t.Fatal("the bundle's file list names sql-status.json")
	}

	var pack bytes.Buffer
	if _, err := BuildPack(&pack, packCfg(), memProgram{[]byte("MZ")}); err != nil {
		t.Fatalf("pack: %v", err)
	}
	if bytes.Contains(pack.Bytes(), []byte(SQLPublicFile)) {
		t.Fatal("the pack holds sql-status.json")
	}
}

type fakeProgram struct{}

func (fakeProgram) Open() (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader([]byte("MZ-program"))), nil
}

func assertNoSidecar(t *testing.T, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && (d.Name() == SQLPublicFile || d.Name() == MongoStatusFile) {
			t.Fatalf("%s was copied", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestRecorderCapabilitiesNameTheNewWords(t *testing.T) {
	caps := RecorderCapabilities()
	if !SupportsPerItemChecks(caps) || !SupportsSignInFacts(caps) || !SupportsTextAnyBase(caps) || !SupportsTextPurge(caps) {
		t.Fatalf("missing a capability: %v", caps)
	}
	if SupportsSignInFacts(nil) || SupportsTextAnyBase(nil) || SupportsTextPurge(nil) {
		t.Fatal("an older recorder reports none")
	}
	for _, c := range caps {
		if strings.ContainsAny(c, " \t\n") || c == "" {
			t.Fatalf("a capability must be one plain word: %q", c)
		}
	}
}

func TestSQLQueryTextOnAnyBaseNeedsQhash(t *testing.T) {
	cases := []struct {
		name string
		sql  SQLSettings
		on   bool
		n    int
	}{
		{"deep as before", SQLSettings{Profile: SQLProfileDeep, QueryText: true}, true, 1000},
		{"standard with qhash", SQLSettings{Checks: []string{"qhash"}, QueryText: true}, true, 1000},
		{"everything with qhash", SQLSettings{Profile: SQLProfileEverything, Checks: []string{"qhash"}, QueryText: true, QueryTextMaxChars: 2000}, true, 2000},
		{"standard with qhash in extras", SQLSettings{Extras: []string{"qhash"}, QueryText: true}, true, 1000},
		{"standard without qhash", SQLSettings{Checks: []string{}, QueryText: true}, false, 0},
		{"standard, no checks", SQLSettings{QueryText: true}, false, 0},
		{"flag off", SQLSettings{Checks: []string{"qhash"}}, false, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := c.sql
			cfg := Config{SQL: &s}
			on, n := cfg.SQLQueryText()
			want := c.n
			if c.on && want == 1000 {
				want = querytext.DefaultMaxChars
			}
			if on != c.on || n != want {
				t.Fatalf("got %v %d, want %v %d", on, n, c.on, c.n)
			}
		})
	}
	if on, _ := (Config{}).SQLQueryText(); on {
		t.Fatal("no sql block turned text on")
	}
}

func TestOpSQLQueryTextKeepsTheBase(t *testing.T) {
	std := testConfig(t)
	std.SQL = &SQLSettings{Checks: []string{"qhash"}}
	out, err := ChangeOp{Verb: OpSQLQueryText, QueryText: "on"}.Apply(std)
	if err != nil {
		t.Fatalf("on: %v", err)
	}
	if on, _ := out.SQLQueryText(); !on || out.SQLProfileName() != SQLProfileStandard {
		t.Fatalf("the base changed or the text is off: %+v", out.SQL)
	}
	// no qhash: refused in plain words, nothing written
	if _, err := (ChangeOp{Verb: OpSQLQueryText, QueryText: "on"}).Apply(func() Config { c := testConfig(t); c.SQL = &SQLSettings{Checks: []string{}}; return c }()); err == nil {
		t.Fatal("text was switched on with no way to record it")
	}
	// untick
	off, err := ChangeOp{Verb: OpSQLQueryText, QueryText: "off"}.Apply(out)
	if err != nil {
		t.Fatal(err)
	}
	if on, _ := off.SQLQueryText(); on {
		t.Fatal("text is still on")
	}
}

func TestPurgeSQLQueryTextOnlyExactNames(t *testing.T) {
	dir := t.TempDir()
	keep := []string{"bb-sql-20261206-10.ndjson", "bb-sqlq-20261206-10.ndjson.tmp", "bb-sqlq-.ndjson", "bb-sqlq-abc.ndjson", "status.json", "login"}
	gone := []string{"bb-sqlq-20261206-10.ndjson", "bb-sqlq-20261207-00.ndjson"}
	for _, n := range append(append([]string{}, keep...), gone...) {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// a folder with a matching name is skipped, and so is a link
	if err := os.Mkdir(filepath.Join(dir, "bb-sqlq-20261206-11.ndjson"), 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.ndjson")
	if err := os.WriteFile(outside, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}
	linked := false
	if err := os.Symlink(outside, filepath.Join(dir, "bb-sqlq-20261206-12.ndjson")); err == nil {
		linked = true
	}
	if err := PurgeSQLQueryText(dir); err == nil {
		t.Fatal("a matching folder (or link) was skipped, so the purge must say that text may remain")
	}
	for _, n := range gone {
		if _, err := os.Lstat(filepath.Join(dir, n)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s was not removed", n)
		}
	}
	for _, n := range append(keep, "bb-sqlq-20261206-11.ndjson") {
		if _, err := os.Lstat(filepath.Join(dir, n)); err != nil {
			t.Fatalf("%s was removed", n)
		}
	}
	if linked {
		if _, err := os.Lstat(filepath.Join(dir, "bb-sqlq-20261206-12.ndjson")); err != nil {
			t.Fatal("a link was removed")
		}
		if b, err := os.ReadFile(outside); err != nil || string(b) != "precious" { //nolint:gosec // the test's own temp folder
			t.Fatal("a link was followed")
		}
	}
	// a missing folder is nothing to do; a link in place of the folder is left alone
	if err := PurgeSQLQueryText(filepath.Join(dir, "nope")); err != nil {
		t.Fatalf("missing folder: %v", err)
	}
	other := t.TempDir()
	victim := filepath.Join(other, "bb-sqlq-20261206-10.ndjson")
	if err := os.WriteFile(victim, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if l := filepath.Join(t.TempDir(), "sql"); os.Symlink(other, l) == nil {
		_ = PurgeSQLQueryText(l)
		if _, err := os.Lstat(victim); err != nil {
			t.Fatal("a linked folder was followed")
		}
	}
}

// Query text switched off while the SQL service runs: the kept text is deleted, the service is stopped and started so it stops
// sampling, and nothing else in the folder is touched. With text still on, nothing happens.
func TestDropKeptTextAfterOff(t *testing.T) {
	needWindows(t)
	g := newSQLRig(t)
	if err := g.m.InstallSQL(g.cfg, g.configPath()); err != nil {
		t.Fatal(err)
	}
	dir := g.sqlDir()
	text := filepath.Join(dir, "bb-sqlq-20261206-10.ndjson")
	sample := filepath.Join(dir, "bb-sql-20261206-10.ndjson")
	for _, p := range []string{text, sample} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	on := g.cfg
	on.SQL = &SQLSettings{Profile: SQLProfileDeep, QueryText: true}
	if err := g.m.DropKeptTextAfterOff(on, "", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(text); err != nil {
		t.Fatal("text was deleted while it is still on")
	}
	off := g.cfg
	off.SQL = &SQLSettings{Profile: SQLProfileDeep}
	if err := g.m.DropKeptTextAfterOff(off, "", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(text); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("kept text was not deleted after it was switched off")
	}
	if _, err := os.Stat(sample); err != nil {
		t.Fatal("a numbers file was deleted")
	}
}

// BL-630 review round 3 (finding 1a, compatibility): the v:1 sidecar is read with DisallowUnknownFields by every older
// build (`sql-status`, `status` and the ops coverage read of an older CLI). A crashReport key in it made those readers
// refuse the whole file and so lose the SQL sign-in facts and state. The sidecar a crash leaves behind must still decode
// with develop's exact reader shape, and the crash report stays reachable for an elevated local reader through the
// runner's own status.json.
func TestSQLPublicSidecarAfterACrashStillDecodesWithAStrictOlderReader(t *testing.T) {
	folder := sqlTestFolder(t)
	now := time.Now().UTC()
	newest := now.Add(-time.Hour).Truncate(time.Second)
	putRunStatus(t, folder, `{"enabled":true,"state":"on","failures":0,"lastOK":"`+now.Add(-time.Minute).Format(time.RFC3339)+`","crashReport":{"count":3,"newestUTC":"`+newest.Format(time.RFC3339)+`"}}`)
	if _, err := PublishSQLSignIn(folder, SQLSignInWindows, now); err != nil {
		t.Fatal(err)
	}
	NewSQLPublisher(folder).Tick(now)
	// develop's ReadSQLPublic shape (d08fa3b2), the reader an older CLI or recorder runs.
	var old struct {
		V            *int       `json:"v"`
		State        *string    `json:"state"`
		LastOK       *time.Time `json:"lastOK"`
		Failures     *int       `json:"failures"`
		Reason       *string    `json:"reason"`
		Code         *string    `json:"code"`
		FailedAt     *time.Time `json:"failedAt"`
		SignIn       *string    `json:"signIn"`
		LoginSavedAt *time.Time `json:"loginSavedAt"`
		Note         *string    `json:"note"`
		WrittenAt    *time.Time `json:"writtenAt"`
	}
	dec := json.NewDecoder(bytes.NewReader(readSidecarBytes(t, folder)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&old); err != nil {
		t.Fatalf("an older strict reader refuses the sidecar written after a crash: %v", err)
	}
	if old.State == nil || *old.State != "on" || old.SignIn == nil || *old.SignIn != SQLSignInWindows {
		t.Fatalf("the older reader's view: %+v", old)
	}
	// This build's reader agrees, and the report is still answered from the runner's own (locked) file.
	if p, ok := ReadSQLPublic(folder, now); !ok || p.State != "on" {
		t.Fatalf("ReadSQLPublic: %+v %v", p, ok)
	}
	st, facts := ReadSQLStatusFacts(folder, now)
	if facts.SignIn != SQLSignInWindows || st.State != "on" {
		t.Fatalf("facts: %+v %+v", st, facts)
	}
	if st.CrashReport == nil || st.CrashReport.Count != 3 || !st.CrashReport.NewestUTC.Equal(newest) {
		t.Fatalf("the local crash report did not reach the elevated reader: %+v", st.CrashReport)
	}
}
