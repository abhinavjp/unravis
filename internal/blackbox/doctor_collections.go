package blackbox

import (
	"context"
	"slices"
	"strings"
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
	CollectionRecording    = "recording"
	CollectionOff          = "off"
	CollectionNotChosen    = "off-chosen-list" // an SQL kind left out of an explicit sql.checks list
	CollectionRecorderDown = "recorder-down"
	CollectionNotRead      = "not-read"
	CollectionStale        = "stale"
	CollectionNoData       = "no-data"
	CollectionPartial      = "partial"
	CollectionUnreadable   = "state-unreadable"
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

// classOfGroup places each catalogue group in its class. A group added to the catalogue and not here fails a test.
var classOfGroup = map[string]string{
	"diskCpu": ClassHostCounters, "memPressure": ClassHostCounters, "tcp": ClassHostCounters, "vm": ClassHostCounters, "extraCounters": ClassHostCounters,
	"proc10": ClassProcess, "procIO": ClassProcess,
	"events": ClassWindowsEvents,
	"iis":    ClassIISWeb, "iisLog": ClassIISWeb, "aspnet": ClassIISWeb, "clr": ClassIISWeb, "http": ClassIISWeb,
	"sqlHost": ClassSQLHost, "sqlLog": ClassSQLHost,
	"redis": ClassRedis,
	"mongo": ClassMongo, "mongoOps": ClassMongo,
	"facts": ClassHostFiles, "paths": ClassHostFiles, "dumps": ClassHostFiles,
}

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
		if !slices.Contains(bbsql.ExtrasForProfile(bbsql.ProfileDeep), kind) || (reason != CollectionOff && reason != CollectionNotChosen) {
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
	class = classOfGroup[group]
	if !found || class == "" {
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
	case CollectionRecorderDown:
		return class, "Nothing recent is recorded because the recorder is not writing samples.",
			[]string{"Run as administrator: unravis-blackbox start", "unravis-blackbox doctor (to check again)"}, state.StateStaleOrFailed, true
	case CollectionNotRead:
		say = "The recorder tried to read this collection and got nothing: either it cannot read it, or there is nothing of this kind on this PC."
		if col.Needs != "" {
			say += " It needs " + col.Needs + "."
		}
		return class, say, collectionLookFix(group), state.StateStaleOrFailed, true
	case CollectionStale:
		return class, "This collection was read earlier and not since.", collectionLookFix(group), state.StateStaleOrFailed, true
	case CollectionNoData:
		return class, "Switched on, and the recorder reported no error, but no sample of the last two hours holds it. The thing it reads may not exist on this PC.",
			collectionLookFix(group), state.StateNoData, true
	case CollectionPartial:
		return class, "Recorded, but at least one IIS log folder could not be read or has no time-taken column, so figures are missing.",
			[]string{"In IIS Manager, open Logging for the site, keep one log file per day, and select the time-taken field.",
				"Give the recorder's service account read access to the site's log folder.", "unravis-blackbox doctor (to check again)"}, state.StateStaleOrFailed, true
	case CollectionUnreadable:
		return class, "Whether this is recorded could not be checked: the settings or the recent samples could not be read.",
			[]string{"Run this command from an elevated (Run as administrator) prompt: unravis-blackbox doctor"}, state.StateStaleOrFailed, true
	}
	return "", "", nil, "", false
}

// collectionLookFix is the read-only next step for a collection that is on but not arriving.
func collectionLookFix(group string) []string {
	switch group {
	case "redis":
		return []string{"unravis-blackbox redis-status", "unravis-blackbox doctor --only redis"}
	case "mongo", "mongoOps":
		return []string{"unravis-blackbox mongo-status", "unravis-blackbox doctor --only mongo"}
	}
	return []string{"unravis-blackbox status", "unravis blackbox diagnostics"}
}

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
	RecentSamples(folder string, from, to time.Time) ([]Sample, error)
}

// RecentSamples reads the samples of [from, to) from the recordings folder. It only reads.
func (e *OSDoctorEnv) RecentSamples(folder string, from, to time.Time) ([]Sample, error) {
	ctx, cancel := context.WithTimeout(context.Background(), e.callTimeout())
	defer cancel()
	src := NewFolderSource(Location{Kind: LocFolder, Path: folder})
	mr, err := src.Manifest(ctx)
	if err != nil {
		return nil, err
	}
	samples, _, err := ReadSamples(ctx, src, mr.Manifest, from, to)
	return samples, err
}

