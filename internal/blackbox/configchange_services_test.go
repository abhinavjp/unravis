package blackbox

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// BL-1008 P-08: config set services.watch add|remove, through the same checked, applied, watched and rolled-back path
// as counters.extra.

func servicesWatch(c Config) []string {
	if c.Services == nil {
		return nil
	}
	return c.Services.Watch
}

func TestConfigChangeServicesAddRemove(t *testing.T) {
	g := changeRig(t)
	for _, name := range []string{"Spooler", "MyApp$One", "W3SVC"} { // W3SVC is a default name: accepted (REQ-024)
		res, err := g.m.ChangeConfig(ChangeOp{Verb: OpServicesAdd, Name: name})
		if err != nil {
			t.Fatalf("add %s: %v", name, err)
		}
		if res.Line.Detail != "services.watch add "+name || res.Line.Result != "applied" {
			t.Errorf("audit line %+v", res.Line)
		}
	}
	// Sorted ignoring case, and what the installed file holds is what config show --json prints.
	if got, want := servicesWatch(g.installedCfg(t)), []string{"MyApp$One", "Spooler", "W3SVC"}; !slices.Equal(got, want) {
		t.Fatalf("watch = %v, want %v", got, want)
	}
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpServicesAdd, Name: "spooler"}); !reasonIs(err, ReasonChangeRefused) || err.Error() != serviceAlreadyAdded {
		t.Errorf("added twice ignoring case: %v", err)
	}
	for _, name := range []string{"spooler", "MyApp$One", "W3SVC"} { // remove ignores case
		if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpServicesRemove, Name: name}); err != nil {
			t.Fatalf("remove %s: %v", name, err)
		}
	}
	cfg := g.installedCfg(t)
	if cfg.Services != nil {
		t.Fatalf("an empty list must drop the block, got %+v", cfg.Services)
	}
	data, err := cfg.Marshal()
	if err != nil || strings.Contains(string(data), `"services"`) {
		t.Fatalf("the saved file still holds a services block: %v\n%s", err, data)
	}
	if h, _ := g.m.History(); !h.Verified || len(h.Lines) != 6 {
		t.Fatalf("history %+v", h)
	}
}

func TestConfigChangeServicesRefusesBadNames(t *testing.T) {
	cfg := testConfig(t)
	for _, name := range []string{"", "My Service", `C:\svc`, "a/b", `"W3SVC"`, "it's", "MSSQL*", "SQL?", "[ab]", strings.Repeat("a", 65), "Ünicode"} { // winok: refused service names, never opened as paths
		for _, verb := range []string{OpServicesAdd, OpServicesRemove} {
			_, err := ChangeOp{Verb: verb, Name: name}.Apply(cfg)
			if !reasonIs(err, ReasonChangeRefused) || err.Error() != ServiceNameSentence {
				t.Errorf("%s %q: %v", verb, name, err)
			}
		}
		if d := (ChangeOp{Verb: OpServicesAdd, Name: name}).Describe(); strings.Contains(d, name) && name != "" {
			t.Errorf("Describe carries a refused name: %q", d)
		}
	}
	if _, err := (ChangeOp{Verb: OpServicesAdd, Name: strings.Repeat("a", 64)}).Apply(cfg); err != nil {
		t.Errorf("64 characters is allowed: %v", err)
	}
	// A ninth name is refused with a plain sentence and nothing changes.
	full := cfg
	for i := range 8 {
		next, err := ChangeOp{Verb: OpServicesAdd, Name: "Svc" + strconv.Itoa(i)}.Apply(full)
		if err != nil {
			t.Fatalf("name %d: %v", i+1, err)
		}
		full = next
	}
	before := hashConfig(full)
	got, err := ChangeOp{Verb: OpServicesAdd, Name: "Svc9"}.Apply(full)
	if !reasonIs(err, ReasonChangeRefused) || !strings.Contains(err.Error(), "at most 8 services") {
		t.Fatalf("ninth name: %v", err)
	}
	if hashConfig(got) != before || hashConfig(full) != before || len(servicesWatch(full)) != 8 {
		t.Error("a refused ninth name changed the settings")
	}
	// Through the locked path a bad name writes nothing: no audit line, same file.
	g := changeRig(t)
	installed := hashConfig(g.installedCfg(t))
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpServicesAdd, Name: "a/b"}); !reasonIs(err, ReasonChangeRefused) {
		t.Fatalf("bad name through ChangeConfig: %v", err)
	}
	if hashConfig(g.installedCfg(t)) != installed {
		t.Error("a bad name changed the installed settings")
	}
	if h, _ := g.m.History(); len(h.Lines) != 0 {
		t.Errorf("a bad name wrote history: %+v", h.Lines)
	}
}

func TestConfigChangeServicesRemoveUnknown(t *testing.T) {
	cfg := testConfig(t)
	if _, err := (ChangeOp{Verb: OpServicesRemove, Name: "Spooler"}).Apply(cfg); !reasonIs(err, ReasonChangeRefused) || err.Error() != "That name is not in your added list." {
		t.Fatalf("remove from no list: %v", err)
	}
	g := changeRig(t)
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpServicesAdd, Name: "Spooler"}); err != nil {
		t.Fatal(err)
	}
	before := hashConfig(g.installedCfg(t))
	_, err := g.m.ChangeConfig(ChangeOp{Verb: OpServicesRemove, Name: "W3SVC"}) // a default name, never added
	if !reasonIs(err, ReasonChangeRefused) || err.Error() != "That name is not in your added list." {
		t.Fatalf("remove a name never added: %v", err)
	}
	if hashConfig(g.installedCfg(t)) != before {
		t.Error("removing an unknown name changed the settings")
	}
	if h, _ := g.m.History(); len(h.Lines) != 1 {
		t.Errorf("removing an unknown name wrote history: %+v", h.Lines)
	}
}

func TestConfigChangeServicesRollback(t *testing.T) {
	// Copied from TestChangeNotHealthyIsRolledBackByItself: a bad apply is put back by itself.
	g := changeRig(t)
	before := g.installedCfg(t)
	g.env.aliveFails = 1000
	_, err := g.m.ChangeConfig(ChangeOp{Verb: OpServicesAdd, Name: "Spooler"})
	if !reasonIs(err, ReasonUnhealthy) {
		t.Fatalf("%v", err)
	}
	if hashConfig(g.installedCfg(t)) != hashConfig(before) || g.installedCfg(t).Services != nil {
		t.Error("the previous settings were not put back")
	}
	if g.svc.state != SvcRunning {
		t.Errorf("the recorder is %s after the roll-back", g.svc.state)
	}
	h, _ := g.m.History()
	if len(h.Lines) != 1 || h.Lines[0].Result != "rolled-back" || h.Lines[0].After != h.Lines[0].Before || h.Pending {
		t.Fatalf("%+v", h)
	}
	// A good add, then config rollback, takes the name away again (services.watch is one of the rolled-back settings).
	g.env.aliveFails = 0
	if _, err := g.m.ChangeConfig(ChangeOp{Verb: OpServicesAdd, Name: "Spooler"}); err != nil {
		t.Fatal(err)
	}
	if got := servicesWatch(g.installedCfg(t)); !slices.Equal(got, []string{"Spooler"}) {
		t.Fatalf("watch = %v", got)
	}
	if _, err := g.m.RollbackConfig(); err != nil {
		t.Fatal(err)
	}
	if g.installedCfg(t).Services != nil {
		t.Errorf("rollback left %+v", g.installedCfg(t).Services)
	}
}
