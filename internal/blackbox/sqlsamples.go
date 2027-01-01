package blackbox

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"api-audit-explorer/internal/bbsql"
)

// Reading the SQL service's samples back ("SQL charts").
//
// The SQL service writes bb-sql-<hour>.ndjson into <recordings>\sql, a folder only
// SYSTEM, Administrators and the service account may read. Unravis runs as an
// ordinary person, so it cannot open that folder. It reads the same files through
// the recorder instead: the recorder (LocalSystem) serves them on /sql/files/<name>
// behind the same read key as every other file (server.go). A folder or share
// source tries the plain file and says when the folder is locked.
//
// Only numbers, enum states and validated wait types are ever in these files (C9),
// and the reader re-checks that on the way in: a line is accepted only when it has
// a known kind, carries no field the writer's structs do not have, holds no more
// rows than its cap, and every wait type has the stored shape. A line that fails is
// counted corrupt and never charted. A line of a kind the writer records but the reader
// never serves (bbsql.NotServedKinds: qtext, the scrubbed query text) is skipped and
// counted NotServed: never decoded, never charted and never called damaged.

// SQLFileNameFor is the hourly SQL sample file that holds a sample taken at t.
func SQLFileNameFor(t time.Time) string {
	return bbsql.SamplePrefix + t.UTC().Format(bbsql.SampleHourLayout) + bbsql.SampleSuffix
}

// SQLHourOfName reads the hour a SQL sample file name stands for.
func SQLHourOfName(name string) (time.Time, bool) {
	if !strings.HasPrefix(name, bbsql.SamplePrefix) || !strings.HasSuffix(name, bbsql.SampleSuffix) {
		return time.Time{}, false
	}
	mid := name[len(bbsql.SamplePrefix) : len(name)-len(bbsql.SampleSuffix)]
	if len(mid) != len("20060102-15") {
		return time.Time{}, false
	}
	h, err := time.Parse(bbsql.SampleHourLayout, mid)
	if err != nil {
		return time.Time{}, false
	}
	// The name must round-trip: no sign, space or other form time.Parse might admit.
	if SQLFileNameFor(h) != name {
		return time.Time{}, false
	}
	return h.UTC(), true
}

// ValidSQLFileName says whether name is one of the SQL sample files, for downloads: the numbers, or the states of the checks
// (SQLStateFileNameFor). The kept query text (bb-sqlq-...) is neither.
func ValidSQLFileName(name string) bool {
	if _, ok := SQLHourOfName(name); ok {
		return true
	}
	rest, ok := strings.CutPrefix(name, bbsql.StateSamplePrefix)
	if !ok {
		return false
	}
	_, ok = SQLHourOfName(bbsql.SamplePrefix + rest)
	return ok
}

// SQLSource is a Source that can also open the SQL service's sample files.
type SQLSource interface {
	// OpenSQLFile opens one hourly SQL sample file by its name.
	OpenSQLFile(ctx context.Context, name string) (io.ReadCloser, error)
}

// Limits on one SQL read. The files are small (a busy hour is a few MB), so these
// are loose, but every one of them is a hard stop.
const (
	maxSQLLineBytes = 256 << 10
	maxSQLReadBytes = 64 << 20
	maxSQLReadLines = 150000
	maxSQLReadHours = MaxReadFiles
)

