package bbredis

import "testing"

// BL-796: settings, persistence and error figures come from the INFO answer the recorder already reads.
func TestBL796PersistenceAndErrorFigures(t *testing.T) {
	info := ParseInfo("server_time_usec:2000000500000\r\nrdb_last_save_time:1999940\r\nmaxmemory_policy:allkeys-lru\r\n" +
		"aof_last_rewrite_time_sec:-1\r\nrdb_last_bgsave_time_sec:3\r\ntotal_error_replies:7\r\naof_current_size:50\r\n")
	n := Numbers(info)
	for k, want := range map[string]float64{RedisLastSaveAge: 60, "rdb_last_bgsave_time_sec": 3, "total_error_replies": 7, "aof_current_size": 50} {
		if n[k] != want {
			t.Errorf("%s = %v, want %v", k, n[k], want)
		}
	}
	if _, ok := n["aof_last_rewrite_time_sec"]; ok {
		t.Error("a rewrite that never happened has a duration")
	}
	if got := Words(info)["maxmemory_policy"]; got != "allkeys-lru" {
		t.Errorf("policy = %q", got)
	}
	// No clock or a save in the future: no age, never a wrong one.
	for _, text := range []string{"rdb_last_save_time:5", "server_time_usec:1000000\r\nrdb_last_save_time:5"} {
		if _, ok := Numbers(ParseInfo(text))[RedisLastSaveAge]; ok {
			t.Errorf("%q gave an age", text)
		}
	}
}
