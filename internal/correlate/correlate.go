// Package correlate lines up the collections of one Blackbox recording by time and key for one incident window, and names a suspect
// or rules it out (BL-1178). It is pure: the caller reads the recording and hands over samples; nothing here reads a file or a port.
//
// The rules are deliberately plain. A suspect is "named" when its own readings show it in the incident window, with the key that says
// which one (a process, a pool, a query fingerprint, an error number). It is "ruled_out" only when what it needs was read in full
// through the incident window (and after it, where the reading comes later) and showed nothing; a cut, unreadable or missing part
// is not a read. Anything else is "cannot_tell", with the reason. A collection that was not recorded is never read as quiet, and a
// named suspect is a place to look, never a proven cause.
package correlate

import (
	"slices"
	"sort"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
	"api-audit-explorer/internal/blackbox/state"
	"api-audit-explorer/internal/investigate"
)

// Verdicts.
const (
	Named      = "named"
	RuledOut   = "ruled_out"
	CannotTell = "cannot_tell"
)

// The longest stretch without a reading that still counts as "read all the way through", by how often the collection is read.
const (
	holeHost  = 3 * time.Minute
	holeGroup = 6 * time.Minute
	holeSQL   = 6 * time.Minute
	holeFacts = 75 * time.Minute
	// Deadlock reports are read once an hour, so a reading must follow the incident within this long.
	holeDeadlocks = 75 * time.Minute
)

// FactsLead is how far before the incident a change on the server still counts as close to it. The facts are read once an hour, so the
// caller reads this much before the incident too.
const FactsLead = 2 * time.Hour

// FactsTail is how far after the incident the next hourly facts reading is read, so a change during the incident is still seen.
const FactsTail = 75 * time.Minute

// MaxEvidence is how many readings one suspect lists. A suspect with more keeps its first reading and its highest ones, in time order,
// and says so (EvidenceCut, EvidenceTotal).
const MaxEvidence = 8

// Reasons a suspect cannot be told: the closed set of Suspect.Reason. The words for "not recorded", "switched off", "not allowed",
// "the server is not there or not answering", "stopped before the window ended" and "part is missing" are the state package's own
// (internal/blackbox/state), so every Blackbox door says one thing one way; the last two exist only here.
var (
	// ReasonNotRecorded: the window holds no reading of what the suspect needs (off, not set up or absent; coverage says which).
	ReasonNotRecorded = string(state.StateNoData)
	// ReasonDisabled: the recording itself says the read is switched off.
	ReasonDisabled = string(state.StateDisabled)
	// ReasonNoPermission: the reading account, or the recorder's sign-in, may not read it.
	ReasonNoPermission = string(state.StateInsufficientPermissions)
	// ReasonServiceUnavailable: the server behind it (Redis, MongoDB) is not installed or did not answer.
	ReasonServiceUnavailable = string(state.StateServiceUnavailable)
	// ReasonStale: the recording stops before the incident window ends.
	ReasonStale = state.ReasonStale
	// ReasonPartial: it was recorded, but not all the way through the window, or a part was cut or could not be read.
	ReasonPartial = state.ReasonPartial
)

const (
	// ReasonInconclusive: it was read through the window and is neither over the mark nor provably quiet.
	ReasonInconclusive = "inconclusive"
	// ReasonNoComparison: the incident window was read, but the comparison window was not, so a rise cannot be told.
	ReasonNoComparison = "no_comparison"
	// ReasonNoNewLines: the recorder was running and reading a log or the Windows events, and nothing new was written there. That is
	// no proof the problem did not happen.
	ReasonNoNewLines = "no_new_lines"
	// ReasonLogMissing: the recorder was running, and the log it would read was not found or could not be opened.
	ReasonLogMissing = "log_missing"
)

// Reasons lists every reason code, for the schemas, the help and the tests of the doors.
func Reasons() []string {
	return []string{ReasonNotRecorded, ReasonDisabled, ReasonNoPermission, ReasonServiceUnavailable, ReasonStale, ReasonPartial, ReasonInconclusive, ReasonNoComparison, ReasonNoNewLines, ReasonLogMissing}
}

// Evidence is one reading behind a verdict.
type Evidence struct {
	T          time.Time `json:"t"`
	Collection string    `json:"collection"`
	Key        string    `json:"key,omitempty"`
	Say        string    `json:"say"`
	// HostKey and HostSay say the key, or the sentence, holds a name the monitored host wrote (a process, a pool, a file, a service,
	// an old or new value), not a number, a fingerprint or a word of this program. A reader that does not print the host's words
	// leaves it out. Neither is part of the answer.
	HostKey bool `json:"-"`
	HostSay bool `json:"-"`
	// Weight is the size of the reading (milliseconds, a count, processor time): when a suspect has more readings than it lists, the
	// highest are kept. Pin keeps a reading whatever its size. Neither is part of the answer.
	Weight float64 `json:"-"`
	Pin    bool    `json:"-"`
}