// SQLSample is one decoded line: the time, the kind and the rows of that kind. Only
// the field of the line's own kind is set. A nil payload (the sampler had nothing to
// report that tick) leaves every field empty and still counts as an observation.
type SQLSample struct {
	T         time.Time
	Kind      string
	Truncated bool
	Requests  []bbsql.Requests
	Waits     []bbsql.Waits
	// More holds the figures of the reading's second line (BL-1591). Empty in older recordings.
	More       SQLMore `json:",omitzero"`
	Schedulers *bbsql.Schedulers
	Semaphores []bbsql.Semaphores
	Tempdb     *bbsql.Tempdb
	FileStats  []bbsql.FileStats
	AG         []bbsql.AG
	// Health holds bb:deadlocks and legacy bb:health events with their
	// own event times, oldest first. A sample's T is when they were read, not when
	// they happened.
	Health []bbsql.HealthEvent
	// Waiting is the bb:waiting payload (BL-792): the tasks waiting right now, one row
	// per wait type. Locks is the bb:locks payload: lock counts by database, resource
	// type, mode and status. Numbers and engine enums only.
	Waiting []bbsql.Waiting
	// Blocking is the bb:blocking payload (BL-1172): one row per blocked task, with its position in the blocking chain (depth, head
	// and cycle) added at READ time by bbsql.ChainDepth — the recorder stores only the flat numbers, never a chain.
	Blocking []bbsql.ChainRow
	Locks    []bbsql.LockCount
	QHashes  []bbsql.QHash
	// The rest of the Everything tier (BL-792, GAP-10), numbers and engine names only. The single-row kinds are one object, the others a list.
	PendingIO *bbsql.PendingIO
	Grants    *bbsql.Grants
	Workers   *bbsql.Workers
	Trans     *bbsql.Trans
	Conns     *bbsql.Conns
	Mem       *bbsql.Mem
	MemClerks []bbsql.MemClerk
	Latches   []bbsql.Latches
	RG        []bbsql.ResourcePool
	AGDetail  []bbsql.AGDetail
	Perf      []bbsql.PerfCounter
	// Facts, FactsDB and FactsCfg are the daily facts of the instance. They are read so a recording that holds them is not called damaged;
	// the database options of FactsDB are the sqlDmv.dbOptions lines, Facts and FactsCfg are lines of sqlDmv.cpu.
	Facts *bbsql.Facts
	// The processor split, database upkeep and Agent jobs (BL-793, BL-795). An empty Suspect, JobFails or JobsRunning list is a
	// reading ("none"); a sample of another kind has nil.
	CPU         *bbsql.CPUSplit
	Backups     []bbsql.Backup
	CheckDB     []bbsql.CheckDB
	Suspect     []bbsql.SuspectPages
	JobFails    []bbsql.JobFailure
	JobsRunning []bbsql.JobRunning
	// TraceFlags are the global flags that are on (BL-795). An empty list is a reading.
	TraceFlags []bbsql.TraceFlag
	// The incident samplers (bbsql/extras_incident.go). An empty list is a reading.
	LogReuse     []bbsql.LogReuse
	ConnErrors   []bbsql.ConnError
	Exceptions   []bbsql.ExceptionCount
	VLF          []bbsql.VLF
	MemNodes     []bbsql.MemNode
	VersionStore []bbsql.VersionStore
	Replicas     []bbsql.Replica
	Spinlocks    []bbsql.Spinlock
	PlanCache    []bbsql.PlanCache
	Mirroring    []bbsql.Mirroring
	// Cluster, version store and memory evidence (bbsql/extras_cluster.go).
	Quorum       []bbsql.Quorum
	ClusterNodes []bbsql.ClusterNode
	PVS          []bbsql.PVS
	MemBrokers   []bbsql.MemBroker
	ClockHands   []bbsql.ClockHand
	// QueryStore is one visit to one database's Query Store (BL-1172): why it could not be read, or its state and heaviest plans.
	QueryStore *bbsql.QueryStore
	// Objects is the bb:qobject payload (BL-1175). The reader hands it back in SQLReadReport.Objects, never as a sample of the window.
	Objects  []bbsql.QObject
	FactsDB  []bbsql.FactsDB
	FactsCfg []bbsql.FactsCfg
}

// SQLReadReport is what one SQL read could and could not read.
type SQLReadReport struct {
	Files   int // hourly files opened
	Samples int // lines kept
	Lines   int // lines read, kept or not
	Missing int // hours with no file (the service was off, or the hour had no sample)
	Dropped int // files that could not be read for another reason
	Corrupt int // lines that did not pass the checks
	// NotServed counts lines of a kind the writer records but the reader never serves (bbsql.NotServedKinds: the scrubbed
	// query text). They are skipped on purpose and are not damage. Like the damage counts, it covers every line of the hour files
	// read for the window, not only the lines inside it.
	NotServed int
	Torn      int // files whose last line was cut
	Newer     bool
	// Locked: the folder exists but this account may not read it (a folder or share read).
	Locked bool
	// Unsupported: the source cannot give SQL files at all (a source type that has none).
	// An older recorder with no /sql route answers 404, which looks like Missing.
	Unsupported bool
	// Limited: a byte, line or hour limit stopped the read; the answer is incomplete.
	Limited bool
	// BytesRead is how many bytes of the SQL files this read took (the figure a caller's read budget counts).
	BytesRead int64
	// Kinds counts the good lines of the window per kind, the held-back extras included, so a door can say a kind was
	// recorded without keeping its samples (BL-1173). Nil when none.
	Kinds map[string]int
	// Objects are the readings of the procedure or function of each heavy statement (BL-1175), only when the kind was asked for, oldest
	// first. They are a lookup table written once an hour, so every one of the hour files read is here, also one outside the window.
	Objects []SQLSample
}

