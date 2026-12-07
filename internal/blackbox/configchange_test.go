package blackbox

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsql"
)

func changeRig(t *testing.T) *svcRig {
	t.Helper()
	g := newSvcRig(t)
	// Linux: the default log folder is a Windows path, so the base is the test config, moved into the rig.
	c := testConfig(t)
	c.Name, c.Folder, c.Port = g.cfg.Name, g.cfg.Folder, g.cfg.Port
	g.cfg = c
	if _, err := g.m.Install(g.cfg); err != nil {
		t.Fatal(err)
	}
	tick := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	old := changeNow
	changeNow = func() time.Time { tick = tick.Add(time.Minute); return tick }
	t.Cleanup(func() { changeNow = old })
	return g
}

func (g *svcRig) changeDir() string { return filepath.Join(g.prog, changeDirName) }

func TestVerifyAuditMatchesReadAudit(t *testing.T) {
	dir := t.TempDir()
	for range 2 {
		if _, err := appendAudit(dir, AuditLine{Who: "test", Verb: OpCollector}); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, auditFileName)) //nolint:gosec // test audit file in a temp directory
	if err != nil {
		t.Fatal(err)
	}
	wantLines, wantProblem, wantErr := ReadAudit(dir)
	lines, problem, err := VerifyAudit(strings.NewReader(string(data)))
	if !reflect.DeepEqual(lines, wantLines) || problem != wantProblem || !errors.Is(err, wantErr) || len(lines) != 2 {
		t.Fatalf("VerifyAudit = %v, %q, %v, ReadAudit = %v, %q, %v", lines, problem, err, wantLines, wantProblem, wantErr)
	}
}

func (g *svcRig) installedCfg(t *testing.T) Config {
	t.Helper()
	c, err := LoadConfig(g.p.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func off(id string) ChangeOp {
	f := false
	return ChangeOp{Verb: OpCollector, ID: id, On: &f}
}

func reasonIs(err error, want Reason) bool {
	var ae *ApplyError
	return errors.As(err, &ae) && ae.Reason == want
}

func TestSQLChangeApply(t *testing.T) {
	deepWithText := &SQLSettings{Profile: SQLProfileDeep, QueryText: true}
	deepWithExtras := &SQLSettings{Profile: SQLProfileDeep, QueryText: true, Extras: []string{"locks"}, QueryTextMaxChars: 1000}
	for _, tc := range []struct {
		name string
		from *SQLSettings
		op   ChangeOp
		want *SQLSettings
		err  string
	}{
		{name: "standard clears the block", from: deepWithText, op: ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileStandard}},
		{name: "standard keeps extras and the cap", from: deepWithExtras, op: ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileStandard},
			want: &SQLSettings{Extras: []string{"locks"}, QueryTextMaxChars: 1000}},
		{name: "everything", op: ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileEverything}, want: &SQLSettings{Profile: SQLProfileEverything}},
		{name: "deep", op: ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileDeep}, want: &SQLSettings{Profile: SQLProfileDeep}},
		{name: "invalid profile", from: deepWithText, op: ChangeOp{Verb: OpSQLProfile, Profile: "Deep"}, err: "Say standard, everything or deep."},
		{name: "query text on under standard", op: ChangeOp{Verb: OpSQLQueryText, QueryText: "on"}, err: "Query text needs the Heaviest queries check. Turn that check on first."},
		{name: "query text on under everything", from: &SQLSettings{Profile: SQLProfileEverything}, op: ChangeOp{Verb: OpSQLQueryText, QueryText: "on"},
			err: "Query text needs the Heaviest queries check. Turn that check on first."},
		{name: "query text on under deep", from: &SQLSettings{Profile: SQLProfileDeep}, op: ChangeOp{Verb: OpSQLQueryText, QueryText: "on"}, want: deepWithText},
		{name: "query text off under deep", from: deepWithText, op: ChangeOp{Verb: OpSQLQueryText, QueryText: "off"}, want: &SQLSettings{Profile: SQLProfileDeep}},
		{name: "invalid query text value", from: deepWithText, op: ChangeOp{Verb: OpSQLQueryText, QueryText: "true"}, err: "Say on or off."},
		{name: "downgrade to everything", from: deepWithText, op: ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileEverything}, want: &SQLSettings{Profile: SQLProfileEverything}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig(t)
			cfg.SQL = tc.from
			before := hashConfig(cfg)
			got, err := tc.op.Apply(cfg)
			if tc.err != "" {
				if !reasonIs(err, ReasonChangeRefused) || err.Error() != tc.err {
					t.Fatalf("error = %v, want %q", err, tc.err)
				}
			} else {
				if err != nil || !reflect.DeepEqual(got.SQL, tc.want) {
					t.Fatalf("sql = %+v, error = %v, want %+v", got.SQL, err, tc.want)
				}
				key, value := "sql.profile", tc.op.Profile
				if tc.op.Verb == OpSQLQueryText {
					key, value = "sql.queryText", tc.op.QueryText
				}
				if desc := tc.op.Describe(); desc != key+" "+value {
					t.Errorf("description = %q, want %q", desc, key+" "+value)
				}
			}
			if hashConfig(cfg) != before {
				t.Fatal("Apply modified its input")
			}
		})
	}
}

