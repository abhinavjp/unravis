package cmdtree

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"api-audit-explorer/internal/bbrank"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
	bbstate "api-audit-explorer/internal/blackbox/state"
	"api-audit-explorer/internal/blackbox/statuscards"
	"api-audit-explorer/internal/clicore"
)

// The four read-only Blackbox verbs (parity gap rows 33 to 35, and BL-963 for coverage). Each one is a field-flag command like the audit reads: the owner runs the
// tool code of the MCP bridge (blackbox_get_status, blackbox_get_series, blackbox_get_events, blackbox_get_coverage), so the window (24 hours at most), the
// points (1 to 120, 60 unless set), the groups (1 to 4), the call limit (6 a minute, one at a time) and the allow-list of fields are the
// ones of that code and are checked there, not here. Every flag-to-field name is data in these specs.
const (
	bbIDUsage       = "the id of a saved Blackbox, as 'unravis blackbox status' lists it (bb- and 24 hexadecimal characters)"
	bbHostUsage     = "the host label of a saved Blackbox (its name, equal to the Salt minion id) instead of --id; give --id or --host, not both"
	bbStartUsage    = "start of the window (RFC 3339 with Z or an offset, for example 2026-12-01T08:00:00Z; a time with no zone is refused)"
	bbRangeEndUsage = "end of the window (RFC 3339 with Z or an offset); any time after --start"
	bbEndUsage      = "end of the window (RFC 3339 with Z or an offset); the window is at most 24 hours"
	// bbStatusAreaUsage is the usage line of --area of the status verb (the words are statuscards.Areas).
	bbStatusAreaUsage = "keep the card of one area only: recorder, sql, redis, mongo, disk, gaps, time or files; leave it out for every card"
)

// bbTarget says how a Blackbox is chosen, for the --help of every verb.
const bbTarget = "Choose the Blackbox with --id (as 'unravis blackbox status' lists it) or with --host (the host label, which is the name of the Blackbox and equals the Salt minion id); give exactly one. " +
	"A --host that no Blackbox has, or that two have, is an error (INVALID_ARGUMENT, exit 2) whose message lists the names to choose from. All times are UTC."

// bbServicesHelp is what --help says about the Windows services group (BL-1008): the words of the MCP tool's groups description
// (internal/mcp/blackbox.go bbServicesDoc), with the command line's flag and verb names.
const bbServicesHelp = "Use --group services for the Windows services you watch: state as a number with its words, when it changed and how often it restarted; names, states and times only; never a path, command line or account. " +
	"Each watched service has two lines: services.<name>.state (unit state: 0 not installed, 1 stopped, 2 starting, 3 stopping, 4 running, 5 resuming, 6 pausing, 7 paused; each point is the last state read in it, never an average) and services.<name>.restarts (unit count: times the service came up again since the recorder last started; a pause and resume is not one, and the count starts again at every recorder start). " +
	"A point that is absent means no reading, never stopped; a service that could not be read is named in the UNREAD column of the coverage table and has no point. The label gives the plain name of a default service, such as IIS web sites (W3SVC); service names are text written by the monitored host. " +
	"A change time is accurate to one reading: the service changed between that reading and the one before, and a very fast restart can be missed. 'unravis blackbox events' lists the changes themselves."

// bbExits says what the exit code is, for the --help of every one of the four verbs, so the help is enough on its own.
const bbExits = "\n\nExit codes: 0 done; 2 a flag or value is wrong (a missing flag, a bad time, a window over 24 hours, an unknown group); 3 the Unravis app is not running or not reachable, " +
	"or the call limit was hit (OWNER_BUSY: wait a minute and run it again); 4 not allowed (for example the case is locked); 5 the thing asked for is gone or not found (NOT_FOUND: no Blackbox has that id; also an answer too large or a version that does not fit); " +
	"6 stopped or timed out; 1 an internal error. With -o json a failure prints an envelope whose error.code is the name (INVALID_ARGUMENT, NOT_FOUND, OWNER_BUSY and so on), and the exit code is the number above."

var blackboxStatusSpec = readSpec{op: "blackbox.status", use: "status [--id ID | --host NAME] [--area AREA]", short: "Status of the saved Blackboxes: recorder facts and the eight Open status cards (a live read)",
	long: "Lists every saved Blackbox with its state, how many samples it holds and when it last recorded, or with --id or --host one Blackbox, which is checked once. " + bbTarget + " " +
		"Each Blackbox also gets its Open status, the same cards as the Unravis app window, in plain words: a headline, then eight cards (Recorder, SQL Server, Redis, MongoDB, Disk space, Gaps, Time zone, Files), each with its state, what it means and, when a script fixes it, the steps and the command that prints it ('unravis blackbox fix-script'). --area keeps the card of one area (the headline still counts all of them). " +
		"Read only. At most 6 Blackbox calls a minute are allowed, one at a time, and the list is cached for 30 seconds. These are the limits of the AI tool of the same name, but they are counted separately from an AI tool's own server. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: one row per Blackbox. ID is what the other two verbs take as --id; NAME is the name of the Blackbox (from its recorder, or typed when it was added); KIND is how the recording is reached (folder, share or url); STATE says if it is recording, and why not if it is not; " +
		"SAMPLES is how many measurements it holds; LAST SAMPLE is the time of the newest one (UTC); GAPS is how many breaks the recording has; FREE % is the free space left for the recording. " +
		"A column with nothing to show is left out. With no Blackbox saved it says so and exits 0. " +
		"Under the rows, for each Blackbox: its headline (the one line over the cards), then one row per card: CARD is its name, STATE the word the window shows on it, NEEDS YOU says yes when it waits for you, and WHAT IT MEANS says what is wrong and what to do. " +
		"Then, for a card that a script fixes, its steps and the command to run. When more than one drive or path is watched, Disk space says Low on space or Could not read and names it, a share or folder by its last name only ('unravis blackbox disks get' lists every row). A card the recorder cannot tell says so. For the Blackbox on this PC, while a recorder is installed, a line above its cards says what the recorder service is and runs with: the service name, whether it runs, the port and listen address, and the folder it records into by its last name and drive letter (never the full path); with -o json it is the recorder object (serviceName, running, port, bind, folderName, folderDrive). " +
		"While the app is restarting the recorder on this PC after a change, the first line says: Applying your change: the recorder is restarting (since HH:MM:SS). With -o json the answer carries a restarting object (since, reason, waitingForWindows, elapsedSeconds, graceSeconds); it is left out otherwise. " +
		"When the recorder on this PC reads another server's MongoDB (you accepted the other-server warning), a line above the table says: This PC reads HOST:PORT over the network (encryption: MODE). Accepted on YYYY-MM-DD. With -o json the answer carries a mongoAcceptedRemote object (address, tlsMode, acceptedAt); the date and mode are left out when this app cannot tell them, and the whole object is left out for a local MongoDB. It never holds a login. " +
		"Last, for a Blackbox whose recorder may make a small bundle by itself (off unless switched on with 'unravis-blackbox config set autoSnapshot...'): which triggers are on, and one line per automatic snapshot, newest first, with its time (UTC), the result (made, skipped or failed), what set it off, the file and its size, and why when none was made. " +
		"A Blackbox whose recorder does not update itself gets a line saying why (facts.update.reason with -o json: turned-off, development-build, no-trusted-keys, could-not-start or recorder-too-old). " +
		"With -o json it prints the same data as the MCP tool blackbox_get_status (items[] with id, name, kind, state, stateReason, facts, recorder (this PC only), autoSnapshots (on, notWatched and items[] with at, triggers, result, reason, name, bytes, heldBack and gone), headline and cards, and restarting and mongoAcceptedRemote when set)." +
		bbExits + "\n\nExamples:\n  unravis blackbox status\n  unravis blackbox status --area sql\n  unravis blackbox status --id bb-0123456789abcdef01234567 -o json\n  unravis blackbox status --host UK-WEB-01",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, false}, {"host", "host", bbHostUsage, kString, false}, {"area", "area", bbStatusAreaUsage, kString, false}},
	table: blackboxStatusTable}

