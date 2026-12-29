// Package bbrows reads the Blackbox lists whose rows have no name key (slow Redis commands, Redis latency spikes, MongoDB operations
// and SQL ERRORLOG events) out of recorded samples. The app route and the one-shot server reader share it.
package bbrows

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/blackbox"
)

// GAP-06 (BL-1051): the row reader of the Blackbox series route. The recorder writes three lists that the series walk skips because their
// rows have no name key: the Redis slow commands (SLOWLOG), the Redis latency spikes (LATENCY LATEST) and the MongoDB operations running
// now ($currentOp). With "rows": true in the body the route also answers those rows, for the window of the request, so the doors that read
// events (blackbox_get_events, `blackbox events`, Code Mode) can say WHICH command or operation was slow.
//
// What leaves, and what never does (the note for the privacy review is in the pull request):
//   - Redis slow command: the command NAME (only a Redis core command name, with an optional subcommand word, else "other"), when it ran, how long it took in milliseconds. The arguments are
//     never copied: SlowEntry.Arg (a key name the owner may have switched on in the recorder) is not read here, whatever the setting says.
//     The client address and name are not in the recorder row at all.
//   - Redis latency spike: the event word (only a real LATENCY event name, else "other"), when, the last and the highest milliseconds.
//   - MongoDB operation: the kind word and the plan word (both fixed sets, else "other"), seconds running, whether it waited for a lock and
//     the yield count. The namespace (database.collection) is NOT served: the recorder clips it but does not reduce it to a fixed set, so it
//     is not proven to be free of names a person typed. The opid is used to join the snapshots of one operation and is not served.
//     Never the command, filter, query, application name, message or client address (the recorder does not read them).
//
//   - SQL ERRORLOG event (BL-1059): the instance label (letters, digits and a few signs, as the recorder already clipped it), the kind word (fixed set,
//     else "other"), the error or allowlisted message number, the severity and state numbers, the database id and slow I/O seconds, how many lines the
//     recorder counted, when (UTC) and whether the stamp fell in the hour that happens twice at the end of daylight saving. The meaning of an allowlisted
//     message number is a fixed word from this program. Never the message text, a login, a host, a file path or a query (the recorder does not read them).
//
// Bounds: at most Max rows of each list, the longest first, the full counts beside them; at most keep distinct rows are held
// while the samples are walked, so a hostile or huge recording cannot grow the answer or the memory.

const (
	Max  = 50
	keep = 5000
)

var (
	commandRe  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._|-]{0,31}$`)
	eventRe    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)
	mongoOps   = map[string]bool{"none": true, "insert": true, "update": true, "remove": true, "query": true, "getmore": true, "command": true, "killcursors": true}
	instanceRe = regexp.MustCompile(`^[A-Za-z0-9_$#@]{1,32}$`)
	mongoPlans = map[string]bool{"COLLSCAN": true, "IXSCAN": true, "IDHACK": true, "COUNT_SCAN": true, "DISTINCT_SCAN": true, "TEXT": true, "EOF": true, "FETCH": true}
)

// SlowCommand is one slow Redis command: its name, when it ran and how long it took. No argument.
type SlowCommand struct {
	T          time.Time `json:"t"`
	Command    string    `json:"command"`
	DurationMs float64   `json:"durationMs"`
}

// LatencySpike is one Redis latency spike of one event word.
type LatencySpike struct {
	Event  string    `json:"event"`
	T      time.Time `json:"t"`
	LastMs int64     `json:"lastMs"`
	MaxMs  int64     `json:"maxMs"`
}

