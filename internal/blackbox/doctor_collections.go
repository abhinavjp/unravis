package blackbox

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/bbsql"
	"api-audit-explorer/internal/blackbox/state"
)

// doctor_collections.go is the per-collection part of the doctor (BL-1174, BL-1177): for every recorder group of every
// collection class it says whether the newest samples hold it, why not, and the lines a person copies to recover it.
// It is a separate field of the report: the twelve checks, the verdict and the Check this PC screen are unchanged.
// Nothing here runs a fix; a line that maps to an approval fix is named in Action so a door can say the app can run it.

// DoctorCollection is one collection the doctor looked at. Every text is derived from (Group, Reason) by
// CollectionGuidance, so a door rebuilds it instead of trusting what it was sent.
type DoctorCollection struct {
	Class  string      `json:"class"`
	Group  string      `json:"group"`
	State  state.State `json:"state"`
	Reason string      `json:"reason"`
	Say    string      `json:"say"`
	Fix    []string    `json:"fix,omitempty"`
	// Action is the fix the Unravis app can run after the Windows prompt, when one of the Fix lines names it.
	Action FixAction `json:"action,omitempty"`
}

// MaxDoctorCollections bounds the list a door accepts: the catalogue groups and the optional SQL kinds, with room.
const MaxDoctorCollections = 64

// Closed reasons of a DoctorCollection.
const (
	CollectionRecording = "recording"
	CollectionOff       = "off"
	CollectionNotChosen = "off-chosen-list" // an SQL kind left out of an explicit sql.checks list
	// CollectionHeavy is a setting warning, not a failure: Heaviest queries is on outside the Deep level (only "sql:qhash").
	CollectionHeavy        = "heavy-outside-deep"
	CollectionRecorderDown = "recorder-down"
	CollectionNotRead      = "not-read"
	CollectionStale        = "stale"
	CollectionNoData       = "no-data"
	CollectionPartial      = "partial"
	CollectionSourceFailed = "source-failed" // the newest Redis or MongoDB sample says the server could not be read
	CollectionNotInstalled = "recorder-not-installed"
	CollectionNotWriting   = "recorder-not-writing" // the service is there but no recent sample arrives
	CollectionAbsent       = "absent"               // there is no such server on this PC
	CollectionNotSetUp     = "not-set-up"           // none seen and none configured
	CollectionUnreadable   = "state-unreadable"     // the settings could not be read
	CollectionNoSamples    = "samples-unreadable"   // the recent samples could not be read, or not all of them
	// CollectionNotHere is the recorder's own word (Sample.Absent) that this server has nothing of the group, for example no IIS; coverage
	// answers service_unavailable for the same evidence.
	CollectionNotHere = "does-not-apply"
)

// Class ids, the ones of docs/blackbox/collection-expectations.json (a test holds the two together).
const (
	ClassHostCounters  = "host-counters"
	ClassProcess       = "process"
	ClassWindowsEvents = "windows-events"
	ClassIISWeb        = "iis-web"
	ClassSQLHost       = "sql-host"
	ClassRedis         = "redis"
	ClassMongo         = "mongo"
	ClassHostFiles     = "host-files-config"
	ClassSQLService    = "sql-service"
)

// iisRoutesEntry is the entry of web.iisroutes, a split inside the iisLog group, so it has no catalogue group of its own.
// The entry is given only while the split is switched on.
const (
	ClassIISRoutes = "iis-routes"
	iisRoutesEntry = "iisRoutes"
)

// sqlExtraPrefix marks the entry of one optional SQL kind that this server does not record.
const sqlExtraPrefix = "sql:"

// collectionLookback is how far back the newest samples are read. Twice the slowest default cadence (one hour),
// so an hourly collection that ran is found.
const collectionLookback = 2*time.Hour + 5*time.Minute

// collectionMinFresh is the youngest age limit a group is judged stale by.
const collectionMinFresh = 10 * time.Minute