// collectionInput is what evalCollections judges, all already read.
type collectionInput struct {
	cfg          Config
	cfgOK        bool
	recorderDown bool
	// unconfigured names the groups whose own doctor check says recording is not set up (redis, mongo).
	unconfigured map[string]bool
	samples      []Sample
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
		case !col.Always && !in.cfg.CollectorOn(col.ID), in.unconfigured[col.Group],
			col.ID == "counters.extra" && (in.cfg.Counters == nil || len(in.cfg.Counters.Extra) == 0):
			add(col.Group, CollectionOff)
		case in.recorderDown:
			add(col.Group, CollectionRecorderDown)
		case !in.samplesOK:
			add(col.Group, CollectionUnreadable)
		default:
			add(col.Group, judgeGroup(in, col))
		}
	}
	// The SQL service's own kinds are recorded only when SQL recording is set up; the sql-service check says so.
	if in.cfgOK && !in.unconfigured[ClassSQLService] {
		on := in.cfg.SQLEffectiveExtras()
		reason := CollectionOff
		if in.cfg.SQL != nil && in.cfg.SQL.Checks != nil {
			reason = CollectionNotChosen
		}
		for _, kind := range bbsql.ExtrasForProfile(bbsql.ProfileDeep) {
			if !slices.Contains(on, kind) {
				add(sqlExtraPrefix+kind, reason)
			}
		}
	}
	return out
}

func judgeGroup(in collectionInput, col CollectorInfo) string {
	fresh := max(collectionMinFresh, 2*in.cfg.CollectorEvery(col.ID)+time.Minute)
	var seen, missed time.Time
	partial := false
	for i := range in.samples {
		s := &in.samples[i]
		if present, degraded := sampleHolds(s, col.Group); present {
			if s.T.After(seen) {
				seen, partial = s.T, degraded
			}
		}
		if s.T.After(missed) && slices.ContainsFunc(s.Missing, func(m string) bool { return m == col.Group || strings.HasPrefix(m, col.Group+":") }) {
			missed = s.T
		}
	}
	switch {
	case !seen.IsZero() && in.now.Sub(seen) <= fresh:
		if partial {
			return CollectionPartial
		}
		return CollectionRecording
	case !missed.IsZero() && missed.After(seen):
		return CollectionNotRead
	case !seen.IsZero():
		return CollectionStale
	}
	return CollectionNoData
}

// sampleHolds says whether a sample carries a group's figures, and for the IIS log whether a site could not be read.
func sampleHolds(s *Sample, group string) (present, degraded bool) {
	switch group {
	case "diskCpu":
		return s.DiskCPU != nil, false
	case "memPressure":
		return s.MemPressure != nil, false
	case "tcp":
		return s.TCP != nil, false
	case "vm":
		return s.VM != nil, false
	case "extraCounters":
		return s.ExtraCounters != nil, false
	case "proc10":
		return s.Proc10 != nil, false
	case "procIO":
		return s.ProcIO != nil, false
	case "events":
		return s.Events != nil, false
	case "iis":
		return s.IIS != nil, false
	case "iisLog":
		if s.IISLog == nil {
			return false, false
		}
		return true, slices.ContainsFunc(s.IISLog.Sites, func(x IISLogSite) bool {
			return slices.Contains(x.Flags, IISLogFlagUnreadable) || slices.Contains(x.Flags, IISLogFlagNoTime)
		})
	case "aspnet":
		return s.ASPNET != nil, false
	case "clr":
		return s.CLR != nil, false
	case "http":
		return s.HTTP != nil, false
	case "sqlHost":
		return s.SQLHost != nil, false
	case "sqlLog":
		return s.SQLLog != nil, false
	case "redis":
		return s.Redis != nil, false
	case "mongo":
		return s.Mongo != nil, false
	case "mongoOps":
		return s.MongoOps != nil, false
	case "facts":
		return s.Facts != nil, false
	case "paths":
		return s.Paths != nil, false
	case "dumps":
		return s.Dumps != nil, false
	}
	return false, false
}