func TestSQLChangeHistoryAndRollback(t *testing.T) {
	g := changeRig(t)
	for _, tc := range []struct {
		op     ChangeOp
		detail string
	}{
		{ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileDeep}, "sql.profile deep"},
		{ChangeOp{Verb: OpSQLQueryText, QueryText: "on"}, "sql.queryText on"},
		{ChangeOp{Verb: OpSQLProfile, Profile: SQLProfileEverything}, "sql.profile everything"},
	} {
		res, err := g.m.ChangeConfig(tc.op)
		if err != nil || !res.Restarted || res.Line.Detail != tc.detail {
			t.Fatalf("change = %+v, error = %v", res, err)
		}
	}
	h, err := g.m.History()
	if err != nil || !h.Verified || len(h.Lines) != 3 || h.Lines[1].Verb != OpSQLQueryText || h.Lines[2].Verb != OpSQLProfile {
		t.Fatalf("history = %+v, error = %v", h, err)
	}
	cur := g.installedCfg(t)
	if cur.SQLProfileName() != SQLProfileEverything || cur.SQL.QueryText {
		t.Fatalf("installed SQL settings = %+v", cur.SQL)
	}
	cur.SQL.Extras = []string{"locks"}
	cur.SQL.QueryTextMaxChars = 1000
	if _, err := g.m.ApplyConfig(cur); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.RollbackConfig(); err != nil {
		t.Fatal(err)
	}
	// Extras are a config set key now, so a roll-back puts them back as well; the size cap is not one and stays.
	want := &SQLSettings{Profile: SQLProfileDeep, QueryText: true, QueryTextMaxChars: cur.SQL.QueryTextMaxChars}
	if got := g.installedCfg(t).SQL; !reflect.DeepEqual(got, want) {
		t.Fatalf("rolled back SQL settings = %+v, want %+v", got, want)
	}
}

