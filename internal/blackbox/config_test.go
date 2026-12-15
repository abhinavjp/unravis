package blackbox

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestDefaultsMatchDecisions(t *testing.T) {
	c := Default()
	c.Name = "web-01"
	if runtime.GOOS == "windows" { // the default folder and logs folder are Windows paths
		if err := c.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	if c.Folder != `D:\UnravisBlackbox` || c.KeepDays != 7 || c.MaxGB != 2 || c.MinFreePercent != 10 || c.Port != 7788 || c.IntervalSeconds != 15 {
		t.Fatalf("defaults drifted from A31/A37: %+v", c)
	}
	if c.Probe.Enabled {
		t.Fatal("the probe block must be off")
	}
}

func TestChooseFolder(t *testing.T) {
	if got := ChooseFolder(func(string) bool { return true }); got != DefaultFolder {
		t.Fatal(got)
	}
	if got := ChooseFolder(func(string) bool { return false }); got != FallbackFolder {
		t.Fatal(got)
	}
}

func TestParseConfigFillsDefaultsAndKeepsProbeOff(t *testing.T) {
	c, err := ParseConfig(localJSON(t, `{"name":"sql-prod-01"}`))
	if err != nil {
		t.Fatal(err)
	}
	if c.KeepDays != 7 || c.Port != 7788 || c.Bind != "127.0.0.1" || len(c.LogPaths) != 1 || c.Probe.Enabled {
		t.Fatalf("%+v", c)
	}
	if !c.Record.Processes || !c.Record.LogsCatalogue || c.Record.CopyLogsOnSnapshot {
		t.Fatalf("record defaults: %+v", c.Record)
	}
}

func TestParseConfigAcceptsByteOrderMark(t *testing.T) {
	// PowerShell's Out-File writes a UTF-8 BOM.
	if _, err := ParseConfig(append([]byte("\xEF\xBB\xBF"), localJSON(t, `{"name":"a"}`)...)); err != nil {
		t.Fatal(err)
	}
}

func TestParseConfigRefusals(t *testing.T) {
	cases := map[string]string{
		"typo in a key":         `{"name":"a","keepDay":3}`,
		"no name":               `{}`,
		"bad name":              `{"name":"a b"}`,
		"name with path":        `{"name":"..\\x"}`,
		"relative folder":       `{"name":"a","folder":"rec"}`,
		"zero keepDays":         `{"name":"a","keepDays":0}`,
		"negative keepDays":     `{"name":"a","keepDays":-1}`,
		"zero maxGB":            `{"name":"a","maxGB":0}`,
		"zero free":             `{"name":"a","minFreePercent":0}`,
		"free above 50":         `{"name":"a","minFreePercent":90}`,
		"port 0":                `{"name":"a","port":0}`,
		"port too high":         `{"name":"a","port":70000}`,
		"odd interval":          `{"name":"a","intervalSeconds":7}`,
		"probe on":              `{"name":"a","probe":{"enabled":true}}`,
		"relative log path":     `{"name":"a","logPaths":["logs"]}`,
		"trailing text":         `{"name":"a"} {"name":"b"}`,
		"not json":              `name: a`,
		"empty file":            ``,
		"wrong type for a port": `{"name":"a","port":"7788"}`,
	}
	for label, text := range cases {
		_, err := ParseConfig([]byte(text))
		if !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("%s: want ErrInvalidConfig, got %v", label, err)
		}
	}
}

func TestParseConfigHousekeepingMessageSaysItCannotBeOff(t *testing.T) {
	_, err := ParseConfig(localJSON(t, `{"name":"a","keepDays":0}`))
	if err == nil || !strings.Contains(err.Error(), "cannot be turned off") {
		t.Fatal(err)
	}
}

func TestSaveAndLoadRoundTripWithBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "blackbox.json")
	c := localDefault(t)
	c.Name = "web-01"
	c.Folder = filepath.Join(dir, "rec")
	if err := SaveConfig(path, c, true); err != nil {
		t.Fatal(err)
	}
	c.KeepDays = 3
	if err := SaveConfig(path, c, true); err != nil {
		t.Fatal(err)
	}
	got, err := LoadConfig(path)
	if err != nil || got.KeepDays != 3 || got.Name != "web-01" {
		t.Fatalf("%+v %v", got, err)
	}
	old, err := LoadConfig(path + ".bak")
	if err != nil || old.KeepDays != 7 {
		t.Fatalf("backup should hold the previous file: %+v %v", old, err)
	}
	// No temporary file is left next to it.
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Fatalf("temporary file left: %s", e.Name())
		}
	}
}

func TestSaveConfigRefusesInvalidAndKeepsOldFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "blackbox.json")
	c := localDefault(t)
	c.Name = "ok"
	c.Folder = filepath.Join(dir, "rec")
	if err := SaveConfig(path, c, false); err != nil {
		t.Fatal(err)
	}
	c.KeepDays = 0
	if err := SaveConfig(path, c, false); !errors.Is(err, ErrInvalidConfig) {
		t.Fatal(err)
	}
	if got, err := LoadConfig(path); err != nil || got.KeepDays != 7 {
		t.Fatalf("old file must survive: %+v %v", got, err)
	}
}

func TestMarshalShowsEmptyProbeBlock(t *testing.T) {
	c := Default()
	c.Name = "x"
	b, _ := c.Marshal()
	if !strings.Contains(string(b), `"probe": {`) || !strings.Contains(string(b), `"enabled": false`) {
		t.Fatalf("probe block missing:\n%s", b)
	}
}

// A53: without the owner's opt-in the status page answers on loopback only.
func TestDefaultBindIsLoopbackNotEveryInterface(t *testing.T) {
	if DefaultBind != "127.0.0.1" || Default().Bind != "127.0.0.1" {
		t.Fatalf("default bind is %q, want 127.0.0.1 (A53)", Default().Bind)
	}
	c, err := ParseConfig(localJSON(t, `{"name":"a"}`))
	if err != nil || c.Bind != "127.0.0.1" {
		t.Fatalf("a file with no bind must listen on loopback: %+v %v", c, err)
	}
}

var unsafeFolderCases = []string{
	`D:\`, `C:\`, `C:`, `\\files01\share`, `D:\Windows`, `C:\Windows\System32\blackbox`,
	`C:\Program Files`, `C:\Program Files\Unravis`, `C:\Program Files (x86)\x`, `C:\Users`, `D:\ProgramData`,
}

// Review F6.2: recordings are deleted from this folder, so it must be one the
// Blackbox owns.
func TestValidateRefusesDriveRootsAndSystemFolders(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows paths")
	}
	for _, p := range unsafeFolderCases {
		c := Default()
		c.Name = "box"
		c.Folder = p
		if !filepath.IsAbs(p) {
			continue // refused earlier, as not a full path
		}
		if err := c.Validate(); err == nil || !strings.Contains(err.Error(), `"folder"`) {
			t.Errorf("folder %q accepted: %v", p, err)
		}
	}
	for _, p := range []string{`D:\UnravisBlackbox`, `C:\UnravisBlackbox`, `E:\data\bb`, `C:\Users\svc\bb`, `\\files01\share\bb`, `C:\ProgramData\Unravis\bb`} {
		c := Default()
		c.Name = "box"
		c.Folder = p
		if err := c.Validate(); err != nil {
			t.Errorf("folder %q refused: %v", p, err)
		}
	}
}

func TestBindMustBeAnAddressOrAName(t *testing.T) {
	good := []string{"127.0.0.1", "0.0.0.0", "::1", "localhost", "web-01", "web-01.corp.example"}
	for _, bind := range good {
		c := localDefault(t)
		c.Name = "web-01"
		c.Bind = bind
		if err := c.Validate(); err != nil {
			t.Errorf("bind %q refused: %v", bind, err)
		}
	}
	bad := []string{"", " ", "not an address !!", "999.1.1.1", "1.2.3", "web 01", "-web", "web-", "a..b", "http://x"}
	for _, bind := range bad {
		c := localDefault(t)
		c.Name = "web-01"
		c.Bind = bind
		err := c.Validate()
		if !errors.Is(err, ErrBadBind) || !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("bind %q: want ErrBadBind, got %v", bind, err)
		}
	}
}

func TestPlainReasonHasNoFileOrFieldNames(t *testing.T) {
	c := localDefault(t)
	c.Name = "web-01"
	c.Bind = "not an address !!"
	got := PlainReason(c.Validate())
	if got == "" || strings.Contains(got, `"`) || strings.Contains(got, "blackbox.json") || strings.Contains(got, "bind") {
		t.Fatalf("bind sentence = %q", got)
	}
	if !strings.Contains(got, "Listens on") {
		t.Fatalf("bind sentence = %q", got)
	}
	if runtime.GOOS == "windows" {
		c = Default()
		c.Name = "web-01"
		c.Folder = `C:\Windows\System32`
		err := c.Validate()
		if !errors.Is(err, ErrUnsafeFolder) {
			t.Fatalf("system folder: %v", err)
		}
		got = PlainReason(err)
		if got == "" || strings.Contains(got, `"folder"`) || strings.Contains(got, "blackbox.json") || !strings.Contains(got, DefaultFolder) {
			t.Fatalf("folder sentence = %q", got)
		}
	}
	if PlainReason(errors.New("other")) != "" || PlainReason(nil) != "" {
		t.Fatal("PlainReason invents a sentence for other errors")
	}
}

