package server

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/casestore"
)

// The Windows services group ("services", BL-1008 P-04) is charted here from the typed rows, like the IIS request log, not by
// the generic walk: a service name is checked against the safe-name rule before it becomes a key, each service has exactly two
// lines (its state and its restart count), the group has its own line cap, and the samples also give the list of changes and
// the short notes. Every door (web, CLI, MCP, Code mode) reads this one answer.
//
// D-3 (answered A): the recorder writes every watched service every round, so a round with no row for a service is a gap in
// its line, never a value. State 0 ("not installed") is a real reading and is drawn. A state is a word, not a quantity, so a
// state point is never an average: its value is the last state read in the bucket, and its lowest and highest say whether it
// moved inside the bucket. Nothing here reads anything but the row's name and numbers, so no path, account, command line or
// description can reach the answer (REQ-004), and no manifest marker is written for a change (REQ-010).

const (
	bbServicesGroup = "services"
	// bbServicesMaxLines is the group's own line cap: both lines of each of the 16 services one round records at most. With more
	// lines than this the restarts lines go first; a state line is cut only when more than this many services were seen.
	bbServicesMaxLines = 32
	// bbServiceChangesMax is how many changes the answer lists (REQ-012); the newest are kept.
	bbServiceChangesMax = 100
	// bbServiceChangeKind is the kind part of a change's record id.
	bbServiceChangeKind = "servicechange"
	// bbServiceNameMax is the longest name the safe-name rule allows.
	bbServiceNameMax = 64
	// bbServiceStateMax is the highest state number (paused).
	bbServiceStateMax = 7
)

// bbServiceChange is one change of one service in the window: one per distinct service and change time.
type bbServiceChange struct {
	// RecordID is <blackbox id>:servicechange:<UTC time>:<hash of the service name>, set by bbStampServiceChanges.
	RecordID string    `json:"recordId"`
	T        time.Time `json:"t"`
	Service  string    `json:"service"`
	State    uint8     `json:"state"`
	// From is the state before the change, when an earlier reading of the same recorder run is in the window and shows it.
	From *uint8 `json:"from,omitempty"`
	// Restart is true when the recorder counted this change as the service coming up again (REQ-007). It is left out when no
	// earlier reading of the same recorder run is in the window, since the count before the change is then unknown.
	Restart *bool `json:"restart,omitempty"`
	// ExitCode is the number Windows kept for the stop, only for a change to stopped (D-4).
	ExitCode *uint32 `json:"exitCode,omitempty"`
}

// bbServiceNotes are the name lists of the newest sample of the window that holds the block (REQ-026).
type bbServiceNotes struct {
	// NotFound names the owner-added services not found on the host.
	NotFound []string `json:"notFound,omitempty"`
	// LeftOut names the services the 16-row cap left out.
	LeftOut []string `json:"leftOut,omitempty"`
}

// bbServiceSeen is what the series remembers of one service: its last row and the run that wrote it.
type bbServiceSeen struct {
	run       string
	state     uint8
	restarts  uint32
	changedAt time.Time
}

// bbServicesSeries collects the services group over a window.
type bbServicesSeries struct {
	bk      *bbBuckets
	win     bbWindow
	m4      bool
	spell   map[string]string // lower-case name -> first spelling seen; only charted services
	cut     map[string]bool   // lower-case names seen after the line cap was full
	last    map[string]*bbServiceSeen
	rose    map[string]bool // lower-case names whose restart count rose between two readings of one run in the window
	changes []bbServiceChange
	lost    bool // changes older than the newest bbServiceChangesMax were dropped
	notes   *bbServiceNotes
	// notesBad is how many names of the newest notes failed the safe-name rule; bad counts every other dropped row or name.
	notesBad, bad int
	unread        []string // services the recorder could not read, by safe name
}

