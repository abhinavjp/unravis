package blackbox

import (
	"net"
	"strings"
	"testing"
	"time"
)

// The recorder runs on servers too, and only talks to a Redis or Mongo on its own machine: the words say "machine".
func TestRedisMongoWordsNeverSayThisPC(t *testing.T) {
	const bad = "on this PC"
	for _, c := range catalogue {
		switch c.Group {
		case "redis", "mongo", "mongoOps":
			if strings.Contains(c.Title, bad) || strings.Contains(c.Needs, bad) {
				t.Errorf("%s: %q / %q says %q", c.ID, c.Title, c.Needs, bad)
			}
		}
	}
	for name, m := range map[string]map[string]string{
		"redisSay": redisSay, "redisSayVersionUnknown": redisSayVersionUnknown, "mongoSay": mongoSay,
		"redisReasonWords": redisReasonWords, "mongoReasonWords": mongoReasonWords,
	} {
		for k, v := range m {
			if strings.Contains(v, bad) {
				t.Errorf("%s[%s] says %q: %s", name, k, bad, v)
			}
		}
	}
}

// A state change is one diagnostics line; the same state on the next beat is none.
func TestRedisMongoStateChangeDiagLine(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	d := OpenDiagLog(dir, func() time.Time { return now })
	defer d.Close()
	cfg := Config{Folder: t.TempDir()}
	rg := &redisGroup{cfg: cfg, dir: RedisDataDir(cfg.Folder), diag: d}
	mg := &mongoGroup{cfg: cfg, dir: MongoDataDir(cfg.Folder), diag: d}
	for i := 0; i < 3; i++ {
		rg.publish(now, &RedisGroup{State: RedisDown})
		mg.publish(now, &MongoGroup{State: MongoDown})
	}
	rg.publish(now, &RedisGroup{State: RedisOK})
	got := string(ReadDiagTail(dir, 8192))
	for _, w := range []string{"redis state=down", "mongo state=down", "redis state=ok"} {
		if n := strings.Count(got, w); n != 1 {
			t.Errorf("want %q once, found %d in:\n%s", w, n, got)
		}
	}
}

// The Redis and Mongo factories hand the diagnostics log to their group, so a state change reaches it.
func TestRedisMongoFactoriesPassTheDiagLog(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	d := OpenDiagLog(t.TempDir(), time.Now)
	defer d.Close()
	cfg := Config{Folder: t.TempDir(), Redis: &RedisSettings{Port: port}, Mongo: &MongoSettings{Port: port}}
	deps := GroupDeps{Config: cfg, Diag: d}
	g, err := newRedisGroup(deps)
	if err != nil {
		t.Fatal(err)
	}
	if g.(*redisGroup).diag != d {
		t.Error("newRedisGroup dropped GroupDeps.Diag")
	}
	m, err := newMongoGroup(deps)
	if err != nil {
		t.Fatal(err)
	}
	if m.(*mongoGroup).diag != d {
		t.Error("newMongoGroup dropped GroupDeps.Diag")
	}
}