// Suspect is one place to look and what the recording says about it.
type Suspect struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Verdict string `json:"verdict"`
	Why     string `json:"why"`
	// Reason is the closed code of why the suspect cannot be told (one of Reasons); absent for the other verdicts. Why says the same
	// in words.
	Reason string `json:"reason,omitempty"`
	// Key names the thing: a process, a pool, a query fingerprint, an error number. Set only when named and the reading has one.
	Key string `json:"key,omitempty"`
	// HostKey is Evidence.HostKey for Key.
	HostKey bool `json:"-"`
	// FirstSeen is the earliest reading that names the suspect; AfterOnsetSeconds is that time minus the host CPU onset (negative:
	// seen before the CPU rose). Absent when there is no onset.
	FirstSeen         *time.Time `json:"firstSeen,omitempty"`
	AfterOnsetSeconds *int       `json:"afterOnsetSeconds,omitempty"`
	Evidence          []Evidence `json:"evidence"`
	// EvidenceTotal is how many readings stand behind the verdict. EvidenceCut says Evidence lists only MaxEvidence of them: the first
	// one and the highest ones, in time order.
	EvidenceTotal int  `json:"evidenceTotal"`
	EvidenceCut   bool `json:"evidenceCut"`
	// Collections are the collections the verdict stands on.
	Collections []string `json:"collections"`
}

// RowEvent is a slow Redis command, a Redis latency spike or a MongoDB operation, already reduced to safe words by the caller.
type RowEvent struct {
	T    time.Time
	Kind string // "redisSlow", "redisLatency" or "mongoOp"
	Key  string
	Ms   int64
}

// Input is one incident and what was recorded around it. Samples and SQL are in time order.
type Input struct {
	Incident  investigate.Window
	Reference investigate.Window
	// Host is the same recording as the host lane reads it (CPU, disk, events, pool recycles).
	Host    investigate.HostInput
	Samples []blackbox.Sample
	SQL     []blackbox.SQLSample
	// SQLAfter are the SQL samples read after the incident end. Only the deadlock suspect uses them: its reports are read once an
	// hour, so the reading that holds an incident's deadlocks usually comes after it.
	SQLAfter []blackbox.SQLSample
	// Objects are the recorder's readings of the procedure or function of each heavy statement (bb:qobject, BL-1175), oldest first.
	// Empty unless the owner turned sql.objectNames on.
	Objects []blackbox.SQLSample
	Rows    []RowEvent
	// Partial and PartialSQL say part of the host recording or of the SQL recording could not be read. Nothing that stands on the
	// unread part may then be ruled out.
	Partial, PartialSQL bool
	// SQLLocked says the SQL sample files are there but the reading account may not open them, so a SQL suspect says that and not that
	// SQL is not collected.
	SQLLocked bool
	// Config is the recorder's settings when they could be read, else nil: then only the recording itself says why something is absent.
	Config *blackbox.Config
}

// Result is the answer.
type Result struct {
	// Onset is when host CPU became busy in the incident window; absent when it did not or was not readable.
	Onset    *time.Time `json:"onset,omitempty"`
	Suspects []Suspect  `json:"suspects"`
	// Links are the pairs of named suspects with a reading in the same minute of the incident window: what happened together.
	Links []Link `json:"links"`
	// RuledOut lists the ids of suspects ruled out, so the answer says what can be left alone.
	RuledOut []string `json:"ruledOut"`
}

// Link says two named suspects were both seen in one minute of the incident window. It is timing, never a proven cause.
type Link struct {
	A      string    `json:"a"`
	B      string    `json:"b"`
	Minute time.Time `json:"minute"`
	Say    string    `json:"say"`
}

// MaxLinks is how many links one answer lists.
const MaxLinks = 8