// ReadSQLSamples reads the SQL samples taken from `from` up to (not including) `to`, in
// time order. It never fails the whole read for one bad hour: the report says what was
// missing, locked, dropped or corrupt. The error is only for a cancelled read or a read
// key that was refused (those would fail every hour).
func ReadSQLSamples(ctx context.Context, src Source, from, to time.Time) ([]SQLSample, SQLReadReport, error) {
	return ReadSQLSamplesFor(ctx, src, from, to, nil)
}

// ReadSQLSamplesFor is ReadSQLSamples that also hands back the samples of the extras named in extras (kinds such as "mem" or "perfctr", see
// SQLExtraKindsOf). Every line of an extras kind is still read and checked, and a damaged one is still counted, but a sample of a kind that
// was not asked for is dropped on the spot, so a window of busy counters is never held in memory for nobody. The plain call asks for none.
func ReadSQLSamplesFor(ctx context.Context, src Source, from, to time.Time, extras map[string]bool) ([]SQLSample, SQLReadReport, error) {
	return ReadSQLSamplesLimited(ctx, src, from, to, extras, maxSQLReadBytes)
}

// ReadSQLSamplesLimited is ReadSQLSamplesFor with a lower byte limit (never above the reader's own 64 MiB). A read the lower limit stops is Limited.
func ReadSQLSamplesLimited(ctx context.Context, src Source, from, to time.Time, extras map[string]bool, maxBytes int64) ([]SQLSample, SQLReadReport, error) {
	var rep SQLReadReport
	maxBytes = min(maxBytes, maxSQLReadBytes)
	ss, ok := src.(SQLSource)
	if !ok {
		rep.Unsupported = true
		return nil, rep, nil
	}
	if !to.After(from) {
		return nil, rep, nil
	}
	release, got := acquireSlot(ctx, readAdmit)
	if !got {
		return nil, rep, readErr(ReadBusy, "Too many Blackbox reads are running at once. Try again in a moment.", ctx.Err())
	}
	defer release()

	var hours []time.Time
	for h := from.UTC().Truncate(time.Hour); h.Before(to); h = h.Add(time.Hour) {
		hours = append(hours, h)
	}
	if len(hours) > maxSQLReadHours {
		rep.Limited = true
		hours = hours[len(hours)-maxSQLReadHours:]
	}
	var out []SQLSample
	bytesLeft, linesLeft := maxBytes, maxSQLReadLines
	// Newest hour first: when a byte or line limit stops the read, the part that is missing is the START of the range
	// (the note says so), never the most recent hours. The result is sorted back into time order below.
	for i := len(hours) - 1; i >= 0; i-- {
		h := hours[i]
		if err := ctx.Err(); err != nil {
			return out, rep, readErr(ReadUnreachable, "The read was cancelled.", err)
		}
		rc, err := ss.OpenSQLFile(ctx, SQLFileNameFor(h))
		if err != nil {
			switch {
			case ctx.Err() != nil:
				return out, rep, readErr(ReadUnreachable, "The read was cancelled.", ctx.Err())
			case KindOf(err) == ReadKeyRefused || KindOf(err) == ReadThrottled:
				return out, rep, err
			case errors.Is(err, fs.ErrPermission):
				rep.Locked = true
			case KindOf(err) == ReadNotFound:
				rep.Missing++
			default:
				rep.Dropped++
			}
			continue
		}
		rep.Files++
		part, st := readSQLFileFor(rc, from, to, &bytesLeft, &linesLeft, extras)
		_ = rc.Close()
		out = append(out, part...)
		rep.Objects = append(rep.Objects, st.objects...)
		rep.Lines += st.lines
		rep.Corrupt += st.corrupt
		rep.NotServed += st.notServed
		for k, n := range st.kinds {
			if rep.Kinds == nil {
				rep.Kinds = map[string]int{}
			}
			rep.Kinds[k] += n
		}
		if st.torn {
			rep.Torn++
		}
		rep.Newer = rep.Newer || st.newer
		if st.err {
			rep.Dropped++
		}
		if st.limited {
			rep.Limited = true
			break
		}
	}
	if extras[bbsql.KindQObject] && len(hours) == 1 && len(rep.Objects) == 0 && rep.Kinds["qhash"] > 0 && !rep.Limited {
		// The window lies in one hour file, and that hour's reading may not be written yet: the table of the hour before still holds.
		if rc, err := ss.OpenSQLFile(ctx, SQLFileNameFor(hours[0].Add(-time.Hour))); err == nil {
			_, st := readSQLFileFor(rc, from, to, &bytesLeft, &linesLeft, extras)
			_ = rc.Close()
			rep.Objects = st.objects
		}
	}
	sort.SliceStable(rep.Objects, func(i, j int) bool { return rep.Objects[i].T.Before(rep.Objects[j].T) })
	sort.SliceStable(out, func(i, j int) bool { return out[i].T.Before(out[j].T) })
	rep.Samples = len(out)
	rep.BytesRead = maxBytes - bytesLeft
	return out, rep, nil
}

