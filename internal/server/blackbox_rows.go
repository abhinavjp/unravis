package server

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
// Bounds: at most bbRowsMax rows of each list, the longest first, the full counts beside them; at most bbRowsKeep distinct rows are held
// while the samples are walked, so a hostile or huge recording cannot grow the answer or the memory.

const (
	bbRowsMax  = 50
	bbRowsKeep = 5000
)

var (
	bbRowCommandRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._|-]{0,31}$`)
	bbRowEventRe   = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)
	bbRowOps       = map[string]bool{"none": true, "insert": true, "update": true, "remove": true, "query": true, "getmore": true, "command": true, "killcursors": true}
	bbRowInstance  = regexp.MustCompile(`^[A-Za-z0-9_$#@]{1,32}$`)
	bbRowPlans     = map[string]bool{"COLLSCAN": true, "IXSCAN": true, "IDHACK": true, "COUNT_SCAN": true, "DISTINCT_SCAN": true, "TEXT": true, "EOF": true, "FETCH": true}
)

// bbSlowCommand is one slow Redis command: its name, when it ran and how long it took. No argument.
type bbSlowCommand struct {
	T          time.Time `json:"t"`
	Command    string    `json:"command"`
	DurationMs float64   `json:"durationMs"`
}

// bbLatencySpike is one Redis latency spike of one event word.
type bbLatencySpike struct {
	Event  string    `json:"event"`
	T      time.Time `json:"t"`
	LastMs int64     `json:"lastMs"`
	MaxMs  int64     `json:"maxMs"`
}

// bbMongoOperation is one MongoDB operation seen running, joined across the samples that saw it. No namespace, no command, no client.
type bbMongoOperation struct {
	Op        string    `json:"op"`
	Plan      string    `json:"plan,omitempty"`
	Secs      int64     `json:"secs"`
	Waiting   bool      `json:"waiting"`
	Yields    int64     `json:"yields"`
	FirstSeen time.Time `json:"firstSeen"`
	LastSeen  time.Time `json:"lastSeen"`
	Samples   int       `json:"samples"`
}

