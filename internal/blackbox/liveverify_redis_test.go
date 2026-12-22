package blackbox

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"
	"time"

	"api-audit-explorer/internal/bbredis"
	"api-audit-explorer/internal/sealedfile"
)

// TestLiveVerifyRedisRecording is driven by tools/live-verify (BL-none: verification harness). It is skipped
// unless UNRAVIS_LIVE_VERIFY_REDIS_PORT is set. It points the REAL Redis group, recorder and store at a throwaway
// server on a loopback port and writes a recording into UNRAVIS_LIVE_VERIFY_OUT, which the harness then reads with the
// real `unravis blackbox inspect --offline` and its --from/--to window. The Windows listener-trust check is bypassed
// ONLY here (a throwaway process is not an installed service) and the harness evidence says so.
func TestLiveVerifyRedisRecording(t *testing.T) {
	portText, out := os.Getenv("UNRAVIS_LIVE_VERIFY_REDIS_PORT"), os.Getenv("UNRAVIS_LIVE_VERIFY_OUT")
	if portText == "" || out == "" {
		t.Skip("driven by tools/live-verify only")
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	start, err := time.Parse(time.RFC3339, os.Getenv("UNRAVIS_LIVE_VERIFY_START"))
	if err != nil {
		t.Fatal(err)
	}
	n, _ := strconv.Atoi(os.Getenv("UNRAVIS_LIVE_VERIFY_SAMPLES"))
	if n < 1 {
		n = 40
	}
	oldCheck := bbredis.ListenerCheck
	bbredis.ListenerCheck = func(*bbredis.Client, int) error { return nil }
	oldDial := redisDial
	redisDial = func(_ int, timeout time.Duration) (*bbredis.Client, error) { return bbredis.Dial(port, timeout) }
	oldProt := redisProtector
	redisProtector = func() (sealedfile.Protector, error) { return xorSealer{}, nil }
	t.Cleanup(func() { bbredis.ListenerCheck, redisDial, redisProtector = oldCheck, oldDial, oldProt })

	cfg := Default()
	cfg.Name = "liveverify"
	cfg.Folder = out
	cfg.Record.LogsCatalogue = false
	cfg.Redis = &RedisSettings{Profile: RedisProfileEverything}
	if err := os.MkdirAll(RedisDataDir(cfg.Folder), 0o700); err != nil {
		t.Fatal(err)
	}
	g, err := newRedisGroup(GroupDeps{Config: cfg})
	if err != nil {
		t.Fatalf("no Redis answered on the loopback port: %v", err)
	}
	clk := &clock{t: start}
	st := openT(t, cfg.Folder, "lv1", clk)
	gc := NewGroupCollector(&gateHost{release: make(chan struct{})}, []Group{g}, NewBudget(15))
	var mono time.Duration
	r := NewRecorder(RecorderOptions{Config: cfg, Store: st, Collector: gc, Disk: &pctDisk{pct: 80}, RunID: "lv1",
		Now: clk.now, Mono: func() time.Duration { return mono }})
	for i := 0; i < n; i++ {
		r.Tick(clk.t)
		clk.t = clk.t.Add(15 * time.Second)
		mono += 15 * time.Second
	}
	_ = r.stop("liveverify")
	b, _ := json.Marshal(map[string]any{"samples": st.Manifest().SampleCount(), "dir": st.Dir()})
	_ = os.WriteFile(out+".result.json", b, 0o600) //nolint:gosec // G703: opt-in live test; the path comes from the harness's own environment variable
}
