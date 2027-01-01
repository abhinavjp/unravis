package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

func TestConfigSetSQLSettings(t *testing.T) {
	g := installedRig(t)
	for _, tc := range []struct {
		key, value string
		want       string
		success    bool
	}{
		{"sql.queryText", "on", "Query text needs the Heaviest queries check. Turn that check on first.", false},
		{"sql.profile", "Deep", "Say standard, everything or deep.", false},
		{"sql.queryText", "true", "Say on or off.", false},
		{"sql.unknown", "off", "That collector id is not known.", false},
		{"sql.profile", "deep", "sql.profile deep", true},
		{"sql.queryText", "on", "sql.queryText on", true},
		{"sql.queryText", "off", "sql.queryText off", true},
		{"sql.queryStore", "yes", "Say on or off.", false},
		{"sql.queryStore", "on", "sql.queryStore on", true},
		{"sql.queryStore", "off", "sql.queryStore off", true},
		{"sql.profile", "everything", "sql.profile everything", true},
		{"sql.profile", "standard", "sql.profile standard", true},
	} {
		code, out, errs := g.do("config", "set", tc.key, tc.value, "--json")
		ans := jsonAnswer(t, out)
		if (code == 0) != tc.success || ans["ok"] != tc.success || !strings.Contains(out, tc.want) {
			t.Fatalf("%s %s: exit %d, stdout %s, stderr %s", tc.key, tc.value, code, out, errs)
		}
	}
	for _, args := range [][]string{
		{"sql.profile"},
		{"sql.profile", "deep", "everything"},
		{"sql.queryText", "on", "--every", "5m"},
	} {
		if code, out, errs := g.do(append([]string{"config", "set"}, args...)...); code == 0 {
			t.Errorf("accepted %v: %s %s", args, out, errs)
		}
	}
}

func TestParseSetSQLKeys(t *testing.T) {
	for _, tc := range []struct {
		name  string
		words []string
		every string
		want  blackbox.ChangeOp // zero: must fail
	}{
		{"profile standard", []string{"sql.profile", "standard"}, "", blackbox.ChangeOp{Verb: blackbox.OpSQLProfile, Profile: "standard"}},
		{"profile everything", []string{"sql.profile", "everything"}, "", blackbox.ChangeOp{Verb: blackbox.OpSQLProfile, Profile: "everything"}},
		{"profile deep", []string{"sql.profile", "deep"}, "", blackbox.ChangeOp{Verb: blackbox.OpSQLProfile, Profile: "deep"}},
		{"profile no value", []string{"sql.profile"}, "", blackbox.ChangeOp{}},
		{"profile extra word", []string{"sql.profile", "deep", "x"}, "", blackbox.ChangeOp{}},
		{"queryText on", []string{"sql.queryText", "on"}, "", blackbox.ChangeOp{Verb: blackbox.OpSQLQueryText, QueryText: "on"}},
		{"queryText off", []string{"sql.queryText", "off"}, "", blackbox.ChangeOp{Verb: blackbox.OpSQLQueryText, QueryText: "off"}},
		{"queryStore on", []string{"sql.queryStore", "on"}, "", blackbox.ChangeOp{Verb: blackbox.OpSQLQueryStore, QueryStore: "on"}},
		{"objectNames on BL1175", []string{"sql.objectNames", "on"}, "", blackbox.ChangeOp{Verb: blackbox.OpSQLObjectNames, ObjectNames: "on"}},
		{"queryStore every", []string{"sql.queryStore", "on"}, "5m", blackbox.ChangeOp{}},
		{"queryText every", []string{"sql.queryText", "on"}, "5m", blackbox.ChangeOp{}},
		{"extras add", []string{"sql.extras", "add", "locks"}, "", blackbox.ChangeOp{Verb: blackbox.OpSQLExtraAdd, Extra: "locks"}},
		{"extras remove", []string{"sql.extras", "remove", "locks"}, "", blackbox.ChangeOp{Verb: blackbox.OpSQLExtraRemove, Extra: "locks"}},
		{"extras wrong case verb", []string{"sql.extras", "Add", "locks"}, "", blackbox.ChangeOp{}},
		{"extras unknown verb", []string{"sql.extras", "set", "locks"}, "", blackbox.ChangeOp{}},
		{"extras no id", []string{"sql.extras", "add"}, "", blackbox.ChangeOp{}},
		{"extras extra word", []string{"sql.extras", "add", "locks", "agdetail"}, "", blackbox.ChangeOp{}},
		{"extras every", []string{"sql.extras", "add", "locks"}, "5m", blackbox.ChangeOp{}},
		{"extras only key", []string{"sql.extras"}, "", blackbox.ChangeOp{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, err := parseSetArgs(tc.words, tc.every)
			if tc.want == (blackbox.ChangeOp{}) {
				if err == nil {
					t.Fatalf("accepted: %+v", op)
				}
				return
			}
			if err != nil || op != tc.want {
				t.Fatalf("op = %+v, error = %v, want %+v", op, err, tc.want)
			}
		})
	}
}