type sqlFileStatus struct {
	lines, corrupt       int
	notServed            int
	kinds                map[string]int
	objects              []SQLSample
	torn, newer, limited bool
	err                  bool
}

// sqlLine is the strict shape of one stored line (bbsql.SampleDoc as written).
type sqlLine struct {
	V         int             `json:"v"`
	T         time.Time       `json:"t"`
	Kind      string          `json:"kind"`
	Truncated bool            `json:"truncated"`
	Rows      json.RawMessage `json:"rows"`
}

func readSQLFile(r io.Reader, from, to time.Time, bytesLeft *int64, linesLeft *int) ([]SQLSample, sqlFileStatus) {
	return readSQLFileFor(r, from, to, bytesLeft, linesLeft, nil)
}

// sqlHeldBack says whether a kind is one of the extras that a read hands back only when it is asked for: the eleven that have chart
// lines, and the daily facts.
func sqlHeldBack(kind string) bool {
	return SQLDailyKind(kind) || SQLExtraKind(kind)
}

func readSQLFileFor(r io.Reader, from, to time.Time, bytesLeft *int64, linesLeft *int, extras map[string]bool) ([]SQLSample, sqlFileStatus) {
	var st sqlFileStatus
	var out []SQLSample
	br := bufio.NewReaderSize(r, 64<<10)
	var last *SQLSample // the reading of the line before: the recorder writes a reading and its second line in one go
	kept := false       // it is the last one of out
	for {
		line, tooLong, terminated, err := readBoundedLine(br, maxSQLLineBytes, bytesLeft)
		if len(bytes.TrimSpace(line)) > 0 || tooLong {
			*linesLeft--
			st.lines++
			before := last
			last = nil
			if tooLong {
				st.corrupt++
			} else {
				s, res := decodeSQLLine(line)
				switch res {
				case sqlLineOK:
					last, kept = &s, false
					if s.Kind == bbsql.KindQObject && extras[s.Kind] {
						st.objects = append(st.objects, s)
					}
					if !s.T.Before(from) && s.T.Before(to) {
						if st.kinds == nil {
							st.kinds = map[string]int{}
						}
						st.kinds[s.Kind]++
						if s.Kind != bbsql.KindQObject && (!sqlHeldBack(s.Kind) || extras[s.Kind]) {
							out = append(out, s)
							kept = true
						}
					}
				case sqlLineMore:
					if before != nil && !addSQLMore(before, s) {
						st.corrupt++
						break
					}
					if before != nil && kept {
						out[len(out)-1].More = before.More
					}
					*linesLeft++ // part of the reading before it, or of one that was already counted as damaged
					st.lines--
				case sqlLineNewer:
					st.newer = true
				case sqlLineNotServed:
					st.notServed++
				default:
					if !terminated {
						st.torn = true // no newline ended it: the writer was in the middle of this line
					} else {
						st.corrupt++
					}
				}
			}
		}
		if *bytesLeft < 0 || *linesLeft < 0 {
			st.limited = true
			return out, st
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				st.err = true
			}
			return out, st
		}
	}
}

