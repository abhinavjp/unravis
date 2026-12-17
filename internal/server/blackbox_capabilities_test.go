package server

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// FID-17: the recorder's own capability words reach the page only when this build knows them. A word from a newer recorder, a
// hand-edited answer or a typo says nothing this app can act on, so it must not be shown as if it did.

// Unknown words are dropped; the known ones stay, in the recorder's order, and still count.
func TestFID17UnknownCapabilityWordsNeverReachThePage(t *testing.T) {
	e := newSignInEnv(t, false)
	e.doc = sqlSignInDoc("windows", "")
	e.world.get(e.pc.loopback()).status.Capabilities = []string{
		"sql.madeUpWord", blackbox.CapSQLSignInFacts, "", "another.unknown", blackbox.CapSQLPerItemChecks,
		"SQL.SIGNINFACTS", " sql.signInFacts ", "sql.signInFacts ",
	}
	pc := e.thisPC()
	want := []string{blackbox.CapSQLSignInFacts, blackbox.CapSQLPerItemChecks}
	if !slices.Equal(pc.RecorderCapabilities, want) {
		t.Fatalf("recorderCapabilities = %q, want %q", pc.RecorderCapabilities, want)
	}
	if !pc.SQLSignInFacts || pc.SQLSignIn != "windows" {
		t.Fatalf("a known word among unknown ones must still count: %+v", pc)
	}
}

// A recorder that only prints words this build does not know gives no capabilities at all: not "an older recorder that answered".
func TestFID17OnlyUnknownWordsGiveNoCapabilities(t *testing.T) {
	e := newSignInEnv(t, false)
	e.doc = sqlSignInDoc("sql", stamp(setupT0))
	e.world.get(e.pc.loopback()).status.Capabilities = []string{"sql.madeUpWord", "future.thing"}
	pc := e.thisPC()
	if len(pc.RecorderCapabilities) != 0 || pc.SQLSignInFacts || pc.SQLSignIn != "" || pc.SQLLogin != "" || pc.SQLServer != "" {
		t.Fatalf("unknown words gave capabilities or sign-in facts: %+v", pc)
	}
	if body := e.e.get("/api/blackbox/this-pc").Body.String(); strings.Contains(body, "madeUpWord") || strings.Contains(body, "future.thing") {
		t.Errorf("the answer carries a word this build does not know: %s", body)
	}
}

// What was true before stays true: every known word is passed on, and an answer with more than 32 words is still refused as a whole.
func TestFID17KnownWordsAndTheLengthCapAreUnchanged(t *testing.T) {
	e := newSignInEnv(t, false)
	e.doc = sqlSignInDoc("none", "")
	st := e.world.get(e.pc.loopback()).status

	st.Capabilities = blackbox.RecorderCapabilities()
	pc := e.thisPC()
	if !slices.Equal(pc.RecorderCapabilities, blackbox.RecorderCapabilities()) || !pc.SQLSignInFacts || pc.SQLSignIn != "none" {
		t.Fatalf("known words = %q, sign-in = %q/%v", pc.RecorderCapabilities, pc.SQLSignIn, pc.SQLSignInFacts)
	}

	// An answer with more than 32 words is still refused as a whole, even when the known words are in it.
	tooMany := slices.Clone(blackbox.RecorderCapabilities())
	for i := 0; i < 40; i++ {
		tooMany = append(tooMany, "extra.word"+strconv.Itoa(i))
	}
	st.Capabilities = tooMany
	if pc = e.thisPC(); len(pc.RecorderCapabilities) != 0 || pc.SQLSignInFacts {
		t.Fatalf("an answer with more than 32 words must give none: %q", pc.RecorderCapabilities)
	}
	// Exactly 32 words is still answered, and only the known ones are kept.
	st.Capabilities = tooMany[:32]
	if pc = e.thisPC(); !slices.Equal(pc.RecorderCapabilities, blackbox.RecorderCapabilities()) || !pc.SQLSignInFacts {
		t.Fatalf("32 words with the known ones in them = %q", pc.RecorderCapabilities)
	}

	// A recorder that reports no words at all still gives none.
	st.Capabilities = nil
	if pc = e.thisPC(); len(pc.RecorderCapabilities) != 0 {
		t.Fatalf("a recorder with no words gave %q", pc.RecorderCapabilities)
	}
}
