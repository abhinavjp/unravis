package statuscards

import (
	"strings"
	"testing"
	"time"
)

// BL-1049: the restart words are fixed sentences, shared by the window's status, the AI tool, Code Mode and both command lines. The window's
// own copy (web/src/lib/copy) must hold the same sentences; the words table below is the one list of them.

func TestBL1049RestartWordsAreTheFixedSentences(t *testing.T) {
	want := map[string]string{
		RestartHeadline:     "Applying your change",
		RestartMessage:      "The recorder is restarting. This usually takes under a minute.",
		RestartWindows:      "Waiting for your OK in the Windows permission window.",
		RestartFirstReading: "Waiting for the first reading",
		RestartUnreachable:  "It has not answered for 90 seconds after the restart. Check that the Blackbox service is running (Services, Unravis Blackbox), then press Check again.",
		RestartedMessage:    "Restarted. Recording again.",
	}
	for got, text := range want {
		if got != text {
			t.Errorf("word changed: %q, want %q", got, text)
		}
		if strings.ContainsAny(got, "—–") {
			t.Errorf("%q has a dash the copy rules forbid", got)
		}
	}
	if RestartGraceSeconds != 90 || !strings.Contains(RestartUnreachable, "90 seconds") {
		t.Errorf("the grace is %d s and the check text says %q: they must agree", RestartGraceSeconds, RestartUnreachable)
	}
	since := time.Date(2026, 12, 10, 9, 30, 15, 0, time.UTC)
	if line := RestartLine(since); !strings.HasPrefix(line, "Applying your change: the recorder is restarting (since ") || !strings.HasSuffix(line, ")") || len(line) != len("Applying your change: the recorder is restarting (since 00:00:00)") {
		t.Errorf("CLI line = %q", line)
	}
	if (Restarting{}).Message() != RestartMessage || (Restarting{WaitingForWindows: true}).Message() != RestartWindows {
		t.Error("the restart message does not follow waitingForWindows")
	}
}

func TestBL1049RestartingItemBuildsNeutralCardsAndKeepsLastReadings(t *testing.T) {
	it, pc := runningPC()
	it.State = State{State: StateRestarting, Label: RestartHeadline, Tone: ToneIdle}
	it.Restarting = &Restarting{Since: time.Now(), Reason: "apply", ElapsedSeconds: 30, GraceSeconds: RestartGraceSeconds}
	cards := Build(it, pc)
	head := HeadlineOf(cards, it)
	if head.Tone != ToneIdle || head.Text != RestartHeadline || head.Sub != RestartMessage {
		t.Fatalf("headline = %+v", head)
	}
	rec := find(t, cards, AreaRecorder)
	if rec.Tone != ToneIdle || rec.State != RestartHeadline || rec.Note != RestartMessage || rec.NeedsYou {
		t.Fatalf("recorder card = %+v", rec)
	}
	for _, c := range cards {
		if c.Tone == ToneBad || c.Tone == ToneWarn || c.NeedsYou || c.State == wordNotRead || c.State == RestartFirstReading {
			t.Errorf("card %s is not neutral or lost its reading: %+v", c.ID, c)
		}
	}
	if !strings.Contains(find(t, cards, AreaDisk).Note, "free") {
		t.Errorf("the disk card lost its last reading: %+v", find(t, cards, AreaDisk))
	}
	it.Restarting.WaitingForWindows = true
	if h := HeadlineOf(Build(it, pc), it); h.Sub != RestartWindows {
		t.Errorf("waiting for Windows: headline = %+v", h)
	}
}

func TestBL1049RestartingWithNoReadingWaitsForTheFirstOne(t *testing.T) {
	it := Item{ThisPC: true, State: State{State: StateRestarting, Label: RestartHeadline, Tone: ToneIdle}, Restarting: &Restarting{Reason: "start", GraceSeconds: RestartGraceSeconds}}
	cards := Build(it, ThisPC{Installed: true})
	if len(cards) < 2 {
		t.Fatalf("cards = %s", ids(cards))
	}
	for _, c := range cards[1:] {
		if c.ID == AreaTime {
			continue
		}
		if c.State != RestartFirstReading || c.Tone != ToneIdle {
			t.Errorf("card %s = %+v, want %q", c.ID, c, RestartFirstReading)
		}
		if c.State == wordNotRead || c.Note == wordNotRead {
			t.Errorf("card %s says Not read", c.ID)
		}
	}
}

func TestBL1049UnreachableAfterTheGraceNamesWhatToCheck(t *testing.T) {
	it, pc := runningPC()
	it.State = State{State: "unreachable", Label: "Unreachable", Tone: ToneBad, Detail: RestartUnreachable}
	head := HeadlineOf(Build(it, pc), it)
	if head.Tone != ToneBad || head.Text != "Recorder Unreachable" || head.Sub != RestartUnreachable {
		t.Fatalf("headline = %+v", head)
	}
}

func TestBL1049RestartedNoteIsTheHeadlineSubOnce(t *testing.T) {
	it, pc := runningPC()
	it.RestartNote = RestartedMessage
	if h := HeadlineOf(Build(it, pc), it); h.Sub != RestartedMessage {
		t.Fatalf("headline = %+v", h)
	}
	it.RestartNote = ""
	if h := HeadlineOf(Build(it, pc), it); h.Sub == RestartedMessage {
		t.Fatalf("the note stayed: %+v", h)
	}
	// Another server never gets the note.
	it.ThisPC, it.RestartNote = false, RestartedMessage
	if h := HeadlineOf(Build(it, pc), it); h.Sub == RestartedMessage {
		t.Fatalf("another server shows the note: %+v", h)
	}
}

// With no marker the answer is the old one: the same cards, with no restart word anywhere.
func TestBL1049NoMarkerBuildsTheOldCards(t *testing.T) {
	it, pc := runningPC()
	it.State = State{State: "stopped", Label: "Stopped", Tone: ToneBad}
	cards := Build(it, pc)
	rec := find(t, cards, AreaRecorder)
	if rec.State != wordStopped || rec.Tone != ToneBad || rec.Note != noteRecorderStop || !rec.NeedsYou {
		t.Fatalf("recorder card = %+v", rec)
	}
	if h := HeadlineOf(cards, it); h.Text != headStopped {
		t.Fatalf("headline = %+v", h)
	}
	for _, c := range cards {
		for _, w := range []string{RestartHeadline, RestartMessage, RestartWindows, RestartFirstReading, RestartUnreachable, RestartedMessage} {
			if strings.Contains(c.State+c.Sub+c.Note, w) {
				t.Errorf("card %s holds the restart word %q without a marker", c.ID, w)
			}
		}
	}
}