var blackboxSeriesSpec = readSpec{op: "blackbox.series", use: "series --start T --end T --group NAME [--id ID | --host NAME] [--resolution raw|auto|1-60] [--rank]", short: "Host measurements of one Blackbox over a window, downsampled (a live read)",
	long: "Reads the measurements of one Blackbox for any window (--start before --end; past 24 hours the answer may hold only the newest part and says which --end reads the rest), cut to --points values (1 to 120, 60 unless set) and to the 1 to 4 groups you name with --group (repeat it). With the host group, netInLinkPct and netOutLinkPct give the network bytes a second as a percent of the speed of all connected network links together (read once an hour; no line when no speed was recorded). " + bbTarget + " " +
		"Groups: host, http, iis, iisLog, diskCpu, sqlHost, sqlDmv, clr, proc10, procIO, events, tcp, aspnet, memPressure, vm, dumps, redis, mongo, mongoOps, sqlLog, extraCounters, volumes, services (the Windows services you watch, see below) and processes (the per-process lists). Use sqlDmv.health for deadlocks by event time or sqlDmv.qhash for the three busiest query and plan pairs by CPU; either one, or sqlDmv, also prints the Top statements table and the Deadlocks: line (see Output). The query fingerprint precedes the optional plan fingerprint in each series key. Three pairs with the longest single execution since the plan was cached (even a quiet one that was only blocked or waiting) also carry it (qMaxElapsedUs, qMaxCpuUs) and qNewRecord for an interval that set a new one; a plan recompile resets both, which qPlanCreated shows (unix seconds, UTC). Two pairs with a plan change or several plans carry qPlanChange (1 = this plan hash appeared since the last sample for a query that had a different plan) and qPlans (how many plan hashes the query has cached). " + blackbox.SQLExtraHelp + " " +
		"iisLog is the IIS request log read as numbers per site (a W3SVC<id> folder), where the recorder has it. Each site has: requests; the counts by status class (2xx, 3xx, 4xx, 5xx) and the exact 500, 502, 503 and 504; requests slower than 1, 5 and 30 seconds; the 50th, 95th and 99th percentile (an upper bound) and the slowest time taken (ms); how many requests had a time taken; unreadable log lines; log bytes not read yet. " +
		"Flags are lines named flagReset, flagRollover, flagNoTimeTaken, flagLayoutUnverified, flagBehind and flagUnreadable: a point means it happened in that reading, no point means it did not. " +
		"Counts are per reading, covering the seconds the iisLog.coverSec line gives, and nothing about a single request is ever recorded. " +
		"Use --group iisLog.W3SVC1 (the folder number of the site) to read one site: its lines and the group's own lines come back. A site name is not accepted, and a site with no readings in the window is refused with the ids of the sites that have readings. With plain --group iisLog every site shares the 40 lines, so ask for one site to see all of its lines. " +
		"The group's own lines also say why a site has no line: iisLog.leftOutNotDaily, iisLog.leftOutOff and iisLog.leftOutCentral count the sites left out because their log is not a daily file, logging is off, or one central log is used (no point from a recorder that does not write the reason yet). " +
		"redis, mongo, mongoOps, sqlLog and extraCounters are the Redis, MongoDB, MongoDB operation, SQL error log and extra counter readings of the recorder, as numbers only; names, addresses and messages are never returned (sqlLog has one count line per error or message number, sqlLog.<instance>.error.<number>.count and sqlLog.<instance>.message.<number>.count, summed per bucket), and row-level slow-log and operation lists are not part of them (blackbox events serves the slow Redis commands, Redis latency spikes and MongoDB operations as names, times and durations only). A group not read in the window has no lines. " +
		"Use --group http for HTTP.sys queues, total ASP.NET application queue depth and IIS requests blocked by bandwidth limits (current count and per-second rate), where recorded: one set of lines per app pool, named by the pool. " +
		"Use --group volumes for the free space of each fixed local drive over the window, one pair of lines per drive letter: volumes.C.p is the free percent and volumes.C.f the free bytes (the letter only, never a path or a label), where the recorder has them. " +
		bbServicesHelp + " " +
		"A bucket with no reading is left out, never counted as 0: each missing stretch is listed as a gap (at most 20 per line). At most 40 lines are returned; ask for fewer groups to see the rest. Names and labels come from the monitored host. " +
		"Read only; at most 6 Blackbox calls a minute, one at a time. Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: a header with the Blackbox name, the window (UTC), the seconds each point covers and how many samples were read, then one row per line: LINE (its key), GROUP, LABEL, UNIT, POINTS (how many values), " +
		"the MIN, AVG, MAX and LAST value over the window, MISSING STRETCHES (how many stretches have no reading) and the RECORD ID to cite that line. " +
		"Then one row per missing stretch: LINE, FROM, TO, SECONDS and its RECORD ID; a missing stretch is a gap, never a zero. " +
		"With --group services, two lines under them name services by their short names (text written by the monitored host), each only when it has a name: \"Added, not found on this host: ...\" (services you added that are not on this server) and \"Left out (more than 16 matched): ...\" (services not recorded because more than 16 matched), from the newest reading of the window; with --resolution minute, or auto on a window over 2 hours, they are not given. " +
		"Then the gaps the recorder itself reports: FROM, TO, SECONDS, the CAUSE and the RECORD ID. Then the coverage per group: READ samples read, MISSING with no reading, SLOW and BUSY (the host was slow or busy while reading) PARTIAL (read in part) and UNREAD (parts that could not be read in some samples). " +
		"Then, when a selected app pool or service had no figures in part of the window: KIND, NAME, STATE (not-running, unavailable or ambiguous) and SAMPLES (how many samples). " +
		"Then one row per PROCESS with its PEAK CPU %. " +
		"With --group sqlDmv, sqlDmv.health or sqlDmv.qhash, the Top statements table follows: the statements that used the most SQL Server time in this range (at most 20, ranked by the app from what each added in this range, never lifetime totals), one row each: RANK; STATEMENT, SQL Server's short code for this kind of statement (0x and 16 hexadecimal characters; it is not the statement's text, which is never shown, and procedure and function names are not recorded yet); " +
		"CPU TIME MS, the processor time it used, and TOTAL TIME MS, how long SQL Server took in all to run it, both in milliseconds; LONGEST RUN MS, the longest single run SQL Server held for a plan of it since that plan was cached, with * when it happened in this range, or - when not recorded; DISK READS, pages read; TIMES RUN; PLANS SEEN, how many plan codes (ways to run it) were seen, with the first one; NEW PLAN, yes and the time when New plan seen: SQL Server used a different way to run this statement (often normal; worth a look when the statement also got slower), or - . With sqlDmv a Head blockers table follows: SESSION that held others up, BLOCKED (the most tasks at one reading), DEPTH (the deepest chain), LONGEST WAIT MS, READINGS, FIRST SEEN and LAST SEEN. " +
		"A line under it says when no statement was heavy (SQL Server was read), when statements are not recorded for the range, or when some readings were cut so the totals are lower than the real ones. " +
		"Then the Deadlocks: line: how many deadlock markers have an exact time (kind deadlock) and how many SQL Server counted in a reading (kind deadlock-seen, time approximate), or that there was no deadlock, that no deadlock was counted while only SQL Server's counter is read (so exact times are not recorded), or that deadlocks are not recorded; when the app kept only the newest 50 markers it says Showing the newest 50 of N deadlocks, N being every marker of the window. 'unravis blackbox events' lists the markers. " +
		"--resolution takes raw (the default: every reading), auto (use it on a window longer than 2 hours: Unravis then reads the per-minute summaries, and every reading for a shorter window), minute, or a whole number of minutes 1 to 60 (minute is 1); anything else is refused with \"resolution: raw, auto, or 1 to 60 minutes\". The summaries are built by the recorder beside its hourly recordings (on unless blackbox.json says summaries.minute false). From the summaries a point is a whole number of minutes (the asked number, or more when the points do not fit the window), the window is widened to whole minutes, a short spike stays visible as the lowest and highest of its point, and a Resolution: line under the heading says how many hours came from stored summaries and names each hour that was worked out from the raw samples with the reason (missing, not-finished, damaged, stale, unordered, too-many-figures, too-large, source-damaged, source-newer, unreadable, slow-sampling: sampled every 30 s or slower, so no summary is kept, or over-quarter: its summary would take more than a quarter of the recording), so an answer is never silently different from --resolution raw. A second line lists what such an answer does not carry, and a Busiest processes table stands in for the per-process lines: the programs with the highest CPU reading (at most 8) and the most memory (at most 5) in the whole hours the window touches. " +
		"--rank adds two short tables at the top: the figures that changed first (in time order) and the figures that changed most (against their own normal level), at most 10 each: SINCE (the minute it started to change, UTC), FIGURE, WENT (up or down), NORMAL (its normal level), FURTHEST (the reading furthest from it), UNIT and LINE (its key). This is order and size, not cause. Every group is looked at, whatever --group says, and points and resolution change nothing; only the figures of the SQL Server service wait to be asked for: --group sqlDmv, or one of its parts, adds them (figures of the whole instance or of a fixed kind such as a wait type, never of one query, session, database or job; one that is read too rarely is listed as not judged; a wait type that was idle before the window cannot be ranked by its wait time; and the start of a figure that counts, once a minute, what happened since the reading before can be up to 3 minutes late, for the service reconnects about once an hour). The window must be 20 minutes to 24 hours. " +
		"Normal is the same length of time just before the window, or the time you give with --compare-from and --compare-to; when too little was recorded before the window it is the window's own first quarter, and the lines under the tables say which and what was not looked at. With -o json it is the ranked object. " +
		"A line that says the answer was cut means the 40-line limit was reached. With -o json it prints the same data as the MCP tool blackbox_get_series " +
		"(lines[].points are [time in ms, average, lowest, highest]; lines[].gaps and gaps[] carry recordId, from, to and seconds; sql carries topStatements, topStatementsState, deadlocksState, deadlocksCut and deadlocksTotal; serviceNotes carries notFound and leftOut)." +
		strings.Replace(bbExits, "a window over 24 hours, ", "", 1) + "\n\nExamples:\n  unravis blackbox series --host UK-WEB-01 --start 2026-12-01T08:00:00Z --end 2026-12-01T10:00:00Z --group host --group http\n  unravis blackbox series --id bb-0123456789abcdef01234567 --start 2026-12-01T08:00:00Z --end 2026-12-01T09:00:00Z --group host --points 12 -o json\n  unravis blackbox series --host UK-WEB-01 --start 2026-12-01T00:00:00Z --end 2026-12-02T00:00:00Z --group host --resolution minute\n  unravis blackbox series --host UK-WEB-01 --start 2026-12-01T08:00:00Z --end 2026-12-01T09:00:00Z --group host --rank\n  unravis blackbox series --host UK-WEB-01 --start 2026-12-01T08:00:00Z --end 2026-12-01T09:00:00Z --group sqlDmv --rank",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, false}, {"host", "host", bbHostUsage, kString, false}, {"start", "start", bbStartUsage, kTime, true}, {"end", "end", bbRangeEndUsage, kTime, true},
		{"points", "points", "values per line, 1 to 120 (60 unless set)", kInt, false},
		{"resolution", "resolution", "raw (the default: read every recorded reading), auto (the per-minute summaries when the window is longer than 2 hours, every reading otherwise: use it on long windows), minute, or a whole number of minutes 1 to 60 (read the recorder's per-minute summaries in steps of that many minutes: the same numbers, far cheaper for a long window; a line under the heading says how many hours had no usable summary and were worked out from raw readings, and why; a number is refused with the groups sqlDmv and sqlDmv.*, auto reads those raw)", kString, false},
		{"rank", "rank", "also list which figures changed first and which changed most, and by how much; this is order and size, not cause", kBool, false},
		{"compare-from", "compareFrom", "with --rank: start of the time that counts as normal, RFC 3339 with a zone; goes with --compare-to (default: the same length of time just before the window)", kTime, false},
		{"compare-to", "compareTo", "with --rank: end of the time that counts as normal, 10 minutes to 24 hours after its start and not inside the window", kTime, false},
		{"group", "groups", "a group to read (repeat for up to 4): host, http, iis, iisLog (IIS request log numbers per site; iisLog.W3SVC1 reads one site), diskCpu, sqlHost, sqlDmv, sqlDmv.health, sqlDmv.qhash (these three also print the Top statements table and the Deadlocks: line), sqlDmv.memory, sqlDmv.pressure, sqlDmv.pools, sqlDmv.agDetail, sqlDmv.perfBuffer, sqlDmv.perfMemory, sqlDmv.perfActivity, sqlDmv.perfLocking, sqlDmv.perfDatabases, sqlDmv.blocking, sqlDmv.dbOptions, sqlDmv.cpu, sqlDmv.upkeep, sqlDmv.jobs, sqlDmv.queryStore, clr, proc10, procIO, events, tcp, aspnet, memPressure, vm, dumps, redis, mongo, mongoOps, sqlLog, extraCounters, volumes, services (the Windows services you watch: state as a number with its words, when it changed and how often it restarted; names, states and times only; never a path, command line or account) or processes", kStrings, true}},
	table: blackboxSeriesTable}

