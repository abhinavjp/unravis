// extras_incident.go: ten incident samplers (BL ids in docs/BACKLOG.md): why a log is not reused, connection and exception errors
// from the engine's ring buffers, virtual log files, processor nodes, version store per database, availability replica states,
// spinlocks, plan cache shape and database mirroring.
//
// Every one reads a documented dynamic management view or catalog view inside the C8 ceiling (VIEW SERVER STATE, VIEW ANY DATABASE).
// Numbers, database numbers and engine-defined names only: no database, replica or login names, no addresses, no statement text.
// The ring buffers hold XML; only the record type and the error number are taken from it, in SQL.
package bbsql

import (
	"errors"
	"reflect"
	"regexp"
	"sort"
	"time"
)

const (
	logReuseKind, connErrorsKind, exceptionsKind, vlfKind, memNodesKind        = "logreuse", "connerrors", "exceptions", "vlf", "memnodes"
	versionStoreKind, replicaKind, spinlocksKind, planCacheKind, mirroringKind = "versionstore", "replica", "spinlocks", "plancache", "mirroring"
)

// Row caps. Each statement asks for one row more, so a cut reading is marked.
const (
	CapLogReuse     = 64
	CapConnRecords  = 200 // ring records read; CapConnErrors is the most (type, error) groups one line keeps
	CapExcRecords   = 256
	CapConnErrors   = 32
	CapExceptions   = 32
	CapVLF          = 64
	CapMemNodes     = 65
	CapVersionStore = 64
	CapReplica      = 16
	CapSpinRead     = 64
	CapSpinlocks    = 20
	CapPlanCache    = 16
	CapMirroring    = 64
)

const stmtLogReuse = setPrefix + `SELECT TOP 65 database_id AS lr_db, log_reuse_wait AS lr_wait
FROM sys.databases
WHERE log_reuse_wait <> 0
ORDER BY log_reuse_wait DESC, database_id /* unravis:bb:logreuse */`

const stmtConnErrors = setPrefix + `SELECT TOP 201 timestamp AS ring_ts,
  CAST(record AS xml).value(N'(/Record/ConnectivityTraceRecord/RecordType)[1]', N'nvarchar(60)') AS ring_type,
  CAST(record AS xml).value(N'(/Record/ConnectivityTraceRecord/SniConsumerError)[1]', N'int') AS ring_error
FROM sys.dm_os_ring_buffers
WHERE ring_buffer_type = N'RING_BUFFER_CONNECTIVITY'
ORDER BY timestamp DESC /* unravis:bb:connerrors */`

const stmtExceptions = setPrefix + `SELECT TOP 257 timestamp AS ring_ts,
  CAST(record AS xml).value(N'(/Record/Exception/Error)[1]', N'int') AS ring_error
FROM sys.dm_os_ring_buffers
WHERE ring_buffer_type = N'RING_BUFFER_EXCEPTION'
ORDER BY timestamp DESC /* unravis:bb:exceptions */`

const stmtVLF = setPrefix + `SELECT TOP 65 d.database_id AS vlf_db, COUNT(*) AS vlf_count, ISNULL(SUM(CAST(li.vlf_active AS int)), 0) AS vlf_active
FROM sys.databases AS d CROSS APPLY sys.dm_db_log_info(d.database_id) AS li
WHERE d.state = 0
GROUP BY d.database_id
ORDER BY COUNT(*) DESC /* unravis:bb:vlf */`

const stmtMemNodes = setPrefix + `SELECT TOP 66 node_id, node_state_desc, online_scheduler_count, memory_node_id
FROM sys.dm_os_nodes
ORDER BY node_id /* unravis:bb:memnodes */`

const stmtVersionStore = setPrefix + `SELECT TOP 65 database_id AS vs_db, reserved_space_kb
FROM sys.dm_tran_version_store_space_usage
ORDER BY reserved_space_kb DESC /* unravis:bb:versionstore */`

const stmtReplica = setPrefix + `SELECT TOP 17 CAST(is_local AS tinyint) AS is_local, role, operational_state, connected_state, synchronization_health, last_connect_error_number
FROM sys.dm_hadr_availability_replica_states
ORDER BY is_local DESC, role /* unravis:bb:replica */`

