package bbredis

import "testing"

func TestKnownCommandIsAFixedList(t *testing.T) {
	cases := map[string]string{
		"GET": "get", "keys": "keys", "Config|Get": "config|get", "client|kill": "client|kill",
		"user:secret-key": "other", "mymodule.cmd": "other", "hunter2": "other", "get|mysecretkey": "other",
		"foo|get": "other", "": "other", "get|": "other",
	}
	for in, want := range cases {
		if got := KnownCommand(in); got != want {
			t.Errorf("KnownCommand(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestKnownLatencyEventIsAFixedSet(t *testing.T) {
	cases := map[string]string{
		"command": "command", "FAST-COMMAND": "fast-command", "aof-fsync-always": "aof-fsync-always", "fork": "fork",
		"rdb-unlink-temp-file": "rdb-unlink-temp-file", "expire-cycle": "expire-cycle", "eviction-cycle": "eviction-cycle",
		"my-secret-event": "other", "modulecycle": "other", "": "other",
	}
	for in, want := range cases {
		if got := KnownLatencyEvent(in); got != want {
			t.Errorf("KnownLatencyEvent(%q) = %q, want %q", in, got, want)
		}
	}
}
