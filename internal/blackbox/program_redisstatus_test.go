package blackbox

import (
	"context"
	"testing"
)

func TestRedisStatusAskerReusesAndFresh(t *testing.T) {
	re := &recElev{}
	if _, err := (&RedisStatusAsker{Elev: re, Program: "x.exe"}).RedisStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	if re.elevated || len(re.args) != 2 || re.args[0] != "redis-status" || re.args[1] != "--json" {
		t.Fatalf("args=%v elevated=%v", re.args, re.elevated)
	}

	ce := &countElev{}
	a := &RedisStatusAsker{Elev: ce, Program: "x.exe"}
	for i := 0; i < 5; i++ {
		if _, err := a.RedisStatus(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if ce.n != 1 {
		t.Fatalf("five quick asks started the program %d times, want 1", ce.n)
	}
	if _, err := a.RedisStatus(FreshRedisStatus(context.Background())); err != nil || ce.n != 2 {
		t.Fatalf("a fresh ask must start the program: n=%d err=%v", ce.n, err)
	}

	refused := &countElev{}
	g := &RedisStatusAsker{Elev: refused, Program: "x.exe", Guard: func(string) (func(), error) { return nil, context.Canceled }}
	if _, err := g.RedisStatus(context.Background()); err == nil || refused.n != 0 {
		t.Fatalf("a refused guard must stop the run: n=%d err=%v", refused.n, err)
	}
}