const stmtSpinlocks = setPrefix + `SELECT TOP 65 name AS spin_name, collisions, spins, backoffs
FROM sys.dm_os_spinlock_stats
WHERE collisions > 0
ORDER BY spins DESC /* unravis:bb:spinlocks */`

const stmtPlanCache = setPrefix + `SELECT TOP 17 objtype, COUNT(*) AS pc_plans, SUM(CAST(size_in_bytes AS bigint)) AS pc_bytes,
  SUM(CASE WHEN usecounts = 1 THEN 1 ELSE 0 END) AS pc_single,
  SUM(CASE WHEN usecounts = 1 THEN CAST(size_in_bytes AS bigint) ELSE 0 END) AS pc_single_bytes
FROM sys.dm_exec_cached_plans
GROUP BY objtype
ORDER BY objtype /* unravis:bb:plancache */`

const stmtMirroring = setPrefix + `SELECT TOP 65 database_id AS mr_db, mirroring_state, mirroring_role, mirroring_safety_level
FROM sys.database_mirroring
WHERE mirroring_guid IS NOT NULL
ORDER BY database_id /* unravis:bb:mirroring */`

var errIncidentShape = errors.New("bbsql: invalid incident row")

// LogReuse says why one database's log cannot be reused (sys.databases.log_reuse_wait, a code).
type LogReuse struct {
	DatabaseID uint32 `json:"lrDb"`
	Wait       uint8  `json:"lrWait"`
}

// ringRaw is one ring buffer record: its time, the record type (connectivity only) and the error number.
type ringRaw struct {
	TS    int64   `json:"ringTs"`
	Type  *string `json:"ringType"`
	Error *int64  `json:"ringError"`
}

// ConnError counts the new connectivity records of one type and error number since the reading before (error 0: none given).
type ConnError struct {
	Type  string `json:"ceType"`
	Error int64  `json:"ceError"`
	Count uint32 `json:"ceCount"`
}

// ExceptionCount counts the new exceptions of one error number since the reading before.
type ExceptionCount struct {
	Error int64  `json:"exError"`
	Count uint32 `json:"exCount"`
}

// VLF is one database's virtual log file count.
type VLF struct {
	DatabaseID uint32 `json:"vlfDb"`
	Count      uint32 `json:"vlfCount"`
	Active     uint32 `json:"vlfActive"`
}

// MemNode is one processor node of the instance.
type MemNode struct {
	Node       uint32 `json:"nodeId"`
	State      string `json:"nodeState"`
	Schedulers uint32 `json:"nodeSchedulers"`
	MemoryNode uint32 `json:"nodeMemory"`
}

// VersionStore is the tempdb space one database's row versions reserve.
type VersionStore struct {
	DatabaseID uint32 `json:"vsDb"`
	ReservedKb uint64 `json:"vsKb"`
}

// Replica is one availability replica as this server sees it, without its name or id.
type Replica struct {
	Local       uint8  `json:"rpLocal"`
	Role        *uint8 `json:"rpRole,omitempty"`
	Operational *uint8 `json:"rpOperational,omitempty"`
	Connected   *uint8 `json:"rpConnected,omitempty"`
	Health      *uint8 `json:"rpHealth,omitempty"`
	LastError   *int64 `json:"rpLastError,omitempty"`
}

type spinRaw struct {
	Name       string `json:"spinName"`
	Collisions uint64 `json:"spinCollisionsCum"`
	Spins      uint64 `json:"spinSpinsCum"`
	Backoffs   uint64 `json:"spinBackoffsCum"`
}

// Spinlock is one spinlock type's activity since the reading before.
type Spinlock struct {
	Name       string `json:"spinName"`
	Collisions uint64 `json:"spinCollisions"`
	Spins      uint64 `json:"spinSpins"`
	Backoffs   uint64 `json:"spinBackoffs"`
}

// PlanCache is the plan cache of one object type.
type PlanCache struct {
	Type        string `json:"pcType"`
	Plans       uint64 `json:"pcPlans"`
	Bytes       uint64 `json:"pcBytes"`
	Single      uint64 `json:"pcSingle"`
	SingleBytes uint64 `json:"pcSingleBytes"`
}

