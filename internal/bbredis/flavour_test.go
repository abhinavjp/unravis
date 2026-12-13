package bbredis

import "testing"

// garnetInfo is the shape of a Garnet INFO answer, CONSTRUCTED (not captured from a live server): the sections are the
// ones Garnet's server commands page lists (https://microsoft.github.io/garnet/docs/commands/server: Server, Memory,
// Stats, Persistence, Clients, Keyspace...), and the Redis fields Netdata's Garnet collector says have no data
// (https://learn.netdata.cloud/docs/collecting-metrics/collectors/databases/garnet, "Limits") are either absent or sent
// as a 0 placeholder. The field names garnet_version and proc_physical_memory_size are unverified against a live Garnet.
const garnetInfo = "# Server\r\n" +
	"garnet_version:1.0.84\r\n" +
	"garnet_mode:standalone\r\n" +
	"redis_version:7.2.5\r\n" +
	"uptime_in_seconds:3600\r\n" +
	"\r\n# Memory\r\n" +
	"proc_physical_memory_size:734003200\r\n" +
	"\r\n# Stats\r\n" +
	"total_connections_received:120\r\n" +
	"total_commands_processed:98765\r\n" +
	"instantaneous_ops_per_sec:42\r\n" +
	"keyspace_hits:900\r\n" +
	"keyspace_misses:100\r\n" +
	"evicted_keys:0\r\n" +
	"latest_fork_usec:0\r\n" +
	"\r\n# Persistence\r\n" +
	"rdb_last_bgsave_status:ok\r\n" +
	"\r\n# Clients\r\n" +
	"connected_clients:7\r\n" +
	"\r\n# Keyspace\r\n" +
	"db0:keys=50,expires=5,avg_ttl=0\r\n"

// redisInfo is the shape of a Redis 7 INFO answer (field names from https://redis.io/docs/latest/commands/info/).
const redisInfo = "# Server\r\n" +
	"redis_version:7.2.4\r\n" +
	"redis_mode:standalone\r\n" +
	"uptime_in_seconds:7200\r\n" +
	"\r\n# Clients\r\n" +
	"connected_clients:3\r\n" +
	"blocked_clients:0\r\n" +
	"\r\n# Memory\r\n" +
	"used_memory:1048576\r\n" +
	"maxmemory:0\r\n" +
	"mem_fragmentation_ratio:1.20\r\n" +
	"\r\n# Persistence\r\n" +
	"rdb_changes_since_last_save:0\r\n" +
	"rdb_last_bgsave_status:ok\r\n" +
	"\r\n# Stats\r\n" +
	"evicted_keys:0\r\n" +
	"expired_keys:12\r\n" +
	"latest_fork_usec:0\r\n" +
	"\r\n# CPU\r\n" +
	"used_cpu_sys:1.5\r\n" +
	"used_cpu_user:2.5\r\n"

// C25/F5: the flavour is read from the server section, and on Garnet a figure it has no data for is missing, never 0.
func TestGarnetFiguresWithNoDataAreMissingNotZero(t *testing.T) {
	info := ParseInfo(garnetInfo)
	if f := Flavour(info); f != FlavourGarnet {
		t.Fatalf("flavour = %q, want garnet (it also reports redis_version)", f)
	}
	nums := Numbers(info)
	DropNoData(nums, Flavour(info))
	for _, k := range []string{"evicted_keys", "latest_fork_usec", "used_cpu_sys", "used_cpu_user", "blocked_clients", "used_memory", "mem_fragmentation_ratio", "expired_keys"} {
		if v, ok := nums[k]; ok {
			t.Errorf("%s = %v on Garnet, want missing", k, v)
		}
	}
	for k, want := range map[string]float64{"uptime_in_seconds": 3600, "connected_clients": 7, "total_commands_processed": 98765, "keyspace_hits": 900} {
		if nums[k] != want {
			t.Errorf("%s = %v, want %v", k, nums[k], want)
		}
	}
	if w := Words(info); w["garnet_version"] != "1.0.84" || w["redis_version"] != "7.2.5" || w["rdb_last_bgsave_status"] != "ok" {
		t.Errorf("words = %v", w)
	}
	if keys, exp := Keyspace(info); keys != 50 || exp != 5 {
		t.Errorf("keyspace = %d/%d", keys, exp)
	}
	// A measured figure above 0 on Garnet is kept.
	measured := map[string]float64{"evicted_keys": 3}
	DropNoData(measured, FlavourGarnet)
	if measured["evicted_keys"] != 3 {
		t.Error("a measured Garnet figure was dropped")
	}
}

// On Redis a 0 is a reading: "0 evictions" and "fork 0 us" are kept, and a field the answer lacks is missing.
func TestRedisZeroIsAReadingAndAbsentIsMissing(t *testing.T) {
	info := ParseInfo(redisInfo)
	if f := Flavour(info); f != FlavourRedis {
		t.Fatalf("flavour = %q", f)
	}
	nums := Numbers(info)
	DropNoData(nums, Flavour(info))
	for k, want := range map[string]float64{"evicted_keys": 0, "latest_fork_usec": 0, "blocked_clients": 0, "expired_keys": 12, "used_cpu_user": 2.5, "maxmemory": 0} {
		if v, ok := nums[k]; !ok || v != want {
			t.Errorf("%s = %v (present %v), want %v", k, v, ok, want)
		}
	}
	for _, k := range []string{"rejected_connections", "keyspace_hits", "master_repl_offset", "loading"} {
		if _, ok := nums[k]; ok {
			t.Errorf("%s is not in the answer but was recorded", k)
		}
	}
	if _, ok := Words(info)["garnet_version"]; ok {
		t.Error("garnet_version recorded for Redis")
	}
}

func TestFlavourWords(t *testing.T) {
	for _, c := range []struct {
		info map[string]string
		want string
	}{
		{map[string]string{"redis_version": "7.2.4", "valkey_version": "8.0.1", "server_name": "valkey"}, FlavourValkey},
		{map[string]string{"redis_version": "7.2.4", "server_name": "valkey"}, FlavourValkey},
		{map[string]string{"redis_version": "3.0.504"}, FlavourRedis},
		{map[string]string{"redis_version": "7.2.5", "garnet_version": "1.0.84"}, FlavourGarnet},
		{map[string]string{"uptime_in_seconds": "5"}, FlavourUnknown},
		{map[string]string{}, FlavourUnknown},
	} {
		if got := Flavour(c.info); got != c.want {
			t.Errorf("Flavour(%v) = %q, want %q", c.info, got, c.want)
		}
	}
}