// links pairs named suspects whose readings share a minute. Evidence is already cut to the incident window, [start, end).
func links(sus []Suspect) []Link {
	out := []Link{}
	for i := range sus {
		for j := i + 1; j < len(sus); j++ {
			a, b := sus[i], sus[j]
			if a.Verdict != Named || b.Verdict != Named {
				continue
			}
			seen := map[time.Time]bool{}
			for _, e := range a.Evidence {
				seen[e.T.UTC().Truncate(time.Minute)] = true
			}
			var best time.Time
			for _, e := range b.Evidence {
				if m := e.T.UTC().Truncate(time.Minute); seen[m] && (best.IsZero() || m.Before(best)) {
					best = m
				}
			}
			if best.IsZero() {
				continue
			}
			x, y := a, b
			if y.ID < x.ID {
				x, y = y, x
			}
			out = append(out, Link{A: x.ID, B: y.ID, Minute: best, Say: x.Title + " and " + y.Title + " were both seen in the minute from " + best.Format("15:04") + " UTC."})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Minute.Before(out[j].Minute) })
	if len(out) > MaxLinks {
		out = out[:MaxLinks]
	}
	return out
}

// Run evaluates every suspect. Named suspects come first, the earliest seen first; then those that could not be told; then those
// ruled out.
func Run(in Input) Result {
	lanes := investigate.HostLane(investigate.Input{Incident: in.Incident, Reference: in.Reference}, in.Host)
	c := &ctx{in: in, host: lanes}
	res := Result{Onset: lanes.Onset}
	// The recorder writes a sample every round, so a newest sample well before the incident end means the recording stops there.
	ended := len(in.Samples) > 0 && in.Samples[len(in.Samples)-1].T.Before(in.Incident.End.Add(-holeGroup))
	for _, f := range c.suspects() {
		s := f()
		if s.Verdict == RuledOut && (in.Partial && !sqlOnly[s.ID] || in.PartialSQL && sqlOnly[s.ID]) {
			s.Verdict, s.Why, s.Reason = CannotTell, "Part of the recording could not be read, so nothing can be ruled out from it.", ReasonPartial
		}
		if s.Verdict == CannotTell && in.SQLLocked && sqlOnly[s.ID] {
			s.Why, s.Reason = coverage.SQLLockedSay, ReasonNoPermission
		}
		if s.Verdict == CannotTell && s.Reason == ReasonNotRecorded && c.allOff(blackbox.SuspectGroups(s.ID)...) {
			s.Why, s.Reason = switchedOffSay, ReasonDisabled
		}
		if s.Verdict != CannotTell {
			s.Reason = ""
		} else if ended && !sqlOnly[s.ID] && (s.Reason == ReasonNotRecorded || s.Reason == ReasonNoNewLines || s.Reason == ReasonPartial || s.Reason == ReasonInconclusive) {
			s.Reason = ReasonStale
		}
		if s.Evidence == nil {
			s.Evidence = []Evidence{}
		}
		sort.SliceStable(s.Evidence, func(i, j int) bool { return s.Evidence[i].T.Before(s.Evidence[j].T) })
		if s.Verdict == Named && len(s.Evidence) > 0 {
			first := s.Evidence[0].T
			s.FirstSeen = &first
			if res.Onset != nil {
				d := int(first.Sub(*res.Onset).Seconds())
				s.AfterOnsetSeconds = &d
			}
		}
		s.EvidenceTotal = len(s.Evidence)
		s.Evidence, s.EvidenceCut = capEvidence(s.Evidence)
		res.Suspects = append(res.Suspects, s)
	}
	rank := map[string]int{Named: 0, CannotTell: 1, RuledOut: 2}
	sort.SliceStable(res.Suspects, func(i, j int) bool {
		a, b := res.Suspects[i], res.Suspects[j]
		if rank[a.Verdict] != rank[b.Verdict] {
			return rank[a.Verdict] < rank[b.Verdict]
		}
		return a.FirstSeen != nil && b.FirstSeen != nil && a.FirstSeen.Before(*b.FirstSeen)
	})
	res.Links = links(res.Suspects)
	res.RuledOut = []string{}
	for _, s := range res.Suspects {
		if s.Verdict == RuledOut {
			res.RuledOut = append(res.RuledOut, s.ID)
		}
	}
	return res
}

// suspects are the checks of one run, in the order they are judged.
func (c *ctx) suspects() []func() Suspect {
	return []func() Suspect{
		c.hostCPU, c.hostMemory, c.hostDisk, c.network, c.webRequests, c.webRoutes, c.appPool, c.crashDump, c.serverChange,
		c.sqlBlocking, c.sqlPlanChange, c.sqlQueryCost, c.sqlMemory, c.sqlDeadlock, c.sqlLogin, c.sqlErrors, c.dotnetGC, c.redis, c.mongo, c.dbLogs,
	}
}