// Mirroring is one mirrored database.
type Mirroring struct {
	DatabaseID uint32 `json:"mrDb"`
	State      *uint8 `json:"mrState,omitempty"`
	Role       *uint8 `json:"mrRole,omitempty"`
	Safety     *uint8 `json:"mrSafety,omitempty"`
}

var (
	ringTypeRe  = regexp.MustCompile("^[A-Za-z]{1,40}$")
	nodeStateRe = regexp.MustCompile("^[A-Z_ ]{1,60}$")
	spinNameRe  = regexp.MustCompile("^[A-Za-z0-9_]{1,80}$")
	// planTypeRe is the fixed set of sys.dm_exec_cached_plans objtype values.
	planTypeRe = regexp.MustCompile("^(Proc|Prepared|Adhoc|ReplProc|Trigger|View|Default|UsrTab|SysTab|Check|Rule)$")
)

// The row checks the reader applies too.
func ValidLogReuse(r LogReuse) bool         { return r.DatabaseID >= 1 && r.Wait >= 1 }
func ValidConnError(r ConnError) bool       { return ringTypeRe.MatchString(r.Type) && r.Count >= 1 }
func ValidException(r ExceptionCount) bool  { return r.Error >= 0 && r.Count >= 1 }
func ValidVLF(r VLF) bool                   { return r.DatabaseID >= 1 && r.Active <= r.Count }
func ValidMemNode(r MemNode) bool           { return nodeStateRe.MatchString(r.State) }
func ValidVersionStore(r VersionStore) bool { return r.DatabaseID >= 1 }
func ValidReplica(r Replica) bool           { return r.Local <= 1 }
func ValidSpinlock(r Spinlock) bool         { return spinNameRe.MatchString(r.Name) }
func ValidPlanCache(r PlanCache) bool {
	return planTypeRe.MatchString(r.Type) && r.Single <= r.Plans && r.SingleBytes <= r.Bytes
}
func ValidMirroring(r Mirroring) bool { return r.DatabaseID >= 1 }

// listSampler decodes a plain list reading: every row is checked and an empty list is a reading (nothing to report).
type listSampler[T any] struct {
	id, kind string
	every    time.Duration
	rowCap   int
	valid    func(T) bool
}

func (s listSampler[T]) ID() string              { return s.id }
func (s listSampler[T]) Kind() string            { return s.kind }
func (s listSampler[T]) Interval() time.Duration { return s.every }

func (s listSampler[T]) Decode(rows []Row) (any, bool, error) {
	out := []T{}
	truncated, err := decodeRows(rows, &out, s.rowCap)
	if err != nil {
		return nil, false, err
	}
	for _, r := range out {
		if !s.valid(r) {
			return nil, false, errIncidentShape
		}
	}
	return out, truncated, nil
}

// ringSampler counts the ring buffer records newer than the newest one of the reading before. The first reading after start or a
// restart of the server only sets that mark. A full buffer whose every row is new has wrapped, and is marked truncated.
type ringSampler struct {
	id, kind      string
	rowCap, keep  int
	connectivity  bool
	obs           Observation
	seen          bool
	last          int64
	baselineEpoch uint64
}

func (s *ringSampler) ID() string              { return s.id }
func (s *ringSampler) Kind() string            { return s.kind }
func (s *ringSampler) Interval() time.Duration { return DemotedInterval }
func (s *ringSampler) Observe(o Observation)   { s.obs = o }

