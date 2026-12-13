package blackbox

import (
	"encoding/json"
	"strings"
	"testing"
)

// garnetFakeInfo is a CONSTRUCTED Garnet INFO answer (see bbredis/flavour_test.go for the sources and what is unverified):
// garnet_version beside the redis_version it reports, and evicted_keys / latest_fork_usec sent as 0 placeholders.
const garnetFakeInfo = "# Server\r\ngarnet_version:1.0.84\r\nredis_version:7.2.5\r\nuptime_in_seconds:3600\r\n" +
	"# Stats\r\ntotal_commands_processed:98765\r\nevicted_keys:0\r\nlatest_fork_usec:0\r\n# Clients\r\nconnected_clients:7\r\n"

// C25/F5: the Redis group names the server flavour and, on Garnet, writes no figure it has no data for; on Redis the same
// zeros are readings. The written sample line carries the flavour for the readers.
func TestRedisGroupFlavourAndGarnetAbsentNotZero(t *testing.T) {
	f := newRedisFake(t)
	f.info = garnetFakeInfo
	cfg := redisTestConfig(t, RedisProfileEverything)
	g, err := newRedisGroup(GroupDeps{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = g.(*redisGroup).Close() }()
	got := collectN(t, g, 1)[0]
	if got.State != RedisOK || got.Flavour != "garnet" || got.Words["garnet_version"] != "1.0.84" || got.Numbers["connected_clients"] != 7 {
		t.Fatalf("garnet sample: %+v", got)
	}
	for _, k := range []string{"evicted_keys", "latest_fork_usec", "used_cpu_sys", "blocked_clients"} {
		if _, ok := got.Numbers[k]; ok {
			t.Errorf("%s written on Garnet: %v", k, got.Numbers)
		}
	}
	raw, _ := json.Marshal(Sample{Redis: got})
	if !strings.Contains(string(raw), `"flavour":"garnet"`) || strings.Contains(string(raw), "evicted_keys") {
		t.Fatalf("sample line: %s", raw)
	}
	var back Sample
	if err := json.Unmarshal(raw, &back); err != nil || back.Redis.Flavour != "garnet" {
		t.Fatalf("read back: %+v %v", back.Redis, err)
	}

	f.info = "# Server\r\nredis_version:7.2.4\r\n# Stats\r\nevicted_keys:0\r\nlatest_fork_usec:0\r\n"
	g2, err := newRedisGroup(GroupDeps{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = g2.(*redisGroup).Close() }()
	r := collectN(t, g2, 1)[0]
	if r.Flavour != "redis" {
		t.Fatalf("redis flavour = %q", r.Flavour)
	}
	if v, ok := r.Numbers["evicted_keys"]; !ok || v != 0 {
		t.Errorf("a Redis 0 is a reading: %v", r.Numbers)
	}
}
