package pull

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestPlanAbsoluteWindow(t *testing.T) {
	from := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	f := newFake(map[string]string{
		"u_ex261205.log":      "a", // rotated before the window, written long before
		"u_ex261206.log":      "b", // the window's day, written inside
		"u_ex261207.log":      "c", // a day that starts after the end, written after it
		"bb-2026-12-06T12.nd": "d", // an hour that starts exactly at to: left out (to is not included)
		"bb-2026-12-06T11.nd": "e", // last hour inside
		"app.log":             "f", // no date in the name, written after the end: kept (cannot be ruled out)
		"early.log":           "g", // no date, written before from: left out
		"old-2026-12-06.log":  "h", // day of the window written exactly at from: kept
	})
	set := func(n string, d time.Time) { f.files[n].mtime = d }
	set("u_ex261205.log", from.Add(-20*time.Hour))
	set("u_ex261206.log", to.Add(-time.Minute))
	set("u_ex261207.log", to.Add(30*time.Hour))
	set("bb-2026-12-06T12.nd", to.Add(time.Hour))
	set("bb-2026-12-06T11.nd", to.Add(-time.Minute))
	set("app.log", to.Add(time.Hour))
	set("early.log", from.Add(-time.Second))
	set("old-2026-12-06.log", from)
	p, err := BuildPlan(context.Background(), f, Request{Kind: "applog", Dir: "/x", Since: from, Until: to}, Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, x := range p.Files {
		kept = append(kept, x.Name)
	}
	if got, want := strings.Join(kept, ","), "app.log,bb-2026-12-06T11.nd,old-2026-12-06.log,u_ex261206.log"; got != want {
		t.Fatalf("kept %s, want %s; skipped %+v", got, want, p.Skipped)
	}
	if p.Window == nil || p.Window.From != "2026-12-06T10:00:00Z" || p.Window.To != "2026-12-06T12:00:00Z" || p.Window.Rule != WindowRule {
		t.Fatalf("window = %+v", p.Window)
	}
	reasons := map[string]string{}
	for _, s := range p.Skipped {
		reasons[s.Name] = s.Reason
	}
	if reasons["u_ex261207.log"] != "newer than the time range" || reasons["bb-2026-12-06T12.nd"] != "newer than the time range" || reasons["u_ex261205.log"] != "older than the time range" {
		t.Fatalf("reasons = %v", reasons)
	}
	// With no end the plan is the old one and carries no window.
	p, _ = BuildPlan(context.Background(), f, Request{Kind: "applog", Dir: "/x", Since: from}, Limits{})
	if p.Window != nil || len(p.Files) != 6 {
		t.Fatalf("hours form changed: %d files, window %+v", len(p.Files), p.Window)
	}
}

func TestParseWindow(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		from, to string
		ok       bool
	}{
		"utc":            {"2026-12-06T10:00:00Z", "2026-12-06T12:00:00Z", true},
		"offset":         {"2026-12-06T14:00:00+04:00", "2026-12-06T16:00:00+04:00", true},
		"fraction":       {"2026-12-06T10:00:00.5Z", "2026-12-06T12:00:00Z", true},
		"no zone":        {"2026-12-06T10:00:00", "2026-12-06T12:00:00Z", false},
		"date only":      {"2026-12-06", "2026-12-07", false},
		"space":          {"2026-12-06 10:00:00Z", "2026-12-06T12:00:00Z", false},
		"equal":          {"2026-12-06T10:00:00Z", "2026-12-06T10:00:00Z", false},
		"reversed":       {"2026-12-06T12:00:00Z", "2026-12-06T10:00:00Z", false},
		"future":         {"2026-12-21T10:00:00Z", "2026-12-22T10:00:00Z", false},
		"leap second":    {"2026-12-06T10:00:00Z", "2016-12-31T23:59:60Z", false},
		"over a year":    {"2025-11-01T00:00:00Z", "2026-12-01T00:00:00Z", false},
		"older than 366": {"2025-01-01T00:00:00Z", "2025-01-02T00:00:00Z", false},
		"one missing":    {"2026-12-06T10:00:00Z", "", false},
	} {
		f, to, problem := ParseWindow(c.from, c.to, now)
		if (problem == "") != c.ok {
			t.Errorf("%s: problem %q", name, problem)
		}
		if c.ok && (f.Location() != time.UTC || to.Location() != time.UTC) {
			t.Errorf("%s: not UTC", name)
		}
	}
	f, _, _ := ParseWindow("2026-12-06T14:00:00+04:00", "2026-12-06T16:00:00+04:00", now)
	if !f.Equal(time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("offset read as %v", f)
	}
}

func TestNameStart(t *testing.T) {
	for n, want := range map[string]string{"u_ex261206.log": "2026-12-06T00:00", "bb-2026-12-06T11.nd": "2026-12-06T11:00", "x20261206.log": "2026-12-06T00:00", "u_ex26120614.log": "2026-12-06T14:00"} {
		got, ok := NameStart(n)
		if !ok || got.Format("2006-01-02T15:04") != want {
			t.Errorf("%s -> %v %v, want %s", n, got, ok, want)
		}
	}
	for _, n := range []string{"app.log", "app-1.log", "u_ex261399.log", "bb-sqlq-3.log"} {
		if _, ok := NameStart(n); ok {
			t.Errorf("%s should carry no date", n)
		}
	}
}