func (s *ringSampler) Decode(rows []Row) (any, bool, error) {
	var cur []ringRaw
	truncated, err := decodeRows(rows, &cur, s.rowCap)
	if err != nil {
		return nil, false, err
	}
	first := !s.seen || s.baselineEpoch != s.obs.Epoch
	mark, newest := s.last, int64(0)
	if first {
		mark = 0
	}
	type group struct {
		typ string
		num int64
	}
	counts := map[group]uint32{}
	fresh := 0
	for _, r := range cur {
		newest = max(newest, r.TS)
		if first || r.TS <= mark {
			continue
		}
		fresh++
		g := group{}
		if r.Error != nil {
			g.num = *r.Error
		}
		if s.connectivity {
			if r.Type == nil || !ringTypeRe.MatchString(*r.Type) {
				continue
			}
			g.typ = *r.Type
		}
		counts[g]++
	}
	s.seen, s.baselineEpoch = true, s.obs.Epoch
	s.last = max(newest, mark)
	if first {
		return nil, false, nil
	}
	keys := make([]group, 0, len(counts))
	for g := range counts {
		keys = append(keys, g)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if counts[a] != counts[b] {
			return counts[a] > counts[b]
		}
		if a.num != b.num {
			return a.num < b.num
		}
		return a.typ < b.typ
	})
	cut := truncated && fresh == len(cur)
	if len(keys) > s.keep {
		keys, cut = keys[:s.keep], true
	}
	if s.connectivity {
		out := make([]ConnError, 0, len(keys))
		for _, g := range keys {
			out = append(out, ConnError{Type: g.typ, Error: g.num, Count: counts[g]})
		}
		return out, cut, nil
	}
	out := make([]ExceptionCount, 0, len(keys))
	for _, g := range keys {
		out = append(out, ExceptionCount{Error: g.num, Count: counts[g]})
	}
	return out, cut, nil
}

// spinSampler gives per-interval deltas by the bb:latches rules.
type spinSampler struct {
	prev          map[string]spinRaw
	obs           Observation
	baselineEpoch uint64
}

func (spinSampler) ID() string               { return "bb:spinlocks" }
func (spinSampler) Kind() string             { return spinlocksKind }
func (spinSampler) Interval() time.Duration  { return DemotedInterval }
func (s *spinSampler) Observe(o Observation) { s.obs = o }