var blackboxEventsSpec = readSpec{op: "blackbox.events", use: "events --start T --end T [--id ID | --host NAME]", short: "Event counts, crash dumps, gaps, markers and Windows service changes of one Blackbox over a window (a live read)",
	long: "Reads what happened on the monitored host in a window of at most 24 hours: how often each event id was logged (counts only, with no message text), crash dump names, gaps in the recording, markers and the changes of the Windows services you watch. " + bbTarget + " " +
		"Dump names, gap causes, marker kinds and service names are text written by the monitored host. Read only; at most 6 Blackbox calls a minute, one at a time. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: a header with the Blackbox name, the window (UTC) and the Blackbox state, then a section for each kind that has rows. Every row ends with its RECORD ID, a stable id to cite that record " +
		"(it is made from the Blackbox id and the kind and, except for an event id, the UTC time; an event id has no time, so its id is made from the channel, event id, level and, when recorded, the source; it holds no path or address). Event ids: CHANNEL, SOURCE (the Windows provider that logged it, from the recorder's fixed list; \"unlisted source\" for one the list does not name, \"source not read\" when the recorder could not read its name, - on older recordings that did not record it), EVENT ID, LEVEL, COUNT (how often it was logged), FIRST and LAST (the earliest and the latest time the recorder gave for the row in the window, UTC, exact to one recording round; left out when the recording holds no time) and MEANING (one plain line on what it usually means). " +
		"Crash dumps: NAME of the dump file, its size in BYTES, the TIME it was written and the TARGET process. Gaps: FROM, TO, SECONDS and the CAUSE of a break in the recording. Markers: the TIME and KIND of a marker and its MEANING, the fixed sentence on what the recorder noted or else the title the app's What happened gives it (for example Clean stop and restart, Held back: a reading with the reason, or a reading read less often by design). " +
		"SQL Server deadlocks are markers too: kind deadlock (an exact deadlock time, read from SQL Server's own log) and kind deadlock-seen (a reading in which SQL Server's deadlock counter rose, so the time is that of the reading). The app keeps the newest 50 of them, and 'unravis blackbox series --group sqlDmv.health' says how many there were. At most 100 markers are listed; when there are more, the deadlock markers are kept first and a line says the list was cut. " +
		"Service changes: one row for each change of a Windows service you watch, oldest first: TIME (UTC, the reading that first saw the change: the service changed between that reading and the one before, so a very fast restart can be missed), " +
		"SERVICE (its short name, such as W3SVC; text written by the monitored host, never a path, command line or account), CHANGED TO (the new state in words: running, stopped, paused, starting, stopping, resuming, pausing or not installed, then the state before it when an earlier reading of the same recorder run is in the window, and for a stop the exit code Windows kept, 0 being a normal stop), " +
		"RESTART (yes when the recorder counted the service coming up again, no when it did not, - when no earlier reading of the same recorder run is in the window; the count starts again at every recorder start, and a pause and resume is not one) and its RECORD ID. At most the newest 100 changes are listed; a line under the table says when the list was cut. 'unravis blackbox series --group services' draws the same states as lines. " +
		"Host breaks: FROM, TO and SECONDS of a break on the monitored host, and its RECORD ID. " +
		"Redis slow commands: TIME, COMMAND (the command name only, never its arguments or keys) and MS (how long it took, in milliseconds). Redis latency spikes: TIME, EVENT, LAST MS and MAX MS. " +
		"MongoDB operations seen running for a second or more: FIRST SEEN, LAST SEEN, OP (the kind), PLAN (the plan word), SECONDS, WAITING (yes when it waited for a lock), YIELDS and SEEN (how many samples saw it); never a namespace or query. " +
		"SQL Server error log events: TIME (UTC), INSTANCE, KIND (error, startup, shutdown, slowio, message), NUMBER (the error or listed message number), SEVERITY and STATE, COUNT (lines the recorder counted), MEANING (a fixed plain word for a listed message number) and NOTE (repeated hour: the stamp fell in the hour that happens twice at the end of daylight saving, so the time is placed by log order); never the message text, a login, a host or a path. " +
		"Each of the four lists holds at most 50 rows, longest first (the error log: highest severity first); a line under the table says when a list was cut. Empty lists do not prove nothing happened: check blackbox coverage. When nothing was recorded it says so and exits 0. With -o json it prints the same data as the MCP tool blackbox_get_events." +
		bbExits + "\n\nExamples:\n  unravis blackbox events --host UK-WEB-01 --start 2026-12-01T08:00:00Z --end 2026-12-01T10:00:00Z\n  unravis blackbox events --id bb-0123456789abcdef01234567 --start 2026-12-01T08:00:00Z --end 2026-12-01T10:00:00Z -o json",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, false}, {"host", "host", bbHostUsage, kString, false}, {"start", "start", bbStartUsage, kTime, true}, {"end", "end", bbEndUsage, kTime, true}},
	table: blackboxEventsTable}

var blackboxCoverageSpec = readSpec{op: "blackbox.coverage", use: "coverage [--id ID | --host NAME] [--from T --to T [--compare-from T --compare-to T]]", short: "What each Blackbox has recorded, by data type, and whether it is stale (a live read)",
	long: "Tells nothing happened apart from nothing was recorded. With no flag it lists every saved Blackbox from the recorders' own status (one cached call); with --id or --host it reads the last 24 hours of that one Blackbox and " +
		"reports every data type, recorded or not: host_metrics, processes, events, sql, iis_log, queue, services, redis, mongo, host_config (server facts), paths (watched files) and extra_counters. " + bbTarget + " " +
		"host_metrics and processes are STALE when their newest record is more than 5 minutes old, or when nothing was recorded; events and sql are sparse, so they are STALE only when the host heartbeat (host_metrics) is stale; SQL health itself is the sql verdict. Read only, nothing is collected for it: it reads data already on disk or the dashboard's existing answers. " +
		"At most 6 Blackbox calls a minute are allowed, one at a time (the detail uses up to 3 of them). These are the limits of the AI tool of the same name. " +
		"Give the same arguments as one JSON object with --request FILE (or - for the input).\n\n" +
		"Output: a header with the time now (UTC) and the stale limit, then one row per data type: BLACKBOX (the name and id), TYPE (host_metrics, processes, events or sql), RECORDED (yes or no), " +
		"FIRST and LAST (the oldest and newest record, UTC), LAG (seconds since the newest record), GAPS (stretches with no record) and STALE (yes when host_metrics or processes is older than 5 minutes, or for events and sql when the host heartbeat is stale). " +
		"In the overview a Blackbox has one row for its host metrics and one for SQL when it is recorded; its GAPS count the whole retained recording. FIRST and LAST of host metrics are exact; for the other types they are accurate to one bucket. " +
		"A line under the table says what GAPS covers (the whole retained recording in the overview, the last 24 hours from the start of the recording in the detail), and another says when the read was cut short (truncated), because a type shown as not recorded may then be hidden by the cut. With -o json it prints the same data as the MCP tool blackbox_get_coverage " +
		"(items[] with recordId, state, truncated, retainedFrom, newest, lagSeconds, gaps, gapsScope, stale, dataTypes[], sql and retention; the coverage recordId names that one read). " +
		"STATUS is one word: recording, behind, quiet, stopped, not-recorded, not-allowed or cannot-tell. The queue row is the waiting web requests of each IIS pool; services is the state of the watched Windows services. " +
		"ROWS is how many readings the last 24 hours hold (empty when the app does not count them) and STATE the shared state word: observed, no_data, disabled, service_unavailable, insufficient_permissions, recorded_not_exposed or stale_or_failed. A table under it gives, for every type and every SQL check (WHAT) that is not observed, the STATE and WHY, with the setting that is off or the right that is missing. The SQL settings are only visible for the recorder on this PC; elsewhere a check that may be switched off says so. " +
		"A Blackbox that is a saved copy pulled from a server has copy in json (pulledThrough, the time it was last pulled, and say) and the line \"Saved copy. Last pulled ... UTC.\" under the table. STALE, STATUS, STATE and the 24 hours read are then as of that time, so an old copy does not read as a stopped recorder; LAG is still the age now. A window asked with --from and --to still counts the minutes after the pull as not recorded. " +
		"With --from and --to (and --id or --host) a second table says, for each kind of data and each window, whether it is recorded, partly (how many of the minutes), not-recorded or cannot-tell, and lists the missing stretches; --compare-from and --compare-to add the comparison period. A window may be no longer than the days the recorder keeps (7 when it does not say). " +
		"Under each Blackbox the table prints two lines. SQL: the SQL rights verdict (sql in json: verdict ready, too-many-rights, needs-grant, denied, not-installed, not-recording or not-reported, with state, code, failedAt, say and source) and a plain sentence; not-reported means a remote recorder's status page cannot tell, and the sentence names the read-only check to run on that host (unravis-blackbox sql-status --json). " +
		"Keeps: how long the Blackbox keeps its recording (retention in json: keepDays, maxGB, bytes, earliest, targetFrom and limitedBy): the days and GB limits, the earliest record (UTC), and what limits it: age, size (the size cap cuts history short), recording-started or unknown; a limit the recorder did not report is left out." +
		bbExits + "\n\nExamples:\n  unravis blackbox coverage\n  unravis blackbox coverage --host UK-WEB-01\n  unravis blackbox coverage --id bb-0123456789abcdef01234567 -o json\n  unravis blackbox coverage --host UK-WEB-01 -o json   (items[].sql is the SQL rights verdict, items[].retention the keep window)",
	flags: []fieldFlag{{"id", "id", bbIDUsage, kString, false}, {"host", "host", bbHostUsage, kString, false},
		{"from", "from", "start of the window to check, RFC 3339 with a zone (with --id or --host)", kString, false},
		{"to", "to", "end of the window (not included), RFC 3339 with a zone", kString, false},
		{"compare-from", "compareFrom", "start of the comparison period to check too", kString, false},
		{"compare-to", "compareTo", "end of the comparison period", kString, false}},
	table: blackboxCoverageTable}

// The column names of the tables. The --help of each verb explains every one of them, and a test checks that it does.
var (
	bbStatusHeader      = []string{"ID", "NAME", "KIND", "STATE", "SAMPLES", "LAST SAMPLE", "GAPS", "FREE %"}
	bbCardHeader        = []string{"CARD", "STATE", "NEEDS YOU", "WHAT IT MEANS"}
	bbLineHeader        = []string{"LINE", "GROUP", "LABEL", "UNIT", "POINTS", "MIN", "AVG", "MAX", "LAST", "MISSING STRETCHES", "RECORD ID"}
	bbStretchHeader     = []string{"LINE", "FROM", "TO", "SECONDS", "RECORD ID"}
	bbCoverageHeader    = []string{"GROUP", "READ", "MISSING", "SLOW", "BUSY", "PARTIAL", "UNREAD"}
	bbTargetStateHeader = []string{"KIND", "NAME", "STATE", "SAMPLES"}
	bbProcessHeader     = []string{"PROCESS", "PEAK CPU %"}
	bbEventIDHeader     = []string{"CHANNEL", "SOURCE", "EVENT ID", "LEVEL", "COUNT", "FIRST", "LAST", "MEANING", "RECORD ID"}
	bbDumpHeader        = []string{"NAME", "BYTES", "TIME", "TARGET", "RECORD ID"}
	bbGapHeader         = []string{"FROM", "TO", "SECONDS", "CAUSE", "RECORD ID"}
	bbMarkerHeader      = []string{"TIME", "KIND", "MEANING", "RECORD ID"}
	bbBreakHeader       = []string{"FROM", "TO", "SECONDS", "RECORD ID"}
	bbSlowHeader        = []string{"TIME", "COMMAND", "MS", "RECORD ID"}
	bbSpikeHeader       = []string{"TIME", "EVENT", "LAST MS", "MAX MS", "RECORD ID"}
	bbErrorLogHeader    = []string{"TIME", "INSTANCE", "KIND", "NUMBER", "SEVERITY", "STATE", "COUNT", "MEANING", "NOTE", "RECORD ID"}
	bbMongoOpHeader     = []string{"FIRST SEEN", "LAST SEEN", "OP", "PLAN", "SECONDS", "WAITING", "YIELDS", "SEEN", "RECORD ID"}
	bbTypeHeader        = []string{"BLACKBOX", "TYPE", "RECORDED", "FIRST", "LAST", "LAG", "GAPS", "STALE", "STATUS", "ROWS", "STATE"}
	bbWhyHeader         = []string{"BLACKBOX", "WHAT", "STATE", "WHY"}
	// bbTopHeader is the Top statements table (BL-1004): the words the web panel uses (spec REQ-042), times in milliseconds.
	bbHeadHeader = []string{"SESSION", "BLOCKED", "DEPTH", "LONGEST WAIT MS", "READINGS", "FIRST SEEN", "LAST SEEN"}
	bbTopHeader  = []string{"RANK", "STATEMENT", "CPU TIME MS", "TOTAL TIME MS", "LONGEST RUN MS", "DISK READS", "TIMES RUN", "PLANS SEEN", "NEW PLAN"}
	// bbServiceChangeHeader is the Service changes table of events (BL-1008 REQ-012).
	bbServiceChangeHeader = []string{"TIME", "SERVICE", "CHANGED TO", "RESTART", "RECORD ID"}
)

