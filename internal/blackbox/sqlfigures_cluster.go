package blackbox

import (
	"strings"

	"api-audit-explorer/internal/bbsql"
)

// The figures of the cluster, version store and memory samplers (bbsql/extras_cluster.go). Databases are numbers; cluster
// members and nodes are only counted.

const (
	sqlMemberOffline = 0 // dm_hadr_cluster_members member_state 0 = offline
	sqlMemberOnline  = 1
	sqlNodeUp        = 0 // dm_os_cluster_nodes status 0 = up
)

var sqlClusterKinds = []string{"quorum", "clusternodes", "pvs", "membrokers", "clockhands"}

func clusterFigures(s *SQLSample, add func(string, float64), addItem sqlAddItem) {
	// total adds a figure that covers the whole reading: a reading cut at its row cap gives none.
	total := func(key string, v float64) {
		if !s.Truncated {
			add(key, v)
		}
	}
	switch s.Kind {
	case "quorum":
		quorumFigures(s.Quorum, add, total)
	case "clusternodes":
		// A server that is not a failover cluster instance lists no node: no figure, never a healthy 0.
		if len(s.ClusterNodes) == 0 {
			return
		}
		var notUp float64
		for _, r := range s.ClusterNodes {
			if r.Status != sqlNodeUp {
				notUp++
			}
		}
		total("clusterNodes.nodes", float64(len(s.ClusterNodes)))
		total("clusterNodes.notUp", notUp)
	case "pvs":
		var all, aborted float64
		for _, r := range s.PVS {
			v := float64(r.Kb) * 1024
			all += v
			aborted += float64(r.Aborted)
			if v > 0 {
				item := dbItem(r.DatabaseID)
				addItem("pvsdb", item, "pvs."+item+".bytes", v, v)
			}
		}
		total("pvs.bytes", all)
		total("pvs.abortedTransactions", aborted)
	case "membrokers":
		brokerFigures(s.MemBrokers, total, addItem)
	case "clockhands":
		handFigures(s.ClockHands, total, addItem)
	}
}

func quorumFigures(rows []bbsql.Quorum, add func(string, float64), total func(string, float64)) {
	if len(rows) == 0 {
		return // no availability group feature on this server
	}
	add("quorum.state", float64(rows[0].State)) // the cluster's own, the same on every row
	var members, offline, votes, online float64
	for _, r := range rows {
		if r.MemberState == nil {
			continue
		}
		members++
		if *r.MemberState == sqlMemberOffline {
			offline++
		}
		if r.Votes != nil {
			votes += float64(*r.Votes)
			if *r.MemberState == sqlMemberOnline {
				online += float64(*r.Votes)
			}
		}
	}
	if members == 0 {
		return
	}
	total("quorum.members", members)
	total("quorum.membersOffline", offline)
	total("quorum.votes", votes)
	total("quorum.votesOnline", online)
}

// brokerFigures adds up each broker over the resource pools.
func brokerFigures(rows []bbsql.MemBroker, total func(string, float64), addItem sqlAddItem) {
	if len(rows) == 0 {
		return
	}
	bytes := map[string]float64{}
	var order []string
	var shrinking float64
	for _, r := range rows {
		item := strings.ToLower(strings.TrimPrefix(r.Type, "MEMORYBROKER_FOR_"))
		if _, ok := bytes[item]; !ok {
			order = append(order, item)
		}
		bytes[item] += float64(r.Kb) * 1024
		if r.Note == "SHRINK" {
			shrinking++
		}
	}
	total("memBrokers.shrinking", shrinking)
	for _, item := range order {
		addItem("broker", item, "memBrokers."+item+".bytes", bytes[item], bytes[item])
	}
}

// handFigures adds up the two hands of each cache.
func handFigures(rows []bbsql.ClockHand, total func(string, float64), addItem sqlAddItem) {
	removed, rounds := map[string]float64{}, map[string]float64{}
	var order []string
	var allRemoved, allRounds float64
	for _, r := range rows {
		if _, ok := removed[r.Type]; !ok {
			order = append(order, r.Type)
		}
		removed[r.Type] += float64(r.Removed)
		rounds[r.Type] += float64(r.Rounds)
		allRemoved += float64(r.Removed)
		allRounds += float64(r.Rounds)
	}
	for _, item := range order {
		addItem("clockhand", item, "clockHands."+item+".removed", removed[item], removed[item])
		addItem("clockhand", item, "clockHands."+item+".rounds", rounds[item], removed[item])
	}
	total("clockHands.removed", allRemoved)
	total("clockHands.rounds", allRounds)
}

var sqlClusterFixedWords = map[string]string{
	"quorum.state":            "State of the Windows failover cluster quorum as SQL Server sees it: 0 unknown, 1 normal, 2 forced. Anything but 1 is worth a look at once.",
	"quorum.members":          "Members of the failover cluster: nodes and witnesses.",
	"quorum.membersOffline":   "Failover cluster members that are offline. Each one brings the cluster closer to losing quorum.",
	"quorum.votes":            "Quorum votes all cluster members hold.",
	"quorum.votesOnline":      "Quorum votes of the members that are online. At half of all votes or fewer the cluster stops.",
	"clusterNodes.nodes":      "Nodes of the failover cluster instance.",
	"clusterNodes.notUp":      "Failover cluster instance nodes that are not up (down, paused, joining or unknown), so a failover has fewer places to go.",
	"pvs.bytes":               "Space the persistent version store takes inside the databases, all together (accelerated database recovery).",
	"pvs.abortedTransactions": "Rolled back transactions whose row versions are still waiting to be cleaned up.",
	"memBrokers.shrinking":    "Memory brokers SQL Server last told to give memory back. Above 0 means it is short of memory inside.",
	"clockHands.removed":      "Entries the cache clock hands threw out since the reading before. A large jump means memory pressure is emptying caches.",
	"clockHands.rounds":       "Sweeps the cache clock hands made since the reading before.",
}

var sqlClusterItemWords = map[string]string{
	"pvs.bytes":          "Space this database's persistent version store takes.",
	"memBrokers.bytes":   "Memory SQL Server's memory broker of this kind has allocated, all resource pools together.",
	"clockHands.removed": "Entries thrown out of this cache since the reading before.",
	"clockHands.rounds":  "Sweeps of this cache's clock hands since the reading before.",
}

func init() {
	for k, v := range sqlClusterFixedWords {
		sqlFixedWords[k] = v
	}
	for k, v := range sqlClusterItemWords {
		sqlItemWords[k] = v
	}
}
