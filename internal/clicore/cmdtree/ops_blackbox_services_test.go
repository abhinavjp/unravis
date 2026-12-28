package cmdtree

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// BL-1008 P-07 (D-5 option A): `unravis ops blackbox --group services` prints the service names, the states and the notFound, leftOut
// and unreadable lists without --include-text, each name masked and marked untrusted, and nothing else about a service, with or without it.

// The six markers stand for what a Windows service carries besides its short name. None may ever be printed.
var opsServicesPlanted = []string{"PLANTED_BINARY_PATH", "PLANTED_CMDLINE", "PLANTED_ACCOUNT", "PLANTED_SID", "PLANTED_DISPLAY", "PLANTED_DESCRIPTION"}

// opsRecordServices writes 3 samples from 10:00:00, 20 s apart, with the block planted.
func opsRecordServices(t *testing.T, g blackbox.ServicesGroup) string {
	t.Helper()
	dir := t.TempDir()
	now := opsFixT0
	st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 20, RunID: "r1", Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		now = opsFixT0.Add(time.Duration(i*20) * time.Second)
		block := g
		if err := st.Append(blackbox.Sample{Run: "r1", Seq: uint64(i + 1), T: now, Services: &block}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close("stopped"); err != nil {
		t.Fatal(err)
	}
	return dir
}

// opsServicesBlock is the services block of the first row of an answer: values.services.services (the group, then its field).
func opsServicesBlock(t *testing.T, d map[string]any) map[string]any {
	t.Helper()
	rows := bbRows(d)
	if len(rows) == 0 {
		t.Fatalf("no rows: %v", d)
	}
	g, ok := rows[0]["values"].(map[string]any)["services"].(map[string]any)["services"].(map[string]any)
	if !ok {
		t.Fatalf("no services in %v", rows[0])
	}
	return g
}

func opsUntrustedText(t *testing.T, v any) string {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok || m["untrusted"] != true {
		t.Fatalf("not a marked text: %v", v)
	}
	return m["text"].(string)
}

func TestOpsBlackboxServicesNamesPass(t *testing.T) {
	code := uint32(1067)
	changed := opsFixT0.Add(-time.Minute)
	dir := opsRecordServices(t, blackbox.ServicesGroup{Items: []blackbox.ServiceRow{
		{Name: "W3SVC", State: blackbox.ServiceRunning, Restarts: 2, ChangedAt: &changed},
		{Name: "MSSQL$SQLEXPRESS", State: blackbox.ServiceStopped, ExitCode: &code},
		{Name: "Svc#2", State: blackbox.ServicePaused},
	}})
	for _, extra := range [][]string{{"--group", "services"}, {"--group", "services", "--include-text"}} {
		e := newOpsEnv(t)
		e.useRecording(dir)
		r := e.blackbox(extra...)
		if r.code != 0 {
			t.Fatalf("%v: %+v", extra, r)
		}
		m := decode(t, r.out)
		if m["meta"].(map[string]any)["untrustedText"] != true {
			t.Errorf("%v: the names are not marked untrusted in meta: %v", extra, m["meta"])
		}
		items := opsServicesBlock(t, m["data"].(map[string]any))["items"].([]any)
		if len(items) != 3 {
			t.Fatalf("%v: items %v", extra, items)
		}
		want := []struct {
			name  string
			state float64
		}{{"W3SVC", 4}, {"MSSQL$SQLEXPRESS", 1}, {"Svc#2", 7}}
		for i, w := range want {
			it := items[i].(map[string]any)
			if got := opsUntrustedText(t, it["name"]); got != w.name || it["state"] != w.state {
				t.Errorf("%v: row %d is %q state %v, want %q state %v", extra, i, got, it["state"], w.name, w.state)
			}
		}
		if w3 := items[0].(map[string]any); w3["restarts"] != float64(2) || w3["changedAt"] != changed.Format(time.RFC3339) {
			t.Errorf("%v: W3SVC row %v", extra, w3)
		}
		if items[1].(map[string]any)["exitCode"] != float64(1067) {
			t.Errorf("%v: exit code %v", extra, items[1])
		}
	}
}

func TestOpsBlackboxServicesPrivacy(t *testing.T) {
	// Planted inside the names: each fails the safe-name rule (a space, a backslash, a colon or more than 64 characters), so each is
	// dropped; the safe row next to it stays.
	dir := opsRecordServices(t, blackbox.ServicesGroup{
		Items: []blackbox.ServiceRow{
			{Name: `C:\PLANTED_BINARY_PATH\svc.exe`, State: blackbox.ServiceRunning}, // winok: planted text only, never opened as a path
			{Name: "svc.exe PLANTED_CMDLINE --run", State: blackbox.ServiceRunning},
			{Name: `NT AUTHORITY\PLANTED_ACCOUNT`, State: blackbox.ServiceRunning},
			{Name: "S-1-5-21:PLANTED_SID", State: blackbox.ServiceRunning},
			{Name: "World Wide Web PLANTED_DISPLAY", State: blackbox.ServiceRunning},
			{Name: "PLANTED_DESCRIPTION_" + strings.Repeat("x", 64), State: blackbox.ServiceRunning},
			{Name: "W3SVC", State: blackbox.ServiceRunning},
		},
		NotFound:   []string{`D:\PLANTED_BINARY_PATH`, "PLANTED_DISPLAY name"}, // winok: planted text only, never opened as a path
		LeftOut:    []string{"PLANTED_ACCOUNT@corp", "PLANTED_CMDLINE -k"},
		Unreadable: []string{"PLANTED_SID S-1-5", `PLANTED_DESCRIPTION\x`},
	})
	for _, extra := range [][]string{{"--group", "services"}, {"--group", "services", "--include-text"}, {"--group", "services", "--summary"}} {
		e := newOpsEnv(t)
		e.useRecording(dir)
		r := e.blackbox(extra...)
		if r.code != 0 {
			t.Fatalf("%v: %+v", extra, r)
		}
		for _, m := range opsServicesPlanted {
			if strings.Contains(r.out, m) {
				t.Errorf("%v: the answer holds %s: %.600s", extra, m, r.out)
			}
		}
		if extra[len(extra)-1] == "--summary" {
			continue
		}
		g := opsServicesBlock(t, bbData(t, r))
		items := g["items"].([]any)
		if len(items) != 7 {
			t.Fatalf("%v: a row was lost with its name: %v", extra, items)
		}
		named := 0
		for _, it := range items {
			if n, ok := it.(map[string]any)["name"]; ok {
				named++
				if got := opsUntrustedText(t, n); got != "W3SVC" {
					t.Errorf("%v: name %q", extra, got)
				}
			}
		}
		if named != 1 {
			t.Errorf("%v: %d names printed, want only W3SVC", extra, named)
		}
		for _, k := range []string{"notFound", "leftOut", "unreadable"} {
			if v, ok := g[k]; ok {
				t.Errorf("%v: %s printed: %v", extra, k, v)
			}
		}
	}

	// Planted as fields the recorder has no place for: the cleaner of the group keeps the name and the numbers and drops every other
	// text, also where the field name is not a place or a login.
	untrusted := false
	got, ok := opsCleanServices("services", map[string]any{
		"items": []any{map[string]any{
			"name": "W3SVC", "state": float64(4), "binaryPath": `C:\PLANTED_BINARY_PATH\w3wp.exe`, "commandLine": "PLANTED_CMDLINE", // winok: planted text only, never opened as a path
			"account": "PLANTED_ACCOUNT", "sid": "PLANTED_SID", "displayName": "PLANTED_DISPLAY", "description": "PLANTED_DESCRIPTION",
			"note": "PLANTED_DESCRIPTION", "nested": map[string]any{"name": "PLANTED DISPLAY x"},
		}},
		"display": []any{"PLANTED_DISPLAY"}, "sids": []any{"PLANTED_SID"},
	}, &untrusted)
	if !ok || !untrusted {
		t.Fatalf("cleaned %v (untrusted %v)", got, untrusted)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	for _, m := range opsServicesPlanted {
		if strings.Contains(out, m) {
			t.Errorf("the cleaner kept %s: %s", m, out)
		}
	}
	if !strings.Contains(out, `"name":{"text":"W3SVC","untrusted":true}`) || !strings.Contains(out, `"state":4`) {
		t.Errorf("the name or the state is gone: %s", out)
	}
	// A key that is not a safe name is replaced by a short hash; a safe one, $ and # included, is printed as it is.
	if k := opsServiceKey("MSSQL$A#1"); k != "MSSQL$A#1" {
		t.Errorf("safe key %q", k)
	}
	if k := opsServiceKey(`C:\PLANTED_BINARY_PATH`); strings.Contains(k, "PLANTED") || !strings.HasPrefix(k, "name-") { // winok: planted text only, never opened as a path
		t.Errorf("unsafe key %q", k)
	}
}

func TestOpsBlackboxServicesNotesPass(t *testing.T) {
	dir := opsRecordServices(t, blackbox.ServicesGroup{
		Items:      []blackbox.ServiceRow{{Name: "W3SVC", State: blackbox.ServiceRunning}},
		NotFound:   []string{"MyAgent", "Agent$Two"},
		LeftOut:    []string{"Redis7", "Memurai#3"},
		Unreadable: []string{"WAS", "MSSQL$X", `PLANTED_BINARY_PATH\svc`, "PLANTED_CMDLINE -k"}, // winok: planted text only, never opened as a path
		Truncated:  true,
	})
	for _, extra := range [][]string{{"--group", "services"}, {"--group", "services", "--include-text"}} {
		e := newOpsEnv(t)
		e.useRecording(dir)
		r := e.blackbox(extra...)
		if r.code != 0 {
			t.Fatalf("%v: %+v", extra, r)
		}
		g := opsServicesBlock(t, bbData(t, r))
		for k, want := range map[string][]string{"notFound": {"MyAgent", "Agent$Two"}, "leftOut": {"Redis7", "Memurai#3"}, "unreadable": {"WAS", "MSSQL$X"}} {
			list, ok := g[k].([]any)
			if !ok || len(list) != len(want) {
				t.Fatalf("%v: %s is %v", extra, k, g[k])
			}
			for i, w := range want {
				if got := opsUntrustedText(t, list[i]); got != w {
					t.Errorf("%v: %s[%d] is %q, want %q", extra, k, i, got, w)
				}
			}
		}
		if g["truncated"] != true {
			t.Errorf("%v: truncated %v", extra, g["truncated"])
		}
		// The planted unsafe names in unreadable fail the safe-name rule: dropped, the safe ones next to them kept.
		for _, m := range opsServicesPlanted {
			if strings.Contains(r.out, m) {
				t.Errorf("%v: the answer holds %s: %.600s", extra, m, r.out)
			}
		}
	}
}
