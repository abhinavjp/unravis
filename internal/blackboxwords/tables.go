package blackboxwords

import "regexp"

// The screen's fixed words (web/src/lib/blackboxHappened.ts and copy/blackboxChartsCopy.ts).

const (
	textNoSamples       = "No samples in this range. Pick a longer range or one inside the recorded span."
	textNotRead         = "not read"
	textLatestEmpty     = "Pick counters in Charts first. This view compares the latest value of each against its own range."
	textLatestHelp      = "Each bar runs from the lowest to the highest value of that counter in this time range. The marker is the latest value."
	textHappenedEmpty   = "No events were recorded in this time range."
	textUntrustedHint   = "Names come from the recorded PC and are shown as plain text."
	textVerdictOk       = "The recorder is working normally. Nothing to do about the recorder."
	textVerdictScope    = "This is about the recorder only. For the server itself, read the charts and the Windows events."
	textShows           = "What this shows"
	textShowsText       = "Blackbox, the flight recorder, records how this server behaves."
	textHeldDefinition  = "Held back means the recorder skipped one reading on purpose so it would not slow your server."
	textHeldUnknownHelp = "This copy of Unravis cannot show why this reading was held back."
	textByDesignSub     = "Some readings are taken less often by design, so gaps in them are normal."
	textGapClean        = "The stop was clean."
	textDiagStopped     = "Your recordings are not affected. Another program may be holding the file diagnostics.log in the recordings folder. The recorder checks again every minute and adds a note here when it is writing to the file again."
	textDiagResumed     = "The recorder can write to the file diagnostics.log in the recordings folder again."
	mainReadings        = "The main readings (processor, memory, disk, network) carried on."
	ownLimitChip        = "recorder at its limit"
	ownMemoryChip       = "recorder's own memory"
	stillRunningChip    = "last read still running"
	willRetryChip       = "will retry"
	heldUnknownChip     = "reason not shown"
)

var (
	stillRe     = regexp.MustCompile(`^code=([a-z-]{1,30}) rounds=(\d{1,9})$`)
	recoveredRe = regexp.MustCompile(`^rounds=(\d{1,9}) seconds=(\d{1,9})$`)
	crashesRe   = regexp.MustCompile(`^crashes=([0-9]{1,6}) at=`)
	heldRe      = regexp.MustCompile(`^([a-z]{1,16}(?:-[a-z]{1,16})?):([A-Za-z0-9]{1,32})$`)
	scheduledRe = regexp.MustCompile(`^([A-Za-z0-9]{1,32}):(\d{1,5})$`)
	levelKeyRe  = regexp.MustCompile(`^events\.level(\d)$`)
)

type titled struct{ title, kind string }

var causeTitles = map[string]titled{
	"late":     {"The recorder skipped samples", "late"},
	"restart":  {"The recorder was stopped and started again", "restart"},
	"crash":    {"The recorder ended without a clean stop", "crash"},
	"disk-low": {"Recording paused: the drive was nearly full", "disk"},
}

var noteTitles = map[string]string{
	"restart":               "The recorder started again",
	"clock-jump":            "The PC clock jumped forward",
	"clock-back":            "The PC clock went back",
	"manifest-rebuilt":      "The recorder rebuilt its file list",
	"file-missing":          "A recording file was missing",
	"file-repaired":         "A damaged recording file was repaired",
	"paused-disk-low":       "Recording paused: the drive was nearly full",
	"resumed":               "Recording resumed",
	"housekeeping":          "Old recordings were removed",
	"host-slow":             "Reading this PC was slow",
	"host-still-slow":       "Reading this PC is still slow",
	"host-recovered":        "Reading this PC is back to normal",
	"collect-failed":        "A reading failed",
	"write-failed":          "A sample could not be saved",
	"collect-still-failing": "Readings are still failing",
	"collect-recovered":     "Readings work again",
	"write-still-failing":   "Samples still cannot be saved",
	"write-recovered":       "Samples are being saved again",
	"settings-applied":      "New settings were applied",
	"diag-log-stopped":      "The recorder's diagnostics file stopped growing",
	"diag-log-resumed":      "The recorder's diagnostics file is growing again",
	"recorder-crashed":      "The recorder crashed and was started again",
	"sql-waiting":           "SQL recording is waiting for SQL Server",
	"sql-recovered":         "SQL recording works again",
}