func TestSQLExtrasApply(t *testing.T) {
	add := func(id string) ChangeOp { return ChangeOp{Verb: OpSQLExtraAdd, Extra: id} }
	remove := func(id string) ChangeOp { return ChangeOp{Verb: OpSQLExtraRemove, Extra: id} }
	bad := "A check id is letters and numbers, starting with a lowercase letter, at most 32 characters."
	for _, tc := range []struct {
		name string
		from *SQLSettings
		op   ChangeOp
		want *SQLSettings
		err  string
	}{
		{name: "add to no block", op: add("locks"), want: &SQLSettings{Extras: []string{"locks"}}},
		{name: "add keeps the list sorted", from: &SQLSettings{Profile: SQLProfileDeep, Extras: []string{"locks"}}, op: add("agdetail"),
			want: &SQLSettings{Profile: SQLProfileDeep, Extras: []string{"agdetail", "locks"}}},
		{name: "add twice changes nothing", from: &SQLSettings{Extras: []string{"locks"}}, op: add("locks"), want: &SQLSettings{Extras: []string{"locks"}}},
		{name: "remove the last one drops the block", from: &SQLSettings{Extras: []string{"locks"}}, op: remove("locks")},
		{name: "remove keeps the profile", from: &SQLSettings{Profile: SQLProfileEverything, Extras: []string{"locks"}}, op: remove("locks"),
			want: &SQLSettings{Profile: SQLProfileEverything}},
		{name: "remove one that is not there", op: remove("locks")},
		{name: "not a check", op: add("nosuchcheck"), err: "That is not a check the SQL recorder has. Choose one of: " + strings.Join(bbsql.ExtraKinds(), ", ") + "."},
		{name: "bad characters", op: add("secret value?"), err: bad},
		{name: "upper case", op: add("Waits"), err: bad},
		{name: "too long", op: add("a" + strings.Repeat("b", 32)), err: bad},
		{name: "empty", op: remove(""), err: bad},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testConfig(t)
			cfg.SQL = tc.from
			before := hashConfig(cfg)
			got, err := tc.op.Apply(cfg)
			if tc.err != "" {
				if !reasonIs(err, ReasonChangeRefused) || err.Error() != tc.err || strings.Contains(err.Error(), tc.op.Extra) && tc.op.Extra != "" {
					t.Fatalf("error = %v, want %q", err, tc.err)
				}
			} else if err != nil || !reflect.DeepEqual(got.SQL, tc.want) {
				t.Fatalf("sql = %+v, error = %v, want %+v", got.SQL, err, tc.want)
			}
			if hashConfig(cfg) != before {
				t.Fatal("Apply modified its input")
			}
		})
	}
	if d := add("locks").Describe(); d != "sql.extras add locks" {
		t.Errorf("description = %q", d)
	}
	if d := remove("locks").Describe(); d != "sql.extras remove locks" {
		t.Errorf("description = %q", d)
	}
	full := testConfig(t)
	full.SQL = &SQLSettings{}
	for i := range maxSQLExtras {
		full.SQL.Extras = append(full.SQL.Extras, "x"+strconv.Itoa(i))
	}
	if _, err := add("one").Apply(full); err == nil || !reasonIs(err, ReasonChangeRefused) {
		t.Errorf("a full list took one more: %v", err)
	}
}

func TestSQLExtrasHistoryRollbackAndIdempotence(t *testing.T) {
	g := changeRig(t)
	res, err := g.m.ChangeConfig(ChangeOp{Verb: OpSQLExtraAdd, Extra: "locks"})
	if err != nil || res.Line.Detail != "sql.extras add locks" || res.Line.Result != "applied" {
		t.Fatalf("change = %+v, error = %v", res, err)
	}
	if got := g.installedCfg(t).SQL; got == nil || !reflect.DeepEqual(got.Extras, []string{"locks"}) {
		t.Fatalf("installed SQL settings = %+v", got)
	}
	// The second add is refused without a history line.
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpSQLExtraAdd, Extra: "locks"}); !reasonIs(err, ReasonChangeRefused) {
		t.Fatalf("second add: %v", err)
	}
	if h, err := g.m.History(); err != nil || !h.Verified || len(h.Lines) != 1 {
		t.Fatalf("history = %+v, error = %v", h, err)
	}
	if _, err := g.m.RollbackConfig(); err != nil {
		t.Fatal(err)
	}
	if got := g.installedCfg(t).SQL; got != nil {
		t.Fatalf("after roll-back SQL settings = %+v, want none", got)
	}
}

func TestChangeSwitchesACollectorAndWritesOneVerifiedLine(t *testing.T) {
	g := changeRig(t)
	res, err := g.m.ChangeConfig(off("web.iis"))
	if err != nil || !res.Restarted || res.Line.Result != "applied" || res.Line.Seq != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if on := g.installedCfg(t).CollectorOn("web.iis"); on {
		t.Error("web.iis is still on in the installed settings")
	}
	h, err := g.m.History()
	if err != nil || !h.Verified || len(h.Lines) != 1 || h.Lines[0].Detail != "collector web.iis off" || h.Lines[0].Before == h.Lines[0].After {
		t.Fatalf("%+v %v", h, err)
	}
	// A second change chains onto the first.
	every := 300
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpCollector, ID: "web.iis", EverySec: &every}); err != nil {
		t.Fatal(err)
	}
	h, _ = g.m.History()
	if !h.Verified || len(h.Lines) != 2 || h.Lines[1].Prev != h.Lines[0].Hash {
		t.Fatalf("%+v", h)
	}
}