func TestConfigSetSQLExtras(t *testing.T) {
	g := installedRig(t)
	const bigID = "aXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX"
	for _, tc := range []struct {
		args    []string
		want    string
		success bool
	}{
		{[]string{"add", "locks"}, "sql.extras add locks", true},
		{[]string{"add", "locks"}, "already how it is set", false},
		{[]string{"add", "agdetail"}, "sql.extras add agdetail", true},
		{[]string{"remove", "locks"}, "sql.extras remove locks", true},
		{[]string{"add", "Not A Check"}, "A check id is letters and numbers", false},
		{[]string{"add", bigID}, "A check id is letters and numbers", false},
		{[]string{"add", ""}, "A check id is letters and numbers", false},
	} {
		code, out, errs := g.do(append([]string{"config", "set", "sql.extras"}, append(tc.args, "--json")...)...)
		ans := jsonAnswer(t, out)
		if (code == 0) != tc.success || ans["ok"] != tc.success || !strings.Contains(out, tc.want) {
			t.Fatalf("%v: exit %d, stdout %s, stderr %s", tc.args, code, out, errs)
		}
		if !tc.success && (strings.Contains(out, tc.args[1]) && tc.args[1] != "" || strings.Contains(errs, tc.args[1]) && tc.args[1] != "") {
			t.Errorf("%v: the refusal repeats the input: %s %s", tc.args, out, errs)
		}
	}
	cfg, err := blackbox.LoadConfig(filepath.Join(g.env.prog, defaultConfigName))
	if err != nil || cfg.SQL == nil || strings.Join(cfg.SQL.Extras, ",") != "agdetail" {
		t.Fatalf("saved SQL settings = %+v, error = %v", cfg.SQL, err)
	}
	code, out, _ := g.do("config", "history", "--json")
	if code != 0 || !strings.Contains(out, "sql.extras add locks") || strings.Contains(out, "Not A Check") {
		t.Fatalf("history: %d %s", code, out)
	}
	if code, out, errs := g.do("config", "rollback", "--json"); code != 0 {
		t.Fatalf("rollback: %d %s %s", code, out, errs)
	}
	cfg, err = blackbox.LoadConfig(filepath.Join(g.env.prog, defaultConfigName))
	if err != nil || cfg.SQL == nil || strings.Join(cfg.SQL.Extras, ",") != "agdetail,locks" {
		t.Fatalf("rolled back SQL settings = %+v, error = %v", cfg.SQL, err)
	}
}

func TestConfigSetSQLExtrasRestartsRunningSQL(t *testing.T) {
	g := runningSQLRig(t)
	g.svc.calls = nil
	code, out, errs := g.do("config", "set", "sql.extras", "add", "locks", "--json")
	if code != 0 || jsonAnswer(t, out)["sqlRestarted"] != true || strings.Join(g.svc.calls, ",") != "stop,start" {
		t.Fatalf("%d %s %s, SQL service calls %v", code, out, errs, g.svc.calls)
	}
}

