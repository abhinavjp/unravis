package blackbox

import (
	"strconv"

	"api-audit-explorer/internal/bbsql"
)

// The figures of the incident samplers (bbsql/extras_incident.go). Databases are numbers, errors are engine error numbers, and an
// availability replica is only counted: no names.

const (
	sqlHealthy            = 2 // synchronization_health 2 = healthy
	sqlMirrorSynchronized = 4 // mirroring_state 4 = synchronized
)

var sqlIncidentKinds = []string{"logreuse", "connerrors", "exceptions", "vlf", "memnodes", "versionstore", "replica", "spinlocks",
	"plancache", "mirroring"}

func dbItem(id uint32) string { return "db" + strconv.FormatUint(uint64(id), 10) }

func incidentFigures(s *SQLSample, add func(string, float64), addItem sqlAddItem) {
	// total adds a figure that covers the whole reading: a reading cut at its row cap gives none.
	total := func(key string, v float64) {
		if !s.Truncated {
			add(key, v)
		}
	}
	switch s.Kind {
	case "logreuse":
		total("logReuse.waiting", float64(len(s.LogReuse)))
		for _, r := range s.LogReuse {
			item := dbItem(r.DatabaseID)
			addItem("logreusedb", item, "logReuse."+item+".reason", float64(r.Wait), float64(r.Wait))
		}
	case "connerrors":
		var all, failed float64
		byErr := map[int64]float64{}
		for _, r := range s.ConnErrors {
			all += float64(r.Count)
			if r.Error != 0 {
				failed += float64(r.Count)
				byErr[r.Error] += float64(r.Count)
			}
		}
		total("connErrors.records", all)
		total("connErrors.withError", failed)
		for num, n := range byErr {
			item := "e" + strconv.FormatInt(num, 10)
			addItem("connerr", item, "connErrors."+item+".count", n, n)
		}
	case "exceptions":
		var all float64
		for _, r := range s.Exceptions {
			all += float64(r.Count)
			item := "e" + strconv.FormatInt(r.Error, 10)
			addItem("excerr", item, "exceptions."+item+".count", float64(r.Count), float64(r.Count))
		}
		total("exceptions.raised", all)
	case "vlf":
		var top float64
		for _, r := range s.VLF {
			item := dbItem(r.DatabaseID)
			addItem("vlfdb", item, "vlf."+item+".count", float64(r.Count), float64(r.Count))
			top = max(top, float64(r.Count))
		}
		add("vlf.maxCount", top) // the read is ordered by the count, so the largest is in it even when cut
	case "memnodes":
		var online, other float64
		for _, r := range s.MemNodes {
			switch r.State {
			case "ONLINE":
				online++
			case "ONLINE DAC": // the dedicated admin node
			default:
				other++
			}
			item := "n" + strconv.FormatUint(uint64(r.Node), 10)
			addItem("memnode", item, "memNodes."+item+".schedulers", float64(r.Schedulers), -float64(r.Node))
		}
		total("memNodes.online", online)
		total("memNodes.notOnline", other)
	case "versionstore":
		var all float64
		for _, r := range s.VersionStore {
			v := float64(r.ReservedKb) * 1024
			all += v
			if v > 0 {
				item := dbItem(r.DatabaseID)
				addItem("vsdb", item, "versionStore."+item+".bytes", v, v)
			}
		}
		total("versionStore.bytes", all)
	case "replica":
		replicaFigures(s.Replicas, total)
	case "spinlocks":
		for _, r := range s.Spinlocks {
			addItem("spinlock", r.Name, "spinlocks."+r.Name+".spins", float64(r.Spins), float64(r.Spins))
			addItem("spinlock", r.Name, "spinlocks."+r.Name+".backoffs", float64(r.Backoffs), float64(r.Spins))
		}
	case "plancache":
		planCacheFigures(s.PlanCache, total, addItem)
	case "mirroring":
		var behind float64
		for _, r := range s.Mirroring {
			if r.State == nil {
				continue
			}
			item := dbItem(r.DatabaseID)
			notSynced := float64(0)
			if *r.State != sqlMirrorSynchronized {
				behind++
				notSynced = 1
			}
			addItem("mirrordb", item, "mirroring."+item+".state", float64(*r.State), notSynced)
		}
		total("mirroring.databases", float64(len(s.Mirroring)))
		total("mirroring.notSynchronized", behind)
	}
}