func blackboxReadSpecs() []readSpec {
	return []readSpec{blackboxStatusSpec, blackboxSeriesSpec, blackboxEventsSpec, blackboxFactsSpec, blackboxHostReadingSpec, blackboxSuspectsSpec, blackboxIISRoutesSpec, blackboxHappenedSpec, blackboxHistorySpec, blackboxDiagnosticsSpec, blackboxCoverageSpec}
}

// The tables read the data of the tool, which is the JSON of the MCP answer. Times print as UTC to the second.

type bbStamp struct{ t *time.Time }

func (s *bbStamp) UnmarshalJSON(b []byte) error {
	var v *time.Time
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	s.t = v
	return nil
}

func (s bbStamp) String() string {
	if s.t == nil || s.t.IsZero() {
		return ""
	}
	return s.t.UTC().Format(time.RFC3339)
}

func itoa(n int) string { return strconv.Itoa(n) }

// num2 prints at most two decimals, with no exponent.
func num2(f float64) string {
	return strings.TrimRight(strings.TrimRight(strconv.FormatFloat(f, 'f', 2, 64), "0"), ".")
}

func blackboxStatusTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		// Restarting is set only while the app itself is restarting the recorder on this PC (BL-1049).
		Restarting *statuscards.Restarting `json:"restarting"`
		// MongoAcceptedRemote is set only while the saved Mongo connection is a pinned other server (BL-1040).
		MongoAcceptedRemote *statuscards.MongoAcceptedRemote `json:"mongoAcceptedRemote"`
		Items               []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Kind  string `json:"kind"`
			State struct {
				Label string `json:"label"`
				State string `json:"state"`
			} `json:"state"`
			StateReason string `json:"stateReason"`
			Facts       *struct {
				Version         string   `json:"version"`
				IntervalSeconds int      `json:"intervalSeconds"`
				LastSample      bbStamp  `json:"lastSample"`
				Samples         int      `json:"samples"`
				Gaps            int      `json:"gaps"`
				FreePercent     *float64 `json:"freePercent"`
				Update          *struct {
					Reason string `json:"reason"`
				} `json:"update"`
			} `json:"facts"`
			Headline *bbHeadline `json:"headline"`
			Cards    []bbCard    `json:"cards"`
			// Recorder is the recorder service on this PC (GAP-31).
			Recorder *struct {
				ServiceName string `json:"serviceName"`
				Running     bool   `json:"running"`
				Port        int    `json:"port"`
				Bind        string `json:"bind"`
				FolderName  string `json:"folderName"`
				FolderDrive string `json:"folderDrive"`
				SQLSignIn   string `json:"sqlSignIn"`
				SQLLogin    string `json:"sqlLogin"`
			} `json:"recorder"`
			// AutoSnapshots is the bundles the recorder made by itself (BL-697).
			AutoSnapshots *blackbox.AutoSnapshotStatus `json:"autoSnapshots"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Items == nil {
		return pretty(w, data)
	}
	if len(d.Items) == 0 {
		_, err := io.WriteString(w, "No Blackbox is saved yet. Add one in the Unravis app (Blackbox page), then run this again.\n")
		return err
	}
	if r := d.Restarting; r != nil && !r.Since.IsZero() && r.ElapsedSeconds < r.GraceSeconds {
		if err := writeLine(w, statuscards.RestartLine(r.Since)); err != nil {
			return err
		}
		if err := writeLine(w, r.Message()); err != nil {
			return err
		}
		if err := writeLine(w, ""); err != nil {
			return err
		}
	}
	if m := d.MongoAcceptedRemote; m != nil && m.Address != "" {
		if err := writeLine(w, statuscards.MongoRemoteLine(*m)); err != nil {
			return err
		}
		if err := writeLine(w, ""); err != nil {
			return err
		}
	}
	rows := make([][]string, len(d.Items))
	for i, it := range d.Items {
		state := it.State.Label
		if state == "" {
			state = it.State.State
		}
		if it.StateReason != "" {
			state += " (" + it.StateReason + ")"
		}
		row := []string{it.ID, it.Name, it.Kind, state, "", "", "", ""}
		if f := it.Facts; f != nil {
			row[4], row[5], row[6] = itoa(f.Samples), f.LastSample.String(), itoa(f.Gaps)
			if f.FreePercent != nil {
				row[7] = num2(*f.FreePercent)
			}
		}
		rows[i] = row
	}
	h, rows := dropEmpty(bbStatusHeader, rows)
	if err := clicore.WriteTable(w, h, rows); err != nil {
		return err
	}
	for _, it := range d.Items {
		if f := it.Facts; f != nil && f.Update != nil {
			if words := blackbox.OffReasonWords(f.Update.Reason); words != "" {
				if err := writeLine(w, "\n"+it.Name+": "+words); err != nil {
					return err
				}
			}
		}
		if r := it.Recorder; r != nil {
			if err := writeLine(w, ""); err != nil {
				return err
			}
			if err := writeLine(w, bbRecorderLine(it.Name, r.ServiceName, r.Running, r.Port, r.Bind, r.FolderName, r.FolderDrive)); err != nil {
				return err
			}
			if l := bbSQLSignInLine(r.SQLSignIn, r.SQLLogin); l != "" {
				if err := writeLine(w, l); err != nil {
					return err
				}
			}
		}
		if it.Headline == nil && len(it.Cards) == 0 {
			continue
		}
		if err := bbOpenStatus(w, it.Name, it.Headline, it.Cards); err != nil {
			return err
		}
	}
	for _, it := range d.Items {
		lines := blackbox.AutoSnapshotLines(it.AutoSnapshots)
		if len(lines) > 0 {
			lines[0] = "\n" + it.Name + ": " + lines[0]
		}
		for _, l := range lines {
			if err := writeLine(w, l); err != nil {
				return err
			}
		}
	}
	return nil
}

// bbRecorderLine is the one line that says what the recorder service on this PC is and runs with (GAP-31), in words: the service name, whether it
// runs, the port and listen address, and the folder it records into by its last name and drive letter (never the full path).
func bbRecorderLine(name, service string, running bool, port int, bind, folder, drive string) string {
	state := "not running"
	if running {
		state = "running"
	}
	line := name + ": recorder service " + service + " is " + state
	if port > 0 {
		line += ", listens on port " + itoa(port)
		if bind != "" {
			line += " at " + bind
		}
	}
	switch {
	case folder != "" && drive != "":
		line += ", records into the folder " + folder + " on drive " + drive
	case folder != "":
		line += ", records into the folder " + folder
	}
	return line + "."
}

// bbHeadline and bbCard are the Open status of one Blackbox as the tool answers it (BBCK-8).
type bbHeadline struct {
	Text string `json:"text"`
	Sub  string `json:"sub"`
}

type bbCard struct {
	Title    string   `json:"title"`
	State    string   `json:"state"`
	Sub      string   `json:"sub"`
	Note     string   `json:"note"`
	NeedsYou bool     `json:"needsYou"`
	Steps    []string `json:"steps"`
	Command  string   `json:"command"`
}

// bbOpenStatus prints the headline of one Blackbox, a row per card, and the fix of each card that has one.
func bbOpenStatus(w io.Writer, name string, head *bbHeadline, cards []bbCard) error {
	if err := writeLine(w, ""); err != nil {
		return err
	}
	title := "Open status of " + name
	if head != nil && head.Text != "" {
		title += ": " + head.Text
	}
	if err := writeLine(w, title); err != nil {
		return err
	}
	if head != nil && head.Sub != "" {
		if err := writeLine(w, head.Sub); err != nil {
			return err
		}
	}
	if len(cards) == 0 {
		return nil
	}
	rows := make([][]string, len(cards))
	for i, c := range cards {
		needs := ""
		if c.NeedsYou {
			needs = "yes"
		}
		rows[i] = []string{c.Title, c.State, needs, strings.TrimSpace(c.Note + " " + c.Sub)}
	}
	h, rows := dropEmpty(bbCardHeader, rows)
	if err := clicore.WriteTable(w, h, rows); err != nil {
		return err
	}
	for _, c := range cards {
		if len(c.Steps) == 0 && c.Command == "" {
			continue
		}
		if err := writeLine(w, ""); err != nil {
			return err
		}
		if err := writeLine(w, "To fix "+c.Title+":"); err != nil {
			return err
		}
		for i, step := range c.Steps {
			if err := writeLine(w, "  "+itoa(i+1)+". "+step); err != nil {
				return err
			}
		}
		if c.Command != "" {
			if err := writeLine(w, "  Run: "+c.Command); err != nil {
				return err
			}
		}
	}
	return nil
}

// pointStats reads the points of a line: each is [time in ms, average, lowest, highest]. A point with fewer numbers still counts for what it has.
func pointStats(points [][]float64) (n int, lo, hi, avg, last float64) {
	lo, hi = math.Inf(1), math.Inf(-1)
	var sum float64
	for _, p := range points {
		if len(p) < 2 {
			continue
		}
		n++
		sum += p[1]
		last = p[1]
		l, h := p[1], p[1]
		if len(p) >= 4 {
			l, h = p[2], p[3]
		}
		lo, hi = math.Min(lo, l), math.Max(hi, h)
	}
	if n == 0 {
		return 0, 0, 0, 0, 0
	}
	return n, lo, hi, sum / float64(n), last
}

func blackboxSeriesTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		HostName      string  `json:"hostName"`
		Start         bbStamp `json:"start"`
		End           bbStamp `json:"end"`
		BucketSeconds int     `json:"bucketSeconds"`
		Samples       int     `json:"samples"`
		Lines         []struct {
			RecordID string      `json:"recordId"`
			Key      string      `json:"key"`
			Group    string      `json:"group"`
			Label    string      `json:"label"`
			Unit     string      `json:"unit"`
			Points   [][]float64 `json:"points"`
			Gaps     []bbStretch `json:"gaps"`
		} `json:"lines"`
		Gaps []struct {
			RecordID string  `json:"recordId"`
			From     bbStamp `json:"from"`
			To       bbStamp `json:"to"`
			Seconds  int     `json:"seconds"`
			Cause    string  `json:"cause"`
		} `json:"gaps"`
		Groups []struct {
			Group   string   `json:"group"`
			Read    int      `json:"read"`
			Missing int      `json:"missing"`
			Slow    int      `json:"slow"`
			Busy    int      `json:"busy"`
			Partial int      `json:"partial"`
			Unread  []string `json:"unread"`
		} `json:"groups"`
		TargetStates []struct {
			Kind    string `json:"kind"`
			Name    string `json:"name"`
			State   string `json:"state"`
			Samples int    `json:"samples"`
		} `json:"targetStates"`
		Processes []struct {
			Name       string  `json:"name"`
			PeakCPUPct float64 `json:"peakCpuPct"`
		} `json:"processes"`
		State     struct{ Label, State string } `json:"state"`
		Truncated bool                          `json:"truncated"`
		Warning   string                        `json:"warning"`
		Next      *struct{ Start, End string }  `json:"next"`
		SQL       *bbSeriesSQL                  `json:"sql"`
		Checks    []blackbox.SQLCheckDoor       `json:"checks"`
		// Resolution and Summary are in a --resolution minute answer only (BL-1009).
		Resolution string `json:"resolution"`
		Summary    *struct {
			Source       string                 `json:"source"`
			SummaryHours int                    `json:"summaryHours"`
			RawHours     []blackbox.MinuteHour  `json:"rawHours"`
			Limited      bool                   `json:"limited"`
			NotIncluded  []string               `json:"notIncluded"`
			Busiest      []blackbox.BusyProcess `json:"busiestProcesses"`
		} `json:"summary"`
		Ranked *bbrank.Ranked `json:"ranked"` // with --rank only
		// ServiceNotes is in an answer with the services group only (BL-1008 REQ-026).
		ServiceNotes *struct {
			NotFound []string `json:"notFound"`
			LeftOut  []string `json:"leftOut"`
		} `json:"serviceNotes"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Lines == nil {
		return pretty(w, data)
	}
	head := bbHeadName(d.HostName) + "Window " + d.Start.String() + " to " + d.End.String() + " (UTC), " + itoa(d.BucketSeconds) + " s per point, " + itoa(d.Samples) + " samples read"
	if s := firstNonEmpty(d.State.Label, d.State.State); s != "" {
		head += ", Blackbox state: " + s
	}
	if err := writeLine(w, head+"."); err != nil {
		return err
	}
	if d.Resolution == "minute" && d.Summary != nil {
		if err := bbMinuteLines(w, d.Summary.Source, d.Summary.SummaryHours, d.Summary.RawHours, d.Summary.Limited, d.Summary.NotIncluded); err != nil {
			return err
		}
		if err := bbBusiestTable(w, d.Summary.Busiest); err != nil {
			return err
		}
	}
	if d.Warning != "" {
		if err := writeLine(w, d.Warning); err != nil {
			return err
		}
	}
	if d.Next != nil {
		if err := writeLine(w, "Older part not read yet (not a gap). Run again with --start "+d.Next.Start+" --end "+d.Next.End+"."); err != nil {
			return err
		}
	}
	if d.Ranked != nil {
		if err := bbRankTables(w, d.Ranked); err != nil {
			return err
		}
	}
	if len(d.Lines) == 0 {
		if err := writeLine(w, "No line matched the groups asked for in this window. A group the Blackbox does not record has no lines."); err != nil {
			return err
		}
	} else {
		rows := make([][]string, len(d.Lines))
		for i, l := range d.Lines {
			n, lo, hi, avg, last := pointStats(l.Points)
			row := []string{l.Key, l.Group, l.Label, l.Unit, itoa(len(l.Points)), "", "", "", "", "", l.RecordID}
			if n > 0 && l.Unit == "state" {
				// A services state line (BL-1008): an average of states is no state, so AVG is a dash, and each other number has its word.
				row[5], row[6], row[7], row[8] = bbStateCell(lo), "-", bbStateCell(hi), bbStateCell(last)
			} else if n > 0 {
				row[5], row[6], row[7], row[8] = num2(lo), num2(avg), num2(hi), num2(last)
			}
			if len(l.Gaps) > 0 {
				row[9] = itoa(len(l.Gaps))
			}
			rows[i] = row
		}
		h, rows := dropEmpty(bbLineHeader, rows)
		if err := clicore.WriteTable(w, h, rows); err != nil {
			return err
		}
		var st [][]string
		for _, l := range d.Lines {
			for _, g := range l.Gaps {
				st = append(st, []string{l.Key, g.From.String(), g.To.String(), itoa(g.Seconds), g.RecordID})
			}
		}
		if len(st) > 0 {
			if err := writeLine(w, "\nMissing stretches (no reading in these times; they are gaps, not zeros):"); err != nil {
				return err
			}
			if err := clicore.WriteTable(w, bbStretchHeader, st); err != nil {
				return err
			}
		}
	}
	if n := d.ServiceNotes; n != nil {
		if err := bbServiceNotesLines(w, n.NotFound, n.LeftOut); err != nil {
			return err
		}
	}
	if len(d.Gaps) > 0 {
		var ga [][]string
		for _, g := range d.Gaps {
			ga = append(ga, []string{g.From.String(), g.To.String(), itoa(g.Seconds), g.Cause, g.RecordID})
		}
		if err := writeLine(w, "\nGaps in the recording (the recorder itself did not record):"); err != nil {
			return err
		}
		h, ga := dropEmpty(bbGapHeader, ga)
		if err := clicore.WriteTable(w, h, ga); err != nil {
			return err
		}
	}
	if len(d.Groups) > 0 {
		if err := writeLine(w, "\nCoverage per group (samples read, missing, slow, busy, partial, and parts not read in some samples):"); err != nil {
			return err
		}
		rows := make([][]string, len(d.Groups))
		for i, g := range d.Groups {
			rows[i] = []string{g.Group, itoa(g.Read), itoa(g.Missing), itoa(g.Slow), itoa(g.Busy), itoa(g.Partial), strings.Join(g.Unread, ", ")}
		}
		h, rows := dropEmpty(bbCoverageHeader, rows)
		if err := clicore.WriteTable(w, h, rows); err != nil {
			return err
		}
	}
	if len(d.TargetStates) > 0 {
		if err := writeLine(w, "\nSelected targets with no figures in part of the window (never zero):"); err != nil {
			return err
		}
		rows := make([][]string, len(d.TargetStates))
		for i, t := range d.TargetStates {
			rows[i] = []string{t.Kind, t.Name, t.State, itoa(t.Samples)}
		}
		if err := clicore.WriteTable(w, bbTargetStateHeader, rows); err != nil {
			return err
		}
	}
	if len(d.Processes) > 0 {
		if err := writeLine(w, "\nProcesses (peak CPU; the full lines are in -o json):"); err != nil {
			return err
		}
		rows := make([][]string, len(d.Processes))
		for i, p := range d.Processes {
			rows[i] = []string{p.Name, num2(p.PeakCPUPct)}
		}
		if err := clicore.WriteTable(w, bbProcessHeader, rows); err != nil {
			return err
		}
	}
	if d.SQL != nil {
		if err := bbSQLTopAndDeadlocks(w, d.SQL); err != nil {
			return err
		}
	}
	if len(d.Checks) > 0 {
		if err := writeLine(w, "\nSQL Server checks (the latest reading in the window; the figures and any fix script are in -o json):"); err != nil {
			return err
		}
		rows := make([][]string, len(d.Checks))
		for i, c := range d.Checks {
			rows[i] = []string{c.Title, c.Tone, c.Say}
		}
		if err := clicore.WriteTable(w, []string{"CHECK", "TONE", "WHAT IT SAYS"}, rows); err != nil {
			return err
		}
	}
	if d.Truncated {
		return writeLine(w, "\nThe answer was cut at its limit (40 lines). Ask for fewer groups to see the rest.")
	}
	return nil
}