func TestConfigShowListsTheSQLSettings(t *testing.T) {
	cfg := blackbox.Default()
	if got := sqlShowText(cfg); !strings.Contains(got, "sql.profile standard") || !strings.Contains(got, "sql.extras none") || !strings.Contains(got, "sql.queryText off") {
		t.Errorf("default: %q", got)
	}
	cfg.SQL = &blackbox.SQLSettings{Profile: blackbox.SQLProfileDeep, QueryText: true, Extras: []string{"agdetail", "locks"}}
	got := configShowText(cfg, nil)
	if !strings.Contains(got, "sql.profile deep, sql.extras agdetail, locks, sql.queryText on") {
		t.Errorf("configured: %q", got)
	}
	if !strings.Contains(sqlShowText(blackbox.Default()), "sql.connect port default, instance default, server certificate pin no, CA certificate no\n") {
		t.Errorf("default connect line: %q", sqlShowText(blackbox.Default()))
	}
	pinned := blackbox.Default()
	pinned.Probe.Port, pinned.Probe.Instance = 1655, "SQL2022"
	pinned.Probe.ServerCertificate, pinned.Probe.Certificate = `C:\secret\path\server.pem`, `C:\secret\path\ca.pem` // winok: strings only checked for absence in the output, never opened
	got = sqlShowText(pinned)
	if !strings.Contains(got, "sql.connect port 1655, instance SQL2022, server certificate pin yes, CA certificate yes\n") || strings.Contains(got, "secret") {
		t.Errorf("pinned connect line: %q", got)
	}
	cfg.SQL = &blackbox.SQLSettings{Profile: blackbox.SQLProfileEverything, QueryText: true} // text is ignored unless deep
	if got := sqlShowText(cfg); !strings.Contains(got, "sql.queryText off") {
		t.Errorf("text under everything: %q", got)
	}
}

func TestConfigHelpCoversTheSQLKeys(t *testing.T) {
	for _, want := range []string{"sql.profile", "sql.extras", "sql.queryText", "sql.queryStore", "config set sql.extras add locks"} {
		if !strings.Contains(verbHelp["config"], want) {
			t.Errorf("config help does not mention %q", want)
		}
	}
	if !strings.Contains(configUsage, "sql.extras add|remove <check-id>") {
		t.Error("configUsage does not list sql.extras")
	}
}

func TestParseSetSQLCollectors(t *testing.T) {
	for _, tc := range []struct {
		name  string
		words []string
		every string
	}{
		{"sql.host off", []string{"sql.host", "off"}, ""},
		{"sql.errlog off", []string{"sql.errlog", "off"}, ""},
		{"sql.host --every 5m", []string{"sql.host"}, "5m"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, err := parseSetArgs(tc.words, tc.every)
			if err != nil || op.Verb != blackbox.OpCollector || op.ID != tc.words[0] {
				t.Fatalf("collector change: %+v, error: %v", op, err)
			}
			if tc.every == "" {
				if op.On == nil || *op.On || op.EverySec != nil {
					t.Fatalf("expected a collector disable: %+v", op)
				}
			} else if op.On != nil || op.EverySec == nil || *op.EverySec != 300 {
				t.Fatalf("expected a 300-second collector interval: %+v", op)
			}
		})
	}
}

func TestConfigSetSQLSettingsRestartsRunningSQL(t *testing.T) {
	g := runningSQLRig(t)
	for _, setting := range [][2]string{{"sql.profile", "deep"}, {"sql.queryText", "on"}} {
		g.svc.calls = nil
		code, out, errs := g.do("config", "set", setting[0], setting[1], "--json")
		if code != 0 {
			t.Fatalf("%v: %d %s %s", setting, code, out, errs)
		}
		ans := jsonAnswer(t, out)
		note, _ := ans["sqlNote"].(string)
		if ans["sqlRestarted"] != true || !strings.Contains(note, "restarted") || strings.Join(g.svc.calls, ",") != "stop,start" {
			t.Fatalf("%v: response %v, SQL service calls %v", setting, ans, g.svc.calls)
		}
	}
}

func TestConfigSetSQLProfileLeavesStoppedSQLAlone(t *testing.T) {
	g := portableSQLRig(t)
	if code, out, errs := g.do("install-sql"); code != 0 {
		t.Fatalf("install-sql: %d %s %s", code, out, errs)
	}
	g.svc.calls = nil
	code, out, errs := g.do("config", "set", "sql.profile", "everything", "--json")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	ans := jsonAnswer(t, out)
	note, _ := ans["sqlNote"].(string)
	if ans["sqlRestarted"] != false || !strings.Contains(note, "next time it starts") || len(g.svc.calls) != 0 {
		t.Fatalf("response %v, SQL service calls %v", ans, g.svc.calls)
	}
}

type sqlStopFailure struct {
	*fakeSQLSvc
}

func (s sqlStopFailure) Stop(string) error {
	s.calls = append(s.calls, "stop")
	return errors.New("stop failed")
}

