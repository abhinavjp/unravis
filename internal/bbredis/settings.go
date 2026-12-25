package bbredis

import (
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Settings, cluster, Sentinel and error figures (BL-1381; matrix rows 60, 62 and 63). The same rule as everywhere in this
// package: numbers and fixed words only, from a fixed list of names.

// ConfigNames are the settings the recorder reads, each with its own CONFIG GET and never with a pattern, so requirepass,
// masterauth and every other setting that could hold a secret is never asked for. The four path settings are used to look
// at the size and age of the data files and are not kept.
var ConfigNames = []string{
	"maxmemory", "maxmemory-policy", "maxclients", "timeout", "tcp-keepalive", "hz", "databases",
	"slowlog-log-slower-than", "latency-monitor-threshold", "repl-backlog-size",
	"save", "appendonly", "appendfsync", "stop-writes-on-bgsave-error",
	"dir", "dbfilename", "appendfilename", "appenddirname",
}

var configNames = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range ConfigNames {
		m[n] = true
	}
	return m
}()

var configNumbers = []string{
	"maxmemory", "maxclients", "timeout", "tcp-keepalive", "hz", "databases",
	"slowlog-log-slower-than", "latency-monitor-threshold", "repl-backlog-size",
}

var configYesNo = []string{"appendonly", "stop-writes-on-bgsave-error"}

// configWords are the settings kept as a word, each with the values Redis itself has; anything else a server answers is its own
// text and is kept as "other".
var configWords = map[string][]string{
	"maxmemory-policy": {"noeviction", "allkeys-lru", "allkeys-lfu", "allkeys-lrm", "allkeys-random", "volatile-lru", "volatile-lfu",
		"volatile-lrm", "volatile-random", "volatile-ttl"},
	"appendfsync": {"always", "everysec", "no"},
}

// ConfigValue reads the answer of CONFIG GET name: a flat array of the name and its value. An empty array (a server that
// does not have the setting) is not found.
func ConfigValue(r Reply, name string) (string, bool) {
	if len(r.Arr) != 2 || r.Arr[0].Str != name {
		return "", false
	}
	return r.Arr[1].Str, true
}

// ConfigFigures turns the settings read into numbers ("cfg_maxmemory") and words ("cfg_appendfsync"). "save" becomes the
// number of save rules and the shortest time of one of them; 0 rules means saving on a timer is off.
func ConfigFigures(values map[string]string) (map[string]float64, map[string]string) {
	nums, words := map[string]float64{}, map[string]string{}
	key := func(n string) string { return "cfg_" + strings.ReplaceAll(n, "-", "_") }
	for _, n := range configNumbers {
		if v, ok := values[n]; ok {
			if f, err := strconv.ParseInt(v, 10, 64); err == nil {
				nums[key(n)] = float64(f)
			}
		}
	}
	for _, n := range configYesNo {
		switch values[n] {
		case "yes":
			nums[key(n)] = 1
		case "no":
			nums[key(n)] = 0
		}
	}
	for n, known := range configWords {
		if v, ok := values[n]; ok && v != "" {
			if !slices.Contains(known, v) {
				v = "other"
			}
			words[key(n)] = v
		}
	}
	if v, ok := values["save"]; ok {
		f := strings.Fields(v)
		shortest := int64(0)
		rules := 0
		for i := 0; i+1 < len(f); i += 2 {
			sec, err := strconv.ParseInt(f[i], 10, 64)
			if err != nil || sec <= 0 {
				continue
			}
			rules++
			if shortest == 0 || sec < shortest {
				shortest = sec
			}
		}
		nums["cfg_save_rules"] = float64(rules)
		if rules > 0 {
			nums["cfg_save_shortest_sec"] = float64(shortest)
		}
	}
	return nums, words
}

// errorKinds are the error prefixes Redis itself answers with. A script can make up a prefix of its own
// (redis.error_reply), and that text is the application's, so every other prefix is counted as "other".
var errorKinds = map[string]bool{
	"ERR": true, "OOM": true, "WRONGTYPE": true, "NOAUTH": true, "NOPERM": true, "WRONGPASS": true, "BUSY": true,
	"BUSYKEY": true, "BUSYGROUP": true, "NOGROUP": true, "LOADING": true, "READONLY": true, "MASTERDOWN": true,
	"MISCONF": true, "NOREPLICAS": true, "NOSCRIPT": true, "EXECABORT": true, "CROSSSLOT": true, "MOVED": true,
	"ASK": true, "CLUSTERDOWN": true, "TRYAGAIN": true, "UNBLOCKED": true, "NOTBUSY": true,
}

// ErrorStats reads "errorstat_WRONGTYPE:count=3" lines into "errors_WRONGTYPE" running totals.
func ErrorStats(info map[string]string) map[string]float64 {
	out := map[string]float64{}
	keys := make([]string, 0, len(info))
	for k := range info {
		if strings.HasPrefix(k, "errorstat_") {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		n, err := strconv.ParseInt(strings.TrimPrefix(strings.TrimSpace(info[k]), "count="), 10, 64)
		if err != nil || n < 0 {
			continue
		}
		name := strings.TrimPrefix(k, "errorstat_")
		if !errorKinds[name] {
			name = "other"
		}
		out["errors_"+name] += float64(n)
	}
	return out
}

var clusterNumbers = []string{
	"cluster_slots_assigned", "cluster_slots_ok", "cluster_slots_pfail", "cluster_slots_fail", "cluster_known_nodes", "cluster_size",
}

// ClusterFigures reads CLUSTER INFO: whether this node sees the cluster as working, and the slot and node counts.
func ClusterFigures(info map[string]string) map[string]float64 {
	out := map[string]float64{}
	if s := strings.TrimSpace(info["cluster_state"]); s != "" {
		out["cluster_state_ok"] = 0
		if s == "ok" {
			out["cluster_state_ok"] = 1
		}
	}
	for _, k := range clusterNumbers {
		if n, err := strconv.ParseInt(strings.TrimSpace(info[k]), 10, 64); err == nil && n >= 0 {
			out[k] = float64(n)
		}
	}
	return out
}

// SentinelFigures reads INFO sentinel of a Sentinel process. A "masterN" line holds the name and address of a watched
// server; only the status and the two counts are used, and only as totals.
func SentinelFigures(info map[string]string) map[string]float64 {
	out := map[string]float64{}
	if _, ok := info["sentinel_masters"]; !ok {
		return out
	}
	for _, k := range []string{"sentinel_masters", "sentinel_tilt"} {
		if n, err := strconv.ParseInt(strings.TrimSpace(info[k]), 10, 64); err == nil && n >= 0 {
			out[k] = float64(n)
		}
	}
	var notOK, replicas, sentinels int64
	for k, v := range info {
		if !strings.HasPrefix(k, "master") {
			continue
		}
		if _, err := strconv.Atoi(k[len("master"):]); err != nil {
			continue
		}
		for _, part := range strings.Split(v, ",") {
			name, val, _ := strings.Cut(part, "=")
			n, err := strconv.ParseInt(val, 10, 64)
			switch {
			case name == "status" && val != "ok":
				notOK++
			case name == "slaves" && err == nil && n >= 0:
				replicas = addSat(replicas, n)
			case name == "sentinels" && err == nil && n >= 0:
				sentinels = addSat(sentinels, n)
			}
		}
	}
	out["sentinel_masters_not_ok"] = float64(notOK)
	out["sentinel_replicas"] = float64(replicas)
	out["sentinel_sentinels"] = float64(sentinels)
	return out
}
