package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1195: the card's sentence keeps the other server and its warning from the recorder's answer.
func TestRedisCardKeepsTheRemoteWarning(t *testing.T) {
	words := blackbox.DescribeRedis(blackbox.RedisStatus{State: blackbox.RedisOK, HasCredential: true,
		RemoteAddress: "cache.example:6379", Encryption: "off"}, time.Now())
	raw, err := json.Marshal(map[string]any{"ok": true, "redis": words})
	if err != nil {
		t.Fatal(err)
	}
	b := &blackboxHub{}
	b.deps.RedisStatus = func(context.Context) ([]byte, error) { return raw, nil }
	var pc bbThisPC
	pc.Available, pc.Installed = true, true
	b.fillRedis(context.Background(), &pc)
	if !strings.Contains(pc.RedisSay, "cache.example:6379") || !strings.Contains(pc.RedisSay, "NOT encrypted") {
		t.Fatalf("%q", pc.RedisSay)
	}
}

// BL-1195: the this-PC answer carries the other server's address, so the status screen's Redis form opens on it; this PC's own Redis gives none.
func TestRedisThisPCCarriesTheRemoteAddress(t *testing.T) {
	for _, c := range []struct{ remote, enc, want string }{{"cache.example:6379", "system", "cache.example:6379"}, {"", "", ""}} {
		words := blackbox.DescribeRedis(blackbox.RedisStatus{State: blackbox.RedisOK, HasCredential: true, RemoteAddress: c.remote, Encryption: c.enc}, time.Now())
		raw, err := json.Marshal(map[string]any{"ok": true, "redis": words})
		if err != nil {
			t.Fatal(err)
		}
		b := &blackboxHub{}
		b.deps.RedisStatus = func(context.Context) ([]byte, error) { return raw, nil }
		var pc bbThisPC
		pc.Available, pc.Installed = true, true
		b.fillRedis(context.Background(), &pc)
		if pc.RedisRemoteAddress != c.want {
			t.Fatalf("remote %q: got %q", c.remote, pc.RedisRemoteAddress)
		}
	}
}