func TestConfigSetSQLProfileSavesChangeWhenSQLStopFails(t *testing.T) {
	g := runningSQLRig(t)
	g.d.sqlMgr.Svc = sqlStopFailure{g.svc}
	code, out, errs := g.do("config", "set", "sql.profile", "deep", "--json")
	if code != 0 {
		t.Fatalf("%d %s %s", code, out, errs)
	}
	ans := jsonAnswer(t, out)
	note, _ := ans["sqlNote"].(string)
	if ans["ok"] != true || ans["sqlRestarted"] != false || !strings.Contains(note, "enable-sql") || strings.Join(g.svc.calls, ",") != "stop" {
		t.Fatalf("response %v, SQL service calls %v", ans, g.svc.calls)
	}
	cfg, err := blackbox.LoadConfig(filepath.Join(g.env.prog, defaultConfigName))
	if err != nil {
		t.Fatal(err)
	}
	if profile := cfg.SQLProfileName(); profile != blackbox.SQLProfileDeep {
		t.Fatalf("saved SQL profile is %q, want deep", profile)
	}
}

func TestConfigRollbackRestartsSQLOnlyWhenSQLSettingsChange(t *testing.T) {
	for _, tc := range []struct {
		key, value string
		restart    bool
	}{
		{"sql.profile", "everything", true},
		{"web.iis", "off", false},
	} {
		t.Run(tc.key, func(t *testing.T) {
			g := runningSQLRig(t)
			if code, out, errs := g.do("config", "set", tc.key, tc.value, "--json"); code != 0 {
				t.Fatalf("set: %d %s %s", code, out, errs)
			}
			g.svc.calls = nil
			code, out, errs := g.do("config", "rollback", "--json")
			if code != 0 {
				t.Fatalf("rollback: %d %s %s", code, out, errs)
			}
			ans := jsonAnswer(t, out)
			if tc.restart {
				if ans["sqlRestarted"] != true || strings.Join(g.svc.calls, ",") != "stop,start" {
					t.Fatalf("response %v, SQL service calls %v", ans, g.svc.calls)
				}
			} else if ans["sqlRestarted"] != nil || ans["sqlNote"] != nil || len(g.svc.calls) != 0 {
				t.Fatalf("response %v, SQL service calls %v", ans, g.svc.calls)
			}
		})
	}
}