func newBBServicesSeries(win bbWindow, width time.Duration, n int, m4 bool) *bbServicesSeries {
	return &bbServicesSeries{
		// The edges are always kept: a state point carries the last state of its bucket.
		bk:  &bbBuckets{start: win.Start, width: width, n: n, byKey: map[string][]bbAcc{}, maxKey: 2 * bbServicesMaxLines, m4: true, edges: map[string][]casestore.M4Edges{}},
		win: win, m4: m4,
		spell: map[string]string{}, cut: map[string]bool{}, last: map[string]*bbServiceSeen{}, rose: map[string]bool{},
	}
}

// bbSafeServiceName is the recorder's safe-name rule (internal/blackbox safeServiceName, REQ-003 and D-5): 1 to 64 characters,
// each an ASCII letter or digit or one of _ . $ - #. The recorder never writes another name; a recording that holds one was
// changed by hand, so its row is dropped and counted, and the name never reaches a key, a label or a list.
func bbSafeServiceName(name string) bool {
	if name == "" || len(name) > bbServiceNameMax {
		return false
	}
	for i := 0; i < len(name); i++ {
		switch c := name[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '_', c == '.', c == '$', c == '-', c == '#':
		default:
			return false
		}
	}
	return true
}

// bbSafeServiceNames keeps the names that pass the rule and says how many did not.
func bbSafeServiceNames(in []string) (out []string, bad int) {
	for _, n := range in {
		if bbSafeServiceName(n) {
			out = append(out, n)
		} else {
			bad++
		}
	}
	return out, bad
}

// add takes one sample's block.
func (x *bbServicesSeries) add(t time.Time, run string, g *blackbox.ServicesGroup) {
	if g == nil {
		return
	}
	nf, badNF := bbSafeServiceNames(g.NotFound)
	lo, badLO := bbSafeServiceNames(g.LeftOut)
	x.notes, x.notesBad = nil, badNF+badLO
	if len(nf) > 0 || len(lo) > 0 {
		x.notes = &bbServiceNotes{NotFound: nf, LeftOut: lo}
	}
	unread, bad := bbSafeServiceNames(g.Unreadable)
	x.bad += bad
	for _, n := range unread {
		if len(x.unread) < bbSeriesMaxUnread && !slices.ContainsFunc(x.unread, func(u string) bool { return strings.EqualFold(u, n) }) {
			x.unread = append(x.unread, n)
		}
	}
	for _, r := range g.Items {
		if !bbSafeServiceName(r.Name) || r.State > bbServiceStateMax {
			x.bad++
			continue
		}
		key := strings.ToLower(r.Name)
		x.change(t, run, key, r)
		name, charted := x.spell[key]
		if !charted {
			if len(x.spell) >= bbServicesMaxLines {
				x.cut[key] = true
				continue
			}
			name = r.Name
			x.spell[key] = name
		}
		prefix := bbJoin(bbServicesGroup, name)
		x.bk.add(bbJoin(prefix, "state"), t, float64(r.State))
		x.bk.add(bbJoin(prefix, "restarts"), t, float64(r.Restarts))
	}
}

// change adds an entry for a row whose change time is new for its service and inside the window, and remembers the row. A
// restart the recorder counts by a new process id (running to running) moves no change time, so when the count rose between
// two readings of one run with the state running in both and no new change time, the entry is the reading's own time t.
func (x *bbServicesSeries) change(t time.Time, run, key string, r blackbox.ServiceRow) {
	prev := x.last[key]
	if prev != nil && prev.run != run {
		prev = nil // counts and change times start again at every recorder start
	}
	rose := prev != nil && r.Restarts > prev.restarts
	if rose {
		x.rose[key] = true
	}
	newAt := r.ChangedAt != nil && (prev == nil || !prev.changedAt.Equal(*r.ChangedAt))
	switch {
	case newAt && !r.ChangedAt.Before(x.win.Start) && !r.ChangedAt.After(x.win.End):
		c := bbServiceChange{T: r.ChangedAt.UTC(), Service: r.Name, State: r.State}
		if prev != nil {
			if prev.state != r.State {
				from := prev.state
				c.From = &from
			}
			c.Restart = &rose
		}
		if r.State == blackbox.ServiceStopped && r.ExitCode != nil {
			code := *r.ExitCode
			c.ExitCode = &code
		}
		x.addChange(c)
	case !newAt && rose && prev.state == blackbox.ServiceRunning && r.State == blackbox.ServiceRunning && !t.Before(x.win.Start) && !t.After(x.win.End):
		from, restart := prev.state, true
		x.addChange(bbServiceChange{T: t.UTC(), Service: r.Name, State: r.State, From: &from, Restart: &restart})
	}
	seen := &bbServiceSeen{run: run, state: r.State, restarts: r.Restarts}
	if r.ChangedAt != nil {
		seen.changedAt = *r.ChangedAt
	}
	x.last[key] = seen
}