func replicaFigures(rows []bbsql.Replica, total func(string, float64)) {
	var down, unhealthy, errored float64
	for _, r := range rows {
		if r.Connected != nil && *r.Connected == 0 {
			down++
		}
		if r.Health != nil && *r.Health != sqlHealthy {
			unhealthy++
		}
		if r.LastError != nil && *r.LastError != 0 {
			errored++
		}
	}
	total("replica.replicas", float64(len(rows)))
	total("replica.disconnected", down)
	total("replica.notHealthy", unhealthy)
	total("replica.withConnectError", errored)
	// This server's own role: 1 primary, 2 secondary, 0 resolving.
	for _, r := range rows {
		if r.Local == 1 && r.Role != nil {
			total("replica.localRole", float64(*r.Role))
			break
		}
	}
}

func planCacheFigures(rows []bbsql.PlanCache, total func(string, float64), addItem sqlAddItem) {
	var plans, bytes, single, singleBytes float64
	for _, r := range rows {
		plans += float64(r.Plans)
		bytes += float64(r.Bytes)
		single += float64(r.Single)
		singleBytes += float64(r.SingleBytes)
		addItem("plantype", r.Type, "planCache."+r.Type+".bytes", float64(r.Bytes), float64(r.Bytes))
	}
	total("planCache.plans", plans)
	total("planCache.bytes", bytes)
	total("planCache.singleUsePlans", single)
	total("planCache.singleUseBytes", singleBytes)
}

var sqlIncidentFixedWords = map[string]string{
	"logReuse.waiting":          "Databases whose transaction log cannot be reused yet. The line for each database gives the reason as SQL Server's code.",
	"connErrors.records":        "Connection records SQL Server noted since the reading before, a minute earlier: refused, timed out, dropped or closed connections.",
	"connErrors.withError":      "Of those connection records, how many carried an error number.",
	"exceptions.raised":         "Errors SQL Server raised since the reading before, including ones an application caught. Counted by number.",
	"vlf.maxCount":              "Virtual log files in the database whose log has the most, read once an hour. Thousands of them slow recovery, restore and log backups.",
	"memNodes.online":           "Processor nodes that are online.",
	"memNodes.notOnline":        "Processor nodes that are not plainly online (offline or idle). Above 0 means part of the server is not taking work.",
	"versionStore.bytes":        "Space in tempdb that row versions reserve, all databases together.",
	"replica.replicas":          "Availability group replicas this server reports. A secondary reports only itself.",
	"replica.disconnected":      "Availability replicas that are not connected.",
	"replica.notHealthy":        "Availability replicas whose synchronisation is not healthy.",
	"replica.withConnectError":  "Availability replicas with a last connection error recorded.",
	"replica.localRole":         "This server's role in the availability group: 1 primary, 2 secondary, 0 resolving. A change means a failover.",
	"planCache.plans":           "Query plans held in the plan cache.",
	"planCache.bytes":           "Memory the plan cache uses.",
	"planCache.singleUsePlans":  "Cached plans used only once. A large share wastes memory and points at queries sent without parameters.",
	"planCache.singleUseBytes":  "Memory held by plans used only once.",
	"mirroring.databases":       "Databases set up for database mirroring.",
	"mirroring.notSynchronized": "Mirrored databases that are not synchronized.",
}

var sqlIncidentItemWords = map[string]string{
	"logReuse.reason":     "Why this database's log cannot be reused, as sys.databases log_reuse_wait: 1 checkpoint, 2 log backup, 3 backup or restore running, 4 an open transaction, 5 mirroring, 6 replication, 9 an availability replica, 13 oldest page, 16 in-memory checkpoint.",
	"connErrors.count":    "Connection records with this error number since the reading before.",
	"exceptions.count":    "Times this error number was raised since the reading before. Look it up in sys.messages.",
	"vlf.count":           "Virtual log files in this database's log.",
	"memNodes.schedulers": "Online schedulers on this processor node.",
	"versionStore.bytes":  "Space in tempdb that this database's row versions reserve.",
	"spinlocks.spins":     "Spins on this internal lock since the reading before. Compare with a normal hour: a large jump points at contention.",
	"spinlocks.backoffs":  "Times a thread gave up spinning on this internal lock and slept, since the reading before.",
	"planCache.bytes":     "Memory the cached plans of this object type use.",
	"mirroring.state":     "Mirroring state of this database: 0 suspended, 1 disconnected, 2 synchronizing, 3 pending failover, 4 synchronized, 5 and 6 not synchronized or synchronized without a witness.",
}

func init() {
	for k, v := range sqlIncidentFixedWords {
		sqlFixedWords[k] = v
	}
	for k, v := range sqlIncidentItemWords {
		sqlItemWords[k] = v
	}
}