// CollectionGuidance returns the plain sentence, the copy-paste lines and the shared state word of one (group, reason).
// ok is false for a group or reason outside the closed sets.
func CollectionGuidance(group, reason string) (class, say string, fix []string, st state.State, ok bool) {
	if kind, isSQL := strings.CutPrefix(group, sqlExtraPrefix); isSQL {
		if kind == "qhash" && reason == CollectionHeavy {
			return ClassSQLService, SQLHeavyWarning,
				[]string{"Optional, to lower the load: in the Unravis app, untick Heaviest queries under Record > SQL Server."}, state.StateObserved, true
		}
		if !slices.Contains(offeredSQLExtras(), kind) || (reason != CollectionOff && reason != CollectionNotChosen) {
			return "", "", nil, "", false
		}
		if reason == CollectionNotChosen {
			return ClassSQLService, "Not recorded: the " + kind + " check is not in this server's chosen list of SQL checks (sql.checks).",
				[]string{"Optional. In the Unravis app, tick it under Record > SQL Server."}, state.StateDisabled, true
		}
		return ClassSQLService, "Not recorded: this server's SQL settings do not include the " + kind + " check.",
			[]string{"Optional. Run as administrator: unravis-blackbox config set sql.extras add " + kind}, state.StateDisabled, true
	}
	col, found := CollectorOfGroup(group)
	if group == iisRoutesEntry {
		col, found = CollectorOfGroup("iisLog")
		col.ID, col.Class = IISRoutesCollector, ClassIISRoutes
		if reason == CollectionOff { // the split is on (else there is no entry), so what is off is the log it splits
			return ClassIISRoutes, "Routes are switched on, but the IIS request log they are split from is switched off.",
				[]string{"Run as administrator: unravis-blackbox config set web.iislog on"}, state.StateDisabled, true
		}
	}
	class = col.Class
	if !found || col.Class == "" {
		return "", "", nil, "", false
	}
	switch reason {
	case CollectionRecording:
		return class, "The newest samples hold this collection.", nil, state.StateObserved, true
	case CollectionOff:
		on := "Optional. Run as administrator: unravis-blackbox config set " + col.ID + " on"
		if col.ID == "counters.extra" {
			return class, "No extra Windows counter has been added, so none is recorded.",
				[]string{`Optional. Run as administrator: unravis-blackbox config set counters.extra add "<\Object(Instance)\Counter>"`}, state.StateDisabled, true
		}
		return class, "This collection is switched off or not set up in the settings.", []string{on}, state.StateDisabled, true
	case CollectionNotInstalled:
		return class, "Nothing is recorded because the recorder is not installed.",
			[]string{"Run as administrator: unravis-blackbox install"}, state.StateStaleOrFailed, true
	case CollectionNotWriting:
		return class, "Nothing recent is recorded: the recorder is not writing samples, and starting it again may not be enough.",
			[]string{"unravis-blackbox status", "unravis-blackbox doctor --only host-service,recording"}, state.StateStaleOrFailed, true
	case CollectionSourceFailed:
		if f := collectionService(col); f != CheckRedis && f != CheckMongo {
			return "", "", nil, "", false
		}
		return class, "The newest sample says the server could not be read: it is not answering, or its sign-in or permission is refused.",
			collectionLookFix(col), state.StateStaleOrFailed, true
	case CollectionAbsent, CollectionNotSetUp:
		f := collectionService(col)
		if f != CheckRedis && f != CheckMongo {
			return "", "", nil, "", false
		}
		if reason == CollectionAbsent {
			return class, "There is no such server on this PC, so there is nothing to record.", nil, state.StateNoData, true
		}
		return class, "None has been seen or set up on this PC, so nothing is recorded.",
			[]string{"Only if the server runs on this PC: unravis-blackbox " + f + "-status"}, state.StateNoData, true
	case CollectionRecorderDown:
		return class, "Nothing recent is recorded because the recorder is not writing samples.",
			[]string{"Run as administrator: unravis-blackbox start", "unravis-blackbox doctor (to check again)"}, state.StateStaleOrFailed, true
	case CollectionNotRead:
		say = "The recorder's last logged read of this collection failed."
		if col.Needs != "" {
			say += " It needs " + col.Needs + "."
		}
		return class, say, collectionLookFix(col), state.StateStaleOrFailed, true
	case CollectionStale:
		return class, "This collection was read earlier and not since.", collectionLookFix(col), state.StateStaleOrFailed, true
	case CollectionNoData:
		return class, "Switched on, but the newest samples hold nothing of it: there may be nothing of this kind on this PC, or nothing has happened.",
			collectionLookFix(col), state.StateNoData, true
	case CollectionPartial:
		if col.ID != "web.iislog" {
			return class, "Recorded, but part of it could not be read, so figures or entries are missing.", collectionLookFix(col), state.StateStaleOrFailed, true
		}
		return class, "Recorded, but at least one IIS log folder could not be read or has no time-taken column, so figures are missing.",
			[]string{"In IIS Manager, open Logging for the site, keep one log file per day, and select the time-taken field.",
				"Give the SYSTEM account read access to the site's log folder.", "unravis-blackbox doctor (to check again)"}, state.StateStaleOrFailed, true
	case CollectionNotHere:
		return class, "The recorder says this does not apply on this server, so there is nothing to record.", nil, state.StateServiceUnavailable, true
	case CollectionUnreadable:
		return class, "Whether this is recorded could not be checked: the settings could not be read.",
			[]string{"Run this command from an elevated (Run as administrator) prompt: unravis-blackbox doctor"}, state.StateStaleOrFailed, true
	case CollectionNoSamples:
		return class, "Whether this is recorded could not be checked: not all of the recent samples could be read.",
			[]string{"unravis-blackbox doctor (check again)", "unravis-blackbox status"}, state.StateStaleOrFailed, true
	}
	return "", "", nil, "", false
}