// addChange keeps a change. The samples come oldest first, so the oldest changes are the ones to drop; trimmed in halves to
// stay cheap.
func (x *bbServicesSeries) addChange(c bbServiceChange) {
	x.changes = append(x.changes, c)
	if len(x.changes) >= 2*bbServiceChangesMax {
		x.changes = slices.Delete(x.changes, 0, len(x.changes)-bbServiceChangesMax)
		x.lost = true
	}
}

// changeList is the change list, oldest first, at most bbServiceChangesMax (the newest), and whether any was left out.
func (x *bbServicesSeries) changeList() ([]bbServiceChange, bool) {
	out, cut := slices.Clone(x.changes), x.lost
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].T.Equal(out[j].T) {
			return out[i].T.Before(out[j].T)
		}
		return out[i].Service < out[j].Service
	})
	if len(out) > bbServiceChangesMax {
		out, cut = out[len(out)-bbServiceChangesMax:], true
	}
	if len(out) == 0 {
		return nil, cut
	}
	return out, cut
}

// lines gives every state line, then the restarts lines while the cap allows: those of services whose count rose between two
// readings of one run in the window first (a count already above 0 when the window began is no restart in it). dropped counts
// the lines left out.
func (x *bbServicesSeries) lines() (out []bbSeriesLine, dropped int) {
	names := make([]string, 0, len(x.spell))
	for _, n := range x.spell {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool {
		a, b := strings.ToLower(names[i]), strings.ToLower(names[j])
		if a != b {
			return a < b
		}
		return names[i] < names[j]
	})
	restarted := func(n string) bool { return x.rose[strings.ToLower(n)] }
	byRestart := slices.Clone(names)
	sort.SliceStable(byRestart, func(i, j int) bool { return restarted(byRestart[i]) && !restarted(byRestart[j]) })
	keep := map[string]bool{}
	for _, n := range byRestart[:min(len(byRestart), max(0, bbServicesMaxLines-len(names)))] {
		keep[n] = true
	}
	for _, n := range names {
		out = append(out, x.stateLine(n))
	}
	for _, n := range names {
		if keep[n] {
			out = append(out, x.restartsLine(n))
		}
	}
	return out, 2*len(x.cut) + len(names) - len(keep)
}

func (x *bbServicesSeries) stateLine(name string) bbSeriesLine {
	key := bbJoin(bbJoin(bbServicesGroup, name), "state")
	l := bbSeriesLine{Key: key, Group: bbServicesGroup, Unit: "state",
		Label: bbServiceLabel(name) + ": state, the last one read in each point (" + bbServiceStateWords() + "); no point means no reading, never stopped"}
	m4 := x.bk.pointsM4(key)
	if x.m4 {
		for i := range m4 {
			m4[i][1] = m4[i][5]
		}
		l.M4 = m4
		return l
	}
	l.Points = make([]bbSeriesPoint, len(m4))
	for i, p := range m4 {
		l.Points[i] = bbSeriesPoint{p[0], p[5], p[2], p[3]}
	}
	return l
}

func (x *bbServicesSeries) restartsLine(name string) bbSeriesLine {
	key := bbJoin(bbJoin(bbServicesGroup, name), "restarts")
	l := bbSeriesLine{Key: key, Group: bbServicesGroup, Unit: "count",
		Label: bbServiceLabel(name) + ": times it came up again since the recorder started (a pause and resume is not one; the count starts again at every recorder start)"}
	if x.m4 {
		l.M4 = x.bk.pointsM4(key)
	} else {
		l.Points = x.bk.points(key)
	}
	return l
}

