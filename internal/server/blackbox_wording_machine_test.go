package server

import (
	"strings"
	"testing"
)

// The recorder also runs on servers: the Redis and Mongo words say "this machine", not "this PC".
func TestRedisMongoServerWordsSayMachine(t *testing.T) {
	for name, s := range map[string]string{"bbMongoNotReported": bbMongoNotReported, "bbRedisNeedsKeeperText": bbRedisNeedsKeeperText} {
		if strings.Contains(s, "this PC") {
			t.Errorf("%s says this PC: %s", name, s)
		}
	}
}