// readBoundedLine reads one line of at most max bytes and takes the bytes it reads off *left.
// A longer line is read to its end without keeping it and reported tooLong. The line has no
// trailing newline; terminated says a newline ended it (a last line with none is the one the
// writer may still be writing). err is io.EOF at the end of the data. It stops at once when
// *left goes negative, so one endless line cannot be read to its end.
func readBoundedLine(br *bufio.Reader, max int, left *int64) (line []byte, tooLong, terminated bool, err error) {
	var buf []byte
	for {
		chunk, rerr := br.ReadSlice('\n')
		*left -= int64(len(chunk))
		if rerr == nil {
			terminated = true
			chunk = bytes.TrimSuffix(chunk, []byte("\n"))
			chunk = bytes.TrimSuffix(chunk, []byte("\r"))
		}
		if !tooLong {
			if len(buf)+len(chunk) > max {
				tooLong = true
				buf = nil
			} else {
				buf = append(buf, chunk...)
			}
		}
		switch {
		case rerr == nil:
			return buf, tooLong, true, nil
		case errors.Is(rerr, bufio.ErrBufferFull):
			if *left < 0 {
				return buf, tooLong, false, nil
			}
			continue
		default:
			return buf, tooLong, false, rerr
		}
	}
}

type sqlLineResult int

const (
	sqlLineBad sqlLineResult = iota
	sqlLineOK
	sqlLineNewer
	// sqlLineNotServed: a well-formed line of a kind the reader skips on purpose (bbsql.NotServedKinds).
	sqlLineNotServed
	// sqlLineMore: the second line of a reading (sqlmore.go).
	sqlLineMore
)

func strictJSON(b []byte, v any) bool {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil {
		return false
	}
	_, err := dec.Token() // exactly one value
	return err == io.EOF
}

// decodeSQLLine checks one line against everything the writer guarantees.
func decodeSQLLine(b []byte) (SQLSample, sqlLineResult) {
	// The version is read loosely first: a newer writer may add fields the strict decode below refuses, and that is "newer", not "damaged".
	var head struct {
		V int `json:"v"`
	}
	if json.Unmarshal(b, &head) == nil && head.V > 1 {
		if head.V == bbsql.MoreVersion {
			return decodeSQLMore(b)
		}
		return SQLSample{}, sqlLineNewer
	}
	var l sqlLine
	if !strictJSON(b, &l) {
		return SQLSample{}, sqlLineBad
	}
	if _, skip := bbsql.NotServedKinds[l.Kind]; skip && l.V == 1 && !l.T.IsZero() {
		return SQLSample{}, sqlLineNotServed // never decoded: its rows are statement text
	}
	limit, known := bbsql.SampleKinds[l.Kind]
	if l.V != 1 || !known || l.T.IsZero() {
		return SQLSample{}, sqlLineBad
	}
	s := SQLSample{T: l.T.UTC(), Kind: l.Kind, Truncated: l.Truncated}
	rows := bytes.TrimSpace(l.Rows)
	if len(rows) == 0 || bytes.Equal(rows, []byte("null")) {
		return s, sqlLineOK // the sampler had nothing to say this tick
	}
	dec, have := sqlKindDecoders[l.Kind]
	if !have || !dec(rows, limit, &s) {
		return SQLSample{}, sqlLineBad
	}
	return s, sqlLineOK
}

// sqlKindDecoder strictly decodes the rows of one kind into its SQLSample field and says
// whether they passed every check the writer guarantees (unknown field, trailing value,
// more rows than the cap, a value outside the writer's own enum or shape).
type sqlKindDecoder func(rows []byte, limit int, s *SQLSample) bool

// decodeArrayRows is the shared decoder of every kind whose rows are an array: strict JSON,
// at most limit rows, and every row accepted by valid (nil accepts any row).
func decodeArrayRows[T any](rows []byte, limit int, dst *[]T, valid func(T) bool) bool {
	var v []T
	if !strictJSON(rows, &v) || len(v) > limit {
		return false
	}
	if valid != nil {
		for _, r := range v {
			if !valid(r) {
				return false
			}
		}
	}
	*dst = v
	return true
}

