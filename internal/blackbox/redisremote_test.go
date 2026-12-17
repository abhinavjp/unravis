package blackbox

import (
	"encoding/json"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbredis"
)

// BL-1195: the recorder reads a Redis on another server from the sealed address, sends the password only there, and drops
// the connection when the address changes.
func TestRedisRecorderReadsAnotherServerAndFollowsItsSealedAddress(t *testing.T) {
	cfg := redisTestConfig(t, "")
	oldAllowed, oldLocal, oldCheck := bbredis.RemoteAddrAllowed, redisHostIsLocal, bbredis.ListenerCheck
	defer func() {
		bbredis.RemoteAddrAllowed, redisHostIsLocal, bbredis.ListenerCheck = oldAllowed, oldLocal, oldCheck
	}()

	a, b := newRedisFake(t), newRedisFake(t)
	a.password, b.password = "secret-a", "secret-b"
	ports := map[string]net.Addr{"a.example": a.ln.Addr(), "b.example": b.ln.Addr()}
	oldDial := redisDialRemote
	defer func() { redisDialRemote = oldDial }()
	redisDialRemote = func(e bbredis.Endpoint, to time.Duration) (*bbredis.Client, error) {
		return bbredis.Dial(ports[e.Host].(*net.TCPAddr).Port, to)
	}
	redisHostIsLocal = func(string) bool { return false }
	bbredis.ListenerCheck = func(*bbredis.Client, int) error {
		t.Error("the local listener check ran for another server")
		return nil
	}

	dir := RedisDataDir(cfg.Folder)
	save := func(host, pw string) {
		t.Helper()
		e := bbredis.Endpoint{Host: host, Port: 6379, IP: "10.1.2.3"}
		if err := bbredis.SaveRemote(dir, "", pw, e, xorSealer{}); err != nil {
			t.Fatal(err)
		}
	}
	save("a.example", "secret-a")
	g, err := newRedisGroup(GroupDeps{Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = g.(*redisGroup).Close() }()
	if got := collectN(t, g, 1)[0]; got.State != RedisOK {
		t.Fatalf("state %s", got.State)
	}
	st := ReadRedisStatus(cfg.Folder, time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC))
	w := DescribeRedis(st, time.Now())
	if st.RemoteAddress != "a.example:6379" || st.Encryption != "off" || !strings.Contains(w.Warning, "NOT encrypted") {
		t.Fatalf("%+v / %+v", st, w)
	}
	time.Sleep(20 * time.Millisecond) // the file time must move
	save("b.example", "secret-b")
	got := collectN(t, g, 1)[0]
	if got.State != RedisOK {
		t.Fatalf("state %s", got.State)
	}
	for _, c := range b.commands() {
		if strings.Contains(strings.Join(c, " "), "secret-a") {
			t.Fatal("the old server's password reached the new server")
		}
	}
	for _, c := range a.commands() {
		if strings.Contains(strings.Join(c, " "), "secret-b") {
			t.Fatal("the new password reached the old server")
		}
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "secret-b") {
		t.Fatal("the sample holds the password")
	}
}

func TestRedisRemoteRefusesSpecialAddresses(t *testing.T) {
	for _, h := range []string{"127.0.0.1", "169.254.169.254", "0.0.0.0", "224.0.0.1", "::1", "fe80::1", ""} {
		if bbredis.ValidRemoteHost(h) {
			t.Errorf("%q was accepted", h)
		}
	}
	for _, a := range []string{"127.0.0.1", "169.254.1.1"} {
		if bbredis.RemoteAddrAllowed(netip.MustParseAddr(a)) {
			t.Errorf("%s may be dialled", a)
		}
	}
	// A plain connection must have the pinned address, and never dials without it.
	if (bbredis.Endpoint{Host: "cache", Port: 6379}).Valid() {
		t.Error("a plain endpoint without a pinned address is valid")
	}
}