// collectionService is the collector's family ("redis" of "redis.info"); for Redis and MongoDB it is their doctor check id.
func collectionService(col CollectorInfo) string {
	family, _, _ := strings.Cut(col.ID, ".")
	return family
}

// collectionLookFix is the read-only next step for a collection that is on but not arriving.
func collectionLookFix(col CollectorInfo) []string {
	if f := collectionService(col); f == CheckRedis || f == CheckMongo {
		return []string{"unravis-blackbox " + f + "-status", "unravis-blackbox doctor --only " + f}
	}
	return []string{"unravis-blackbox status", "unravis blackbox diagnostics"}
}

// offeredSQLExtras are the optional SQL checks the doctor offers to turn on. The deep tier is left out: it stays off
// until its overhead is measured (BL-1175), so no copy-paste line turns one on.
func offeredSQLExtras() []string { return bbsql.ExtrasForProfile(bbsql.ProfileEverything) }

// newCollection builds one entry, or ok false for something outside the closed sets.
func newCollection(group, reason string) (DoctorCollection, bool) {
	class, say, fix, st, ok := CollectionGuidance(group, reason)
	if !ok {
		return DoctorCollection{}, false
	}
	c := DoctorCollection{Class: class, Group: group, State: st, Reason: reason, Say: say, Fix: fix}
	for _, line := range fix {
		if a, found := FixActionForStep(line); found {
			c.Action = a
			break
		}
	}
	return c, true
}

// RebuildCollection is the allow-list a door passes a received entry through: only the group and reason are believed.
func RebuildCollection(group, reason string) (DoctorCollection, bool) {
	return newCollection(group, reason)
}

// collectionSampleReader is the optional part of DoctorEnv that reads the newest samples. An environment without it
// yields no collections.
type collectionSampleReader interface {
	RecentSamples(folder string, from, to time.Time) (CollectionEvidence, error)
}

// CollectionEvidence is what the recordings folder says about the last while.
type CollectionEvidence struct {
	Samples []Sample
	// Incomplete says a read limit left samples out, so an absent group proves nothing.
	Incomplete bool
	// Failed is, per group, when the diagnostics log last recorded a failed read of it with no good read after.
	Failed map[string]time.Time
}

// collectionDiagTail bounds the diagnostics log read (the log itself is capped by the recorder).
const collectionDiagTail = 128 << 10

// failedGroups reads the round lines of the diagnostics log ("groups=name:ms:outcome,...") and keeps each group whose
// newest ok, empty or error outcome since from is error. The log names only slow or failed reads, so no entry is not
// proof of success; it is only used to tell a failure apart from an empty read.
func failedGroups(log string, from time.Time) map[string]time.Time {
	out := map[string]time.Time{}
	for _, line := range strings.Split(log, "\n") {
		stamp, rest, _ := strings.Cut(line, " ")
		at, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil || at.Before(from) || !strings.HasPrefix(rest, "round ") {
			continue
		}
		_, list, found := strings.Cut(rest, " groups=")
		if !found {
			continue
		}
		list, _, _ = strings.Cut(list, " ")
		for _, item := range strings.Split(list, ",") {
			p := strings.SplitN(item, ":", 3)
			if len(p) != 3 {
				continue
			}
			switch outcome, _, _ := strings.Cut(p[2], "("); outcome {
			case "error":
				out[p[0]] = at
			case "ok", "empty":
				delete(out, p[0])
			}
		}
	}
	return out
}

// RecentSamples reads the samples of [from, to) and the diagnostics log from the recordings folder. It only reads.
func (e *OSDoctorEnv) RecentSamples(folder string, from, to time.Time) (CollectionEvidence, error) {
	ctx, cancel := context.WithTimeout(context.Background(), e.callTimeout())
	defer cancel()
	src := NewFolderSource(Location{Kind: LocFolder, Path: folder})
	mr, err := src.Manifest(ctx)
	if err != nil {
		return CollectionEvidence{}, err
	}
	samples, rep, err := ReadSamples(ctx, src, mr.Manifest, from, to)
	return CollectionEvidence{Samples: samples, Incomplete: rep.CoverageIncomplete(), Failed: failedGroups(string(ReadDiagTail(folder, collectionDiagTail)), from)}, err
}