func TestChangeNotHealthyIsRolledBackByItself(t *testing.T) {
	g := changeRig(t)
	before := g.installedCfg(t)
	g.env.aliveFails = 1000
	_, err := g.m.ChangeConfig(off("web.iis"))
	if !reasonIs(err, ReasonUnhealthy) {
		t.Fatalf("%v", err)
	}
	if hashConfig(g.installedCfg(t)) != hashConfig(before) {
		t.Error("the previous settings were not put back")
	}
	if g.svc.state != SvcRunning {
		t.Errorf("the recorder is %s after the roll-back", g.svc.state)
	}
	h, _ := g.m.History()
	if len(h.Lines) != 1 || h.Lines[0].Result != "rolled-back" || h.Lines[0].After != h.Lines[0].Before || h.Pending {
		t.Fatalf("%+v", h)
	}
	if g.env.slept < healthWindow-healthStep {
		t.Errorf("gave up after %v; the recorder gets a minute", g.env.slept)
	}
	// Nothing to go back to: the snapshot of the failed change is gone.
	if _, err := g.m.RollbackConfig(); !reasonIs(err, ReasonNothingToRollBack) {
		t.Errorf("rollback after a rolled-back change: %v", err)
	}
}

func TestChangeAFlappingRecorderDoesNotCountAsHealthy(t *testing.T) {
	g := changeRig(t)
	g.env.aliveFails = 1 // one failed answer, then good: three good polls in a row are still reached
	if _, err := g.m.ChangeConfig(off("web.iis")); err != nil {
		t.Fatalf("one slow answer rolled back a good change: %v", err)
	}
}

func TestChangeRefusals(t *testing.T) {
	g := changeRig(t)
	bad := []ChangeOp{
		off("nope.nothing"),
		off("host.diskcpu"), // always on
		{Verb: OpCounterAdd, Path: `\\server\Process(*)\% Processor Time`},
		{Verb: OpCounterAdd, Path: "not a path"},
		{Verb: OpCounterRemove, Path: `\Memory\Available MBytes`}, // not there
		{Verb: OpCollector, ID: "web.iis"},                        // says nothing
		{Verb: "run", ID: "x"},
	}
	for _, op := range bad {
		if _, err := g.m.ChangeConfig(op); !reasonIs(err, ReasonChangeRefused) {
			t.Errorf("%+v: %v", op, err)
		}
	}
	every := 7 // not an allowed interval
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpCollector, ID: "web.iis", EverySec: &every}); !reasonIs(err, ReasonChangeRefused) {
		t.Errorf("odd interval: %v", err)
	}
	// Setting what is already set changes nothing and says so.
	on := true
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpCollector, ID: "web.iis", On: &on}); !reasonIs(err, ReasonChangeRefused) {
		t.Errorf("no-op: %v", err)
	}
	if g.svc.did("stop") != 0 {
		t.Errorf("a refused change restarted the recorder: %v", g.svc.calls)
	}
	g.env.admin = false
	if _, err := g.m.ChangeConfig(off("web.iis")); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("non-admin: %v", err)
	}
	g.env.admin = true
	g.svc.state = SvcNotInstalled
	if _, err := g.m.ChangeConfig(off("web.iis")); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("not installed: %v", err)
	}
}

func TestChangeCountersAddAndRemove(t *testing.T) {
	g := changeRig(t)
	p := `\Memory\Available MBytes`
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpCounterAdd, Path: p}); err != nil {
		t.Fatal(err)
	}
	if got := g.installedCfg(t).ExtraCounterPaths(); len(got) != 1 || got[0] != p {
		t.Fatalf("%v", got)
	}
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpCounterAdd, Path: strings.ToLower(p)}); !reasonIs(err, ReasonChangeRefused) {
		t.Errorf("twice: %v", err)
	}
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpCounterRemove, Path: p}); err != nil {
		t.Fatal(err)
	}
	if got := g.installedCfg(t).ExtraCounterPaths(); len(got) != 0 {
		t.Fatalf("%v", got)
	}
}