// decodeObjectRow is the shared decoder of every single-row kind: one strict JSON object,
// never a one-element array, accepted by valid (nil accepts any row).
func decodeObjectRow[T any](rows []byte, dst **T, valid func(T) bool) bool {
	var v T
	if !strictJSON(rows, &v) || (valid != nil && !valid(v)) {
		return false
	}
	*dst = &v
	return true
}

// sqlKindDecoders has one decoder per kind the reader accepts. A kind in bbsql.SampleKinds
// with no entry here is a corrupt line; TestEveryExtraKindHasAReader keeps the two tables
// and the writer's extra registry in step.
var sqlKindDecoders = map[string]sqlKindDecoder{
	"requests": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayRows(rows, limit, &s.Requests, bbsql.ValidRequests)
	},
	"waits": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayRows(rows, limit, &s.Waits, func(r bbsql.Waits) bool { return bbsql.ValidWaitType(r.WaitType) })
	},
	"schedulers": func(rows []byte, _ int, s *SQLSample) bool { return decodeObjectRow(rows, &s.Schedulers, nil) },
	"semaphores": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayRows(rows, limit, &s.Semaphores, nil)
	},
	"tempdb": func(rows []byte, _ int, s *SQLSample) bool { return decodeObjectRow(rows, &s.Tempdb, nil) },
	"filestats": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayRows(rows, limit, &s.FileStats, nil)
	},
	"ag": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayRows(rows, limit, &s.AG, func(r bbsql.AG) bool { return bbsql.ValidSyncState(r.SyncState) })
	},
	"health": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayRows(rows, limit, &s.Health, bbsql.ValidHealthEvent)
	},
	"deadlocks": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayRows(rows, limit, &s.Health, func(e bbsql.HealthEvent) bool {
			return e.Kind == bbsql.HealthDeadlock && bbsql.ValidHealthEvent(e)
		})
	},
	"qhash": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayRows(rows, limit, &s.QHashes, bbsql.ValidQHash)
	},
	"waiting": func(rows []byte, limit int, s *SQLSample) bool {
		return everyRowHasExactly(rows, "waitType", "wtTasks", "wtMaxMs", "wtBlocked", "wtBlockers", "wtMaxBlockMs") &&
			decodeArrayRows(rows, limit, &s.Waiting, bbsql.ValidWaiting)
	},
	"blocking": func(rows []byte, limit int, s *SQLSample) bool {
		var raw []bbsql.Blocking
		if !decodeArrayRows(rows, limit, &raw, bbsql.ValidBlocking) {
			return false
		}
		s.Blocking = bbsql.ChainDepth(raw) // computed at read time; never stored by the writer
		return true
	},
	"locks": func(rows []byte, limit int, s *SQLSample) bool {
		return everyRowHasExactly(rows, "lockDb", "lockType", "lockMode", "lockStatus", "lockCount") &&
			decodeArrayRows(rows, limit, &s.Locks, bbsql.ValidLockCount)
	},
	"pendingio": func(rows []byte, _ int, s *SQLSample) bool {
		return decodeObjectKind(rows, &s.PendingIO, bbsql.ValidPendingIO)
	},
	"grants": func(rows []byte, _ int, s *SQLSample) bool {
		return decodeObjectKind(rows, &s.Grants, bbsql.ValidGrants)
	},
	"workers": func(rows []byte, _ int, s *SQLSample) bool {
		return decodeObjectKind(rows, &s.Workers, bbsql.ValidWorkers)
	},
	"trans": func(rows []byte, _ int, s *SQLSample) bool { return decodeObjectKind(rows, &s.Trans, bbsql.ValidTrans) },
	"conns": func(rows []byte, _ int, s *SQLSample) bool { return decodeObjectKind(rows, &s.Conns, bbsql.ValidConns) },
	"mem":   func(rows []byte, _ int, s *SQLSample) bool { return decodeObjectKind(rows, &s.Mem, bbsql.ValidMem) },
	"memclerks": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.MemClerks, bbsql.ValidMemClerk)
	},
	"latches": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.Latches, bbsql.ValidLatches)
	},
	"rg": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.RG, bbsql.ValidResourcePool)
	},
	"agdetail": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.AGDetail, bbsql.ValidAGDetail)
	},
	"perfctr": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.Perf, bbsql.ValidPerfCounter)
	},
	"facts": func(rows []byte, _ int, s *SQLSample) bool { return decodeObjectKind(rows, &s.Facts, bbsql.ValidFacts) },
	"factsdb": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.FactsDB, bbsql.ValidFactsDB)
	},
	"factscfg": func(rows []byte, limit int, s *SQLSample) bool { return decodeArrayKind(rows, limit, &s.FactsCfg, nil) },
	"cpusplit": func(rows []byte, _ int, s *SQLSample) bool { return decodeObjectRow(rows, &s.CPU, bbsql.ValidCPUSplit) },
	"backups": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayRows(rows, limit, &s.Backups, bbsql.ValidBackup)
	},
	"checkdb": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayRows(rows, limit, &s.CheckDB, bbsql.ValidCheckDB)
	},
	"suspect": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.Suspect, bbsql.ValidSuspect)
	},
	"jobfails": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.JobFails, bbsql.ValidJobFailure)
	},
	"traceflags": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.TraceFlags, bbsql.ValidTraceFlag)
	},
	"quorum": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.Quorum, bbsql.ValidQuorum)
	},
	"clusternodes": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.ClusterNodes, bbsql.ValidClusterNode)
	},
	"pvs": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.PVS, bbsql.ValidPVS)
	},
	"membrokers": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.MemBrokers, bbsql.ValidMemBroker)
	},
	"clockhands": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.ClockHands, bbsql.ValidClockHand)
	},
	"logreuse": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.LogReuse, bbsql.ValidLogReuse)
	},
	"connerrors": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.ConnErrors, bbsql.ValidConnError)
	},
	"exceptions": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.Exceptions, bbsql.ValidException)
	},
	"vlf": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.VLF, bbsql.ValidVLF)
	},
	"memnodes": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.MemNodes, bbsql.ValidMemNode)
	},
	"versionstore": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.VersionStore, bbsql.ValidVersionStore)
	},
	"replica": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.Replicas, bbsql.ValidReplica)
	},
	"spinlocks": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.Spinlocks, bbsql.ValidSpinlock)
	},
	"plancache": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.PlanCache, bbsql.ValidPlanCache)
	},
	"mirroring": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.Mirroring, bbsql.ValidMirroring)
	},
	"jobsrunning": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.JobsRunning, bbsql.ValidJobRunning)
	},
	"qobject": func(rows []byte, limit int, s *SQLSample) bool {
		return decodeArrayKind(rows, limit, &s.Objects, bbsql.ValidQObject)
	},
	"querystore": func(rows []byte, _ int, s *SQLSample) bool {
		var in struct {
			Plans json.RawMessage `json:"qsPlans"`
		}
		if json.Unmarshal(rows, &in) != nil || (in.Plans != nil && !hasExactKeys[bbsql.QueryStorePlan](in.Plans, true)) {
			return false
		}
		return decodeObjectKind(rows, &s.QueryStore, bbsql.ValidQueryStore)
	},
}

