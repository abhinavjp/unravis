package cmdtree

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/blackbox/coverage"
	bbstate "api-audit-explorer/internal/blackbox/state"
	"api-audit-explorer/internal/mcp"
)

func TestOpsCoverageSQLStateContractTable(t *testing.T) {
	now := opsFixNow
	recent := now.Add(-30 * time.Second)
	old := now.Add(-10 * time.Minute)

	// Feed the same 7-scenario facts table to coverage.SQLState and verify that
	// both opsCoverageType and mcp.BlackboxCoverageType carry identical state,
	// stateReason, serviceState, profile, readable, and say.
	cases := []struct {
		name string
		in   coverage.SQLStateInput
	}{
		{
			name: "sql not installed",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceNotInstalled, Profile: "standard", AgeSeconds: -1, Now: now},
		},
		{
			name: "needs grant",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceNeedsGrant, MissingGrant: "permission", Profile: "everything", AgeSeconds: -1, Now: now},
		},
		{
			name: "working with rows",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceWorking, Profile: "deep", Recorded: true, Readable: true, RowCount: 5, NewestAt: &recent, AgeSeconds: 30, Now: now},
		},
		{
			name: "working but no rows in window",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceWorking, Profile: "standard", Recorded: false, Readable: false, AgeSeconds: -1, Now: now},
		},
		{
			name: "turned off",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceTurnedOff, Profile: "standard", AgeSeconds: -1, Now: now},
		},
		{
			name: "stopped or stale",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceStopped, Profile: "standard", SQLStale: true, HostStale: true, NewestAt: &old, AgeSeconds: 600, Now: now},
		},
		{
			name: "status file unreadable",
			in:   coverage.SQLStateInput{ServiceState: coverage.ServiceUnknown, Profile: "unknown", AgeSeconds: -1, Now: now},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			shared := coverage.SQLState(tc.in)
			opsRow := opsCoverageType{
				Type:         mcp.BlackboxTypeSQL,
				Recorded:     tc.in.Recorded,
				Readable:     shared.Readable,
				State:        string(shared.State),
				StateReason:  shared.StateReason,
				Say:          shared.Say,
				ServiceState: shared.ServiceState,
				Profile:      shared.Profile,
			}
			mcpRow := mcp.BlackboxCoverageType{
				Type:         mcp.BlackboxTypeSQL,
				Recorded:     tc.in.Recorded,
				Readable:     shared.Readable,
				State:        string(shared.State),
				StateReason:  shared.StateReason,
				Say:          shared.Say,
				ServiceState: shared.ServiceState,
				Profile:      shared.Profile,
			}
			if opsRow.State != mcpRow.State || opsRow.StateReason != mcpRow.StateReason ||
				opsRow.ServiceState != mcpRow.ServiceState || opsRow.Profile != mcpRow.Profile ||
				opsRow.Readable != mcpRow.Readable || opsRow.Say != mcpRow.Say {
				t.Fatalf("ops vs mcp mismatch: ops=%+v mcp=%+v", opsRow, mcpRow)
			}
			if opsRow.State == "" || opsRow.ServiceState == "" || opsRow.Profile == "" || opsRow.Say == "" {
				t.Fatalf("empty required field in %+v", opsRow)
			}
		})
	}
}