// bbSeriesSQL is the sql object of blackbox_get_series (BL-1004): the server's top statements and deadlock numbers, printed as they
// come; nothing is ranked, summed or counted here.
type bbSeriesSQL struct {
	TopStatements []struct {
		Rank      int    `json:"rank"`
		QHash     string `json:"qHash"`
		CPUUs     uint64 `json:"cpuUs"`
		ElapsedUs uint64 `json:"elapsedUs"`
		Reads     uint64 `json:"reads"`
		Execs     uint64 `json:"execs"`
		Plans     []struct {
			QPlanHash string `json:"qPlanHash"`
		} `json:"plans"`
		PlansMore      int     `json:"plansMore"`
		PlanSeen       bool    `json:"planSeen"`
		PlanSeenAt     bbStamp `json:"planSeenAt"`
		LongestUs      uint64  `json:"longestUs"`
		LongestInRange bool    `json:"longestInRange"`
		Objects        []struct {
			DatabaseID uint32 `json:"databaseId"`
			ObjectID   uint32 `json:"objectId"`
			Name       string `json:"name"`
		} `json:"objects"`
		ObjectsMore int `json:"objectsMore"`
	} `json:"topStatements"`
	TopStatementsState  string `json:"topStatementsState"`
	DeadlocksState      string `json:"deadlocksState"`
	DeadlocksCut        int    `json:"deadlocksCut"`
	DeadlocksTotal      int    `json:"deadlocksTotal"`
	DeadlockMarkers     int    `json:"deadlockMarkers"`
	DeadlockSeenMarkers int    `json:"deadlockSeenMarkers"`
	DroppedRows         int    `json:"droppedRows"`
	HeadBlockers        []struct {
		Session   uint64  `json:"session"`
		Blocked   uint64  `json:"blocked"`
		MaxDepth  uint64  `json:"maxDepth"`
		MaxWaitMs uint64  `json:"maxWaitMs"`
		Readings  int     `json:"readings"`
		FirstSeen bbStamp `json:"firstSeen"`
		LastSeen  bbStamp `json:"lastSeen"`
	} `json:"headBlockers"`
	HeadBlockersState string `json:"headBlockersState"`
}

// The sentences of the states (spec REQ-043, the words the web panel uses).
var (
	bbTopStateWords = map[string]string{
		"none":         "No statement was heavy in this range. SQL Server was read.",
		"not-recorded": "SQL statements are not recorded for this range. 'unravis blackbox status --area sql' says why (for example the Deep setting is off, or the SQL reader is not running).",
		"cut":          "Some readings were cut, so these totals are lower than the real ones.",
	}
	// counter-only: the server says it only when no deadlock was found (internal/server/blackbox_sqldeadlocks.go).
	bbDeadlockStateWords = map[string]string{
		"none":         "No deadlock in this range. SQL Server was read.",
		"counter-only": "No deadlock counted in this range; only SQL Server's counter is read on this setting, so exact times are not recorded.",
		"not-recorded": "Deadlocks are not recorded for this range.",
	}
)

var bbHeadStateWords = map[string]string{
	"rows":         "Blocked and depth are the most seen at one reading. SQL Server reuses session numbers.",
	"none":         "No task was blocked at any blocking reading in this range.",
	"no-head":      "Tasks were blocked, but no reading could name the session at the head (the reading was cut, or the waits form a loop).",
	"cut":          "Some readings were cut or not read, so head blockers can be missing.",
	"not-recorded": "This answer holds no blocking reading. The group sqlDmv reads them.",
}

// bbMs prints microseconds as milliseconds, at most two decimals.
func bbMs(us uint64) string { return num2(float64(us) / 1000) }

