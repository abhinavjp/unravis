package statuscards

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Restart words are shared by the status API, the tools, and the recorder CLI.
const (
	RestartHeadline     = "Applying your change"
	RestartMessage      = "The recorder is restarting. This usually takes under a minute."
	RestartWindows      = "Waiting for your OK in the Windows permission window."
	RestartFirstReading = "Waiting for the first reading"
	RestartUnreachable  = "It has not answered for 90 seconds after the restart. Check that the Blackbox service is running (Services, Unravis Blackbox), then press Check again."
	RestartedMessage    = "Restarted. Recording again."
)

// RestartLine is the short CLI summary, with the since-time in local time.
func RestartLine(since time.Time) string {
	return fmt.Sprintf("%s: the recorder is restarting (since %s)", RestartHeadline, since.Local().Format("15:04:05"))
}

// MongoRemoteLine is the one line that says this PC reads another server's MongoDB (BL-1040), the same in the CLI and in the window's words.
// The date is UTC; a mode or date that is not known is left out of the sentence.
func MongoRemoteLine(r MongoAcceptedRemote) string {
	s := "This PC reads " + r.Address + " over the network"
	if r.TLSMode != "" {
		s += " (encryption: " + r.TLSMode + ")"
	}
	s += "."
	if r.AcceptedAt != nil && !r.AcceptedAt.IsZero() {
		s += " Accepted on " + r.AcceptedAt.UTC().Format("2006-01-02") + "."
	}
	return s
}

// The plain words of the Open status cards. They are the same sentences the window shows (web/src/lib/copy/blackbox*Copy.ts); words_drift_test.go
// fails when one of them is changed on one side only. Every chip starts with a capital letter, the way chip() does in the window.