// IDs are the ids of every suspect an answer holds, in the order they are judged. The doors take the list and its length from here.
func IDs() []string {
	var out []string
	for _, f := range (&ctx{}).suspects() {
		out = append(out, f().ID)
	}
	return out
}

// capEvidence cuts readings in time order to MaxEvidence: the first one (when the suspect was first seen), every pinned one and then
// the highest, still in time order. Readings of equal size keep the earlier one.
func capEvidence(ev []Evidence) ([]Evidence, bool) {
	if len(ev) <= MaxEvidence {
		return ev, false
	}
	keep := map[int]bool{0: true}
	for i, e := range ev {
		if e.Pin && len(keep) < MaxEvidence {
			keep[i] = true
		}
	}
	order := make([]int, len(ev))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return ev[order[a]].Weight > ev[order[b]].Weight })
	for _, i := range order {
		if len(keep) >= MaxEvidence {
			break
		}
		keep[i] = true
	}
	out := make([]Evidence, 0, MaxEvidence)
	for i, e := range ev {
		if keep[i] {
			out = append(out, e)
		}
	}
	return out, true
}

// sqlOnly are the suspects that stand on the SQL recording; the others stand on the host samples.
var sqlOnly = map[string]bool{"sqlBlocking": true, "sqlPlanChange": true, "sqlQueryCost": true, "sqlDeadlock": true}

type ctx struct {
	in   Input
	host investigate.HostResult
}

// everyMinute says there is a reading in every whole minute of w: what a sentence about the whole window needs.
func everyMinute(times []time.Time, w investigate.Window) bool {
	seen := map[int]bool{}
	for _, t := range times {
		if w.Contains(t) {
			seen[int(t.Sub(w.Start)/time.Minute)] = true
		}
	}
	n := int(w.End.Sub(w.Start) / time.Minute)
	for i := range n {
		if !seen[i] {
			return false
		}
	}
	return len(seen) > 0
}

// flagged says a sample from the start of the incident until tail after its end carries a mark of partial reading.
func (c *ctx) flagged(tail time.Duration, has func(blackbox.Sample) bool) bool {
	for _, s := range c.in.Samples {
		if !s.T.Before(c.in.Incident.Start) && !s.T.After(c.in.Incident.End.Add(tail)) && has(s) {
			return true
		}
	}
	return false
}

// eventsPartial says the Windows event log was not read in full for the incident (cut, unreadable or lost records).
func (c *ctx) eventsPartial() bool {
	return c.flagged(FactsTail, func(x blackbox.Sample) bool {
		return x.Events != nil && (x.Events.Truncated || x.Events.Unreadable > 0 || x.Events.Lost > 0)
	})
}

// eventsSeen says the read holds at least one Windows event. The recorder writes events only when there are some, so with none at all a quiet
// event log cannot be told from one that is switched off or was not read.
func (c *ctx) eventsSeen() bool {
	return len(c.sampled(func(x blackbox.Sample) bool { return x.Events != nil })) > 0
}

const eventsUnseen = " No Windows event was recorded around the incident, so the event log may be switched off or unread; blackbox coverage says more."

const switchedOffSay = "The recorder is running with this part switched off, so the recording holds nothing to check."

// off says the recorder's settings switch this group off. Without the settings nothing is called switched off.
func (c *ctx) off(group string) bool {
	cfg := c.in.Config
	if cfg == nil {
		return false
	}
	if group == "sqlLog" {
		if errlog, _ := cfg.SQLHostLogs(); !errlog {
			return true
		}
	}
	col, ok := blackbox.CollectorOfGroup(group)
	return ok && !col.Always && !cfg.CollectorOn(col.ID)
}

func (c *ctx) allOff(groups ...string) bool {
	for _, g := range groups {
		if !c.off(g) {
			return false
		}
	}
	return len(groups) > 0
}

// incidentHas says a sample of the incident window matches.
func (c *ctx) incidentHas(has func(blackbox.Sample) bool) bool {
	return slices.ContainsFunc(c.in.Samples, func(x blackbox.Sample) bool { return c.inIncident(x.T) && has(x) })
}

// absent says the recorder, in the incident window, said this group found nothing on the server to read.
func (c *ctx) absent(group string) bool {
	return c.incidentHas(func(x blackbox.Sample) bool { return slices.Contains(x.Absent, group) })
}