// collectionInput is what evalCollections judges, all already read.
type collectionInput struct {
	cfg   Config
	cfgOK bool
	// recorderDown is the reason every collection gets while the recorder is not writing, "" while it is.
	recorderDown string
	// absent names the doctor checks (Redis, MongoDB) that say there is no such server on this PC.
	absent map[string]bool
	// unconfigured names the doctor checks that say recording is not set up (Redis, MongoDB), and ClassSQLService.
	unconfigured map[string]bool
	evidence     CollectionEvidence
	samplesOK    bool
	now          time.Time
}

// evalCollections gives one entry per catalogue group, then one per optional SQL kind this server does not record.
func evalCollections(in collectionInput) []DoctorCollection {
	var out []DoctorCollection
	add := func(group, reason string) {
		if c, ok := newCollection(group, reason); ok {
			out = append(out, c)
		}
	}
	for _, col := range Catalogue() {
		if col.Group == "" {
			continue
		}
		switch {
		case !in.cfgOK:
			add(col.Group, CollectionUnreadable)
		case !col.Always && !in.cfg.CollectorOn(col.ID),
			col.ID == "counters.extra" && (in.cfg.Counters == nil || len(in.cfg.Counters.Extra) == 0):
			add(col.Group, CollectionOff)
		case in.absent[collectionService(col)]:
			add(col.Group, CollectionAbsent)
		case in.unconfigured[collectionService(col)]:
			add(col.Group, CollectionNotSetUp)
		case in.recorderDown != "":
			add(col.Group, in.recorderDown)
		case !in.samplesOK:
			add(col.Group, CollectionNoSamples)
		default:
			add(col.Group, judgeGroup(in, col))
		}
	}
	if in.cfgOK && in.cfg.CollectorOn(IISRoutesCollector) {
		add(iisRoutesEntry, iisRoutesReason(in, out))
	}
	// The SQL service's own kinds are recorded only when SQL recording is set up; the sql-service check says so.
	if in.cfgOK && !in.unconfigured[ClassSQLService] {
		on := in.cfg.SQLEffectiveExtras()
		reason := CollectionOff
		if in.cfg.SQL != nil && in.cfg.SQL.Checks != nil {
			reason = CollectionNotChosen
		}
		for _, kind := range offeredSQLExtras() {
			if !slices.Contains(on, kind) {
				add(sqlExtraPrefix+kind, reason)
			}
		}
		if in.cfg.SQLHeavyOutsideDeep() {
			add(sqlExtraPrefix+"qhash", CollectionHeavy)
		}
	}
	return out
}

// iisRoutesReason is the reason of the iisLog entry, except that routes are recorded only when a fresh sample holds some.
func iisRoutesReason(in collectionInput, entries []DoctorCollection) string {
	i := slices.IndexFunc(entries, func(c DoctorCollection) bool { return c.Group == "iisLog" })
	if i < 0 {
		return CollectionNoData
	}
	reason := entries[i].Reason
	if reason != CollectionRecording && reason != CollectionPartial {
		return reason
	}
	fresh := max(collectionMinFresh, 2*in.cfg.CollectorEvery("web.iislog")+time.Minute)
	for _, s := range in.evidence.Samples {
		if s.IISLog == nil || in.now.Sub(s.T) > fresh {
			continue
		}
		for _, site := range s.IISLog.Sites {
			if site.Routes != nil {
				return reason
			}
		}
	}
	return CollectionNoData
}