func TestRollbackUndoesTheLastChangeAndGoesBackAndForth(t *testing.T) {
	g := changeRig(t)
	if _, err := g.m.RollbackConfig(); !reasonIs(err, ReasonNothingToRollBack) {
		t.Fatalf("fresh: %v", err)
	}
	orig := hashConfig(g.installedCfg(t))
	if _, err := g.m.ChangeConfig(off("web.iis")); err != nil {
		t.Fatal(err)
	}
	changed := hashConfig(g.installedCfg(t))
	if _, err := g.m.RollbackConfig(); err != nil || hashConfig(g.installedCfg(t)) != orig {
		t.Fatalf("rollback: %v", err)
	}
	if _, err := g.m.RollbackConfig(); err != nil || hashConfig(g.installedCfg(t)) != changed {
		t.Fatalf("rollback of the rollback: %v", err)
	}
	h, _ := g.m.History()
	if !h.Verified || len(h.Lines) != 3 || h.Lines[1].Result != "rollback" {
		t.Fatalf("%+v", h)
	}
}

func TestAuditTamperingStopsChanges(t *testing.T) {
	g := changeRig(t)
	for i := 0; i < 3; i++ {
		on := i%2 == 1
		if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpCollector, ID: "web.iis", On: &on}); err != nil {
			t.Fatal(err)
		}
	}
	path := filepath.Join(g.changeDir(), auditFileName)
	raw, _ := os.ReadFile(path) //nolint:gosec // test file
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	cases := map[string]string{
		"edited":  strings.Join([]string{strings.Replace(lines[0], "web.iis off", "web.iis on", 1), lines[1], lines[2]}, "\n"),
		"removed": strings.Join([]string{lines[0], lines[2]}, "\n"),
		"swapped": strings.Join([]string{lines[1], lines[0], lines[2]}, "\n"),
		"junk":    strings.Join([]string{lines[0], "not json", lines[2]}, "\n"),
	}
	for name, body := range cases {
		if err := os.WriteFile(path, []byte(body+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		h, err := g.m.History()
		if err != nil || h.Verified || h.Problem == "" {
			t.Errorf("%s: history says verified (%+v, %v)", name, h, err)
		}
		before := hashConfig(g.installedCfg(t))
		backOn := true
		if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpCollector, ID: "web.iis", On: &backOn}); !reasonIs(err, ReasonAuditBroken) {
			t.Errorf("%s: %v", name, err)
		}
		if hashConfig(g.installedCfg(t)) != before {
			t.Errorf("%s: settings changed although the history is broken", name)
		}
	}
}