// eventsUnread is what a suspect adds when no Windows event at all was recorded, with the reason code. Only the recorder's settings
// can show that the event log was being read, because the recorder writes events only when there are some.
func (c *ctx) eventsUnread() (say, reason string) {
	switch {
	case c.off("events"):
		return " The recorder is running with Windows events switched off.", ReasonDisabled
	case c.in.Config != nil && c.incidentHas(func(blackbox.Sample) bool { return true }):
		return " The recorder was reading Windows events and none was written around the incident, so this is not proof.", ReasonNoNewLines
	}
	return eventsUnseen, ReasonNotRecorded
}

// coverageHint is the next step of a SQL suspect that was not read.
const coverageHint = " Blackbox coverage says whether that is off, stopped or not allowed."

// serverUnread is why Redis or MongoDB cannot be told in the incident window, with its reason code, or "" when it was read at least once
// and never failed.
func (c *ctx) serverUnread(typ, name string) (why, reason string) {
	read := false
	word := ""
	for i := range c.in.Samples {
		x := &c.in.Samples[i]
		if !c.inIncident(x.T) {
			continue
		}
		if w := coverage.SampleFailure(typ, x); w != "" {
			word = w
		} else if slices.Contains(coverage.SampleKinds(x), typ) {
			read = true
		}
	}
	// The failure word goes through the state package, like coverage and the doctor, so the code is the one they give for it.
	failed := ReasonServiceUnavailable
	if st, _, ok := state.FromDoctorCheck(typ, "", word); ok && slices.Contains(Reasons(), string(st)) {
		failed = string(st)
	}
	switch {
	case word != "" && read:
		return "Part of the incident window has no " + name + " reading. " + coverage.FailureSay(typ, word), ReasonPartial
	case word != "":
		return "The incident window has no " + name + " reading. " + coverage.FailureSay(typ, word), failed
	case !read:
		return name + " was not recorded in the incident window: it may be switched off, not set up or not on this server. Blackbox coverage says which.", ReasonNotRecorded
	}
	return "", ""
}

// unreadReason is the reason code of a figure that was not read all the way through: no reading at all in the window, or holes.
func unreadReason(readings int) string {
	if readings == 0 {
		return ReasonNotRecorded
	}
	return ReasonPartial
}

// inWindow counts the times inside w.
func inWindow(times []time.Time, w investigate.Window) int {
	n := 0
	for _, t := range times {
		if w.Contains(t) {
			n++
		}
	}
	return n
}

// sqlCut says a SQL reading of this kind between from and to was cut short.
func (c *ctx) sqlCut(kind string, from, to time.Time) bool {
	for _, list := range [][]blackbox.SQLSample{c.in.SQL, c.in.SQLAfter} {
		for _, s := range list {
			if s.Kind == kind && s.Truncated && !s.T.Before(from) && !s.T.After(to) {
				return true
			}
		}
	}
	return false
}

// sqlThrough says the SQL readings of one kind ran through the incident window, none of them cut short.
func (c *ctx) sqlThrough(kind string) bool {
	return covered(c.sqlSampled(kind), c.in.Incident, holeSQL) && !c.sqlCut(kind, c.in.Incident.Start, c.in.Incident.End)
}

// covered says the readings at times run all the way through w with no hole longer than hole.
func covered(times []time.Time, w investigate.Window, hole time.Duration) bool {
	last := w.Start
	n := 0
	for _, t := range times {
		if t.Before(w.Start) || t.After(w.End) {
			continue
		}
		if t.Sub(last) > hole {
			return false
		}
		last = t
		n++
	}
	return n > 0 && w.End.Sub(last) <= hole
}

// sampled returns the times of the samples that hold a reading.
func (c *ctx) sampled(has func(blackbox.Sample) bool) []time.Time {
	var out []time.Time
	for _, s := range c.in.Samples {
		if has(s) {
			out = append(out, s.T.UTC())
		}
	}
	return out
}

func (c *ctx) sqlSampled(kind string) []time.Time {
	var out []time.Time
	for _, s := range c.in.SQL {
		if s.Kind == kind && !s.Truncated {
			out = append(out, s.T.UTC())
		}
	}
	return out
}

func (c *ctx) inIncident(t time.Time) bool { return c.in.Incident.Contains(t.UTC()) }

// decide sets the verdict from whether anything was seen and whether the collection was read all the way through. reason is the code
// of unread.
func decide(s Suspect, readThrough bool, named, quiet, unread, reason string) Suspect {
	switch {
	case len(s.Evidence) > 0:
		s.Verdict, s.Why = Named, named
	case readThrough:
		s.Verdict, s.Why, s.Key = RuledOut, quiet, ""
	default:
		s.Verdict, s.Why, s.Key, s.Reason = CannotTell, unread, "", reason
	}
	return s
}
