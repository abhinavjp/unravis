// extras_cluster.go: five samplers (BL-1642 to BL-1646): failover cluster quorum and member states, failover cluster instance
// node states, the persistent version store per database, the engine's memory brokers and the cache clock hands.
//
// Every one reads a documented dynamic management view inside the C8 ceiling (VIEW SERVER STATE). Numbers, database numbers
// and engine-defined names only: cluster, member and node names are never selected.
package bbsql

import (
	"reflect"
	"regexp"
	"sort"
	"time"
)

const (
	quorumKind, clusterNodesKind, pvsKind, memBrokersKind, clockHandsKind = "quorum", "clusternodes", "pvs", "membrokers", "clockhands"
)

// Row caps. Each statement asks for one row more, so a cut reading is marked.
const (
	CapQuorum       = 64
	CapClusterNodes = 64
	CapPVS          = 64
	CapMemBrokers   = 64
	CapHandRead     = 256
	CapClockHands   = 20
)

const stmtQuorum = setPrefix + `SELECT TOP 65 c.quorum_type AS q_type, c.quorum_state AS q_state, m.member_type AS q_member_type,
  m.member_state AS q_member_state, m.number_of_quorum_votes AS q_votes
FROM sys.dm_hadr_cluster AS c LEFT JOIN sys.dm_hadr_cluster_members AS m ON 1 = 1
ORDER BY m.member_state, m.member_type /* unravis:bb:quorum */`

const stmtClusterNodes = setPrefix + `SELECT TOP 65 status AS cn_status, CAST(is_current_owner AS tinyint) AS cn_owner
FROM sys.dm_os_cluster_nodes
ORDER BY status DESC, is_current_owner DESC /* unravis:bb:clusternodes */`

const stmtPVS = setPrefix + `SELECT TOP 65 database_id AS pvs_db, persistent_version_store_size_kb AS pvs_kb,
  current_aborted_transaction_count AS pvs_aborted
FROM sys.dm_tran_persistent_version_store_stats
ORDER BY persistent_version_store_size_kb DESC /* unravis:bb:pvs */`

const stmtMemBrokers = setPrefix + `SELECT TOP 65 pool_id AS br_pool, memory_broker_type AS br_type, allocations_kb AS br_kb,
  target_allocations_kb AS br_target_kb, last_notification AS br_note
FROM sys.dm_os_memory_brokers
ORDER BY pool_id, memory_broker_type /* unravis:bb:membrokers */`

const stmtClockHands = setPrefix + `SELECT TOP 257 type AS hand_type, clock_hand AS hand_name,
  SUM(CAST(rounds_count AS bigint)) AS hand_rounds, SUM(CAST(removed_all_rounds_count AS bigint)) AS hand_removed
FROM sys.dm_os_memory_cache_clock_hands
GROUP BY type, clock_hand
HAVING SUM(CAST(rounds_count AS bigint)) > 0
ORDER BY SUM(CAST(removed_all_rounds_count AS bigint)) DESC /* unravis:bb:clockhands */`

// Quorum is one failover cluster member with the cluster's own quorum type and state. With no member visible the member
// columns are absent.
type Quorum struct {
	Type        uint8   `json:"qType"`
	State       uint8   `json:"qState"`
	MemberType  *uint8  `json:"qMemberType,omitempty"`
	MemberState *uint8  `json:"qMemberState,omitempty"`
	Votes       *uint32 `json:"qVotes,omitempty"`
}

// ClusterNode is one node of a failover cluster instance: its status (0 up, 1 down, 2 paused, 3 joining, -1 unknown).
type ClusterNode struct {
	Status int8  `json:"cnStatus"`
	Owner  uint8 `json:"cnOwner"`
}

// PVS is the persistent version store of one database (accelerated database recovery).
type PVS struct {
	DatabaseID uint32 `json:"pvsDb"`
	Kb         uint64 `json:"pvsKb"`
	Aborted    uint64 `json:"pvsAborted"`
}

// MemBroker is one memory broker of one resource pool.
type MemBroker struct {
	Pool     uint32 `json:"brPool"`
	Type     string `json:"brType"`
	Kb       uint64 `json:"brKb"`
	TargetKb uint64 `json:"brTargetKb"`
	Note     string `json:"brNote"`
}

type handRaw struct {
	Type    string `json:"handType"`
	Hand    string `json:"handName"`
	Rounds  uint64 `json:"handRoundsCum"`
	Removed uint64 `json:"handRemovedCum"`
}

// ClockHand is what one clock hand of one cache did since the reading before.
type ClockHand struct {
	Type    string `json:"handType"`
	Hand    string `json:"handName"`
	Rounds  uint64 `json:"handRounds"`
	Removed uint64 `json:"handRemoved"`
}

var (
	brokerTypeRe = regexp.MustCompile("^MEMORYBROKER_FOR_[A-Z_]{1,40}$")
	brokerNoteRe = regexp.MustCompile("^(GROW|SHRINK|STABLE)$")
	cacheTypeRe  = regexp.MustCompile("^[A-Z0-9_]{1,80}$")
	handNameRe   = regexp.MustCompile("^HAND_[A-Z]{1,20}$")
)

