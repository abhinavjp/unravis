package blackbox

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// The runner's rights note travels runner file -> public sidecar -> reader -> words, only as one of the fixed sentences.
func TestSQLRightsNoteTravelsAsFixedSentenceOnly(t *testing.T) {
	now := time.Now().UTC()
	note := bbsql.RightsWarning(bbsql.ErrTooManyRights)
	folder := sqlTestFolder(t)
	runner := func(text string) {
		p := filepath.Join(SQLDataDir(folder), "status.json")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, now, now); err != nil {
			t.Fatal(err)
		}
	}

	runner(`{"enabled":true,"state":"on","failures":0,"note":"` + note + `"}`)
	run := readSQLStatus(folder, now)
	if run.Note != note {
		t.Fatalf("runner file note = %q, want the fixed sentence", run.Note)
	}
	runner(`{"enabled":true,"state":"on","failures":0,"note":"free text"}`)
	if got := readSQLStatus(folder, now).Note; got != "" {
		t.Fatalf("free text kept as a note: %q", got)
	}
	runner(`{"enabled":false,"state":"denied","failures":1,"note":"` + note + `"}`)
	if got := readSQLStatus(folder, now).Note; got != "" {
		t.Fatalf("a denied status kept a note: %q", got)
	}

	// The public sidecar carries it, and drops it when the state is not recording.
	p := buildSQLPublic(SQLStatus{Enabled: true, State: "on", Note: note}, SQLSignInWindows, nil, now)
	if p.Note != note {
		t.Fatalf("sidecar note = %q", p.Note)
	}
	if got := buildSQLPublic(SQLStatus{State: "denied", Note: note}, SQLSignInWindows, nil, now).Note; got != "" {
		t.Fatalf("a denied sidecar carries a note: %q", got)
	}
	if got := buildSQLPublic(SQLStatus{Enabled: true, State: "on", Note: "free text"}, SQLSignInWindows, nil, now).Note; got != "" {
		t.Fatalf("free text went into the sidecar: %q", got)
	}
	m := validSidecar(now)
	m["note"] = note
	writeSidecar(t, folder, m)
	st, _ := ReadSQLStatusFacts(folder, now)
	if st.Note != note {
		t.Fatalf("sidecar read note = %q", st.Note)
	}
	m["note"] = "free text"
	writeSidecar(t, folder, m)
	if st, _ := ReadSQLStatusFacts(folder, now); st.Note != "" {
		t.Fatalf("free text read from the sidecar: %q", st.Note)
	}

	// The words show it only for a running service with an enabled runner.
	if w := DescribeSQL(SvcRunning, nil, SQLStatus{Enabled: true, State: "on", Note: note}); w.Note != note {
		t.Fatalf("words note = %q", w.Note)
	}
	if w := DescribeSQL(SvcStopped, nil, SQLStatus{Enabled: true, State: "on", Note: note}); w.Note != "" {
		t.Fatalf("a stopped service shows a stale note: %q", w.Note)
	}
}

// The publisher rewrites the sidecar when the note appears or goes, not only on the hourly refresh.
func TestSQLPublisherRewritesOnNoteChange(t *testing.T) {
	now := time.Now().UTC()
	note := bbsql.RightsWarning(bbsql.ErrTooManyRights)
	cur := SQLStatus{Enabled: true, State: "on", Note: note}
	var writes []SQLPublic
	pub := &SQLPublisher{Folder: t.TempDir(),
		lstat:   func(string) (os.FileInfo, error) { return nil, os.ErrNotExist },
		readRun: func(string, time.Time) SQLStatus { return cur },
		readPub: func(string, time.Time) (SQLPublic, bool) { return SQLPublic{}, false },
		write:   func(_ string, p SQLPublic) error { writes = append(writes, p); return nil },
	}
	pub.Tick(now)
	cur.Note = ""
	pub.Tick(now.Add(2 * sqlPublicEvery))
	if len(writes) != 2 || writes[0].Note != note || writes[1].Note != "" {
		t.Fatalf("writes = %+v, want one with the note and one without", writes)
	}
}