// MongoOperation is one MongoDB operation seen running, joined across the samples that saw it. No namespace, no command, no client.
type MongoOperation struct {
	Op        string    `json:"op"`
	Plan      string    `json:"plan,omitempty"`
	Secs      int64     `json:"secs"`
	Waiting   bool      `json:"waiting"`
	Yields    int64     `json:"yields"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
	Samples   int       `json:"samples"`
}

// ErrorLogRow is one SQL ERRORLOG event row of the recorder, in numbers and fixed words only.
type ErrorLogRow struct {
	T            time.Time `json:"t"`
	Instance     string    `json:"instance"`
	Kind         string    `json:"kind"`
	Number       uint32    `json:"number,omitempty"`
	Severity     uint8     `json:"severity,omitempty"`
	State        uint8     `json:"state,omitempty"`
	Database     uint32    `json:"database,omitempty"`
	Seconds      uint32    `json:"seconds,omitempty"`
	Count        uint32    `json:"count"`
	Meaning      string    `json:"meaning,omitempty"`
	RepeatedHour bool      `json:"repeatedHour,omitempty"`
}

// Counts are the distinct rows of each list before the cap.
type Counts struct {
	ErrorLog        int `json:"errorLog"`
	SlowCommands    int `json:"slowCommands"`
	LatencySpikes   int `json:"latencySpikes"`
	MongoOperations int `json:"mongoOperations"`
}

// Answer is the "rows" block of the series answer.
type Answer struct {
	SlowCommands    []SlowCommand    `json:"slowCommands"`
	LatencySpikes   []LatencySpike   `json:"latencySpikes"`
	MongoOperations []MongoOperation `json:"mongoOperations"`
	ErrorLog        []ErrorLogRow    `json:"errorLog"`
	Counts          Counts           `json:"counts"`
	// Truncated is true when a list was cut at Max or the walk stopped holding new rows at keep.
	Truncated bool `json:"truncated"`
}

// Command maps a Redis command name through the fixed list of Redis core command names (with an optional |subcommand word), else "other".
func Command(s string) string {
	s = strings.ToLower(s)
	if !commandRe.MatchString(s) {
		return "other"
	}
	return bbredis.KnownCommand(s)
}

// Event maps a Redis latency event word through the fixed set of real LATENCY event names, else "other".
func Event(s string) string {
	if !eventRe.MatchString(s) {
		return "other"
	}
	return bbredis.KnownLatencyEvent(s)
}

func word(s string, set map[string]bool) string {
	if set[s] {
		return s
	}
	return "other"
}

// Build walks the samples once and collects the rows that fall in the window.
func Build(samples []blackbox.Sample, start, end time.Time) *Answer {
	add, done := Stream(start, end)
	for i := range samples {
		add(&samples[i])
	}
	return done()
}

// Stream is Build over samples handed over one at a time, oldest first, so they need not all be in memory (BL-AUD-075).
// add keeps nothing of the sample itself; done makes the answer after the last one.
func Stream(start, end time.Time) (add func(*blackbox.Sample), done func() *Answer) {
	type slowKey struct{ id, unix int64 }
	type latKey struct {
		event string
		unix  int64
	}
	type opKey struct {
		opid int64
		op   string
		seq  int // 0 for an operation with an opid; the sample number for one without, so two of them are never merged
	}
	slow := map[slowKey]SlowCommand{}
	lat := map[latKey]LatencySpike{}
	ops := map[opKey]*MongoOperation{}
	type elKey struct {
		inst, kind string
		num        uint32
		sev, st    uint8
		db, secs   uint32
		unix       int64
	}
	elog := map[elKey]ErrorLogRow{}
	held := false // a row was not held: the keep bound was reached
	inWindow := func(t time.Time) bool { return !t.Before(start) && !t.After(end) }

	n := 0
	add = func(s *blackbox.Sample) {
		i := n
		n++
		if r := s.Redis; r != nil {
			for _, e := range r.Slow {
				t := time.Unix(e.Unix, 0).UTC()
				k := slowKey{e.ID, e.Unix}
				if _, seen := slow[k]; seen || !inWindow(t) || e.Usec < 0 {
					continue
				}
				if len(slow) >= keep {
					held = true
					continue
				}
				slow[k] = SlowCommand{T: t, Command: Command(e.Cmd), DurationMs: float64(e.Usec) / 1000}
			}
			for _, e := range r.Latency {
				t := time.Unix(e.Unix, 0).UTC()
				k := latKey{e.Event, e.Unix}
				if !inWindow(t) || e.Last < 0 || e.Max < 0 {
					continue
				}
				cur, seen := lat[k]
				if !seen && len(lat) >= keep {
					held = true
					continue
				}
				if !seen {
					cur = LatencySpike{Event: Event(e.Event), T: t}
				}
				cur.LastMs, cur.MaxMs = max(cur.LastMs, e.Last), max(cur.MaxMs, e.Max)
				lat[k] = cur
			}
		}
		if g := s.SQLLog; g != nil {
			for _, e := range g.Errors {
				t := e.T.UTC()
				if !inWindow(t) || !instanceRe.MatchString(e.Instance) || e.Count == 0 {
					continue
				}
				kind := e.Kind
				if _, known := SQLLogKinds[kind]; !known {
					kind = "other"
				}
				row := ErrorLogRow{T: t, Instance: e.Instance, Kind: kind, Count: e.Count, RepeatedHour: e.RepeatedHour}
				switch kind {
				case blackbox.SQLLogKindError:
					row.Number, row.Severity, row.State = e.Number, e.Severity, e.State
				case blackbox.SQLLogKindMessage:
					if w, ok := SQLLogMessageWords[e.Number]; ok {
						row.Number, row.Meaning = e.Number, w
					} else {
						kind, row.Kind = "other", "other"
					}
				case blackbox.SQLLogKindSlowIO:
					row.Database, row.Seconds = e.Database, e.Seconds
				}
				k := elKey{row.Instance, row.Kind, row.Number, row.Severity, row.State, row.Database, row.Seconds, t.Unix()}
				if cur, seen := elog[k]; seen {
					// the same line counted again by a repeated sample of the same poll is not new; keep the larger count
					row.Count = max(row.Count, cur.Count)
					row.RepeatedHour = row.RepeatedHour || cur.RepeatedHour
				} else if len(elog) >= keep {
					held = true
					continue
				}
				elog[k] = row
			}
		}
		if m := s.MongoOps; m != nil {
			for _, o := range m.List {
				if o.Secs < 1 { // an operation that has run under a second is not a slow one
					continue
				}
				k := opKey{o.OpID, word(o.Op, mongoOps), 0}
				if o.OpID == 0 {
					k.seq = i + 1
				}
				cur := ops[k]
				if cur == nil {
					if len(ops) >= keep {
						held = true
						continue
					}
					cur = &MongoOperation{Op: k.op, FirstSeen: s.T.UTC()}
					ops[k] = cur
				}
				cur.LastSeen = s.T.UTC()
				cur.Samples++
				cur.Secs, cur.Yields = max(cur.Secs, o.Secs), max(cur.Yields, o.Yields)
				cur.Waiting = cur.Waiting || o.Waiting
				if p := word(o.Plan, mongoPlans); o.Plan != "" && cur.Plan == "" {
					cur.Plan = p
				}
			}
		}
	}
	done = func() *Answer {

		out := &Answer{ErrorLog: []ErrorLogRow{}, SlowCommands: []SlowCommand{}, LatencySpikes: []LatencySpike{}, MongoOperations: []MongoOperation{}}
		for _, v := range elog {
			out.ErrorLog = append(out.ErrorLog, v)
		}
		for _, v := range slow {
			out.SlowCommands = append(out.SlowCommands, v)
		}
		for _, v := range lat {
			out.LatencySpikes = append(out.LatencySpikes, v)
		}
		for _, v := range ops {
			out.MongoOperations = append(out.MongoOperations, *v)
		}
		// Worst first: the higher severity, then the newest, then a stable word order.
		sort.Slice(out.ErrorLog, func(i, j int) bool {
			a, b := out.ErrorLog[i], out.ErrorLog[j]
			if a.Severity != b.Severity {
				return a.Severity > b.Severity
			}
			if !a.T.Equal(b.T) {
				return a.T.After(b.T)
			}
			if a.Instance != b.Instance {
				return a.Instance < b.Instance
			}
			if a.Kind != b.Kind {
				return a.Kind < b.Kind
			}
			return a.Number < b.Number
		})
		sort.Slice(out.SlowCommands, func(i, j int) bool {
			a, b := out.SlowCommands[i], out.SlowCommands[j]
			if a.DurationMs != b.DurationMs {
				return a.DurationMs > b.DurationMs
			}
			if !a.T.Equal(b.T) {
				return a.T.Before(b.T)
			}
			return a.Command < b.Command
		})
		sort.Slice(out.LatencySpikes, func(i, j int) bool {
			a, b := out.LatencySpikes[i], out.LatencySpikes[j]
			if a.MaxMs != b.MaxMs {
				return a.MaxMs > b.MaxMs
			}
			if !a.T.Equal(b.T) {
				return a.T.Before(b.T)
			}
			return a.Event < b.Event
		})
		sort.Slice(out.MongoOperations, func(i, j int) bool {
			a, b := out.MongoOperations[i], out.MongoOperations[j]
			if a.Secs != b.Secs {
				return a.Secs > b.Secs
			}
			if !a.FirstSeen.Equal(b.FirstSeen) {
				return a.FirstSeen.Before(b.FirstSeen)
			}
			return a.Op < b.Op
		})
		out.Counts = Counts{ErrorLog: len(out.ErrorLog), SlowCommands: len(out.SlowCommands), LatencySpikes: len(out.LatencySpikes), MongoOperations: len(out.MongoOperations)}
		out.Truncated = held
		if len(out.ErrorLog) > Max {
			out.ErrorLog, out.Truncated = out.ErrorLog[:Max], true
		}
		if len(out.SlowCommands) > Max {
			out.SlowCommands, out.Truncated = out.SlowCommands[:Max], true
		}
		if len(out.LatencySpikes) > Max {
			out.LatencySpikes, out.Truncated = out.LatencySpikes[:Max], true
		}
		if len(out.MongoOperations) > Max {
			out.MongoOperations, out.Truncated = out.MongoOperations[:Max], true
		}
		return out
	}
	return add, done
}

// SQLLogKinds are the ERRORLOG kinds the recorder writes, and whether their rows carry a number.
var SQLLogKinds = map[string]bool{
	blackbox.SQLLogKindError: true, blackbox.SQLLogKindMessage: true,
	blackbox.SQLLogKindStartup: false, blackbox.SQLLogKindShutdown: false, blackbox.SQLLogKindSlowIO: false,
}

// SQLLogMessageWords say in plain words what each allowlisted message number means (sqllog_errorlog.go, sqlLogMessages).
var SQLLogMessageWords = map[uint32]string{
	17890: "SQL Server memory paged out",
	3197:  "I/O frozen for a snapshot backup",
	3198:  "I/O resumed after a snapshot backup",
	17883: "non-yielding worker",
	17884: "new queries not picked up by a worker",
	17887: "non-yielding I/O completion listener",
	17888: "all schedulers appear deadlocked",
	17891: "non-yielding resource monitor",
	844:   "buffer latch wait timed out",
	5144:  "file autogrow cancelled or timed out",
	5145:  "file autogrow completed",
	18264: "database backed up",
	18265: "log backed up",
}
