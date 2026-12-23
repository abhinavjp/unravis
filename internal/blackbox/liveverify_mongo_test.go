package blackbox

import (
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"api-audit-explorer/internal/bbmongo"
	"api-audit-explorer/internal/sealedfile"
)

// TestLiveVerifyMongoRecording is the MongoDB twin of TestLiveVerifyRedisRecording (tools/live-verify/mongo.sh). It points the
// REAL mongo and mongoOps groups, recorder and store at a throwaway MongoDB and writes a recording into
// UNRAVIS_LIVE_VERIFY_OUT. The Windows listener-trust check is bypassed ONLY here.
func TestLiveVerifyMongoRecording(t *testing.T) {
	// The product's own read-only role script, for the harness to run as the administrator: the account is the one an owner makes.
	if path := os.Getenv("UNRAVIS_LIVE_VERIFY_MONGO_SCRIPT"); path != "" {
		if err := os.WriteFile(path, []byte(MongoAclScript()), 0o600); err != nil { //nolint:gosec // G703: the script path the harness names
			t.Fatal(err)
		}
		return
	}
	portText, out := os.Getenv("UNRAVIS_LIVE_VERIFY_MONGO_PORT"), os.Getenv("UNRAVIS_LIVE_VERIFY_OUT")
	if portText == "" || out == "" {
		t.Skip("driven by tools/live-verify only")
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	oldCheck, oldProt := bbmongo.ListenerCheck, mongoProtector
	bbmongo.ListenerCheck = func(net.Conn, int, time.Time) error { return nil }
	mongoProtector = func() (sealedfile.Protector, error) { return xorSealer{}, nil }
	t.Cleanup(func() { bbmongo.ListenerCheck, mongoProtector = oldCheck, oldProt })

	cfg := Default()
	cfg.Name = "liveverify"
	cfg.Folder = out
	cfg.Record.LogsCatalogue = false
	cfg.Mongo = &MongoSettings{Profile: MongoProfileEverything, Port: port}
	if err := os.MkdirAll(MongoDataDir(cfg.Folder), 0o700); err != nil {
		t.Fatal(err)
	}
	cred := bbmongo.Credential{User: os.Getenv("UNRAVIS_LIVE_VERIFY_MONGO_USER"), Password: os.Getenv("UNRAVIS_LIVE_VERIFY_MONGO_PASSWORD"),
		Host: "127.0.0.1", Port: port, AuthDB: "admin", TLSMode: "off"}
	if err := bbmongo.SaveCredential(MongoDataDir(cfg.Folder), cred, xorSealer{}); err != nil {
		t.Fatal(err)
	}
	var groups []Group
	for _, f := range []GroupFactory{newMongoGroup, newMongoOpsGroup} {
		g, err := f(GroupDeps{Config: cfg})
		if err != nil {
			t.Fatalf("no MongoDB answered on the loopback port: %v", err)
		}
		groups = append(groups, g)
	}
	// Real time: the server's own counters and the profiler's window are real.
	clk := &clock{t: time.Now().UTC()}
	st := openT(t, cfg.Folder, "lv1", clk)
	gc := NewGroupCollector(&gateHost{release: make(chan struct{})}, groups, NewBudget(15))
	var mono time.Duration
	r := NewRecorder(RecorderOptions{Config: cfg, Store: st, Collector: gc, Disk: &pctDisk{pct: 80}, RunID: "lv1",
		Now: clk.now, Mono: func() time.Duration { return mono }})
	for i := 0; i < 8; i++ {
		r.Tick(clk.t)
		time.Sleep(5 * time.Second)
		clk.t = time.Now().UTC()
		mono += 5 * time.Second
	}
	_ = r.stop("liveverify")
	t.Logf("liveverify: %d samples recorded", st.Manifest().SampleCount())
}