var restartDetail = map[string]string{
	"after-stop":  "The earlier run had stopped cleanly. Nothing for you to do.",
	"after-crash": "The earlier run did not stop cleanly (power cut or forced close).",
}

var failureCause = map[string]string{
	"collect-failed":    "the Windows counters could not be read",
	"host-slow":         "reading this PC took too long",
	"host-busy":         "an earlier reading of this PC was still running",
	"write-failed":      "the sample could not be written",
	"permission-denied": "permission was denied",
	"disk-full":         "the drive is full",
}

var partNames = map[string]string{
	"facts": "Server details", "paths": "Log and settings file locations", "sqlLog": "SQL Server error log",
	"proc10": "Watched programs’ processor and memory", "procIO": "Watched program activity", "aspnet": "Web app readings",
	"clr": "Windows program readings", "iis": "Web server processes", "http": "Waiting web requests", "extraCounters": "Extra Windows readings",
}

var groupTitles = map[string]string{
	"host": "Machine", "diskCpu": "Disks and processor detail", "memPressure": "Memory pressure", "vm": "Virtual machine", "tcp": "Network (TCP)",
	"http": "HTTP.sys request queues", "iis": "IIS worker processes", "aspnet": "ASP.NET", "clr": ".NET runtime", "proc10": "Watched programs",
	"procIO": "Watched programs: disk and memory", "sqlHost": "SQL Server", "sqlDmv": "SQL Server: deeper checks", "events": "Windows events",
	"redis": "Redis", "mongo": "MongoDB", "mongoOps": "MongoDB: slow work",
}

type heldReason struct{ chip, why string }

var heldReasons = map[string]heldReason{
	"own-cpu":       {ownLimitChip, "The recorder held back this reading. It had reached its processor limit. " + mainReadings + " Nothing for you to do."},
	"read-cap":      {ownLimitChip, "The recorder held back this reading. It had reached its limit for how much it reads at once. " + mainReadings + " Nothing for you to do."},
	"own-heap":      {ownMemoryChip, "The recorder held back this reading. It had reached its memory limit. " + mainReadings + " Nothing for you to do."},
	"own-private":   {ownMemoryChip, "The recorder held back this reading. It had reached its memory limit. " + mainReadings + " Nothing for you to do."},
	"still-running": {stillRunningChip, "The recorder held back this reading while the previous one was still running. Nothing for you to do."},
	"failing":       {willRetryChip, "The recorder skipped this reading after three failures. It tries again by itself. " + mainReadings + " Nothing for you to do now."},
}

// The status chips (statusChips in blackboxHappened.ts).
var (
	chipSaved  = Chip{"Saved copy", "This Blackbox is not recording right now. You are looking at what it saved earlier."}
	chipLate   = Chip{"Running late", "The recorder is taking samples later than planned right now. A busy PC makes it slow down on purpose to stay light."}
	chipPartly = Chip{"Partly ready", "Some recording files or some counters could not be read in this range. Charts show what was read."}
)

var chipOrder = []string{ownLimitChip, ownMemoryChip, stillRunningChip, willRetryChip}

var levelNames = map[string]string{"1": "Critical", "2": "Error", "3": "Warning", "4": "Information"}
var channelNames = map[string]string{"1": "System", "2": "Application"}

var knownEvents = map[string]string{
	"1:41":   "Windows restarted without a clean shutdown (Kernel-Power)",
	"1:6008": "The last shutdown was not expected",
	"1:1074": "A shutdown or restart was started",
	"1:6005": "The Windows event log started (the PC booted)",
	"1:6006": "The Windows event log stopped (the PC shut down)",
	"1:7031": "A service ended without being asked to",
	"1:7034": "A service ended without being asked to",
	"2:1000": "A program crashed",
	"2:1002": "A program stopped responding",
}

var defaultKeys = []string{"cpu", "memAvail", "diskMs", "diskQueue"}

var defaultTitles = map[string]string{
	"cpu": "Processor busy (% Processor Time)", "memAvail": "Memory available (Available Bytes)",
	"diskMs": "Disk time per transfer (Avg. Disk sec/Transfer)", "diskQueue": "Disk queue (Current Disk Queue Length)",
}