// bbServiceStateWords is the word list of the state numbers, from the recorder's own words: "0 not installed, 1 stopped, ...".
func bbServiceStateWords() string {
	words := make([]string, 0, bbServiceStateMax+1)
	for s := uint8(0); s <= bbServiceStateMax; s++ {
		words = append(words, strconv.Itoa(int(s))+" "+blackbox.ServiceStateWord(s))
	}
	return strings.Join(words, ", ")
}

// bbServiceFriendly is the plain name of each default service (BL-1008 D-1 A), by upper-case name, fixed in code: never text
// from Windows.
var bbServiceFriendly = map[string]string{
	"W3SVC":              "IIS web sites",
	"WAS":                "IIS process activation (app pools)",
	"MSSQLSERVER":        "SQL Server (default instance)",
	"SQLSERVERAGENT":     "SQL Server Agent (default instance)",
	"REDIS":              "Redis",
	"MONGODB":            "MongoDB",
	"UNRAVISBLACKBOX":    "Unravis Blackbox recorder",
	"UNRAVISBLACKBOXSQL": "Unravis Blackbox SQL reader",
	"UNRAVISKEEPER":      "Unravis Keeper",
}

// bbServiceLabel is "<plain name> (<name>)" for a default service and the name alone for one the owner added.
func bbServiceLabel(name string) string {
	up := strings.ToUpper(name)
	friendly := bbServiceFriendly[up]
	switch {
	case friendly != "":
	case strings.HasPrefix(up, "MSSQL$") && len(name) > len("MSSQL$"):
		friendly = "SQL Server instance " + name[len("MSSQL$"):]
	case strings.HasPrefix(up, "SQLAGENT$") && len(name) > len("SQLAGENT$"):
		friendly = "SQL Server Agent for instance " + name[len("SQLAGENT$"):]
	case strings.HasPrefix(up, "REDIS"):
		friendly = "Redis"
	case strings.HasPrefix(up, "MEMURAI"):
		friendly = "Memurai (Redis for Windows)"
	default:
		return name
	}
	return friendly + " (" + name + ")"
}

// finish puts the group's lines, changes, notes and counts into the answer and the group's cover.
func (x *bbServicesSeries) finish(ans *bbSeriesAnswer, c *bbSeriesGroupCover) {
	lines, dropped := x.lines()
	ans.Lines = append(ans.Lines, lines...)
	if dropped > 0 {
		ans.Truncated = true
		ans.Dropped = append(ans.Dropped, bbSeriesDropped{Group: bbServicesGroup, Lines: dropped})
		sort.SliceStable(ans.Dropped, func(i, j int) bool { return ans.Dropped[i].Group < ans.Dropped[j].Group })
	}
	ans.ServiceChanges, ans.ServiceChangesTruncated = x.changeList()
	ans.ServiceNotes = x.notes
	c.Unreadable += x.bad + x.notesBad
	for _, n := range x.unread {
		if len(c.Unread) < bbSeriesMaxUnread && !slices.Contains(c.Unread, n) {
			c.Unread = append(c.Unread, n)
		}
	}
}

// bbStampServiceChanges gives each change its record id. The id is the one every Blackbox record has (internal/mcp bbRecID:
// <blackbox id>:<kind>:<UTC time to the second>:<first 3 bytes of sha256 of the service name, hex>); it is written out here
// because the lite server links this package without internal/mcp, and a test pins the two equal. The same change read again
// gets the same id.
func bbStampServiceChanges(id string, ch []bbServiceChange) {
	for i := range ch {
		sum := sha256.Sum256([]byte(ch[i].Service))
		ch[i].RecordID = id + ":" + bbServiceChangeKind + ":" + ch[i].T.UTC().Format(time.RFC3339) + ":" + hex.EncodeToString(sum[:3])
	}
}