// bbErrorLogRow is one SQL ERRORLOG event row of the recorder, in numbers and fixed words only.
type bbErrorLogRow struct {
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

// bbRowCounts are the distinct rows of each list before the cap.
type bbRowCounts struct {
	ErrorLog        int `json:"errorLog"`
	SlowCommands    int `json:"slowCommands"`
	LatencySpikes   int `json:"latencySpikes"`
	MongoOperations int `json:"mongoOperations"`
}

// bbRowsAnswer is the "rows" block of the series answer.
type bbRowsAnswer struct {
	SlowCommands    []bbSlowCommand    `json:"slowCommands"`
	LatencySpikes   []bbLatencySpike   `json:"latencySpikes"`
	MongoOperations []bbMongoOperation `json:"mongoOperations"`
	ErrorLog        []bbErrorLogRow    `json:"errorLog"`
	Counts          bbRowCounts        `json:"counts"`
	// Truncated is true when a list was cut at bbRowsMax or the walk stopped holding new rows at bbRowsKeep.
	Truncated bool `json:"truncated"`
}

// bbRowCommand maps a Redis command name through the fixed list of Redis core command names (with an optional |subcommand word), else "other".
func bbRowCommand(s string) string {
	s = strings.ToLower(s)
	if !bbRowCommandRe.MatchString(s) {
		return "other"
	}
	return bbredis.KnownCommand(s)
}

// bbRowEvent maps a Redis latency event word through the fixed set of real LATENCY event names, else "other".
func bbRowEvent(s string) string {
	if !bbRowEventRe.MatchString(s) {
		return "other"
	}
	return bbredis.KnownLatencyEvent(s)
}

func bbRowWord(s string, set map[string]bool) string {
	if set[s] {
		return s
	}
	return "other"
}

// buildBBRows walks the samples once and collects the rows that fall in the window.
func buildBBRows(samples []blackbox.Sample, win bbWindow) *bbRowsAnswer {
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
	slow := map[slowKey]bbSlowCommand{}
	lat := map[latKey]bbLatencySpike{}
	ops := map[opKey]*bbMongoOperation{}
	type elKey struct {
		inst, kind string
		num        uint32
		sev, st    uint8
		db, secs   uint32
		unix       int64
	}
	elog := map[elKey]bbErrorLogRow{}
	held := false // a row was not held: the keep bound was reached
	inWindow := func(t time.Time) bool { return !t.Before(win.Start) && !t.After(win.End) }

	for i := range samples {
		s := &samples[i]
		if r := s.Redis; r != nil {
			for _, e := range r.Slow {
				t := time.Unix(e.Unix, 0).UTC()
				k := slowKey{e.ID, e.Unix}
				if _, seen := slow[k]; seen || !inWindow(t) || e.Usec < 0 {
					continue
				}
				if len(slow) >= bbRowsKeep {
					held = true
					continue
				}
				slow[k] = bbSlowCommand{T: t, Command: bbRowCommand(e.Cmd), DurationMs: float64(e.Usec) / 1000}
			}
			for _, e := range r.Latency {
				t := time.Unix(e.Unix, 0).UTC()
				k := latKey{e.Event, e.Unix}
				if !inWindow(t) || e.Last < 0 || e.Max < 0 {
					continue
				}
				cur, seen := lat[k]
				if !seen && len(lat) >= bbRowsKeep {
					held = true
					continue
				}
				if !seen {
					cur = bbLatencySpike{Event: bbRowEvent(e.Event), T: t}
				}
				cur.LastMs, cur.MaxMs = max(cur.LastMs, e.Last), max(cur.MaxMs, e.Max)
				lat[k] = cur
			}
		}
		if g := s.SQLLog; g != nil {
			for _, e := range g.Errors {
				t := e.T.UTC()
				if !inWindow(t) || !bbRowInstance.MatchString(e.Instance) || e.Count == 0 {
					continue
				}
				kind := e.Kind
				if _, known := bbSQLLogKinds[kind]; !known {
					kind = "other"
				}
				row := bbErrorLogRow{T: t, Instance: e.Instance, Kind: kind, Count: e.Count, RepeatedHour: e.RepeatedHour}
				switch kind {
				case blackbox.SQLLogKindError:
					row.Number, row.Severity, row.State = e.Number, e.Severity, e.State
				case blackbox.SQLLogKindMessage:
					if w, ok := bbSQLLogMessageWords[e.Number]; ok {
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
				} else if len(elog) >= bbRowsKeep {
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
				k := opKey{o.OpID, bbRowWord(o.Op, bbRowOps), 0}
				if o.OpID == 0 {
					k.seq = i + 1
				}
				cur := ops[k]
				if cur == nil {
					if len(ops) >= bbRowsKeep {
						held = true
						continue
					}
					cur = &bbMongoOperation{Op: k.op, FirstSeen: s.T.UTC()}
					ops[k] = cur
				}
				cur.LastSeen = s.T.UTC()
				cur.Samples++
				cur.Secs, cur.Yields = max(cur.Secs, o.Secs), max(cur.Yields, o.Yields)
				cur.Waiting = cur.Waiting || o.Waiting
				if p := bbRowWord(o.Plan, bbRowPlans); o.Plan != "" && cur.Plan == "" {
					cur.Plan = p
				}
			}
		}
	}

	out := &bbRowsAnswer{ErrorLog: []bbErrorLogRow{}, SlowCommands: []bbSlowCommand{}, LatencySpikes: []bbLatencySpike{}, MongoOperations: []bbMongoOperation{}}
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
	out.Counts = bbRowCounts{ErrorLog: len(out.ErrorLog), SlowCommands: len(out.SlowCommands), LatencySpikes: len(out.LatencySpikes), MongoOperations: len(out.MongoOperations)}
	out.Truncated = held
	if len(out.ErrorLog) > bbRowsMax {
		out.ErrorLog, out.Truncated = out.ErrorLog[:bbRowsMax], true
	}
	if len(out.SlowCommands) > bbRowsMax {
		out.SlowCommands, out.Truncated = out.SlowCommands[:bbRowsMax], true
	}
	if len(out.LatencySpikes) > bbRowsMax {
		out.LatencySpikes, out.Truncated = out.LatencySpikes[:bbRowsMax], true
	}
	if len(out.MongoOperations) > bbRowsMax {
		out.MongoOperations, out.Truncated = out.MongoOperations[:bbRowsMax], true
	}
	return out
}