func (s *spinSampler) Decode(rows []Row) (any, bool, error) {
	var cur []spinRaw
	truncated, err := decodeRows(rows, &cur, CapSpinRead)
	if err != nil {
		return nil, false, err
	}
	first := s.prev == nil || s.baselineEpoch != s.obs.Epoch
	next := make(map[string]spinRaw, len(cur))
	out := []Spinlock{}
	for _, r := range cur {
		// An engine name outside the plain shape (some carry spaces or colons) is left out rather than failing the reading.
		if !spinNameRe.MatchString(r.Name) {
			continue
		}
		next[r.Name] = r
		p, ok := s.prev[r.Name]
		if first || !ok || r.Collisions < p.Collisions || r.Spins < p.Spins || r.Backoffs < p.Backoffs {
			continue
		}
		d := Spinlock{Name: r.Name, Collisions: r.Collisions - p.Collisions, Spins: r.Spins - p.Spins, Backoffs: r.Backoffs - p.Backoffs}
		if d.Collisions != 0 || d.Spins != 0 || d.Backoffs != 0 {
			out = append(out, d)
		}
	}
	s.prev, s.baselineEpoch = next, s.obs.Epoch
	if len(out) == 0 {
		return nil, false, nil
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Spins != out[j].Spins {
			return out[i].Spins > out[j].Spins
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > CapSpinlocks {
		out = out[:CapSpinlocks]
	}
	// Only the busiest are kept, so the line is never a total: truncated says the read itself was cut.
	return out, truncated, nil
}

func registerList[T any](s listSampler[T], text, source string, keys []string, optional ...string) {
	registerExtraStatement(s.id, text, s.rowCap, source)
	registerExtraRowSpec(reflectTypeOf[T](), specWith(optional, keys...))
	// completeness: api-only read back through blackbox series --group sqlDmv.errors and sqlDmv.internals (CLI, MCP, Code mode)
	RegisterExtraFactory(TierEverything, func() Sampler { c := s; return &c })
}

func init() {
	registerExtraColumns(map[string]string{
		"lr_db": "lrDb", "lr_wait": "lrWait",
		"ring_ts": "ringTs", "ring_type": "ringType", "ring_error": "ringError",
		"vlf_db": "vlfDb", "vlf_count": "vlfCount", "vlf_active": "vlfActive",
		"node_id": "nodeId", "node_state_desc": "nodeState", "online_scheduler_count": "nodeSchedulers", "memory_node_id": "nodeMemory",
		"vs_db": "vsDb", "reserved_space_kb": "vsKb",
		"is_local": "rpLocal", "role": "rpRole", "operational_state": "rpOperational", "connected_state": "rpConnected",
		"synchronization_health": "rpHealth", "last_connect_error_number": "rpLastError",
		"spin_name": "spinName", "collisions": "spinCollisionsCum", "spins": "spinSpinsCum", "backoffs": "spinBackoffsCum",
		"objtype": "pcType", "pc_plans": "pcPlans", "pc_bytes": "pcBytes", "pc_single": "pcSingle", "pc_single_bytes": "pcSingleBytes",
		"mr_db": "mrDb", "mirroring_state": "mrState", "mirroring_role": "mrRole", "mirroring_safety_level": "mrSafety",
	})
	registerList(listSampler[LogReuse]{"bb:logreuse", logReuseKind, DemotedInterval, CapLogReuse, ValidLogReuse},
		stmtLogReuse, "sys.databases", []string{"lrDb", "lrWait"})
	registerList(listSampler[VLF]{"bb:vlf", vlfKind, ExtraEveryHr, CapVLF, ValidVLF},
		stmtVLF, "sys.databases AS d CROSS APPLY sys.dm_db_log_info(d.database_id) AS li", []string{"vlfDb", "vlfCount", "vlfActive"})
	registerList(listSampler[MemNode]{"bb:memnodes", memNodesKind, DemotedInterval, CapMemNodes, ValidMemNode},
		stmtMemNodes, "sys.dm_os_nodes", []string{"nodeId", "nodeState", "nodeSchedulers", "nodeMemory"})
	registerList(listSampler[VersionStore]{"bb:versionstore", versionStoreKind, DemotedInterval, CapVersionStore, ValidVersionStore},
		stmtVersionStore, "sys.dm_tran_version_store_space_usage", []string{"vsDb", "vsKb"})
	registerList(listSampler[Replica]{"bb:replica", replicaKind, DemotedInterval, CapReplica, ValidReplica},
		stmtReplica, "sys.dm_hadr_availability_replica_states", []string{"rpLocal"},
		"rpRole", "rpOperational", "rpConnected", "rpHealth", "rpLastError")
	registerList(listSampler[PlanCache]{"bb:plancache", planCacheKind, ExtraEvery5m, CapPlanCache, ValidPlanCache},
		stmtPlanCache, "sys.dm_exec_cached_plans", []string{"pcType", "pcPlans", "pcBytes", "pcSingle", "pcSingleBytes"})
	registerList(listSampler[Mirroring]{"bb:mirroring", mirroringKind, DemotedInterval, CapMirroring, ValidMirroring},
		stmtMirroring, "sys.database_mirroring", []string{"mrDb"}, "mrState", "mrRole", "mrSafety")

	registerExtraStatement("bb:connerrors", stmtConnErrors, CapConnRecords, "sys.dm_os_ring_buffers")
	registerExtraStatement("bb:exceptions", stmtExceptions, CapExcRecords, "sys.dm_os_ring_buffers")
	registerExtraStatement("bb:spinlocks", stmtSpinlocks, CapSpinRead, "sys.dm_os_spinlock_stats")
	registerExtraRowSpec(reflect.TypeOf(ringRaw{}), specWith([]string{"ringType", "ringError"}, "ringTs"))
	registerExtraRowSpec(reflect.TypeOf(spinRaw{}), specAll("spinName", "spinCollisionsCum", "spinSpinsCum", "spinBackoffsCum"))
	// completeness: api-only read back through blackbox series --group sqlDmv.errors (CLI, MCP, Code mode)
	RegisterExtraFactory(TierEverything, func() Sampler {
		return &ringSampler{id: "bb:connerrors", kind: connErrorsKind, rowCap: CapConnRecords, keep: CapConnErrors, connectivity: true}
	})
	// completeness: api-only read back through blackbox series --group sqlDmv.errors (CLI, MCP, Code mode)
	RegisterExtraFactory(TierEverything, func() Sampler {
		return &ringSampler{id: "bb:exceptions", kind: exceptionsKind, rowCap: CapExcRecords, keep: CapExceptions}
	})
	// completeness: api-only read back through blackbox series --group sqlDmv.internals (CLI, MCP, Code mode)
	RegisterExtraFactory(TierEverything, func() Sampler { return &spinSampler{} })
}