func chip(w string) string {
	if w == "" {
		return w
	}
	return strings.ToUpper(w[:1]) + w[1:]
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// ---- the five small cards and the headline (copy/blackboxAreasCopy.ts) ----

const (
	titleRecorder = "Recorder"
	titleDisk     = "Disk space"
	titleGaps     = "Gaps"
	titleTime     = "Time zone"
	titleFiles    = "Files"

	wordRecording    = "Recording"
	wordRunningLate  = "Running late"
	wordStopped      = "Stopped"
	wordStoppedDisk  = "Stopped"
	wordNotRead      = "Not read"
	wordAllFine      = "All fine"
	wordGettingFull  = "Getting full"
	wordLowOnSpace   = "Low on space"
	wordCouldNotRead = "Could not read"
	wordCantRead     = "Can't read"
	wordStillWaiting = "Still waiting"
	wordTooFull      = "Too full"
	wordGapsNone     = "None"
	wordGapsSome     = "Old gaps"
	wordFilesUnread  = "Some unreadable"
	noteRecorderLate = "It is running, but its last reading is late."
	noteRecorderStop = "Recording is stopped. Nothing was deleted."
	noteRecorderDisk = "Stopped. The drive is nearly full. Free space on that drive first."
	noteRecorderNone = "Nothing was read from the recorder yet."
	noteGapsNone     = "No stretch of missing readings."
	headStopped      = "Recording is stopped"
	headLate         = "Recording is late"
	headFine         = "Nothing needs you now"
	diskWarnPercent  = 20
)

func noteRecorderOn(every int) string { return "Every " + strconv.Itoa(every) + " s." }
func noteDisk(free int) string        { return strconv.Itoa(free) + "% free." }
func noteGaps(n int) string           { return plural(n, "gap", "gaps") + "." }
func noteTime(zone string) string     { return zone }
func noteFiles(files, days int) string {
	s := plural(files, "file", "files")
	if days > 0 {
		s += ", kept " + plural(days, "day", "days")
	}
	return s + "."
}
func noteFilesUnread(n int) string {
	if n == 1 {
		return "1 file was not read to the end."
	}
	return strconv.Itoa(n) + " files were not read to the end."
}
func headOne(a string) string        { return "1 thing needs you: " + a }
func headTwo(a, b string) string     { return "2 things need you: " + a + " and " + b }
func headMany(n int) string          { return strconv.Itoa(n) + " things need you" }
func headAlso(names []string) string { return "Also needs you: " + strings.Join(names, ", ") + "." }

// ---- SQL Server, Redis, MongoDB, sites (copy/blackboxStatusCopy.ts) ----

const (
	titleSQL   = "SQL Server"
	titleRedis = "Redis"
	titleMongo = "MongoDB"
	titleSites = "Sites and programs"

	wordSQLCollecting = "Collecting"
	wordSQLGrant      = "Needs access"
	wordSQLOff        = "Off"
	wordSQLWaiting    = "Waiting"
	wordSQLStopped    = "Stopped"
	wordSQLTurnedOff  = "Turned itself off"
	wordSQLRetrying   = "Retrying"
	wordSetToRecord   = "Set to record"
	wordRedisOff      = "Switched off"
	wordSitesNone     = "Whole machine only"
	wordSitesPicked   = "Watched closely"

	noteSQLOn              = "The SQL reader had a good read."
	noteSQLGrant           = "SQL Server refused the recorder's own Windows login. The SQL section below says what to do."
	noteSQLOff             = "The SQL service is not set up on this PC. Collect SQL data below turns it on."
	noteSQLStopped         = "The SQL service is set up and stopped. Collect SQL data below turns it on."
	noteSQLWaiting         = "The SQL service runs but has not had a good read yet."
	noteSQLGrantRemote     = "SQL Server refused that recorder's Windows login. Allow it on that server."
	noteSQLOffRemote       = "This Blackbox reports SQL as off."
	noteSQLRunsOff         = "The SQL service runs but reports itself off. Collect SQL data below shows why."
	noteSQLTurnedOffRemote = "The SQL reader turned itself off after repeated failures. Allow its Windows login on that server."
	noteSQLTurnedOff       = "The SQL reader turned itself off after repeated failures. The SQL section below shows what is wrong."
	noteRedisSet           = "It only sends read commands to Redis. Whether Redis answered is not shown here yet."
	noteRedisOff           = "You switched Redis recording off in the settings."
	noteMongoSet           = "It only sends read commands to MongoDB. Whether MongoDB answered is not shown here yet."
	noteSitesNone          = "Nothing is picked for per-site detail. The whole server is recorded together."
)

func noteSQLRetrying(failures int) string {
	s := "Reads are failing"
	if failures > 0 {
		s += " (" + strconv.Itoa(failures) + " in a row)"
	}
	return s + ". It keeps trying."
}
func lastOK(when string) string { return "Last good read " + when }
func subRedis(port int, set string) string {
	return "Port " + strconv.Itoa(port) + ", " + set + " set"
}
func subMongo(port int) string { return "Port " + strconv.Itoa(port) }
func noteSitesPicked(pools, services int) string {
	var parts []string
	if pools > 0 {
		parts = append(parts, plural(pools, "app pool", "app pools"))
	}
	if services > 0 {
		parts = append(parts, plural(services, "service", "services"))
	}
	return strings.Join(parts, " and ") + " get their own processor and memory figures."
}

// ---- a database of a Blackbox on another server (copy/blackboxWhyCopy.ts) ----

const (
	wordNotKnown      = "Not known from here"
	noteNotKnownSQL   = "This Blackbox did not report SQL Server on its status page, so Unravis cannot tell if it is set up."
	noteNotKnownRedis = "A Blackbox on another server does not report Redis. Unravis cannot tell if it is set up."
	noteNotKnownMongo = "A Blackbox on another server does not report MongoDB. Unravis cannot tell if it is set up."
)

// ---- Redis and MongoDB states (copy/blackboxRedisCopy.ts, copy/blackboxMongoCopy.ts) ----

// kindWords are the chip, the button and the fixed sentence of one state kind. The sentence is used when the server sent none.
type kindWords struct{ chip, button, line string }

var redisWords = map[string]kindWords{
	"recording":     {"Recording", "Manage", "Redis is being recorded."},
	"none":          {"Needs access", "Connect", "The recorder has no read-only user on this server yet. That is normal the first time. Press \"Make the read-only user\" below."},
	"refused":       {"Password refused", "Fix sign-in", "The server did not accept this user or password. Check them, or press \"Make the read-only user\" below to make a new one."},
	"down":          {"Cannot reach", "Check again", "Cannot reach Redis at that address. Start it on the server (Windows: Services; Linux: its service) or fix the address, then test again."},
	"old":           {"Old Redis (before 6)", "Review", "This Redis is older than version 6, so it has no separate users. The recorder signs in with the one Redis password, which can do more than read. Only continue if you accept that."},
	"denied":        {"Needs read rights", "Fix sign-in", "The recorder signed in, but Redis would not let it read. Make the read-only user below, then press Check again."},
	"not-trusted":   {"Another program uses the port", "Check again", "Another program uses the Redis port, so the recorder did not sign in. Press Check again once that is sorted out."},
	"not-installed": {"Not installed", "", "Redis was not found on this PC."},
	"unknown":       {"Not reported yet", "Check again", "The recorder has not reported on Redis yet. Press Check again."},
}

var mongoWords = map[string]kindWords{
	"recording":     {"Recording", "Manage", "MongoDB is being recorded."},
	"none":          {"Needs access", "Connect", "The recorder has no read-only user on this server yet. That is normal the first time. Make one, then save its sign-in."},
	"refused":       {"Password refused", "Fix sign-in", "The server did not accept this user or password. Check them, or make a new read-only user."},
	"down":          {"Cannot reach", "Check again", "Cannot reach MongoDB at that address. Start it on the server or fix the address, then press “Test and list databases”."},
	"wide":          {"Too many rights", "Fix sign-in", "This user can do more than read. Make a read-only user and save that one instead."},
	"denied":        {"Needs read rights", "Fix sign-in", "The recorder signed in, but MongoDB would not let it read. Ask the owner of the MongoDB server to give this user read rights, then press “Test and list databases”."},
	"not-trusted":   {"Another program uses the port", "Check again", "Something other than MongoDB is answering where MongoDB should be, so the recorder sent no login. Stop that program or move it, then press “Test and list databases”."},
	"not-installed": {"Not installed", "", "MongoDB was not found on this PC."},
	"unknown":       {"Not reported yet", "Check again", "The recorder has not reported on MongoDB yet. Press Connect to look."},
}

// mongoCardLine is the sentence of the status card, which has the one button named in mongoWords. A kind without one uses the line above.
var mongoCardLine = map[string]string{
	"none":        "The recorder has no read-only user on this server yet. That is normal the first time. Press Connect, then “Make the read-only user”.",
	"refused":     "The server did not accept this user or password. Press Fix sign-in to check them or make a new one.",
	"down":        "Cannot reach MongoDB at that address. Start it on the server or fix the address, then press Check again.",
	"wide":        "This user can do more than read. Press Fix sign-in to save a read-only user instead.",
	"denied":      "The recorder signed in, but MongoDB would not let it read. Press Fix sign-in to see what to do.",
	"not-trusted": "Something other than MongoDB is answering where MongoDB should be, so the recorder sent no login. Stop that program or move it, then press Check again.",
}

// ---- helpers ----

const maxText = 300

// clean strips control and format characters from a sentence that did not come from this package's tables (the recorder's own words, the
// server's sentences) and cuts it at 300 characters.
func clean(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, s)
	if r := []rune(s); len(r) > maxText {
		s = string(r[:maxText])
	}
	return s
}