// BBX-1-03: owner-selected targets are pool/service names only.

func TestTargetsValid(t *testing.T) {
	cases := []Target{
		{Kind: "appPool", Name: "Payroll API"},
		{Kind: "service", Name: "EmailSvc"},
	}
	for _, target := range cases {
		c := localDefault(t)
		c.Name = "web-01"
		c.Targets = []Target{target}
		if err := c.Validate(); err != nil {
			t.Errorf("target %+v refused: %v", target, err)
		}
	}
}

func TestTargetsBadKind(t *testing.T) {
	for _, kind := range []string{"process", "AppPool", "Service", ""} {
		c := localDefault(t)
		c.Name = "web-01"
		c.Targets = []Target{{Kind: kind, Name: "EmailSvc"}}
		if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("kind %q: want ErrInvalidConfig, got %v", kind, err)
		}
	}
}

func TestTargetsBadName(t *testing.T) {
	bad := []string{
		``,
		`back\slash`,
		`C:pool`,
		`a/b`, `a*b`, `a?b`, `a"b`, `a<b`, `a>b`, `a|b`,
		"a\tb", "a\nb", "a\x01b",
		strings.Repeat("x", 129),
	}
	for _, name := range bad {
		c := localDefault(t)
		c.Name = "web-01"
		c.Targets = []Target{{Kind: "appPool", Name: name}}
		if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("name %q: want ErrInvalidConfig, got %v", name, err)
		}
	}
	good := []string{"Payroll API", "My.App-Pool (v2)", strings.Repeat("x", 128)}
	for _, name := range good {
		c := localDefault(t)
		c.Name = "web-01"
		c.Targets = []Target{{Kind: "appPool", Name: name}}
		if err := c.Validate(); err != nil {
			t.Errorf("name %q refused: %v", name, err)
		}
	}
}

func TestTargetsTooMany(t *testing.T) {
	c := localDefault(t)
	c.Name = "web-01"
	c.Targets = make([]Target, 33)
	for i := range c.Targets {
		c.Targets[i] = Target{Kind: "service", Name: fmt.Sprintf("svc-%d", i)}
	}
	if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("33 targets: want ErrInvalidConfig, got %v", err)
	}
	c.Targets = c.Targets[:32]
	if err := c.Validate(); err != nil {
		t.Fatalf("32 targets refused: %v", err)
	}
}