// decodeObjectKind is decodeObjectRow for a kind whose object must carry exactly the keys of its struct: every key spelled exactly, none
// null, none missing (a key tagged omitempty may be absent). The writer emits every column, so a row with a field missing was damaged or
// edited, and must never be read back as a zero. (encoding/json alone matches key names without regard to case and leaves an absent
// number at 0.)
func decodeObjectKind[T any](rows []byte, dst **T, valid func(T) bool) bool {
	return hasExactKeys[T](rows, false) && decodeObjectRow(rows, dst, valid)
}

// decodeArrayKind is decodeArrayRows with the same exact-key rule for every row.
func decodeArrayKind[T any](rows []byte, limit int, dst *[]T, valid func(T) bool) bool {
	return hasExactKeys[T](rows, true) && decodeArrayRows(rows, limit, dst, valid)
}

// jsonKeyCache holds, per payload struct, the keys the writer must write and every key it may write. Both are worked out once per type (R-20:
// the reflection over the struct tags and the set of allowed keys are not rebuilt for every line read).
var jsonKeyCache sync.Map // reflect.Type -> *writerKeys

// writerKeys is the key set of one payload struct: required lists the keys without omitempty, allowed holds every key of the struct.
type writerKeys struct {
	required []string
	allowed  map[string]bool
}