func TestPendingChangeIsFinishedByTheNextCommand(t *testing.T) {
	g := changeRig(t)
	orig := g.installedCfg(t)
	dir := g.changeDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// A change that died in its minute: settings changed, snapshot of the old ones, marker past its deadline.
	snap, err := writeSnapshot(dir, 1, orig)
	if err != nil {
		t.Fatal(err)
	}
	changed, _ := off("web.iis").Apply(orig)
	if err := SaveConfig(g.p.ConfigPath, changed, false); err != nil {
		t.Fatal(err)
	}
	if err := writePending(dir, pendingMark{Seq: 1, Snapshot: snap, Detail: "collector web.iis off"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.RollbackConfig(); !reasonIs(err, ReasonChangeRefused) {
		t.Fatalf("%v", err) // the unfinished change is undone first, and rollback stops there
	}
	if hashConfig(g.installedCfg(t)) != hashConfig(orig) {
		t.Fatal("the unfinished change was not undone")
	}
	h, _ := g.m.History()
	if !h.Verified || len(h.Lines) == 0 || h.Lines[0].Result != "recovered" || h.Pending {
		t.Fatalf("%+v", h)
	}
}

func TestAChangeRunningRightNowBlocksAnother(t *testing.T) {
	g := changeRig(t)
	dir := g.changeDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(dir, lockFileName)
	if err := os.WriteFile(lock, []byte("1"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := hashConfig(g.installedCfg(t))
	if _, err := g.m.ChangeConfig(off("web.iis")); !reasonIs(err, ReasonChangeRefused) {
		t.Fatalf("fresh lock: %v", err)
	}
	if hashConfig(g.installedCfg(t)) != before {
		t.Fatal("a change ran while another held the lock")
	}
	// A lock left by a process that died is taken over.
	old := time.Now().Add(-2 * staleLock)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.ChangeConfig(off("web.iis")); err != nil {
		t.Fatalf("stale lock: %v", err)
	}
	if _, err := os.Stat(lock); err == nil {
		t.Error("the lock was not released")
	}
}

// sleepEnv runs a hook at each Sleep, so a test can crash the recorder in the middle of the watch.
type sleepEnv struct {
	*fakeEnv
	hook func()
}

func (e *sleepEnv) Sleep(d time.Duration) {
	if e.hook != nil {
		e.hook()
	}
	e.fakeEnv.Sleep(d)
}

func TestACrashedRecorderIsRolledBackAndStartedAgain(t *testing.T) {
	g := changeRig(t)
	before := hashConfig(g.installedCfg(t))
	crashed := false
	g.m.Env = &sleepEnv{fakeEnv: g.env, hook: func() {
		if !crashed {
			crashed = true
			g.svc.state = SvcStopped // the recorder died on the new settings
		}
	}}
	_, err := g.m.ChangeConfig(off("web.iis"))
	if !reasonIs(err, ReasonUnhealthy) {
		t.Fatalf("%v", err)
	}
	if g.svc.state != SvcRunning {
		t.Errorf("the recorder is %s: the roll-back must start it again", g.svc.state)
	}
	if hashConfig(g.installedCfg(t)) != before {
		t.Error("the previous settings were not put back")
	}
	if h, _ := g.m.History(); len(h.Lines) != 1 || h.Lines[0].Result != "rolled-back" {
		t.Errorf("%+v", h)
	}
}

func TestAFailedRollBackKeepsTheMarkerAndTheNextCommandFinishesIt(t *testing.T) {
	g := changeRig(t)
	before := hashConfig(g.installedCfg(t))
	g.env.aliveFails = 1 << 20
	armed := true
	g.m.Env = &sleepEnv{fakeEnv: g.env, hook: func() {
		if armed {
			armed = false
			g.svc.failStarts = 1 // the roll-back's own restart fails once
		}
	}}
	if _, err := g.m.ChangeConfig(off("web.iis")); !reasonIs(err, ReasonUnhealthy) {
		t.Fatalf("%v", err)
	}
	h, _ := g.m.History()
	if len(h.Lines) != 1 || h.Lines[0].Result != "rollback-failed" || !h.Pending {
		t.Fatalf("a failed roll-back must be said, and its marker kept: %+v", h)
	}
	if hashConfig(g.installedCfg(t)) == before {
		t.Fatal("test set-up: the roll-back should not have taken")
	}
	g.env.aliveFails = 0
	g.m.Env = g.env
	// Any change command finishes the unfinished roll-back first; a rollback command stops after that.
	if _, err := g.m.RollbackConfig(); !reasonIs(err, ReasonChangeRefused) {
		t.Fatalf("%v", err)
	}
	if hashConfig(g.installedCfg(t)) != before {
		t.Error("the unfinished roll-back was not finished")
	}
	if h, _ := g.m.History(); !h.Verified || h.Pending || h.Lines[len(h.Lines)-1].Result != "recovered" {
		t.Fatalf("%+v", h)
	}
}

func TestRollbackNeverBringsBackThePortOrTheBindAddress(t *testing.T) {
	g := changeRig(t)
	if _, err := g.m.ChangeConfig(off("web.iis")); err != nil {
		t.Fatal(err)
	}
	// An administrator changes the status port with apply afterwards.
	cur := g.installedCfg(t)
	cur.Port = 7799
	if _, err := g.m.ApplyConfig(cur); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.RollbackConfig(); err != nil {
		t.Fatal(err)
	}
	got := g.installedCfg(t)
	if got.Port != 7799 {
		t.Errorf("roll-back brought the old port back: %d", got.Port)
	}
	if !got.CollectorOn("web.iis") {
		t.Error("the collector was not switched back on")
	}
}

func TestANoOpWritesNothingToTheAudit(t *testing.T) {
	g := changeRig(t)
	on := true
	for i := 0; i < 5; i++ {
		if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpCollector, ID: "web.iis", On: &on}); !reasonIs(err, ReasonChangeRefused) {
			t.Fatal(err)
		}
	}
	if h, _ := g.m.History(); len(h.Lines) != 0 {
		t.Errorf("no-ops filled the audit: %+v", h.Lines)
	}
}

func TestChangeOnAStoppedRecorderSavesWithoutWatching(t *testing.T) {
	g := changeRig(t)
	g.svc.state = SvcStopped
	g.env.aliveFails = 1000
	res, err := g.m.ChangeConfig(off("web.iis"))
	if err != nil || res.Restarted || res.Line.Result != "applied" {
		t.Fatalf("%+v %v", res, err)
	}
	if g.installedCfg(t).CollectorOn("web.iis") {
		t.Error("not saved")
	}
}

func TestOnlyTheNewestTwentySnapshotsAreKept(t *testing.T) {
	g := changeRig(t)
	for i := 0; i < 25; i++ {
		on := i%2 == 1
		if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpCollector, ID: "web.iis", On: &on}); err != nil {
			t.Fatalf("change %d: %v", i, err)
		}
	}
	ents, _ := os.ReadDir(g.changeDir())
	n := 0
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), "snap-") {
			n++
		}
	}
	if n != historyKeep {
		t.Errorf("%d snapshots kept, want %d", n, historyKeep)
	}
	if h, _ := g.m.History(); len(h.Lines) != historyKeep || !h.Verified {
		t.Errorf("history shows %d lines", len(h.Lines))
	}
}