func TestTargetsDuplicate(t *testing.T) {
	c := localDefault(t)
	c.Name = "web-01"
	c.Targets = []Target{
		{Kind: "service", Name: "EmailSvc"},
		{Kind: "service", Name: "EmailSvc"},
	}
	if err := c.Validate(); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("duplicate (kind,name): want ErrInvalidConfig, got %v", err)
	}
	// The same name under a different kind is a different pair, not a duplicate.
	c.Targets = []Target{
		{Kind: "appPool", Name: "EmailSvc"},
		{Kind: "service", Name: "EmailSvc"},
	}
	if err := c.Validate(); err != nil {
		t.Fatalf("same name, different kind refused: %v", err)
	}
}

func TestTargetsEmptyOK(t *testing.T) {
	c := localDefault(t)
	c.Name = "web-01"
	if len(c.Targets) != 0 {
		t.Fatalf("default targets must be empty: %+v", c.Targets)
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	got, err := ParseConfig(localJSON(t, `{"name":"a"}`))
	if err != nil || len(got.Targets) != 0 {
		t.Fatalf("a file with no targets must stay machine-wide: %+v %v", got, err)
	}
}

func TestTargetsRoundTrip(t *testing.T) {
	c := localDefault(t)
	c.Name = "web-01"
	c.Targets = []Target{
		{Kind: "appPool", Name: "Payroll API"},
		{Kind: "service", Name: "EmailSvc"},
	}
	b, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"targets"`) || !strings.Contains(string(b), `"kind": "appPool"`) || !strings.Contains(string(b), `"name": "Payroll API"`) {
		t.Fatalf("targets missing from marshalled config:\n%s", b)
	}
	got, err := ParseConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Targets) != len(c.Targets) {
		t.Fatalf("round trip lost targets: %+v", got.Targets)
	}
	for i := range c.Targets {
		if got.Targets[i] != c.Targets[i] {
			t.Fatalf("round trip changed target %d: %+v != %+v", i, got.Targets[i], c.Targets[i])
		}
	}
	// omitempty: a machine-wide config writes no targets key.
	c.Targets = nil
	b, err = c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), `"targets"`) {
		t.Fatalf("empty targets must be omitted:\n%s", b)
	}
}

// TestProbeTrustAnchor proves the SQL trust-anchor config shape: absolute
// credential-free PEM/DER paths, the CA pair set together, the two anchor
// modes never mixed, and a plain host name. The probe stays off throughout.
func TestProbeTrustAnchor(t *testing.T) {
	certPath := filepath.Join(t.TempDir(), "sql.pem")
	caPath := filepath.Join(t.TempDir(), "ca.pem")
	base := localDefault(t)
	base.Name = "web-01"

	ok := []Probe{
		{}, // no anchor: default self-signed still fails closed at connect
		{ServerCertificate: certPath},
		{Certificate: caPath, HostNameInCertificate: "sql.local"},
	}
	for i, p := range ok {
		c := base
		c.Probe = p
		if err := c.Validate(); err != nil {
			t.Errorf("case %d: valid anchor refused: %v", i, err)
		}
	}

	bad := []Probe{
		{ServerCertificate: "sql.pem"},                                                         // relative
		{ServerCertificate: filepath.Join(t.TempDir(), "sql.txt")},                             // wrong ext
		{ServerCertificate: certPath + ";password=x"},                                          // credentials
		{ServerCertificate: certPath + "user id=sa"},                                           // credentials
		{Certificate: "ca.pem", HostNameInCertificate: "sql.local"},                            // relative CA
		{Certificate: caPath},                                                                  // half pair
		{HostNameInCertificate: "sql.local"},                                                   // half pair
		{Certificate: caPath, HostNameInCertificate: "sa:pw@host"},                             // credential host
		{Certificate: caPath, HostNameInCertificate: "bad name"},                               // not a host
		{ServerCertificate: certPath, Certificate: caPath, HostNameInCertificate: "sql.local"}, // mixed
	}
	for i, p := range bad {
		c := base
		c.Probe = p
		if err := c.Validate(); err == nil {
			t.Errorf("case %d: bad anchor accepted: %+v", i, p)
		} else if !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("case %d: err = %v; want ErrInvalidConfig", i, err)
		}
	}

	// The anchors round-trip through blackbox.json and stay off-by-default.
	c := base
	c.Probe = Probe{Certificate: caPath, HostNameInCertificate: "sql.local"}
	b, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	if got.Probe != c.Probe || got.Probe.Enabled {
		t.Fatalf("probe round trip changed: %+v", got.Probe)
	}
}

// TestProbeReach pins BL-811: a local port or a local named instance, never
// both, never a host, and they round-trip while probe.enabled stays false.
func TestProbeReach(t *testing.T) {
	base := testConfig(t) // folder and log folder valid on this OS; Default() holds Windows-only paths
	base.Name = "web-01"
	ok := []Probe{
		{Port: 1},
		{Port: 1655},
		{Port: 65535},
		{Instance: "SQL2022"},
		{Instance: "_inst_1"},
		{Instance: "A234567890123456"}, // 16 characters
		{Port: 1655, ServerCertificate: filepath.Join(t.TempDir(), "server.der")},
	}
	for i, p := range ok {
		c := base
		c.Probe = p
		if err := c.Validate(); err != nil {
			t.Errorf("ok case %d (%+v): %v", i, p, err)
		}
	}
	bad := []Probe{
		{Port: -1},
		{Port: 65536},
		{Port: 1 << 40},
		{Instance: "A2345678901234567"},   // 17 characters
		{Instance: "1abc"},                // starts with a digit
		{Instance: "a b"},                 // space
		{Instance: `a\b`},                 // separator
		{Instance: "a;b"},                 // DSN metacharacter
		{Instance: "a=b"},                 // DSN metacharacter
		{Instance: "a$"},                  // no dollar sign
		{Instance: "a#"},                  // no hash
		{Instance: `host\INST`},           // a host is not accepted
		{Instance: "sql.corp.example"},    // a dotted name is a host
		{Instance: "MSSQLSERVER"},         // the default instance has no name
		{Instance: "default"},             // ditto
		{Port: 1655, Instance: "SQL2022"}, // mutually exclusive
	}
	for i, p := range bad {
		c := base
		c.Probe = p
		err := c.Validate()
		if err == nil {
			t.Errorf("bad case %d accepted: %+v", i, p)
		} else if !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("bad case %d: err = %v; want ErrInvalidConfig", i, err)
		}
	}
	// probe.enabled is still refused; the reach fields do not unlock it.
	c := base
	c.Probe = Probe{Enabled: true, Port: 1655}
	if err := c.Validate(); err == nil {
		t.Error("probe.enabled=true was accepted")
	}
	// Round trip; the file has no host field and one is not read.
	c = base
	c.Probe = Probe{Port: 1655}
	b, err := c.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"port": 1655`) || strings.Contains(string(b), `"instance"`) {
		t.Fatalf("marshal:\n%s", b)
	}
	got, err := ParseConfig(b)
	if err != nil || got.Probe != c.Probe || got.Probe.Enabled {
		t.Fatalf("round trip: %+v %v", got.Probe, err)
	}
	// The folder and log folder go in as quoted JSON strings so the same text is valid on every OS.
	where := fmt.Sprintf(`"folder":%s,"logPaths":[%s]`, strconv.Quote(base.Folder), strconv.Quote(base.LogPaths[0]))
	if _, err := ParseConfig([]byte(`{"name":"a",` + where + `,"probe":{"server":"other-host"}}`)); err == nil || !strings.Contains(err.Error(), "server") {
		t.Errorf("a probe.server host field was accepted or refused for another reason: %v", err)
	}
	// An older file without the new fields still loads with them empty.
	old, err := ParseConfig([]byte(`{"name":"a",` + where + `,"probe":{"enabled":false}}`))
	if err != nil || old.Probe.Port != 0 || old.Probe.Instance != "" {
		t.Fatalf("old file: %+v %v", old.Probe, err)
	}
}