func judgeGroup(in collectionInput, col CollectorInfo) string {
	fresh := max(collectionMinFresh, 2*in.cfg.CollectorEvery(col.ID)+time.Minute)
	var seen, missed, notHere time.Time
	held := holdsFigures
	for i := range in.evidence.Samples {
		s := &in.evidence.Samples[i]
		if h := sampleHolds(s, col.Group); h != holdsNothing && s.T.After(seen) {
			seen, held = s.T, h
		}
		if s.T.After(missed) && slices.ContainsFunc(s.Missing, func(m string) bool { return m == col.Group || strings.HasPrefix(m, col.Group+":") }) {
			missed = s.T
		}
		if s.T.After(notHere) && slices.Contains(s.Absent, col.Group) {
			notHere = s.T
		}
	}
	switch {
	case !seen.IsZero() && in.now.Sub(seen) <= fresh:
		switch held {
		case holdsPart:
			return CollectionPartial
		case holdsFailure:
			return CollectionSourceFailed
		}
		return CollectionRecording
	case notHere.After(seen):
		return CollectionNotHere
	case in.evidence.Failed[col.Group].After(seen):
		return CollectionNotRead
	case held == holdsFailure:
		return CollectionSourceFailed
	case in.evidence.Incomplete:
		return CollectionNoSamples
	case !seen.IsZero() && !missed.After(seen):
		return CollectionStale
	}
	// Named as missing is also what an empty read looks like (no events, no such program), so it is no failure by itself.
	return CollectionNoData
}

// sampleFields finds a group's field in Sample: the group name is the field's JSON name.
var sampleFields = sync.OnceValue(func() map[string]int {
	t := reflect.TypeFor[Sample]()
	out := map[string]int{}
	for i := range t.NumField() {
		name, _, _ := strings.Cut(t.Field(i).Tag.Get("json"), ",")
		if t.Field(i).Type.Kind() == reflect.Pointer {
			out[name] = i
		}
	}
	return out
})

// What one sample says about a group.
type sampleHold int

const (
	holdsNothing sampleHold = iota // no figures and no failure word
	holdsFigures
	holdsPart    // figures, with something that could not be read
	holdsFailure // the group says its source could not be read
)

// sampleHolds reads what a sample carries for a group. A block being there is not enough: Redis and MongoDB write a
// block that only holds a failure word, and other groups count what they could not read.
func sampleHolds(s *Sample, group string) sampleHold {
	i, ok := sampleFields()[group]
	if !ok {
		return holdsNothing
	}
	v := reflect.ValueOf(s).Elem().Field(i)
	if v.IsNil() {
		return holdsNothing
	}
	part := func(p bool) sampleHold {
		if p {
			return holdsPart
		}
		return holdsFigures
	}
	switch g := v.Interface().(type) {
	case *RedisGroup:
		if g.State != RedisOK {
			return holdsFailure
		}
		return part(len(g.Denied) > 0)
	case *MongoGroup:
		switch {
		case g.State != MongoOK:
			return holdsFailure
		case g.Skipped != "" && g.Status == nil: // nothing was read this round; it says neither way
			return holdsNothing
		}
		return part(len(g.Denied) > 0)
	case *MongoOpsGroup:
		if g.State != MongoOK {
			return holdsFailure
		}
		return part(len(g.Denied) > 0 || g.Skipped != "")
	case *IISLogGroup:
		return part(slices.ContainsFunc(g.Sites, func(x IISLogSite) bool {
			return slices.Contains(x.Flags, IISLogFlagUnreadable) || slices.Contains(x.Flags, IISLogFlagNoTime)
		}))
	case *SQLLogGroup:
		return part(g.Unreadable > 0 || g.HealthUnavailable)
	case *FactsGroup:
		return part(len(g.Unread) > 0)
	case *EventsGroup:
		return part(g.Unreadable > 0)
	case *DumpsGroup:
		return part(g.Unreadable > 0)
	}
	return holdsFigures
}

// collectionHeading keeps the verdict and the lines below it apart, and covers a run with --config without printing the path.
const collectionHeading = "Collections (not counted in the verdict; if you ran the doctor with --config, add the same --config to these commands):"

// CollectionLines is the one text form of the collections for every door: a recorded one is left out, and one that is
// off with a single line is one line, so optional checks do not bury a failure.
func CollectionLines(list []DoctorCollection) []string {
	var out []string
	for _, c := range list {
		switch {
		case c.Reason == CollectionHeavy:
			out = append(out, fmt.Sprintf("[load] %s %s: %s", c.Class, c.Group, c.Say))
			for i, step := range c.Fix {
				out = append(out, fmt.Sprintf("  %d. %s", i+1, step))
			}
		case c.State == state.StateObserved:
		case c.State == state.StateDisabled && len(c.Fix) == 1:
			out = append(out, fmt.Sprintf("[off] %s %s: %s", c.Class, c.Group, c.Fix[0]))
		default:
			out = append(out, fmt.Sprintf("[%s] %s %s: %s", c.State, c.Class, c.Group, c.Say))
			for i, step := range c.Fix {
				out = append(out, fmt.Sprintf("  %d. %s", i+1, step))
			}
		}
	}
	if len(out) > 0 {
		out = append([]string{collectionHeading}, out...)
	}
	return out
}
