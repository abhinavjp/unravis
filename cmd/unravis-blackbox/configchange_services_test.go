package main

import (
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// BL-1008 P-08: config set services.watch add|remove and the services lines of config show.

func TestConfigSetServicesUsage(t *testing.T) {
	if !strings.Contains(configUsage, `config set services.watch add|remove "<service name>"`) {
		t.Error("configUsage does not list services.watch")
	}
	for _, tc := range []struct {
		words []string
		every string
		want  blackbox.ChangeOp // zero: must fail
		err   string
	}{
		{[]string{"services.watch", "add", "Spooler"}, "", blackbox.ChangeOp{Verb: blackbox.OpServicesAdd, Name: "Spooler"}, ""},
		{[]string{"services.watch", "remove", "MSSQL$SQL2019"}, "", blackbox.ChangeOp{Verb: blackbox.OpServicesRemove, Name: "MSSQL$SQL2019"}, ""},
		{[]string{"services.watch"}, "", blackbox.ChangeOp{}, "usage:"},
		{[]string{"services.watch", "add"}, "", blackbox.ChangeOp{}, "usage:"},
		{[]string{"services.watch", "Spooler"}, "", blackbox.ChangeOp{}, "usage:"},
		{[]string{"services.watch", "list", "Spooler"}, "", blackbox.ChangeOp{}, "usage:"},
		{[]string{"services.watch", "add", "Spooler", "W3SVC"}, "", blackbox.ChangeOp{}, "usage:"},
		{[]string{"services.watch", "add", "Spooler"}, "60", blackbox.ChangeOp{}, "usage:"},
		{[]string{"services.watch", "add", "My Service"}, "", blackbox.ChangeOp{}, blackbox.ServiceNameSentence},
		{[]string{"services.watch", "add", `C:\Windows\svc.exe`}, "", blackbox.ChangeOp{}, blackbox.ServiceNameSentence}, // winok: a refused service name, never opened as a path
		{[]string{"services.watch", "add", "MSSQL*"}, "", blackbox.ChangeOp{}, blackbox.ServiceNameSentence},
		{[]string{"services.watch", "add", strings.Repeat("x", 65)}, "", blackbox.ChangeOp{}, blackbox.ServiceNameSentence},
	} {
		got, err := parseSetArgs(tc.words, tc.every)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("%v every %q: %+v, %v, want an error with %q", tc.words, tc.every, got, err, tc.err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%v: %+v, %v, want %+v", tc.words, got, err, tc.want)
		}
	}
	// Through the command: add, config show --json lists it, remove, a second remove is refused.
	r := installedRig(t)
	if c, out, errs := r.do("config", "set", "services.watch", "add", "Spooler", "--json"); c != 0 || !strings.Contains(out, "services.watch add Spooler") {
		t.Fatalf("add: %d %s %s", c, out, errs)
	}
	if c, out, errs := r.do("config", "show", "--json"); c != 0 || !strings.Contains(out, `"services":{"watch":["Spooler"]}`) {
		t.Fatalf("show --json: %d %s %s", c, out, errs)
	}
	if c, out, errs := r.do("config", "set", "services.watch", "remove", "Spooler", "--json"); c != 0 {
		t.Fatalf("remove: %d %s %s", c, out, errs)
	}
	if c, out, _ := r.do("config", "set", "services.watch", "remove", "Spooler", "--json"); c == 0 || !strings.Contains(out, "That name is not in your added list.") {
		t.Fatalf("remove again: %d %s", c, out)
	}
	if c, out, errs := r.do("config", "set", "services.watch", "add", "a/b", "--json"); c == 0 || !strings.Contains(out+errs, "short name as sc query shows it") {
		t.Fatalf("bad name: %d %s %s", c, out, errs)
	}
}

func TestConfigSetServicesShowMarksMissing(t *testing.T) {
	cfg := blackbox.Default()
	cfg.Services = &blackbox.ServicesSettings{Watch: []string{"MyApp", "Spooler"}}
	fake := func(blackbox.Config) (watched, notFound, leftOut []string, ok bool) {
		return []string{"Spooler", "W3SVC"}, []string{"MyApp"}, []string{"MSSQL$Z1", "MSSQL$Z2"}, true
	}
	got := servicesShowText(cfg, fake)
	for _, want := range []string{
		"MyApp added, not found on this host",
		"Spooler found",
		"Left out because more than 16 matched: MSSQL$Z1, MSSQL$Z2\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("show text has no %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "Spooler added") {
		t.Errorf("a found name is marked missing:\n%s", got)
	}
	notWindows := func(blackbox.Config) (watched, notFound, leftOut []string, ok bool) { return nil, nil, nil, false }
	if got := servicesShowText(cfg, notWindows); !strings.Contains(got, "MyApp, Spooler (cannot be checked on this system)") {
		t.Errorf("not Windows: %q", got)
	}
	if got := servicesShowText(blackbox.Default(), notWindows); !strings.Contains(got, "none added") ||
		!strings.Contains(got, "cannot be checked on this system") {
		t.Errorf("none added, not Windows: %q", got)
	}
	noneAddedSomeLeftOut := func(blackbox.Config) (watched, notFound, leftOut []string, ok bool) {
		return []string{"W3SVC"}, nil, []string{"MSSQL$Z1"}, true
	}
	got = servicesShowText(blackbox.Default(), noneAddedSomeLeftOut)
	if !strings.Contains(got, "none added (only the default list is watched)\n") ||
		!strings.Contains(got, "Left out because more than 16 matched: MSSQL$Z1\n") ||
		strings.Contains(got, "cannot be checked") {
		t.Errorf("none added, some left out: %q", got)
	}
	// config show itself prints the lines from the report.
	old := servicesWatchReport
	servicesWatchReport = fake
	t.Cleanup(func() { servicesWatchReport = old })
	if got := configShowText(cfg, nil); !strings.Contains(got, "MyApp added, not found on this host") {
		t.Errorf("config show:\n%s", got)
	}
}