// structJSONKeys gives the JSON keys of a struct from its tags: those without omitempty are required, those with it may be absent.
func structJSONKeys(t reflect.Type) *writerKeys {
	if v, ok := jsonKeyCache.Load(t); ok {
		return v.(*writerKeys)
	}
	k := &writerKeys{allowed: map[string]bool{}}
	for i := 0; i < t.NumField(); i++ {
		tag := t.Field(i).Tag.Get("json")
		name, opts, _ := strings.Cut(tag, ",")
		if name == "" || name == "-" {
			continue
		}
		k.allowed[name] = true
		if !strings.Contains(opts, "omitempty") {
			k.required = append(k.required, name)
		}
	}
	v, _ := jsonKeyCache.LoadOrStore(t, k)
	return v.(*writerKeys)
}

// hasExactKeys says whether rows (a JSON array of objects, or one object) carries for T every required key, only keys of T, and no null.
func hasExactKeys[T any](rows []byte, array bool) bool {
	keys := structJSONKeys(reflect.TypeOf((*T)(nil)).Elem())
	required, allowed := keys.required, keys.allowed
	check := func(m map[string]json.RawMessage) bool {
		for _, k := range required {
			if _, ok := m[k]; !ok {
				return false
			}
		}
		for k, raw := range m {
			if !allowed[k] || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
				return false
			}
		}
		return true
	}
	if !array {
		var m map[string]json.RawMessage
		return json.Unmarshal(rows, &m) == nil && m != nil && check(m)
	}
	var v []map[string]json.RawMessage
	if json.Unmarshal(rows, &v) != nil {
		return false
	}
	for _, m := range v {
		if m == nil || !check(m) {
			return false
		}
	}
	return true
}

// everyRowHasExactly says whether every row of a JSON array carries exactly the named keys (spelled
// exactly, none null). The writer emits every column of a row, so a row with a field missing was
// damaged or edited, and must never be read back as a zero. (encoding/json alone would match key
// names case-insensitively and leave an absent number at 0.)
func everyRowHasExactly(rows []byte, keys ...string) bool {
	var v []map[string]json.RawMessage
	if json.Unmarshal(rows, &v) != nil {
		return false
	}
	for _, r := range v {
		if len(r) != len(keys) {
			return false
		}
		for _, k := range keys {
			if raw, ok := r[k]; !ok || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
				return false
			}
		}
	}
	return true
}

// OpenSQLFile opens sql/<name> inside the recordings folder as a plain file (the same
// containment rules as a recording file). A folder this account may not read comes back as
// an error that satisfies errors.Is(err, fs.ErrPermission), which ReadSQLSamples reports as Locked.
func (s *FolderSource) OpenSQLFile(ctx context.Context, name string) (io.ReadCloser, error) {
	if !ValidSQLFileName(name) {
		return nil, readErr(ReadBadData, "That is not a SQL sample file name.", nil)
	}
	da, ok := s.Access.(DirAccess)
	if !ok {
		// A test access or another file system: it has no SQL folder to offer.
		return nil, readErr(ReadNotFound, "No SQL samples are in that "+s.place()+".", fs.ErrNotExist)
	}
	sub := DirAccess{Dir: filepath.Join(da.Dir, SQLDataSubdir), Trusted: da.Trusted, OpenFile: da.OpenFile}
	f, err := openFileCtx(ctx, sub, name, s.sourceSlots())
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return nil, readErr(ReadUnreachable, "The SQL samples are locked to administrators on this "+s.place()+". Read this Blackbox by its address to see them.", err)
		}
		return nil, s.classifyFile(err, name)
	}
	return f, nil
}

// OpenSQLFile opens /sql/files/<name>.
func (s *HTTPSource) OpenSQLFile(ctx context.Context, name string) (io.ReadCloser, error) {
	if !ValidSQLFileName(name) {
		return nil, readErr(ReadBadData, "That is not a SQL sample file name.", nil)
	}
	rc, _, rerr := s.open(ctx, "/sql/files/"+name)
	if rerr != nil {
		return nil, rerr
	}
	return rc, nil
}