func TestSQLSettingsDiffer(t *testing.T) {
	for _, tc := range []struct {
		name string
		a, b *blackbox.SQLSettings
		want bool
	}{
		{"absent and zero", nil, &blackbox.SQLSettings{}, false},
		{"empty and standard profiles", &blackbox.SQLSettings{}, &blackbox.SQLSettings{Profile: blackbox.SQLProfileStandard}, false},
		{"nil and empty extras", &blackbox.SQLSettings{}, &blackbox.SQLSettings{Extras: []string{}}, false},
		{"same extras", &blackbox.SQLSettings{Extras: []string{"a"}}, &blackbox.SQLSettings{Extras: []string{"a"}}, false},
		{"different extras", &blackbox.SQLSettings{Extras: []string{"a"}}, &blackbox.SQLSettings{Extras: []string{"b"}}, true},
		{"profile", nil, &blackbox.SQLSettings{Profile: blackbox.SQLProfileEverything}, true},
		{"query text", &blackbox.SQLSettings{Profile: blackbox.SQLProfileDeep}, &blackbox.SQLSettings{Profile: blackbox.SQLProfileDeep, QueryText: true}, true},
		{"query store", nil, &blackbox.SQLSettings{QueryStore: true}, true},
		{"query text cap", &blackbox.SQLSettings{}, &blackbox.SQLSettings{QueryTextMaxChars: 100}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := sqlSettingsDiffer(tc.a, tc.b); got != tc.want {
				t.Errorf("sqlSettingsDiffer(%+v, %+v) = %t, want %t", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestParseSetKeepKeys(t *testing.T) {
	for _, tc := range []struct {
		name  string
		words []string
		every string
		want  blackbox.ChangeOp // zero: must fail
	}{
		{"days 30", []string{"keep.days", "30"}, "", blackbox.ChangeOp{Verb: blackbox.OpKeepDays, KeepDays: 30}},
		{"days 1", []string{"keep.days", "1"}, "", blackbox.ChangeOp{Verb: blackbox.OpKeepDays, KeepDays: 1}},
		{"days 365", []string{"keep.days", "365"}, "", blackbox.ChangeOp{Verb: blackbox.OpKeepDays, KeepDays: 365}},
		{"days 0", []string{"keep.days", "0"}, "", blackbox.ChangeOp{}},
		{"days 366", []string{"keep.days", "366"}, "", blackbox.ChangeOp{}},
		{"days negative", []string{"keep.days", "-1"}, "", blackbox.ChangeOp{}},
		{"days text", []string{"keep.days", "abc"}, "", blackbox.ChangeOp{}},
		{"days decimal", []string{"keep.days", "7.5"}, "", blackbox.ChangeOp{}},
		{"days no value", []string{"keep.days"}, "", blackbox.ChangeOp{}},
		{"days extra word", []string{"keep.days", "30", "x"}, "", blackbox.ChangeOp{}},
		{"days every", []string{"keep.days", "30"}, "5m", blackbox.ChangeOp{}},
		{"maxGB whole", []string{"keep.maxGB", "3"}, "", blackbox.ChangeOp{Verb: blackbox.OpKeepMaxGB, MaxGB: 3}},
		{"maxGB decimal", []string{"keep.maxGB", "3.5"}, "", blackbox.ChangeOp{Verb: blackbox.OpKeepMaxGB, MaxGB: 3.5}},
		{"maxGB low", []string{"keep.maxGB", "0.1"}, "", blackbox.ChangeOp{Verb: blackbox.OpKeepMaxGB, MaxGB: 0.1}},
		{"maxGB high", []string{"keep.maxGB", "10000"}, "", blackbox.ChangeOp{Verb: blackbox.OpKeepMaxGB, MaxGB: 10000}},
		{"maxGB zero", []string{"keep.maxGB", "0"}, "", blackbox.ChangeOp{}},
		{"maxGB negative", []string{"keep.maxGB", "-1"}, "", blackbox.ChangeOp{}},
		{"maxGB NaN", []string{"keep.maxGB", "NaN"}, "", blackbox.ChangeOp{}},
		{"maxGB Inf", []string{"keep.maxGB", "Inf"}, "", blackbox.ChangeOp{}},
		{"maxGB exponent", []string{"keep.maxGB", "1e9"}, "", blackbox.ChangeOp{}},
		{"maxGB too high", []string{"keep.maxGB", "10001"}, "", blackbox.ChangeOp{}},
		{"maxGB text", []string{"keep.maxGB", "abc"}, "", blackbox.ChangeOp{}},
		{"maxGB two points", []string{"keep.maxGB", "1.2.3"}, "", blackbox.ChangeOp{}},
		{"maxGB trailing point", []string{"keep.maxGB", "3."}, "", blackbox.ChangeOp{}},
		{"maxGB leading point", []string{"keep.maxGB", ".5"}, "", blackbox.ChangeOp{}},
		{"maxGB plus sign", []string{"keep.maxGB", "+3"}, "", blackbox.ChangeOp{}},
		{"free key", []string{"keep.other", "3"}, "", blackbox.ChangeOp{}},
		{"keepDays spelling", []string{"keepDays", "30"}, "", blackbox.ChangeOp{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op, err := parseSetArgs(tc.words, tc.every)
			if tc.want == (blackbox.ChangeOp{}) {
				if err == nil {
					t.Fatalf("accepted: %+v", op)
				}
				return
			}
			if err != nil || op != tc.want {
				t.Fatalf("op = %+v, error = %v, want %+v", op, err, tc.want)
			}
		})
	}
}

func TestKeepDaysNoteUsesTheValueOnly(t *testing.T) {
	want := "History is also capped at 3.5 GB; if that fills first, the oldest hours go first. Check with `unravis blackbox coverage` (retention.limitedBy)."
	if got := keepDaysNote(3.5); got != want {
		t.Fatalf("note = %q", got)
	}
	if got := keepDaysNote(3); !strings.Contains(got, "capped at 3 GB;") {
		t.Fatalf("note = %q", got)
	}
}

// privacy.showNames is off by default, takes only on or off, and off leaves no key behind.
func TestConfigSetPrivacyShowNames(t *testing.T) {
	cfg := blackbox.Default()
	cfg.Name = "uk-web-01"
	cfg.Folder = t.TempDir()
	cfg.LogPaths = []string{t.TempDir()} // the defaults are Windows paths
	for _, word := range []string{"on", "off"} {
		op, err := parseSetArgs([]string{"privacy.showNames", word}, "")
		if err != nil {
			t.Fatal(err)
		}
		next, err := op.Apply(cfg)
		if err != nil {
			t.Fatal(err)
		}
		if got := next.Privacy != nil && next.Privacy.ShowNames; got != (word == "on") {
			t.Fatalf("%s: %+v", word, next.Privacy)
		}
		cfg = next
	}
	if _, err := parseSetArgs([]string{"privacy.showNames", "yes"}, ""); err == nil {
		t.Fatal("accepted yes")
	}
}
