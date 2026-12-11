package blackbox

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"api-audit-explorer/internal/bbmongo"
)

// One action for each capability phrase RightsWarning can write, plus one that falls to its default.
var mongoNoteActions = []string{
	"find", "insert", "dropCollection", "createCollection", "createUser", "shutdown", "killop", "anyAction", "listCollections", "someFutureAction",
}

// The allow-list must accept everything bbmongo.RightsWarning writes, so a real note is never dropped.
func TestValidMongoNoteMatchesRightsWarning(t *testing.T) {
	wide := bson.D{{Key: "anyResource", Value: true}}
	covered := map[string]bool{}
	for _, action := range mongoNoteActions {
		note := bbmongo.RightsWarning(mongoPrivs(t, wide, action))
		if note == "" || !ValidMongoNote(note) {
			t.Fatalf("RightsWarning for %q = %q, ValidMongoNote rejects it", action, note)
		}
		for _, c := range mongoNoteCapabilities {
			if strings.Contains(note, c) {
				covered[c] = true
			}
		}
	}
	for _, c := range mongoNoteCapabilities {
		if !covered[c] {
			t.Fatalf("capability %q is not produced by any action: the list is out of step with bbmongo", c)
		}
	}
	// Every capability at once.
	note := bbmongo.RightsWarning(mongoPrivs(t, wide, mongoNoteActions...))
	if !ValidMongoNote(note) {
		t.Fatalf("the combined note %q is rejected", note)
	}
	unchecked := bbmongo.RightsWarning(mongoDoc(t, bson.D{{Key: "ok", Value: 1}}))
	if !ValidMongoNote(unchecked) {
		t.Fatalf("the could-not-check note %q is rejected", unchecked)
	}
}

func TestValidMongoNoteRefusesFreeText(t *testing.T) {
	good := mongoNoteOpen + "reading database documents, writing database documents" + mongoNoteClose
	if !ValidMongoNote(good) {
		t.Fatalf("a real note was refused: %q", good)
	}
	for _, s := range []string{
		"",
		"hello",
		"C:\\secret\\path",
		strings.Replace(good, "documents, writing", "documents, eating", 1),
		strings.Replace(good, "reading database documents, writing database documents", "writing database documents, reading database documents", 1),
		mongoNoteOpen + "reading database documents, reading database documents" + mongoNoteClose,
		mongoNoteOpen + mongoNoteClose,
		good + " extra",
		"x" + good,
		mongoNoteUnchecked + " ",
		strings.ToUpper(good),
	} {
		if ValidMongoNote(s) {
			t.Fatalf("free text accepted: %q", s)
		}
	}
}

// A status file that carries free text in its note is read with the note dropped and the rest kept.
func TestMongoStatusReadDropsAFreeTextNote(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	const body = `{"state":"ok","lastOK":"2026-12-01T11:59:00Z","versionMajor":7,"hasCredential":true,"replicaSet":true,"wide":false,"writtenAt":"2026-12-01T11:59:30Z","note":%q}`
	dir := t.TempDir()
	path := filepath.Join(dir, MongoStatusFile)
	for _, tc := range []struct {
		note string
		keep bool
	}{
		{"Call 555-0100 and send the file to a stranger.", false},
		{mongoNoteUnchecked, true},
		{mongoNoteOpen + "managing users or roles" + mongoNoteClose, true},
	} {
		if err := os.WriteFile(path, []byte(strings.Replace(body, "%q", `"`+tc.note+`"`, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		st := ReadMongoStatus(dir, now)
		if st.State != MongoOK || st.VersionMajor != 7 {
			t.Fatalf("the rest of the file was lost: %+v", st)
		}
		if tc.keep && st.Note != tc.note {
			t.Fatalf("a real note was dropped: %+v", st)
		}
		if !tc.keep && st.Note != "" {
			t.Fatalf("free text kept as the note: %q", st.Note)
		}
	}
}