func TestOpsCoverageReadsSQLServiceStateAndProfileEndToEnd(t *testing.T) {
	writePublicSQL := func(t *testing.T, dir string, p blackbox.SQLPublic) {
		t.Helper()
		b, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, blackbox.SQLPublicFile), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeCfg := func(t *testing.T, profile string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "blackbox.json")
		// The settings parser wants full paths for the folder and the log folders, and its default log folder is a Windows
		// path that is not a full path off Windows; the folders are only parsed here, never opened.
		dir := filepath.ToSlash(t.TempDir())
		body := `{"name":"box","folder":"` + dir + `","logPaths":["` + dir + `"],"sql":{"profile":"` + profile + `"}}`
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	sqlRowOf := func(t *testing.T, d map[string]any) map[string]any {
		t.Helper()
		for _, dt := range d["dataTypes"].([]any) {
			m := dt.(map[string]any)
			if m["type"] == "sql" {
				return m
			}
		}
		t.Fatalf("no sql row in %v", d["dataTypes"])
		return nil
	}

	t.Run("sqlHost only is recorded true, readable false, never observed", func(t *testing.T) {
		fx := opsRecord3h(t)
		e := newOpsEnv(t)
		e.useRecording(fx.dir)
		oldCfg := opsConfigPath
		t.Cleanup(func() { opsConfigPath = oldCfg })
		cfgPath := writeCfg(t, "everything")
		opsConfigPath = func() string { return cfgPath }

		lastOK := opsFixNow.Add(-30 * time.Second)
		writePublicSQL(t, fx.dir, blackbox.SQLPublic{
			V: 1, State: "on", LastOK: &lastOK, SignIn: blackbox.SQLSignInWindows, WrittenAt: opsFixNow,
		})

		d := bbData(t, e.bbRun("coverage", bbFrom, bbTo))
		sql := sqlRowOf(t, d)
		if sql["recorded"] != true || sql["readable"] != false {
			t.Errorf("expected recorded=true readable=false, got %v", sql)
		}
		if sql["state"] == string(bbstate.StateObserved) {
			t.Errorf("sqlHost-only must never be observed: %v", sql)
		}
		if sql["serviceState"] != coverage.ServiceWorking || sql["profile"] != coverage.ProfileEverything {
			t.Errorf("serviceState/profile mismatch: %v", sql)
		}
		if say, _ := sql["say"].(string); !strings.Contains(say, "sqlHost") {
			t.Errorf("expected sqlHost note in say: %q", say)
		}
	})

	t.Run("missing sql folder and status file is unknown, never a guessed not_installed", func(t *testing.T) {
		fx := opsRecord3h(t)
		e := newOpsEnv(t)
		e.useRecording(fx.dir)
		oldCfg := opsConfigPath
		t.Cleanup(func() { opsConfigPath = oldCfg })
		opsConfigPath = func() string { return filepath.Join(t.TempDir(), "missing.json") }

		d := bbData(t, e.bbRun("coverage", "2026-11-30T10:00:00Z", "2026-11-30T11:00:00Z"))
		sql := sqlRowOf(t, d)
		if sql["recorded"] != false || sql["readable"] != false {
			t.Errorf("expected recorded=false readable=false, got %v", sql)
		}
		if sql["state"] != string(bbstate.StateServiceUnavailable) || sql["stateReason"] != "unknown" ||
			sql["serviceState"] != coverage.ServiceUnknown || sql["profile"] != coverage.ProfileUnknown {
			t.Errorf("unexpected sql state: %v", sql)
		}
	})

	// BL-630 review round 3 (finding 1b): a key the reader does not know (crashReport, or whatever a newer SQL service
	// adds next) must not make this CLI report a working SQL service as unknown.
	t.Run("status file with a newer runner's keys is still working", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(blackbox.SQLDataDir(dir), 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(blackbox.SQLDataDir(dir), "status.json")
		lastOK := opsFixNow.Add(-time.Minute).Format(time.RFC3339)
		body := `{"enabled":true,"state":"on","failures":0,"lastOK":"` + lastOK + `","crashReport":{"count":1,"newestUTC":"2026-12-01T12:00:00Z"},"futureKey":1}`
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, opsFixNow, opsFixNow); err != nil {
			t.Fatal(err)
		}
		svc, _, got := opsReadSQLServiceStatus(dir, opsFixNow)
		if svc != coverage.ServiceWorking || got == nil {
			t.Errorf("got %q %v, want %q", svc, got, coverage.ServiceWorking)
		}
	})

	t.Run("corrupt status file is unknown, never not_installed", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.MkdirAll(blackbox.SQLDataDir(dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(blackbox.SQLDataDir(dir), "status.json"), []byte("{bad json"), 0o600); err != nil {
			t.Fatal(err)
		}
		svc, _, _ := opsReadSQLServiceStatus(dir, opsFixNow)
		if svc != coverage.ServiceUnknown {
			t.Errorf("got %q, want %q", svc, coverage.ServiceUnknown)
		}
	})
}

