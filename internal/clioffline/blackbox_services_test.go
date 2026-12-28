package clioffline

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-1008 P-07: the group services through the file reader (`unravis ops blackbox --group services`, MCP ops_blackbox) and the
// Salt allow-list that sends it.

func TestServicesGroupCopiedAndPresent(t *testing.T) {
	code := uint32(1067)
	s := blackbox.Sample{V: 1, Run: "r", Seq: 2, T: t0, Services: &blackbox.ServicesGroup{
		Items:    []blackbox.ServiceRow{{Name: "W3SVC", State: blackbox.ServiceRunning, Restarts: 1}, {Name: "MSSQL$SQLEXPRESS", State: blackbox.ServiceStopped, ExitCode: &code}},
		NotFound: []string{"MyAgent"},
		LeftOut:  []string{"Redis2"},
	}}
	if !ValidGroup("services") || !slices.Contains(GroupNames(), "services") {
		t.Fatalf("services is not a reader group: %v", GroupNames())
	}
	if got := GroupsPresent(&s); !slices.Equal(got, []string{"services"}) {
		t.Errorf("present %v", got)
	}
	if got := GroupsPresent(&blackbox.Sample{T: t0}); slices.Contains(got, "services") {
		t.Errorf("a sample without the block holds services: %v", got)
	}
	cut := CutGroups([]blackbox.Sample{s}, []string{"services"})
	if cut[0].Services != s.Services || cut[0].Seq != 2 {
		t.Errorf("cut %+v", cut[0])
	}
	if other := CutGroups([]blackbox.Sample{s}, []string{"cpu"}); other[0].Services != nil {
		t.Error("another group carried the services block")
	}
	v := GroupValues(&s, "services")
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"name":"W3SVC"`, `"name":"MSSQL$SQLEXPRESS"`, `"notFound":["MyAgent"]`, `"leftOut":["Redis2"]`, `"exitCode":1067`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("services values lack %s: %s", want, raw)
		}
	}
}

// The six markers stand for what a Windows service carries besides its name. The recorder has no field for any of them; a file that
// holds them (written by hand or by a broken writer) must not bring them into what the reader hands on.
var servicesPlanted = []string{"PLANTED_BINARY_PATH", "PLANTED_CMDLINE", "PLANTED_ACCOUNT", "PLANTED_SID", "PLANTED_DISPLAY", "PLANTED_DESCRIPTION"}

func TestServicesGroupPrivacy(t *testing.T) {
	line := `{"v":1,"run":"r","seq":1,"t":"2026-12-01T10:00:00Z","services":{` +
		`"items":[{"name":"W3SVC","state":4,"restarts":0,"binaryPath":"C:\\PLANTED_BINARY_PATH\\w3.exe","commandLine":"PLANTED_CMDLINE -k",` + // winok: planted text only, never opened as a path
		`"account":"NT AUTHORITY\\PLANTED_ACCOUNT","sid":"S-1-5-PLANTED_SID","displayName":"PLANTED_DISPLAY","description":"PLANTED_DESCRIPTION"}],` +
		`"binaryPath":"PLANTED_BINARY_PATH","account":"PLANTED_ACCOUNT","displayNames":["PLANTED_DISPLAY"],"description":"PLANTED_DESCRIPTION",` +
		`"sid":"PLANTED_SID","commandLine":"PLANTED_CMDLINE"}}`
	var s blackbox.Sample
	if err := json.Unmarshal([]byte(line), &s); err != nil {
		t.Fatal(err)
	}
	if s.Services == nil || len(s.Services.Items) != 1 || s.Services.Items[0].Name != "W3SVC" {
		t.Fatalf("services %+v", s.Services)
	}
	for _, got := range []any{GroupValues(&s, "services"), CutGroups([]blackbox.Sample{s}, []string{"services"})} {
		raw, err := json.Marshal(got)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range servicesPlanted {
			if strings.Contains(string(raw), m) {
				t.Errorf("the reader handed on %s: %s", m, raw)
			}
		}
		if !strings.Contains(string(raw), "W3SVC") {
			t.Errorf("the name is gone: %s", raw)
		}
	}
	// The summary has no figure of a service text: only numbers are figures, and the rows are a list.
	figs, capped := summarize(CutGroups([]blackbox.Sample{s}, []string{"services"}))
	if capped {
		t.Fatal("one sample reached the figure cap")
	}
	for _, f := range figs {
		for _, m := range servicesPlanted {
			if strings.Contains(f.Name, m) {
				t.Errorf("figure %q", f.Name)
			}
		}
	}
}

// saltKnownDrift lists the names the Salt allow-list may hold that the reader refuses, each with why it is still there. It is empty:
// the four names of the first drift (counters, queries, sessions, waiting; BL-1008 context.md) left the tuple before this test, and
// tools/salt/tests/test_unravis.py refuses them. A new name the reader does not take makes this test fail.
var saltKnownDrift = map[string]string{}

var (
	saltGroupsTuple = regexp.MustCompile(`(?s)_BLACKBOX_GROUPS\s*=\s*\((.*?)\)`)
	saltGroupName   = regexp.MustCompile(`"([^"]+)"`)
)

func TestSaltAllowListNamesAreReaderGroups(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "tools", "salt", "_modules", "unravis.py")) // winok: the repo's own module, read as text
	if err != nil {
		t.Fatal(err)
	}
	m := saltGroupsTuple.FindSubmatch(raw)
	if m == nil {
		t.Fatal("_BLACKBOX_GROUPS not found in the Salt module")
	}
	var salt []string
	for _, q := range saltGroupName.FindAllSubmatch(m[1], -1) {
		salt = append(salt, string(q[1]))
	}
	if len(salt) == 0 {
		t.Fatal("no name in _BLACKBOX_GROUPS")
	}
	// The reader's names: the groups of a host sample (GroupNames) and the groups of the SQL service, which the reader also takes.
	reader := OpsGroupNames()
	for _, g := range salt {
		if slices.Contains(reader, g) {
			continue
		}
		if why, ok := saltKnownDrift[g]; ok {
			t.Logf("known drift %q: %s", g, why)
			continue
		}
		t.Errorf("the Salt allow-list holds %q, which the reader refuses (reader groups: %v)", g, reader)
	}
	if !slices.Contains(salt, "services") {
		t.Error("the Salt allow-list does not take the group services")
	}
}
