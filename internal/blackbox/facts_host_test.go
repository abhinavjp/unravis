package blackbox

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeHostsSeams(t *testing.T, deps ...string) string {
	t.Helper()
	k, d, keys := factsKeyDir, configuredDependencies, t.TempDir()
	factsKeyDir = func() (string, error) { return keys, nil }
	configuredDependencies = func(Config) []string { return deps }
	t.Cleanup(func() { factsKeyDir, configuredDependencies = k, d })
	return keys
}

func TestHostsMatchOnlyConfiguredDependenciesAndScrubbed(t *testing.T) {
	keys := fakeHostsSeams(t, "cache.example.test")
	dir := t.TempDir()
	read := func(show bool) (*FactsGroup, string) {
		entries := parseHosts([]byte("\ufeff# c\n10.1.2.3 Cache.example.test other.internal # x\r\n127.0.0.1 secretbox\n"))
		f := &FactsGroup{Host: &HostFacts{rawHosts: entries, hostsOK: true}}
		finishHostFacts(f, Config{Folder: dir, Privacy: &PrivacySettings{ShowNames: show}})
		b, err := json.Marshal(boundFacts(f))
		if err != nil {
			t.Fatal(err)
		}
		return f, string(b)
	}
	f, text := read(false)
	if *f.Host.HostsCount != 3 || f.Host.Hosts == nil || len(f.Host.HostsMatches) != 1 {
		t.Fatalf("%+v", f.Host)
	}
	for _, leak := range []string{"cache", "other", "secretbox", "10.1.2.3"} {
		if strings.Contains(strings.ToLower(text), leak) {
			t.Fatalf("%q leaked: %s", leak, text)
		}
	}
	shown, text := read(true)
	if shown.Host.HostsMatches[0] != (HostsMatch{Name: "cache.example.test", Address: "10.1.2.3"}) || strings.Contains(text, "secretbox") {
		t.Fatalf("%+v %s", shown.Host.HostsMatches, text)
	}
	if *shown.Host.Hosts != *f.Host.Hosts {
		t.Fatal("the fingerprint must not depend on the display setting")
	}
	if _, err := os.Stat(filepath.Join(keys, scrubKeyFile)); err != nil {
		t.Fatal(err)
	}
}

func TestParseListenersAndProcessorsAndLicence(t *testing.T) {
	v4 := make([]byte, 4+24)
	binary.LittleEndian.PutUint32(v4, 2) // says two, holds one
	binary.BigEndian.PutUint16(v4[4+8:], 1433)
	v4[4+4] = 127
	binary.LittleEndian.PutUint32(v4[4+20:], 7)
	got := parseListeners(v4, false, func(uint32) string { return "sqlservr.exe" })
	if len(got) != 1 || got[0] != (ListenerFact{Port: 1433, Program: "sqlservr.exe", Loopback: true}) {
		t.Fatalf("%+v", got)
	}
	rec := func(rel, size int) []byte {
		b := make([]byte, size)
		binary.LittleEndian.PutUint32(b, uint32(rel))      //nolint:gosec // test data
		binary.LittleEndian.PutUint32(b[4:], uint32(size)) //nolint:gosec // test data
		return b
	}
	group := rec(4, 32+48)
	binary.LittleEndian.PutUint16(group[10:], 1)
	group[33] = 8
	buf := append(append(append(append(rec(0, 48), rec(0, 48)...), rec(1, 48)...), rec(3, 48)...), group...)
	if l, c, s, n := parseProcessorInfo(buf); l != 8 || c != 2 || s != 1 || n != 1 {
		t.Fatal(l, c, s, n)
	}
	lic := make([]byte, 80)
	binary.LittleEndian.PutUint32(lic[40+16:], 5)
	binary.LittleEndian.PutUint32(lic[40+20:], 2880)
	if state, grace, _, ok := parseLicence(lic, 2); !ok || state != "notification" || grace != 2880 {
		t.Fatal(state, grace, ok)
	}
}

func TestHostAndExpiryChangesAreListed(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	yes, no, one := true, false, 1
	mk := func(proxy *bool, mem uint64, prog, cert, end string) *FactsGroup {
		return &FactsGroup{
			Host:   &HostFacts{ProxySet: proxy, MemoryBytes: mem, HostsCount: &one, Listeners: []ListenerFact{{Port: 80, Program: prog}}},
			Expiry: &ExpiryFacts{Bindings: []BindingFact{{Port: 443, ID: cert, NotAfter: end}}, Chains: []ChainFact{{ID: "aaaaaaaa", NotAfter: end, Depth: 2}}},
		}
	}
	v := BuildFactsView([]Sample{
		{T: at, Facts: mk(&no, 8<<30, "w3wp.exe", "11111111", "2027-06-01T00:00:00Z")},
		{T: at.Add(time.Hour), Facts: mk(&yes, 16<<30, "nginx.exe", "22222222", "2026-12-11T00:00:00Z")},
	})
	var what []string
	for _, c := range v.Changes {
		what = append(what, c.What)
	}
	if got := strings.Join(what, ","); got != "memory,system-proxy,listener-program,chain-end,tls-binding-certificate" {
		t.Fatal(got)
	}
	if b := v.Latest.Expiry.Bindings[0]; b.State != "ends-soon" || b.DaysLeft != 9 {
		t.Fatalf("%+v", b)
	}
}

func TestChainFactTakesTheEarliestEnd(t *testing.T) {
	a := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, keep := chainFact("x", []time.Time{a}, false); keep {
		t.Fatal("a chain of one is in the certificate list already")
	}
	c, keep := chainFact("x", []time.Time{a, a.AddDate(0, -1, 0)}, false)
	if !keep || !c.Issuer || c.NotAfter != "2026-12-01T00:00:00Z" {
		t.Fatalf("%+v", c)
	}
}

func TestWorstCaseHostAndExpiryStayUnder16KB(t *testing.T) {
	long := strings.Repeat("x", 500)
	yes, n := true, 100000
	h := &HostFacts{CPUModel: long, LogicalCPUs: 1024, PhysicalCPUs: 512, Sockets: 8, NUMANodes: 8, MemoryBytes: 1 << 60,
		BIOSVersion: long, BIOSDate: long, Licence: "non-genuine-grace", GraceDays: 100000, LicenceEnds: "2027-01-01T00:00:00Z",
		TimeSource: "AllSync", PowerPlan: "high-performance", DateFormat: long, Decimal: long, ProxySet: &yes,
		Hosts: &SetFact{Count: n, Hash: "0123456789abcdef"}, HostsCount: &n}
	for i := range 2000 {
		h.Listeners = append(h.Listeners, ListenerFact{Port: 60000 + i, Program: long, Loopback: true})
	}
	e := &ExpiryFacts{}
	for i := range 200 {
		id := fmt.Sprintf("%08x", i)
		h.HostsMatches = append(h.HostsMatches, HostsMatch{Name: clip(long), Address: "h:0123456789abcdef"})
		e.Chains = append(e.Chains, ChainFact{ID: id, NotAfter: "2027-01-01T00:00:00Z", Depth: 16, Issuer: true, Partial: true})
		e.Bindings = append(e.Bindings, BindingFact{Port: 60000 + i, SNI: true, ID: id, NotAfter: "2027-01-01T00:00:00Z"})
	}
	b, err := json.Marshal(boundFacts(&FactsGroup{Host: h, Expiry: e}))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) >= 16<<10 {
		t.Fatalf("%d bytes", len(b))
	}
}