// BL-1177: every collection answers with a state, a reason and its row count, and every SQL kind stays listed, whatever is down or off.
func TestBL1177OpsCoverageGivesEveryCollectionAStateAndItsRows(t *testing.T) {
	const from, to = "2026-12-01T10:00:00Z", "2026-12-01T10:30:00Z"
	now := opsFixT0.Add(30 * time.Minute)
	ok := now.Add(-time.Minute)
	for _, c := range []struct {
		name   string
		edit   func(s *blackbox.Sample, min int)
		public *blackbox.SQLPublic
		cfg    string
		want   map[string]string // type: state/reason/setting or missing
		kinds  string            // the state of a kind every profile records
	}{
		{
			name: "all down", cfg: `"sql":{"profile":"standard"}`,
			edit: func(s *blackbox.Sample, _ int) {
				s.Redis, s.Mongo = &blackbox.RedisGroup{State: blackbox.RedisDown}, &blackbox.MongoGroup{State: blackbox.MongoDown}
				s.Services = &blackbox.ServicesGroup{Items: []blackbox.ServiceRow{{Name: "W3SVC", State: blackbox.ServiceStopped}}}
			},
			public: &blackbox.SQLPublic{V: 1, State: "backing-off", SignIn: blackbox.SQLSignInWindows, WrittenAt: now},
			want: map[string]string{"redis": "service_unavailable/cannot_connect/", "mongo": "service_unavailable/cannot_connect/", "iis_log": "service_unavailable/stopped/",
				"queue": "service_unavailable/stopped/", "services": "observed//", "host_metrics": "observed//", "extra_counters": "disabled//counters.extra", "sql": "service_unavailable/stopped/"},
			kinds: "service_unavailable",
		},
		{
			name: "all off", cfg: `"sql":{"profile":"standard"},"collectors":{"redis.info":{"on":false},"mongo.status":{"on":false},"web.iislog":{"on":false},"host.facts":{"on":false},"paths.files":{"on":false},"host.events":{"on":false}}`,
			public: &blackbox.SQLPublic{V: 1, State: "off", SignIn: blackbox.SQLSignInWindows, WrittenAt: now},
			want: map[string]string{"redis": "disabled//redis.info", "mongo": "disabled//mongo.status", "iis_log": "disabled//web.iislog", "host_config": "disabled//host.facts",
				"paths": "disabled//paths.files", "events": "disabled//host.events", "sql": "disabled//sql"},
			kinds: "disabled",
		},
		{
			name: "not allowed", cfg: `"sql":{"profile":"standard"}`,
			edit: func(s *blackbox.Sample, _ int) {
				s.Redis, s.Mongo = &blackbox.RedisGroup{State: blackbox.RedisDenied}, &blackbox.MongoGroup{State: blackbox.MongoDenied}
			},
			public: &blackbox.SQLPublic{V: 1, State: "denied", Code: "permission", SignIn: blackbox.SQLSignInWindows, WrittenAt: now},
			want: map[string]string{"redis": "insufficient_permissions//redis read-only user", "mongo": "insufficient_permissions//mongo read-only user",
				"sql": "insufficient_permissions//permission"},
			kinds: "insufficient_permissions",
		},
		{
			name: "on and never recorded", cfg: `"sql":{"profile":"standard"},"counters":{"extra":["\\System\\Processes"]}`,
			public: &blackbox.SQLPublic{V: 1, State: "on", LastOK: &ok, SignIn: blackbox.SQLSignInWindows, WrittenAt: now},
			want: map[string]string{"redis": "no_data//", "mongo": "no_data//", "iis_log": "no_data//", "queue": "no_data//", "services": "no_data//", "host_config": "no_data//",
				"paths": "no_data//", "extra_counters": "no_data//", "events": "no_data//", "sql": "no_data//"},
			kinds: "no_data",
		},
		{
			name: "does not apply", edit: func(s *blackbox.Sample, _ int) { s.Absent = []string{"iisLog", "redis", "redisLog"} },
			want:  map[string]string{"iis_log": "service_unavailable/not_installed/", "redis": "service_unavailable/not_installed/", "mongo": "no_data//"},
			kinds: "service_unavailable",
		},
		{
			name: "down since a while", edit: func(s *blackbox.Sample, min int) {
				s.Redis = &blackbox.RedisGroup{State: blackbox.RedisOK}
				if min >= 20 {
					s.Redis.State = blackbox.RedisDown
				}
			},
			want: map[string]string{"redis": "service_unavailable/cannot_connect/"}, kinds: "service_unavailable",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir, at := t.TempDir(), opsFixT0
			st, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "test", Host: "HOST1", IntervalSeconds: 60, RunID: "r1", Now: func() time.Time { return at }})
			if err != nil {
				t.Fatal(err)
			}
			for min := 0; min < 30; min++ {
				at = opsFixT0.Add(time.Duration(min) * time.Minute)
				cpu := 5.0
				s := blackbox.Sample{Run: "r1", Seq: uint64(min + 1), T: at, CPU: &cpu, Procs: []blackbox.ProcRow{{PID: 4, Name: "a.exe"}}}
				if c.edit != nil {
					c.edit(&s, min)
				}
				if err := st.Append(s, ""); err != nil {
					t.Fatal(err)
				}
			}
			if err := st.Close("stopped"); err != nil {
				t.Fatal(err)
			}
			if c.public != nil {
				b, _ := json.Marshal(c.public)
				if err := os.WriteFile(filepath.Join(dir, blackbox.SQLPublicFile), b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			e := newOpsEnv(t)
			e.useRecording(dir)
			oldNow, oldCfg := opsNow, opsConfigPath
			t.Cleanup(func() { opsNow, opsConfigPath = oldNow, oldCfg })
			opsNow = func() time.Time { return now }
			cfgPath := filepath.Join(t.TempDir(), "blackbox.json")
			opsConfigPath = func() string { return cfgPath }
			if c.cfg != "" {
				d := filepath.ToSlash(t.TempDir())
				if err := os.WriteFile(cfgPath, []byte(`{"name":"box","folder":"`+d+`","logPaths":["`+d+`"],`+c.cfg+`}`), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			seen := map[string]bool{}
			for _, x := range bbData(t, e.bbRun("coverage", from, to))["dataTypes"].([]any) {
				m := x.(map[string]any)
				typ := m["type"].(string)
				seen[typ] = true
				str := func(k string) string { s, _ := m[k].(string); return s }
				if _, counted := m["rows"].(float64); !counted || str("state") == "" || str("say") == "" {
					t.Errorf("%s: no rows, state or say: %v", typ, m)
				}
				if want, ok := c.want[typ]; ok {
					if got := str("state") + "/" + str("stateReason") + "/" + str("setting") + str("missing"); got != want {
						t.Errorf("%s: %s, want %s (%s)", typ, got, want, str("say"))
					}
				}
				if typ == "host_metrics" && m["rows"] != float64(30) {
					t.Errorf("host rows %v, want 30", m["rows"])
				}
				if typ != mcp.BlackboxTypeSQL {
					continue
				}
				kinds := m["kinds"].([]any)
				if want := len(coverage.SQLKindStates(coverage.SQLKindInput{})); len(kinds) != want {
					t.Fatalf("%d SQL kinds, want all %d", len(kinds), want)
				}
				for _, k := range kinds {
					k := k.(map[string]any)
					if k["rows"] != float64(0) {
						t.Errorf("kind without its row count: %v", k)
					}
					if k["kind"] == coverage.StandardSQLKinds()[0] && k["state"] != c.kinds {
						t.Errorf("%v: want %s", k, c.kinds)
					}
				}
			}
			for _, typ := range coverage.DetailTypes() {
				if !seen[typ] {
					t.Errorf("%s is not listed", typ)
				}
			}
		})
	}
}