func TestRollbackAfterAnUnfinishedChangeDoesNotUndoTheOneBefore(t *testing.T) {
	g := changeRig(t)
	if _, err := g.m.ChangeConfig(off("web.iis")); err != nil { // change 1, finished
		t.Fatal(err)
	}
	afterFirst := hashConfig(g.installedCfg(t))
	dir := g.changeDir()
	snap, err := writeSnapshot(dir, 2, g.installedCfg(t)) // change 2 starts, saves, and its process dies
	if err != nil {
		t.Fatal(err)
	}
	every := 300
	changed, _ := (ChangeOp{Verb: OpCollector, ID: "web.apppool", EverySec: &every}).Apply(g.installedCfg(t))
	if err := SaveConfig(g.p.ConfigPath, changed, false); err != nil {
		t.Fatal(err)
	}
	if err := writePending(dir, pendingMark{Seq: 2, Snapshot: snap, Detail: "collector web.apppool"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.RollbackConfig(); !reasonIs(err, ReasonChangeRefused) {
		t.Fatalf("%v", err)
	}
	if hashConfig(g.installedCfg(t)) != afterFirst {
		t.Fatal("rollback after an unfinished change undid more than that change")
	}
}

func TestARecoveryThatDiedBeforeRemovingItsMarkerIsNotDoneTwice(t *testing.T) {
	g := changeRig(t)
	dir := g.changeDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Change 1 ended as rollback-failed, was recovered (line 2 says so), and the process died before the marker went.
	l1, err := appendAudit(dir, AuditLine{Who: "x", Verb: OpCollector, Detail: "collector web.iis off", Result: "rollback-failed"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := appendAudit(dir, AuditLine{Who: "x", Verb: "recover", Detail: "x", Result: "recovered", Ref: l1.Seq}); err != nil {
		t.Fatal(err)
	}
	if err := writePending(dir, pendingMark{Seq: l1.Seq, Snapshot: snapName(l1.Seq), Detail: "x"}); err != nil { // snapshot is gone
		t.Fatal(err)
	}
	on := true
	_, _ = g.m.ChangeConfig(ChangeOp{Verb: OpCollector, ID: "web.iis", On: &on}) // any command runs the recovery check
	h, _ := g.m.History()
	for _, l := range h.Lines {
		if l.Result == "recover-failed" {
			t.Fatalf("a spurious recover-failed line: %+v", l)
		}
	}
	if h.Pending {
		t.Error("the marker was not cleared")
	}
}

func TestCutTextKeepsWholeCharacters(t *testing.T) {
	if got := CutText("aé", 2); got != "a" {
		t.Errorf("%q", got)
	}
	if got := CutText("héllo", 3); got != "hé" {
		t.Errorf("%q", got)
	}
	if got := CutText("abc", 10); got != "abc" {
		t.Errorf("%q", got)
	}
}
