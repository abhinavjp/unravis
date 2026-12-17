package statuscards

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

// The words of the cards are the window's words. These tests read the window's copy files and fail when a sentence here is not in them, so a
// change on one side only is caught (web/src/lib/copy/*.ts). They check text, not behaviour: cards_test.go checks the behaviour.

func webCopy(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "src", "lib", name)) //nolint:gosec // a test reading fixed copy files in the repo
	if err != nil {
		t.Fatalf("the window's copy file %s cannot be read: %v", name, err)
	}
	s := strings.ReplaceAll(string(b), "\r\n", "\n")
	s = strings.ReplaceAll(s, "`", "")
	return strings.ReplaceAll(s, `\'`, "'")
}

// wantIn fails for every piece that is not in the file. A piece is a whole sentence, or the text around a number in a templated one.
func wantIn(t *testing.T, file string, pieces ...string) {
	t.Helper()
	src := webCopy(t, file)
	for _, p := range pieces {
		if p != "" && !strings.Contains(src, p) {
			t.Errorf("%s no longer holds %q: the window and the status cards say different things", file, p)
		}
	}
}

// around cuts a rendered sentence at the sample value and returns the text before and after it.
func around(rendered, sample string) []string { return strings.Split(rendered, sample) }

func lowerFirst(s string) string {
	r := []rune(s)
	r[0] = unicode.ToLower(r[0])
	return string(r)
}

// chipOf is how a copy file writes a chip word: chip('word').
func chipOf(s string) string { return "chip('" + lowerFirst(s) + "')" }

func TestAreaWordsAreTheWindowsWords(t *testing.T) {
	wantIn(t, "copy/blackboxAreasCopy.ts",
		"recorderTitle: '"+titleRecorder+"'", "diskTitle: '"+titleDisk+"'", "gapsTitle: '"+titleGaps+"'", "tzTitle: '"+titleTime+"'", "filesTitle: '"+titleFiles+"'",
		chipOf(wordRecording), chipOf(wordRunningLate), chipOf(wordStopped), chipOf(wordStoppedDisk), chipOf(wordNotRead), chipOf(wordAllFine),
		chipOf(wordGettingFull), chipOf(wordTooFull), chipOf(wordGapsNone), chipOf(wordGapsSome), chipOf(wordFilesUnread),
		noteRecorderLate, noteRecorderStop, "Stopped. The drive is nearly full. Free space on ", "that drive", noteRecorderNone, noteGapsNone,
		headStopped, headLate, headFine)
	wantIn(t, "blackboxAreas.ts", "const DISK_WARN_PERCENT = 20")
	wantIn(t, "copy/blackboxAreasCopy.ts", around(noteRecorderOn(777), "777")...)
	wantIn(t, "copy/blackboxAreasCopy.ts", around(noteDisk(777), "777")...)
	wantIn(t, "copy/blackboxAreasCopy.ts", "${n === 1 ? 'gap' : 'gaps'}")
	wantIn(t, "copy/blackboxAreasCopy.ts", "tzNote: (zone: string): string => zone")
	wantIn(t, "copy/blackboxAreasCopy.ts", "' not read to the end.'", "' files were'", "'1 file was'")
	wantIn(t, "copy/blackboxAreasCopy.ts", "'1 thing needs you: '", "' things need you'", "' and '", "'Also needs you: '")
	if headOne("A") != "1 thing needs you: A" || headTwo("A", "B") != "2 things need you: A and B" || headMany(3) != "3 things need you" || headAlso([]string{"A", "B"}) != "Also needs you: A, B." {
		t.Error("the headline sentences changed shape")
	}
	if noteFiles(1, 1) != "1 file, kept 1 day." || noteFiles(12, 14) != "12 files, kept 14 days." || noteGaps(1) != "1 gap." || noteGaps(3) != "3 gaps." {
		t.Error("the file and gap sentences changed shape")
	}
}

// "Could not read" joins this list once the window has the word (PR 1161).
func TestWatchedDriveWordsAreTheWindowsWords(t *testing.T) {
	wantIn(t, "copy/blackboxDisksCopy.ts", chipOf(wordLowOnSpace), "chip(\""+lowerFirst(wordCantRead)+"\")", chipOf(wordStillWaiting), "' low on space.'", "' still waiting'")
}

func TestDatabaseWordsAreTheWindowsWords(t *testing.T) {
	wantIn(t, "copy/blackboxStatusCopy.ts",
		"sqlTitle: '"+titleSQL+"'", "redisTitle: '"+titleRedis+"'", "mongoTitle: '"+titleMongo+"'", "sitesTitle: '"+titleSites+"'",
		chipOf(wordSQLCollecting), chipOf(wordSQLGrant), chipOf(wordSQLOff), chipOf(wordSQLWaiting), chipOf(wordSQLStopped), chipOf(wordSQLTurnedOff),
		chipOf(wordSQLRetrying), chipOf(wordSetToRecord), chipOf(wordRedisOff), chipOf(wordSitesNone), chipOf(wordSitesPicked),
		noteSQLOn, noteSQLGrant, noteSQLOff, noteSQLStopped, noteSQLWaiting, noteSQLGrantRemote, noteSQLOffRemote, noteSQLRunsOff,
		noteSQLTurnedOffRemote, noteSQLTurnedOff, noteRedisSet, noteRedisOff, noteMongoSet, noteSitesNone)
	wantIn(t, "copy/blackboxStatusCopy.ts", "'Reads are failing'", "' in a row)'", "'. It keeps trying.'", "'Last good read '", "'Port '", "' set'", "' get their own processor and memory figures.'")
	wantIn(t, "copy/blackboxStatusCopy.ts", "'1 app pool'", "' app pools'", "'1 service'", "' services'", "' and '")
	wantIn(t, "copy/blackboxWhyCopy.ts", chipOf(wordNotKnown), noteNotKnownSQL, noteNotKnownRedis, noteNotKnownMongo)
	if noteSitesPicked(2, 1) != "2 app pools and 1 service get their own processor and memory figures." || subRedis(6379, "Standard") != "Port 6379, Standard set" {
		t.Error("the sites and Redis sentences changed shape")
	}
}

func TestRedisAndMongoWordsAreTheWindowsWords(t *testing.T) {
	for _, c := range []struct {
		file  string
		words map[string]kindWords
	}{{"copy/blackboxRedisCopy.ts", redisWords}, {"copy/blackboxMongoCopy.ts", mongoWords}} {
		for kind, w := range c.words {
			wantIn(t, c.file, "'"+w.chip+"'", w.line)
			if w.button != "" {
				wantIn(t, c.file, "'"+w.button+"'")
			}
			if kind == "" {
				t.Error("a kind has no name")
			}
		}
	}
	for _, l := range mongoCardLine {
		wantIn(t, "copy/blackboxMongoCopy.ts", l)
	}
}