// The row checks the reader applies too.
func ValidQuorum(r Quorum) bool           { return true }
func ValidClusterNode(r ClusterNode) bool { return r.Status >= -1 && r.Owner <= 1 }
func ValidPVS(r PVS) bool                 { return r.DatabaseID >= 1 }
func ValidMemBroker(r MemBroker) bool {
	return brokerTypeRe.MatchString(r.Type) && brokerNoteRe.MatchString(r.Note)
}
func ValidClockHand(r ClockHand) bool {
	return cacheTypeRe.MatchString(r.Type) && handNameRe.MatchString(r.Hand)
}

// handSampler gives per-interval deltas. A hand that was not listed before had done no round, unless that reading was cut.
type handSampler struct {
	prev          map[[2]string]handRaw
	prevCut       bool
	obs           Observation
	baselineEpoch uint64
}

func (handSampler) ID() string               { return "bb:clockhands" }
func (handSampler) Kind() string             { return clockHandsKind }
func (handSampler) Interval() time.Duration  { return DemotedInterval }
func (s *handSampler) Observe(o Observation) { s.obs = o }

func (s *handSampler) Decode(rows []Row) (any, bool, error) {
	var cur []handRaw
	truncated, err := decodeRows(rows, &cur, CapHandRead)
	if err != nil {
		return nil, false, err
	}
	first := s.prev == nil || s.baselineEpoch != s.obs.Epoch
	next := make(map[[2]string]handRaw, len(cur))
	out := []ClockHand{}
	for _, r := range cur {
		if !cacheTypeRe.MatchString(r.Type) || !handNameRe.MatchString(r.Hand) {
			continue
		}
		k := [2]string{r.Type, r.Hand}
		next[k] = r
		p, ok := s.prev[k]
		if first || (!ok && s.prevCut) || r.Rounds < p.Rounds || r.Removed < p.Removed {
			continue
		}
		d := ClockHand{Type: r.Type, Hand: r.Hand, Rounds: r.Rounds - p.Rounds, Removed: r.Removed - p.Removed}
		if d.Rounds != 0 || d.Removed != 0 {
			out = append(out, d)
		}
	}
	s.prev, s.prevCut, s.baselineEpoch = next, truncated, s.obs.Epoch
	if first {
		return nil, false, nil
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Removed != out[j].Removed {
			return out[i].Removed > out[j].Removed
		}
		if out[i].Rounds != out[j].Rounds {
			return out[i].Rounds > out[j].Rounds
		}
		return out[i].Type+out[i].Hand < out[j].Type+out[j].Hand
	})
	if len(out) > CapClockHands {
		out, truncated = out[:CapClockHands], true
	}
	return out, truncated, nil
}

func init() {
	// The list samplers below are read back through blackbox series --group sqlDmv.agDetail, sqlDmv.perfLocking and sqlDmv.internals (BL-1642 to 1645).
	registerExtraColumns(map[string]string{
		"q_type": "qType", "q_state": "qState", "q_member_type": "qMemberType", "q_member_state": "qMemberState", "q_votes": "qVotes",
		"cn_status": "cnStatus", "cn_owner": "cnOwner",
		"pvs_db": "pvsDb", "pvs_kb": "pvsKb", "pvs_aborted": "pvsAborted",
		"br_pool": "brPool", "br_type": "brType", "br_kb": "brKb", "br_target_kb": "brTargetKb", "br_note": "brNote",
		"hand_type": "handType", "hand_name": "handName", "hand_rounds": "handRoundsCum", "hand_removed": "handRemovedCum",
	})
	registerList(listSampler[Quorum]{"bb:quorum", quorumKind, DemotedInterval, CapQuorum, ValidQuorum},
		stmtQuorum, "sys.dm_hadr_cluster AS c LEFT JOIN sys.dm_hadr_cluster_members AS m ON 1 = 1", []string{"qType", "qState"},
		"qMemberType", "qMemberState", "qVotes")
	registerList(listSampler[ClusterNode]{"bb:clusternodes", clusterNodesKind, DemotedInterval, CapClusterNodes, ValidClusterNode},
		stmtClusterNodes, "sys.dm_os_cluster_nodes", []string{"cnStatus", "cnOwner"})
	registerList(listSampler[PVS]{"bb:pvs", pvsKind, ExtraEvery5m, CapPVS, ValidPVS},
		stmtPVS, "sys.dm_tran_persistent_version_store_stats", []string{"pvsDb", "pvsKb", "pvsAborted"})
	registerList(listSampler[MemBroker]{"bb:membrokers", memBrokersKind, DemotedInterval, CapMemBrokers, ValidMemBroker},
		stmtMemBrokers, "sys.dm_os_memory_brokers", []string{"brPool", "brType", "brKb", "brTargetKb", "brNote"})

	registerExtraStatement("bb:clockhands", stmtClockHands, CapHandRead, "sys.dm_os_memory_cache_clock_hands")
	registerExtraRowSpec(reflect.TypeOf(handRaw{}), specAll("handType", "handName", "handRoundsCum", "handRemovedCum"))
	// completeness: api-only read back through blackbox series --group sqlDmv.perfMemory (CLI, MCP, Code mode)
	RegisterExtraFactory(TierEverything, func() Sampler { return &handSampler{} })
}
