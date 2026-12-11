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

const (
	mongoNoteUnchecked = "Unravis could not check what this user can do. Unravis still only reads."
	mongoNoteOpen      = "This MongoDB user can do more than read server figures. Extra capabilities include "
	mongoNoteClose     = ". Unravis still only reads."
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
		for _, c := range bbmongo.CapabilityPhrases() {
			if strings.Contains(note, c) {
				covered[c] = true
			}
		}
	}
	for _, c := range bbmongo.CapabilityPhrases() {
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

// Every subset of the capability phrases, written as RightsWarning writes it (sorted, ", " between), is accepted.
func TestValidMongoNoteAcceptsEveryPhraseCombination(t *testing.T) {
	phrases := bbmongo.CapabilityPhrases()
	for mask := 1; mask < 1<<len(phrases); mask++ {
		var picked []string
		for i, p := range phrases {
			if mask&(1<<i) != 0 {
				picked = append(picked, p)
			}
		}
		note := mongoNoteOpen + strings.Join(picked, ", ") + mongoNoteClose
		if !ValidMongoNote(note) {
			t.Fatalf("combination rejected: %q", note)
		}
	}
}

func TestValidMongoNoteRefusesNamesAndLongText(t *testing.T) {
	for _, s := range []string{
		mongoNoteOpen + "dropCollection" + mongoNoteClose,
		mongoNoteOpen + "reading database documents, dropCollection" + mongoNoteClose,
		mongoNoteOpen + "reading database documents, " + mongoNoteClose,
		mongoNoteOpen + "deleting collections" + mongoNoteClose,
		mongoNoteOpen + "deleting collections, databases or indexes, and more" + mongoNoteClose,
		mongoNoteOpen + strings.Repeat("reading database documents, ", 500) + mongoNoteClose,
		strings.Repeat("x", 100000),
	} {
		if ValidMongoNote(s) {
			t.Fatalf("accepted: %.80q", s)
		}
	}
	for _, c := range bbmongo.CapabilityPhrases() {
		for _, name := range []string{"dropCollection", "anyAction", "root", "clusterAdmin", "createUser"} {
			if strings.Contains(c, name) {
				t.Fatalf("phrase %q carries the name %q", c, name)
			}
		}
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