// bbSQLTopAndDeadlocks prints the Top statements table and the Deadlocks: line of the series answer. A deadlock state this version
// does not know (the MCP door blanks it) with no marker and nothing cut prints no Deadlocks: line, never a bare one.
func bbSQLTopAndDeadlocks(w io.Writer, s *bbSeriesSQL) error {
	if err := writeLine(w, "\nTop statements (the statements that used the most SQL Server time in this range, CPU time in this range first):"); err != nil {
		return err
	}
	nameNote := "Statement text is never shown; procedure and function names are not recorded for this range (the recorder keeps them only with sql.objectNames on)."
	if len(s.TopStatements) > 0 {
		objects := make([]string, len(s.TopStatements))
		rows := make([][]string, len(s.TopStatements))
		named, hidden := false, 0
		for i, r := range s.TopStatements {
			plans := itoa(len(r.Plans) + r.PlansMore)
			if len(r.Plans) > 0 {
				plans += " (" + r.Plans[0].QPlanHash + ")"
			}
			newPlan := "-"
			if r.PlanSeen {
				newPlan = strings.TrimSpace("yes " + r.PlanSeenAt.String())
			}
			longest := "-"
			if r.LongestUs > 0 {
				longest = bbMs(r.LongestUs)
				if r.LongestInRange {
					longest += " *"
				}
			}
			var names []string
			for _, o := range r.Objects {
				named = true
				if o.Name == "" {
					hidden++
					continue
				}
				names = append(names, o.Name)
			}
			if r.ObjectsMore > 0 {
				names = append(names, "+"+itoa(r.ObjectsMore))
			}
			objects[i] = strings.Join(names, ", ")
			rows[i] = []string{itoa(r.Rank), r.QHash, bbMs(r.CPUUs), bbMs(r.ElapsedUs), longest, strconv.FormatUint(r.Reads, 10), strconv.FormatUint(r.Execs, 10), plans, newPlan}
		}
		header := bbTopHeader
		if named { // a recorder that does not read the names keeps the table it had
			header = append(slices.Clone(bbTopHeader), "OBJECT")
			for i := range rows {
				rows[i] = append(rows[i], objects[i])
			}
			nameNote = "Statement text is never shown. Object is the procedure or function the statement belongs to, blank when it is not in one."
			if hidden > 0 {
				nameNote += " " + itoa(hidden) + " more have no name the recorder's SQL login may see."
			}
		}
		if err := clicore.WriteTable(w, header, rows); err != nil {
			return err
		}
	}
	var notes []string
	if say := bbTopStateWords[s.TopStatementsState]; say != "" {
		notes = append(notes, say)
	}
	if s.DroppedRows > 0 {
		notes = append(notes, itoa(s.DroppedRows)+" rows were left out because a statement or plan code was not in the shape SQL Server gives it.")
	}
	if len(s.TopStatements) > 0 {
		notes = append(notes, "Longest run is the longest single run since SQL Server cached the plan; * marks one that happened in this range.")
	}
	notes = append(notes, nameNote)
	if err := writeLine(w, strings.Join(notes, " ")); err != nil {
		return err
	}
	if err := bbSQLHeadBlockers(w, s); err != nil {
		return err
	}
	line := "\nDeadlocks:"
	bare := len(line)
	if s.DeadlockMarkers+s.DeadlockSeenMarkers > 0 {
		line += " " + itoa(s.DeadlockMarkers) + " with an exact time, " + itoa(s.DeadlockSeenMarkers) + " counted by SQL Server in a reading (time approximate)."
	}
	if say := bbDeadlockStateWords[s.DeadlocksState]; say != "" {
		line += " " + say
	}
	if s.DeadlocksCut > 0 {
		line += fmt.Sprintf(" Showing the newest %d of %d deadlocks.", s.DeadlocksTotal-s.DeadlocksCut, s.DeadlocksTotal)
	}
	if len(line) == bare {
		return nil
	}
	if s.DeadlockMarkers+s.DeadlockSeenMarkers > 0 {
		line += " 'unravis blackbox events' lists them."
	}
	return writeLine(w, line)
}

// bbSQLHeadBlockers prints who held others up (BL-1175). An app that does not send the state prints nothing.
func bbSQLHeadBlockers(w io.Writer, s *bbSeriesSQL) error {
	say := bbHeadStateWords[s.HeadBlockersState]
	if len(s.HeadBlockers) == 0 && say == "" {
		return nil
	}
	if err := writeLine(w, "\nHead blockers (sessions that held others up in this range, the most tasks held up first):"); err != nil {
		return err
	}
	if len(s.HeadBlockers) > 0 {
		rows := make([][]string, len(s.HeadBlockers))
		for i, r := range s.HeadBlockers {
			rows[i] = []string{strconv.FormatUint(r.Session, 10), strconv.FormatUint(r.Blocked, 10), strconv.FormatUint(r.MaxDepth, 10),
				strconv.FormatUint(r.MaxWaitMs, 10), itoa(r.Readings), r.FirstSeen.String(), r.LastSeen.String()}
		}
		if err := clicore.WriteTable(w, bbHeadHeader, rows); err != nil {
			return err
		}
	}
	if say == "" {
		return nil
	}
	return writeLine(w, say)
}

func blackboxEventsTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Start    bbStamp `json:"start"`
		End      bbStamp `json:"end"`
		EventIDs []struct {
			RecordID     string  `json:"recordId"`
			Channel      int     `json:"channel"`
			Provider     int     `json:"provider"`
			ProviderName string  `json:"providerName"`
			Meaning      string  `json:"meaning"`
			EventID      int     `json:"eventId"`
			Level        int     `json:"level"`
			Count        int     `json:"count"`
			FirstAt      bbStamp `json:"firstAt"`
			LastAt       bbStamp `json:"lastAt"`
		} `json:"eventIds"`
		Dumps []struct {
			RecordID string  `json:"recordId"`
			Name     string  `json:"name"`
			Size     int64   `json:"size"`
			MTime    bbStamp `json:"mtime"`
			Target   string  `json:"target"`
		} `json:"dumps"`
		Gaps []struct {
			RecordID string  `json:"recordId"`
			From     bbStamp `json:"from"`
			To       bbStamp `json:"to"`
			Seconds  int     `json:"seconds"`
			Cause    string  `json:"cause"`
		} `json:"gaps"`
		Markers []struct {
			RecordID     string  `json:"recordId"`
			T            bbStamp `json:"t"`
			Kind         string  `json:"kind"`
			Detail       string  `json:"detail"`
			Restart      string  `json:"restart"`
			HeldReason   string  `json:"heldReason"`
			Group        string  `json:"group"`
			EverySeconds int     `json:"everySeconds"`
		} `json:"markers"`
		HostBreaks []struct {
			RecordID string  `json:"recordId"`
			From     bbStamp `json:"from"`
			To       bbStamp `json:"to"`
			Seconds  int     `json:"seconds"`
		} `json:"hostBreaks"`
		SlowCommands []struct {
			RecordID   string  `json:"recordId"`
			T          bbStamp `json:"t"`
			Command    string  `json:"command"`
			DurationMs float64 `json:"durationMs"`
		} `json:"slowCommands"`
		LatencySpikes []struct {
			RecordID string  `json:"recordId"`
			Event    string  `json:"event"`
			T        bbStamp `json:"t"`
			LastMs   int64   `json:"lastMs"`
			MaxMs    int64   `json:"maxMs"`
		} `json:"latencySpikes"`
		ErrorLog []struct {
			RecordID     string  `json:"recordId"`
			T            bbStamp `json:"t"`
			Instance     string  `json:"instance"`
			Kind         string  `json:"kind"`
			Number       int64   `json:"number"`
			Severity     int64   `json:"severity"`
			State        int64   `json:"state"`
			Database     int64   `json:"database"`
			Seconds      int64   `json:"seconds"`
			Count        int64   `json:"count"`
			Meaning      string  `json:"meaning"`
			RepeatedHour bool    `json:"repeatedHour"`
		} `json:"errorLog"`
		MongoOperations []struct {
			RecordID  string  `json:"recordId"`
			Op        string  `json:"op"`
			Plan      string  `json:"plan"`
			Secs      int64   `json:"secs"`
			Waiting   bool    `json:"waiting"`
			Yields    int64   `json:"yields"`
			FirstSeen bbStamp `json:"firstSeen"`
			LastSeen  bbStamp `json:"lastSeen"`
			Samples   int     `json:"samples"`
		} `json:"mongoOperations"`
		RowCounts struct {
			ErrorLog        int `json:"errorLog"`
			SlowCommands    int `json:"slowCommands"`
			LatencySpikes   int `json:"latencySpikes"`
			MongoOperations int `json:"mongoOperations"`
		} `json:"rowCounts"`
		RowsTruncated    bool                          `json:"rowsTruncated"`
		MarkersTruncated bool                          `json:"markersTruncated"`
		State            struct{ Label, State string } `json:"state"`
		HostName         string                        `json:"hostName"`
		// ServiceChanges are the changes of the watched Windows services (BL-1008 REQ-012), oldest first.
		ServiceChanges []struct {
			RecordID string  `json:"recordId"`
			T        bbStamp `json:"t"`
			Service  string  `json:"service"`
			State    uint8   `json:"state"`
			From     *uint8  `json:"from"`
			Restart  *bool   `json:"restart"`
			ExitCode *uint32 `json:"exitCode"`
		} `json:"serviceChanges"`
		ServiceChangesTruncated bool `json:"serviceChangesTruncated"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.EventIDs == nil {
		return pretty(w, data)
	}
	head := bbHeadName(d.HostName) + "Window " + d.Start.String() + " to " + d.End.String() + " (UTC)"
	if s := firstNonEmpty(d.State.Label, d.State.State); s != "" {
		head += ", Blackbox state: " + s
	}
	if err := writeLine(w, head+"."); err != nil {
		return err
	}
	if len(d.EventIDs)+len(d.Dumps)+len(d.Gaps)+len(d.Markers)+len(d.HostBreaks)+len(d.SlowCommands)+len(d.LatencySpikes)+len(d.MongoOperations)+len(d.ErrorLog)+len(d.ServiceChanges) == 0 && !d.ServiceChangesTruncated {
		return writeLine(w, "Nothing was recorded in this window: no event ids, dumps, gaps, markers, service changes or host breaks.\n"+blackbox.EventsStorageResetNote())
	}
	section := func(title string, header []string, rows [][]string) error {
		if len(rows) == 0 {
			return nil
		}
		if err := writeLine(w, "\n"+title); err != nil {
			return err
		}
		return clicore.WriteTable(w, header, rows)
	}
	var ev, du, ga, ma, hb [][]string
	for _, e := range d.EventIDs {
		// The source and meaning come from the recorder's fixed table (looked up by code here, not taken from the answer's text).
		src, mean := "-", ""
		if e.Provider > 0 && e.Provider < 256 && e.EventID >= 0 && e.EventID <= math.MaxUint16 {
			if n := blackbox.EventProviderLabel(uint8(e.Provider)); n != "" { // a name, or the fixed word of an unlisted or unread source
				src, mean = n, blackbox.EventMeaning(uint8(e.Provider), uint32(e.EventID)) // #nosec G115 -- bounded to 0..65535 just above
			}
		}
		ev = append(ev, []string{itoa(e.Channel), src, itoa(e.EventID), itoa(e.Level), itoa(e.Count), e.FirstAt.String(), e.LastAt.String(), mean, e.RecordID})
	}
	for _, x := range d.Dumps {
		du = append(du, []string{x.Name, strconv.FormatInt(x.Size, 10), x.MTime.String(), x.Target, x.RecordID})
	}
	for _, g := range d.Gaps {
		ga = append(ga, []string{g.From.String(), g.To.String(), itoa(g.Seconds), g.Cause, g.RecordID})
	}
	for _, m := range d.Markers {
		meaning := m.Detail
		if meaning == "" {
			meaning = bbMarkerMeaning(m.Kind, m.Restart, m.HeldReason, m.Group, m.EverySeconds)
		}
		ma = append(ma, []string{m.T.String(), m.Kind, meaning, m.RecordID})
	}
	for _, b := range d.HostBreaks {
		hb = append(hb, []string{b.From.String(), b.To.String(), itoa(b.Seconds), b.RecordID})
	}
	var sc, sp, mo, el, sv [][]string
	for _, c := range d.ServiceChanges {
		restart := "-"
		if c.Restart != nil {
			restart = yesNo(*c.Restart)
		}
		sv = append(sv, []string{c.T.String(), c.Service, bbServiceChangedTo(c.State, c.From, c.ExitCode), restart, c.RecordID})
	}
	for _, e := range d.ErrorLog {
		num, sev, st, rep := "", "", "", ""
		if e.Number != 0 {
			num = strconv.FormatInt(e.Number, 10)
		}
		if e.Severity != 0 {
			sev, st = strconv.FormatInt(e.Severity, 10), strconv.FormatInt(e.State, 10)
		}
		if e.RepeatedHour {
			rep = "repeated hour"
		}
		el = append(el, []string{e.T.String(), e.Instance, e.Kind, num, sev, st, strconv.FormatInt(e.Count, 10), e.Meaning, rep, e.RecordID})
	}
	for _, c := range d.SlowCommands {
		sc = append(sc, []string{c.T.String(), c.Command, strconv.FormatFloat(c.DurationMs, 'f', -1, 64), c.RecordID})
	}
	for _, l := range d.LatencySpikes {
		sp = append(sp, []string{l.T.String(), l.Event, strconv.FormatInt(l.LastMs, 10), strconv.FormatInt(l.MaxMs, 10), l.RecordID})
	}
	for _, o := range d.MongoOperations {
		w := "no"
		if o.Waiting {
			w = "yes"
		}
		mo = append(mo, []string{o.FirstSeen.String(), o.LastSeen.String(), o.Op, o.Plan, strconv.FormatInt(o.Secs, 10), w, strconv.FormatInt(o.Yields, 10), itoa(o.Samples), o.RecordID})
	}
	for _, s := range []struct {
		title  string
		header []string
		rows   [][]string
	}{
		{"Event ids (counts only):", bbEventIDHeader, ev},
		{"SQL Server error log events (numbers and fixed words only, never the message text):", bbErrorLogHeader, el},
		{"Redis slow commands (names and durations only):", bbSlowHeader, sc},
		{"Redis latency spikes:", bbSpikeHeader, sp},
		{"MongoDB operations running for a second or more (no namespace or query):", bbMongoOpHeader, mo},
		{"Crash dumps:", bbDumpHeader, du},
		{"Gaps in the recording:", bbGapHeader, ga},
		{"Markers:", bbMarkerHeader, ma},
		{"Service changes:", bbServiceChangeHeader, sv},
		{"Host breaks:", bbBreakHeader, hb},
	} {
		h, rows := dropEmpty(s.header, s.rows)
		if len(s.rows) > 0 {
			if err := section(s.title, h, rows); err != nil {
				return err
			}
		}
	}
	if d.MarkersTruncated {
		if err := writeLine(w, "\nThe markers were cut at 100: the deadlock markers were kept first, newest first, then the others."); err != nil {
			return err
		}
	}
	if d.ServiceChangesTruncated {
		if err := writeLine(w, "\nThe service changes were cut at 100: the newest were kept. Ask for a shorter window to see the rest."); err != nil {
			return err
		}
	}
	if err := writeLine(w, "\n"+blackbox.EventsStorageResetNote()); err != nil {
		return err
	}
	if d.RowsTruncated {
		return writeLine(w, fmt.Sprintf("\nThe row lists were cut at 50 each, longest first (found %d slow commands, %d latency spikes, %d MongoDB operations). Ask for a shorter window to see the rest.",
			d.RowCounts.SlowCommands, d.RowCounts.LatencySpikes, d.RowCounts.MongoOperations))
	}
	return nil
}

// bbStretch is a missing stretch of a line (a gap, never a zero).
type bbStretch struct {
	RecordID string  `json:"recordId"`
	From     bbStamp `json:"from"`
	To       bbStamp `json:"to"`
	Seconds  int     `json:"seconds"`
}

// bbServiceChangedTo is the CHANGED TO cell of a service change (BL-1008): the new state in words, the state before when it is known
// and the exit code of a stop. Every number has its word.
func bbServiceChangedTo(state uint8, from *uint8, exitCode *uint32) string {
	out := bbServiceStateWord(state)
	if from != nil {
		out += ", was " + bbServiceStateWord(*from)
	}
	if exitCode != nil {
		out += ", exit code " + strconv.FormatUint(uint64(*exitCode), 10)
		if *exitCode == 0 {
			out += " (a normal stop)"
		}
	}
	return out
}

// bbStateCell is a services state number with its word ("4 running"), or a dash for a value that is no single state (a bucket that
// held more than one state reads as a fraction).
func bbStateCell(f float64) string {
	if f != math.Trunc(f) || f < 0 || f > math.MaxUint8 {
		return "-"
	}
	return num2(f) + " " + bbServiceStateWord(uint8(f)) // #nosec G115 -- a whole number in 0..255, checked just above
}

// bbServiceStateWord is the word of a services state number, or "state N" for a number the recorder does not write.
func bbServiceStateWord(state uint8) string {
	if w := blackbox.ServiceStateWord(state); w != "" {
		return w
	}
	return "state " + strconv.Itoa(int(state))
}

// bbServiceNotesLines prints the services group's notes under the series lines (BL-1008 REQ-026), each only when it has a name.
func bbServiceNotesLines(w io.Writer, notFound, leftOut []string) error {
	sep := "\n"
	for _, n := range []struct {
		say   string
		names []string
	}{{"Added, not found on this host: ", notFound}, {"Left out (more than 16 matched): ", leftOut}} {
		if len(n.names) == 0 {
			continue
		}
		if err := writeLine(w, sep+n.say+strings.Join(n.names, ", ")+"."); err != nil {
			return err
		}
		sep = ""
	}
	return nil
}

// bbHeadName starts a header line with the name of the Blackbox, when the answer has it.
func bbHeadName(name string) string {
	if name == "" {
		return ""
	}
	return "Blackbox " + name + ". "
}

func blackboxCoverageTable(w io.Writer, data json.RawMessage) error {
	var d struct {
		Now               bbStamp `json:"now"`
		StaleAfterSeconds int     `json:"staleAfterSeconds"`
		Items             []struct {
			ID        string          `json:"id"`
			Name      string          `json:"name"`
			GapsScope string          `json:"gapsScope"`
			Truncated bool            `json:"truncated"`
			SQL       *bbCovSQL       `json:"sql"`
			Retention *bbCovRetention `json:"retention"`
			DataTypes []struct {
				Type       string  `json:"type"`
				Recorded   bool    `json:"recorded"`
				First      bbStamp `json:"first"`
				Last       bbStamp `json:"last"`
				LagSeconds *int    `json:"lagSeconds"`
				Gaps       int     `json:"gaps"`
				Stale      bool    `json:"stale"`
				Status     string  `json:"status"`
				Rows       *int    `json:"rows"`
				State      string  `json:"state"`
				Say        string  `json:"say"`
				Kinds      []struct {
					Kind  string `json:"kind"`
					State string `json:"state"`
					Say   string `json:"say"`
					Rows  *int   `json:"rows"`
				} `json:"kinds"`
			} `json:"dataTypes"`
			Windows *bbCovWindows  `json:"windows"`
			Copy    *coverage.Copy `json:"copy"`
		} `json:"items"`
	}
	if err := json.Unmarshal(data, &d); err != nil || d.Items == nil {
		return pretty(w, data)
	}
	if len(d.Items) == 0 {
		return writeLine(w, "No Blackbox is saved yet. Add one in the Unravis app (Blackbox page), then run this again.")
	}
	if err := writeLine(w, "Now "+d.Now.String()+" (UTC). A data type is stale when its newest record is more than "+itoa(d.StaleAfterSeconds/60)+" minutes old, or when nothing was recorded (host metrics and processes); events and sql are sparse, so they are stale only when the host heartbeat (host metrics) is stale."); err != nil {
		return err
	}
	var rows [][]string
	scopes, cut := map[string]bool{}, false
	var why bbWhyRows
	var verdicts []string // under the table: the SQL verdict and the retention window of each Blackbox
	for _, it := range d.Items {
		who := it.ID
		if it.Name != "" {
			who = it.Name + " (" + it.ID + ")"
		}
		lines := bbCoverageLines(it.SQL, it.Retention)
		if it.Copy != nil {
			lines = append([]string{it.Copy.Say}, lines...)
		}
		if len(lines) > 0 {
			verdicts = append(verdicts, "\n"+who+":")
			verdicts = append(verdicts, lines...)
		}
		if it.GapsScope != "" {
			scopes[it.GapsScope] = true
		}
		cut = cut || it.Truncated
		for _, t := range it.DataTypes {
			lag := ""
			if t.LagSeconds != nil {
				lag = itoa(*t.LagSeconds) + " s"
			}
			rows = append(rows, []string{who, t.Type, yesNo(t.Recorded), t.First.String(), t.Last.String(), lag, itoa(t.Gaps), yesNo(t.Stale), t.Status, optInt(t.Rows), t.State})
			why.add(who, t.Type, t.State, t.Say)
			for _, k := range t.Kinds {
				why.add(who, t.Type+" "+k.Kind, k.State, k.Say)
			}
		}
	}
	if len(rows) == 0 {
		return writeLine(w, "No data type is recorded yet.")
	}
	h, rows := dropEmpty(bbTypeHeader, rows)
	if err := clicore.WriteTable(w, h, rows); err != nil {
		return err
	}
	for _, l := range verdicts {
		if err := writeLine(w, l); err != nil {
			return err
		}
	}
	if len(why.rows) > 0 {
		if err := writeLine(w, "\nNot recorded, or not whole (SQL checks are named by their short name; the same answer is one line):"); err != nil {
			return err
		}
		if err := clicore.WriteTable(w, bbWhyHeader, why.rows); err != nil {
			return err
		}
	}
	// gapsScope: what the GAPS count covers. It is a note under the table, not a column, so the table stays narrow.
	var scope []string
	if scopes["retained"] {
		scope = append(scope, "the whole retained recording (the overview)")
	}
	if scopes["window"] {
		scope = append(scope, "the last 24 hours, counted from the start of the recording (the detail)")
	}
	if len(scope) > 0 {
		if err := writeLine(w, "\nGAPS counts stretches with no record over "+strings.Join(scope, " and ")+"."); err != nil {
			return err
		}
	}
	if cut {
		if err := writeLine(w, "The read was cut short (truncated): a data type shown as not recorded or stale may be hidden by the cut."); err != nil {
			return err
		}
	}
	for _, it := range d.Items {
		if err := bbCoverageWindowTables(w, it.Windows); err != nil {
			return err
		}
	}
	return nil
}

// bbWhyRows are the rows of the "not recorded" table: every data type and SQL check whose state is not observed. Checks that share one answer
// (a stopped SQL service gives every check the same) share one row.
type bbWhyRows struct {
	rows [][]string
	at   map[string]int
}

func (r *bbWhyRows) add(who, what, st, say string) {
	if st == "" || st == string(bbstate.StateObserved) {
		return
	}
	key := who + "\x00" + st + "\x00" + say
	if i, ok := r.at[key]; ok {
		r.rows[i][1] += ", " + what
		return
	}
	if r.at == nil {
		r.at = map[string]int{}
	}
	r.at[key] = len(r.rows)
	r.rows = append(r.rows, []string{who, what, st, say})
}

func optInt(n *int) string {
	if n == nil {
		return ""
	}
	return itoa(*n)
}

// bbCovWindows is the windows object of the coverage answer.
type bbCovWindows struct {
	Investigation     *coverage.WindowResult `json:"investigation"`
	Comparison        *coverage.WindowResult `json:"comparison"`
	ComparisonMissing string                 `json:"comparisonMissing"`
}

func bbCoverageWindowTables(w io.Writer, win *bbCovWindows) error {
	if win == nil {
		return nil
	}
	const stamp = "2006-01-02T15:04Z"
	for _, p := range []struct {
		name string
		res  *coverage.WindowResult
	}{{"Investigation window", win.Investigation}, {"Comparison period", win.Comparison}} {
		if p.res == nil {
			continue
		}
		if err := writeLine(w, "\n"+p.name+" "+p.res.From.UTC().Format(stamp)+" to "+p.res.To.UTC().Format(stamp)+" (UTC):"); err != nil {
			return err
		}
		rows := make([][]string, 0, len(p.res.Kinds))
		for _, k := range p.res.Kinds {
			missing := make([]string, 0, 3)
			for i, m := range k.Missing {
				if i == 3 {
					missing = append(missing, "and "+itoa(len(k.Missing)-i+k.MissingMore)+" more")
					break
				}
				missing = append(missing, m.From.UTC().Format(stamp)+" to "+m.To.UTC().Format(stamp))
			}
			rows = append(rows, []string{k.Type, string(k.State), itoa(k.RecordedMinutes) + " of " + itoa(k.TotalMinutes), strings.Join(missing, ", "), k.Reason})
		}
		if err := clicore.WriteTable(w, []string{"TYPE", "STATE", "MINUTES", "MISSING", "REASON"}, rows); err != nil {
			return err
		}
	}
	if win.ComparisonMissing != "" {
		return writeLine(w, win.ComparisonMissing)
	}
	return nil
}

// bbCovSQL and bbCovRetention are the parts of the coverage sql and retention objects the table prints.
type bbCovSQL struct {
	Verdict string `json:"verdict"`
	Say     string `json:"say"`
}

type bbCovRetention struct {
	KeepDays  *int     `json:"keepDays"`
	MaxGB     *float64 `json:"maxGB"`
	Earliest  bbStamp  `json:"earliest"`
	LimitedBy string   `json:"limitedBy"`
}

// bbCoverageLines are the two lines printed under a Blackbox: "SQL: <verdict> - <say>" and "Keeps: <days> days, up to <GB> GB, earliest <UTC time>,
// limited by <limitedBy>". A part the recorder did not report is left out of the Keeps line; a missing object prints no line.
func bbCoverageLines(sql *bbCovSQL, ret *bbCovRetention) []string {
	var out []string
	if sql != nil && sql.Verdict != "" {
		out = append(out, "SQL: "+sql.Verdict+" - "+sql.Say)
	}
	if ret != nil {
		var parts []string
		if ret.KeepDays != nil {
			parts = append(parts, itoa(*ret.KeepDays)+" days")
		}
		if ret.MaxGB != nil {
			parts = append(parts, "up to "+num2(*ret.MaxGB)+" GB")
		}
		if e := ret.Earliest.String(); e != "" {
			parts = append(parts, "earliest "+e)
		}
		if ret.LimitedBy != "" {
			parts = append(parts, "limited by "+ret.LimitedBy)
		}
		if len(parts) > 0 {
			out = append(out, "Keeps: "+strings.Join(parts, ", "))
		}
	}
	return out
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func writeLine(w io.Writer, s string) error {
	_, err := io.WriteString(w, clicore.Printable(s)+"\n")
	return err
}

// addBlackboxReads adds the four verbs to the blackbox group.
func (st *state) addBlackboxReads(group *cobra.Command) {
	for _, sp := range blackboxReadSpecs() {
		group.AddCommand(sp.command(st))
	}
}

// bbSQLSignInLine says how the recorder's SQL service signs in (FID-24), so the grant the SQL card's command prints is for the right login.
func bbSQLSignInLine(signIn, login string) string {
	switch {
	case signIn == "sql" && login != "":
		return "SQL Server sign-in: the SQL login " + clicore.Printable(login) + " (its grant: unravis blackbox fix-script sql --login NAME)."
	case signIn == "sql":
		return "SQL Server sign-in: a SQL login."
	case signIn == "windows":
		return "SQL Server sign-in: the recorder's Windows account."
	}
	return ""
}

// The titles of the app's What happened list (web/src/lib/blackboxHappened.ts NOTE_TITLES and the HELD_REASONS chips), so blackbox
// events says the same words; TestBLAUD081EventsWordsAreTheApps checks them against the web file. A reading is named by its group id
// (as blackbox series names it), not by the app's display name: a second list of collection names here would drift from the matrix
// (tools/ci/check-blackbox-matrix.mjs R1).
var (
	bbNoteTitles = map[string]string{
		"restart": "The recorder started again", "clock-jump": "The PC clock jumped forward", "clock-back": "The PC clock went back",
		"manifest-rebuilt": "The recorder rebuilt its file list", "file-missing": "A recording file was missing",
		"file-repaired": "A damaged recording file was repaired", "paused-disk-low": "Recording paused: the drive was nearly full",
		"resumed": "Recording resumed", "housekeeping": "Old recordings were removed", "host-slow": "Reading this PC was slow",
		"host-still-slow": "Reading this PC is still slow", "host-recovered": "Reading this PC is back to normal",
		"collect-failed": "A reading failed", "write-failed": "A sample could not be saved", "collect-still-failing": "Readings are still failing",
		"collect-recovered": "Readings work again", "write-still-failing": "Samples still cannot be saved",
		"write-recovered": "Samples are being saved again", "settings-applied": "New settings were applied",
		"diag-log-stopped": "The recorder's diagnostics file stopped growing", "diag-log-resumed": "The recorder's diagnostics file is growing again",
		"recorder-crashed": "The recorder crashed and was started again",
		"sql-waiting":      "SQL recording is waiting for SQL Server", "sql-recovered": "SQL recording works again",
	}
	bbHeldChips = map[string]string{"own-cpu": "recorder at its limit", "read-cap": "recorder at its limit", "own-heap": "recorder's own memory",
		"own-private": "recorder's own memory", "still-running": "last read still running", "failing": "will retry"}
)

// bbMarkerMeaning is the title the app's What happened gives a marker (BL-AUD-081): Clean stop and restart, Held back: a reading with
// the reason's chip, a reading read less often by design, or the note's own title. Empty for a kind the app has no title for.
func bbMarkerMeaning(kind, restart, held, group string, every int) string {
	switch kind {
	case "restart":
		if restart == "after-stop" {
			return "Clean stop and restart"
		}
		if restart == "after-crash" {
			return bbNoteTitles[kind] + " (the earlier run did not stop cleanly)"
		}
	case "throttled":
		title := "Reading held back"
		if group != "" && held != "" {
			title = "Held back: " + group
		}
		if chip := bbHeldChips[held]; chip != "" {
			title += " (" + chip + ")"
		}
		return title
	case "deadlock": // BL-1004: the words of the web marker (spec REQ-040)
		return "A deadlock happened here: SQL Server stopped one of two sessions that were waiting on each other."
	case "deadlock-seen":
		return "SQL Server counted a deadlock in this reading (time is approximate)."
	case "scheduled":
		if group != "" && every > 0 {
			return group + " is read less often, by design (every " + itoa(every) + " s)"
		}
		return "Some readings are read less often, by design"
	}
	return bbNoteTitles[kind]
}

// bbBusiestTable prints the busiest-processes list of a per-minute answer (BL-1009, decision D-6); nothing when it is empty.
func bbBusiestTable(w io.Writer, list []blackbox.BusyProcess) error {
	if len(list) == 0 {
		return nil
	}
	if err := writeLine(w, "Busiest processes of the hours read (highest CPU reading, then most memory; all processes of one program added):"); err != nil {
		return err
	}
	rows := make([][]string, 0, len(list))
	for _, p := range list {
		cpu, ws, priv, at := "-", "-", "-", "-"
		if p.PeakCPUPct != nil {
			cpu = strconv.FormatFloat(*p.PeakCPUPct, 'f', 1, 64)
		}
		if p.PeakWorkingSet != nil {
			ws = strconv.FormatUint(*p.PeakWorkingSet>>20, 10)
		}
		if p.PeakPrivateBytes != nil {
			priv = strconv.FormatUint(*p.PeakPrivateBytes>>20, 10)
		}
		if p.PeakCPUHour != nil {
			at = p.PeakCPUHour.UTC().Format("2006-01-02T15Z")
		}
		rows = append(rows, []string{p.Name, cpu, at, ws, priv, itoa(p.Readings)})
	}
	return clicore.WriteTable(w, []string{"PROGRAM", "PEAK CPU %", "IN HOUR", "PEAK WS MB", "PEAK PRIVATE MB", "READINGS"}, rows)
}

// bbMinuteLines prints what a --resolution minute answer rests on (BL-1009): how many hours came from the stored per-minute
// summaries, each hour worked out from the raw samples with its reason, and what the answer does not carry.
func bbMinuteLines(w io.Writer, source string, summaryHours int, rawHours []blackbox.MinuteHour, limited bool, notIncluded []string) error {
	line := "Resolution: per-minute summary. " + itoa(summaryHours) + " hour(s) from stored summaries, " + itoa(len(rawHours)) + " worked out from raw samples"
	if source == "none" {
		line = "Resolution: per-minute summary. The recording holds nothing in this window"
	}
	if len(rawHours) > 0 {
		parts := make([]string, 0, len(rawHours))
		for _, h := range rawHours {
			parts = append(parts, h.Hour.UTC().Format("2006-01-02T15Z")+" "+h.Reason)
		}
		line += " (" + strings.Join(parts, ", ") + ")"
	}
	line += "."
	if limited {
		line += " The oldest hours were left out: see the line about the part still to read."
	}
	if err := writeLine(w, line); err != nil {
		return err
	}
	if len(notIncluded) == 0 {
		return nil
	}
	return writeLine(w, "Not in a per-minute answer (ask with --resolution raw): "+strings.Join(notIncluded, ", ")+".")
}
