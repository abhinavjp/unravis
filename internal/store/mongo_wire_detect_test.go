package store

import (
	"context"
	"strings"
	"testing"
	"time"
)

// BL-1027 / BL-AUD-061: the version check at connect must name the server's generation for every MongoDB, old ones included. The wire
// probe used to run a command (isMaster through RunCommand), which waits for server selection; both bundled drivers refuse to select a
// server older than they support, so the probe never answered for MongoDB 3.4 and the 3.4 path was never chosen. The probe now reads
// the wire version from the driver's own handshake (a heartbeat), which every server answers.
func TestWireProbeNamesMongo34ServerFromTheHandshake(t *testing.T) {
	fake := startFakeOldMongo(t, 5)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	wire, err := probeMongoWireVersion(ctx, fake.uri(), nil)
	if err != nil || wire != 5 {
		t.Fatalf("probe of a MongoDB 3.4 handshake = wire %d, error %v; want wire 5 and no error", wire, err)
	}
	if _, opMsgs := fake.counts(); opMsgs != 0 {
		t.Fatalf("the probe sent %d OP_MSG commands to a 3.4 server; want none (it reads the handshake only)", opMsgs)
	}
}

func TestWireProbeNamesMongo42ServerFromTheHandshake(t *testing.T) {
	fake := startFakeOldMongo(t, 8)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	wire, err := probeMongoWireVersion(ctx, fake.uri(), nil)
	if err != nil || wire != 8 {
		t.Fatalf("probe of a MongoDB 4.2 handshake = wire %d, error %v; want wire 8 and no error", wire, err)
	}
}

func TestWireProbeGivesUpWithinItsDeadlineWhenNothingAnswers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// Port 1 on the loopback refuses at once on every platform; the probe must return an error, not hang, and (review of BL-AUD-061,
	// SHOULD 8) it returns on the failed heartbeat rather than waiting out its own deadline.
	start := time.Now()
	if wire, err := probeMongoWireVersion(ctx, "mongodb://127.0.0.1:1/?directConnection=true", nil); err == nil {
		t.Fatalf("probe of a closed port = wire %d and no error; want an error", wire)
	}
	if took := time.Since(start); took >= wireProbeTimeout/2 {
		t.Fatalf("probe of a closed port took %v; want it to stop at the failed heartbeat, well before its %v deadline", took, wireProbeTimeout)
	}
}

func TestSeedHostsSpellHostsAsTheDriverDoes(t *testing.T) {
	got := seedHosts("mongodb://A.example,b.example:27018/db")
	want := []string{"a.example:27017", "b.example:27018"}
	if strings.Join(got, " ") != strings.Join(want, " ") || seedHosts("mongodb+srv://c.example/db") != nil || seedHosts("mongodb://[::1]/db")[0] != "[::1]:27017" {
		t.Fatalf("seedHosts = %v; want %v and none for mongodb+srv", got, want)
	}
}

// The finding behind the version note: the MongoDB driver v1.17 that the kept 3.4 path uses needs wire version 6 (MongoDB 3.6) or
// later, so it refuses a 3.4 server before sending any command. If a later driver or a reader of our own reads 3.4 again, this test fails:
// then flip mongoversion's mongo34Readable and the note says the server is read.
func TestBundledLegacyDriverRefusesMongo34(t *testing.T) {
	fake := startFakeOldMongo(t, 5)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	legacy, err := newLegacyMongoHandle(ctx, fake.uri(), nil)
	if err != nil {
		t.Fatalf("construct the legacy client: %v", err)
	}
	defer closeClientWithTimeout(legacy)
	err = legacy.Ping(ctx)
	if err == nil || !strings.Contains(err.Error(), "wire version 5") {
		t.Fatalf("legacy Ping against a MongoDB 3.4 handshake = %v; want the driver's wire version refusal", err)
	}
	if _, opMsgs := fake.counts(); opMsgs != 0 {
		t.Fatalf("the legacy driver sent %d OP_MSG commands to a 3.4 server; want none (it refuses before any command)", opMsgs)
	}
}

func TestHeartbeatHostKeepsIPv6(t *testing.T) {
	for in, want := range map[string]string{"A.example:27017[-1]": "a.example:27017", "[::1]:27017[-3]": "[::1]:27017", "b.example:27018": "b.example:27018"} {
		if got := heartbeatHost(in); got != want {
			t.Fatalf("heartbeatHost(%q) = %q; want %q", in, got, want)
		}
	}
}
