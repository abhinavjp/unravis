package localci

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	cfgPath = ".github/local-ci.yml"
	hourly  = "schedule:\n  scope.yml: [\"7 * * * *\"]\n"
)

// settingPoller is a poller with no schedule flag, one minute before a firing of the hourly entry.
func settingPoller(t *testing.T) (*Poller, *watchHost, *Queue, *fakeClock) {
	t.Helper()
	p, h, q, clk, _ := newTestPoller(t)
	p.PRWorkflows = nil
	p.ScheduleBranch = "main"
	p.StatePath = filepath.Join(t.TempDir(), "poller.json")
	h.setTip("main", sha1)
	clk.t = time.Date(2026, 11, 25, 1, 0, 0, 0, time.UTC)
	return p, h, q, clk
}

func poll(t *testing.T, p *Poller) {
	t.Helper()
	if err := p.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func readsOf(h *watchHost, suffix string) int {
	n := 0
	for _, r := range h.read {
		if strings.HasSuffix(r, suffix) {
			n++
		}
	}
	return n
}

func TestPollerScheduleSettingFiresWithoutAFlag(t *testing.T) {
	p, h, q, clk := settingPoller(t)
	h.files[sha1+":"+cfgPath] = hourly
	poll(t, p)
	if n := len(queuedOf(t, q)); n != 0 {
		t.Fatalf("%d queued at the first look: the past is not caught up", n)
	}
	clk.Advance(10 * time.Minute)
	poll(t, p)
	got := queuedOf(t, q)
	if len(got) != 1 || got[0].Kind != KindSchedule || got[0].Workflow != "scope.yml" || got[0].Cron != "7 * * * *" || got[0].SHA != sha1 || got[0].Ref != "main" {
		t.Fatalf("%+v", got)
	}
	if n := readsOf(h, cfgPath); n != 1 {
		t.Fatalf("the setting was read %d times for one tip", n)
	}
	if n := readsOf(h, "scope.yml"); n != 0 {
		t.Fatalf("a workflow named in the setting is not read for its cron entries: %d", n)
	}
	h.setTip("main", sha2)
	h.files[sha2+":"+cfgPath] = hourly
	poll(t, p)
	poll(t, p)
	if n := readsOf(h, cfgPath); n != 2 {
		t.Fatalf("%d reads after the tip moved once, want 2", n)
	}
}

func TestPollerScheduleSettingWinsOverTheFlagAndQueuesOnce(t *testing.T) {
	p, h, q, clk := settingPoller(t)
	p.ScheduleWorkflows = []string{"scope.yml", "nightly.yml"}
	// scope.yml has lost its on.schedule; that is no error while the setting names it
	h.files[sha1+":.github/workflows/scope.yml"] = prOnlyWF
	h.files[sha1+":.github/workflows/nightly.yml"] = cronWF
	h.files[sha1+":"+cfgPath] = hourly
	poll(t, p)
	clk.Advance(30 * time.Minute)
	poll(t, p)
	n := map[string]int{}
	for _, r := range queuedOf(t, q) {
		n[r.Workflow]++
	}
	if n["scope.yml"] != 1 || n["nightly.yml"] != 1 {
		t.Fatalf("%v", n)
	}
	got, err := p.Schedules(context.Background())
	if err != nil || len(got) != 3 {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestPollerScheduleSettingRemovedEntryStopsAndDoesNotCatchUp(t *testing.T) {
	for name, without := range map[string]string{"no map": "runs-on:\n  macos-14: skip\n", "no file": ""} {
		t.Run(name, func(t *testing.T) {
			p, h, q, clk := settingPoller(t)
			h.files[sha1+":"+cfgPath] = hourly
			poll(t, p)
			h.setTip("main", sha2)
			if without != "" {
				h.files[sha2+":"+cfgPath] = without
			}
			clk.Advance(2 * time.Hour)
			poll(t, p)
			poll(t, p) // a missing file counts from the second look
			if n := len(queuedOf(t, q)); n != 0 {
				t.Fatalf("a removed entry fired: %d", n)
			}
			h.setTip("main", sha3)
			h.files[sha3+":"+cfgPath] = hourly
			clk.Advance(2 * time.Hour)
			poll(t, p)
			if n := len(queuedOf(t, q)); n != 0 {
				t.Fatalf("an entry seen anew made up for the past: %d", n)
			}
			clk.Advance(time.Hour)
			poll(t, p)
			if n := len(queuedOf(t, q)); n != 1 {
				t.Fatalf("%d queued, want 1", n)
			}
		})
	}
}

func TestPollerBrokenScheduleSettingStopsNothingElse(t *testing.T) {
	p, h, q, clk := settingPoller(t)
	p.ScheduleWorkflows = []string{"nightly.yml"}
	p.PRWorkflows = map[string]string{"develop": "gate.yml"}
	p.PushWorkflows = map[string][]string{"main": {"gate.yml"}}
	h.files["*:.github/workflows/nightly.yml"] = cronWF
	h.files["*:.github/workflows/gate.yml"] = prOnlyWF
	h.files[sha1+":"+cfgPath] = "schedule:\n  scope.yml: [\"@daily\"]\n"
	h.setPR(PullRequest{Number: 5, State: "OPEN", BaseRef: "develop", HeadRef: "f", HeadSHA: sha2})
	err := p.Poll(context.Background())
	if err == nil || !strings.Contains(err.Error(), "scope.yml") || !strings.Contains(err.Error(), "local-ci.yml") {
		t.Fatalf("error = %v", err)
	}
	clk.Advance(30 * time.Minute)
	poll(t, p) // the same problem is reported once
	kinds := map[string]int{}
	for _, r := range queuedOf(t, q) {
		kinds[r.Kind]++
	}
	if kinds[KindPR] != 1 || kinds[KindPush] != 1 || kinds[KindSchedule] != 0 {
		t.Fatalf("%v", kinds)
	}
	got, serr := p.Schedules(context.Background())
	if !errors.Is(serr, ErrScheduleSetting) || len(got) != 2 {
		t.Fatalf("%v %+v", serr, got)
	}
}

func TestPollerScheduleSettingReadFailureIsTriedAgain(t *testing.T) {
	p, h, q, clk := settingPoller(t)
	h.files[sha1+":"+cfgPath] = hourly
	h.fileErr = errors.New("HTTP 502")
	if err := p.Poll(context.Background()); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("error = %v", err)
	}
	h.fileErr = nil
	poll(t, p) // the tip has not moved
	clk.Advance(10 * time.Minute)
	h.setTip("main", sha2)
	h.fileErr = errors.New("HTTP 502")
	_ = p.Poll(context.Background())
	h.fileErr = nil
	h.files[sha2+":"+cfgPath] = hourly
	poll(t, p)
	if n := len(queuedOf(t, q)); n != 1 { // the failed look did not forget when the entry last fired
		t.Fatalf("%d queued, want 1", n)
	}
}

// Only the schedule branch's copy of the setting counts: a pull request's own never makes a scheduled run.
func TestPollerScheduleSettingOfAPullRequestIsIgnored(t *testing.T) {
	p, h, q, clk := settingPoller(t)
	p.PRWorkflows = map[string]string{"main": "gate.yml"}
	h.setPR(PullRequest{Number: 5, State: "OPEN", BaseRef: "main", HeadRef: "f", HeadSHA: sha2})
	h.files[sha2+":"+cfgPath] = hourly
	poll(t, p)
	clk.Advance(2 * time.Hour)
	poll(t, p)
	for _, r := range mustList(t, q) {
		if r.Kind == KindSchedule {
			t.Fatalf("%+v", r)
		}
	}
	for _, r := range h.read {
		if strings.HasPrefix(r, sha2) {
			t.Fatalf("read at the pull request head: %s", r)
		}
	}
}

func TestPollerMissingScheduleBranchStopsNothingElse(t *testing.T) {
	p, h, q, _ := settingPoller(t)
	p.ScheduleBranch = "gone"
	p.PRWorkflows = map[string]string{"develop": "gate.yml"}
	p.PushWorkflows = map[string][]string{"main": {"gate.yml"}}
	h.files["*:.github/workflows/gate.yml"] = prOnlyWF
	h.setPR(PullRequest{Number: 5, State: "OPEN", BaseRef: "develop", HeadRef: "f", HeadSHA: sha2})
	if err := p.Poll(context.Background()); !errors.Is(err, ErrNoBranch) {
		t.Fatalf("error = %v", err)
	}
	if n := len(queuedOf(t, q)); n != 2 {
		t.Fatalf("%d queued, want the pull request and the push", n)
	}
}

func TestLocalConfigSchedule(t *testing.T) {
	c, err := ParseLocalConfig([]byte("schedule:\n  release-scope.yml: [\"7 * * * *\"]\n  n.yaml:\n    - '0 1 * * *'\n    - '0 2 * * *'\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Schedule) != 2 || len(c.Schedule["n.yaml"]) != 2 || c.Schedule["release-scope.yml"][0].Spec != "7 * * * *" {
		t.Fatalf("%+v", c.Schedule)
	}
	for name, tc := range map[string]struct{ key, value string }{
		"path":          {".github/workflows/a.yml", `["7 * * * *"]`},
		"backslash":     {`sub\a.yml`, `["7 * * * *"]`},
		"not yaml name": {"a.txt", `["7 * * * *"]`},
		"only suffix":   {".yml", `["7 * * * *"]`},
		"empty list":    {"a.yml", `[]`},
		"null":          {"a.yml", ``},
		"not a list":    {"a.yml", `"7 * * * *"`},
		"bad cron":      {"a.yml", `["7 * * * *", "@daily"]`},
		"map value":     {"a.yml", `{cron: x}`},
		"space":         {"a b.yml", `["7 * * * *"]`},
		"first letter":  {"_a.yml", `["7 * * * *"]`},
		"double dot":    {"a..yml", `["7 * * * *"]`},
		"too long":      {strings.Repeat("a", 90) + ".yml", `["7 * * * *"]`},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseLocalConfig([]byte("schedule:\n  '" + tc.key + "': " + tc.value + "\n"))
			if err == nil || !strings.Contains(err.Error(), strings.Trim(strconv.Quote(tc.key), `"`)) {
				t.Fatalf("error = %v, want one naming %q", err, tc.key)
			}
		})
	}
}

func TestGHHostFileAtTellsAMissingFileFromAFailure(t *testing.T) {
	ch, _ := fakeGHHost(t)
	if _, err := ch.H.FileAt(context.Background(), "o/r", sha1, "absent.yml"); !errors.Is(err, ErrNoFile) {
		t.Fatalf("404: %v", err)
	}
	if _, err := ch.H.FileAt(context.Background(), "o/r", sha1, "flaky.yml"); err == nil || errors.Is(err, ErrNoFile) {
		t.Fatalf("502: %v", err)
	}
}

func TestPollerSchedulePassing404ForgetsNothing(t *testing.T) {
	p, h, q, clk := settingPoller(t)
	var log bytes.Buffer
	p.Log = &log
	h.files[sha1+":"+cfgPath] = hourly
	poll(t, p)
	h.setTip("main", sha2)
	h.fileErr = ErrNoFile
	clk.Advance(10 * time.Minute)
	poll(t, p)
	h.fileErr = nil
	h.files[sha2+":"+cfgPath] = hourly
	poll(t, p)
	if n := len(queuedOf(t, q)); n != 1 {
		t.Fatalf("%d queued, want the one that fell due during the 404", n)
	}
	if n := strings.Count(log.String(), "no local-ci.yml"); n != 1 {
		t.Fatalf("%d log lines:\n%s", n, log.String())
	}
}

func TestPollerScheduleWithoutASettingFileKeepsTheFlag(t *testing.T) {
	p, h, q, clk := settingPoller(t)
	var log bytes.Buffer
	p.Log = &log
	p.ScheduleWorkflows = []string{"nightly.yml"}
	h.files["*:.github/workflows/nightly.yml"] = cronWF
	for range 3 {
		poll(t, p)
	}
	clk.Advance(30 * time.Minute)
	poll(t, p)
	if n := len(queuedOf(t, q)); n != 1 {
		t.Fatalf("%d queued, want 1", n)
	}
	if n := strings.Count(log.String(), "no local-ci.yml"); n != 1 {
		t.Fatalf("%d log lines:\n%s", n, log.String())
	}
}

func TestPollerScheduleUnknownSettingHoldsTheFlagToo(t *testing.T) {
	for name, set := range map[string]func(h *watchHost){
		"broken":      func(h *watchHost) { h.files[sha2+":"+cfgPath] = "schedule: 3\n" },
		"failed read": func(h *watchHost) { h.fileErr = errors.New("HTTP 502") },
		"first 404":   func(*watchHost) {},
	} {
		t.Run(name, func(t *testing.T) {
			p, h, q, clk := settingPoller(t)
			p.ScheduleWorkflows = []string{"nightly.yml"}
			h.files["*:.github/workflows/nightly.yml"] = cronWF
			// the map gives nightly.yml another time than its on.schedule
			setting := "schedule:\n  nightly.yml: [\"0 5 * * *\"]\n"
			h.files[sha1+":"+cfgPath] = setting
			poll(t, p)
			h.setTip("main", sha2)
			set(h)
			clk.Advance(time.Hour)
			_ = p.Poll(context.Background())
			if name != "first 404" { // a second 404 would mean that there is no file
				clk.Advance(time.Hour)
				_ = p.Poll(context.Background())
			}
			if n := len(queuedOf(t, q)); n != 0 {
				t.Fatalf("on.schedule fired while the setting was unknown: %d", n)
			}
			h.fileErr = nil
			h.setTip("main", sha3)
			h.files[sha3+":"+cfgPath] = setting
			clk.Advance(4 * time.Hour) // past 05:00: the map's last firing was not forgotten
			poll(t, p)
			if got := queuedOf(t, q); len(got) != 1 || got[0].Cron != "0 5 * * *" {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestPollerBrokenScheduleSettingIsLoggedOncePerCommit(t *testing.T) {
	p, h, _, _ := settingPoller(t)
	said := 0
	for _, sha := range []string{sha1, sha2} {
		h.setTip("main", sha)
		h.files[sha+":"+cfgPath] = "schedule: 3\n"
		for range 3 {
			if p.Poll(context.Background()) != nil {
				said++
			}
		}
	}
	if said != 2 {
		t.Fatalf("reported %d times for two commits", said)
	}
}

func TestPollerScheduleSettingNamingNoWorkflowIsLoggedOnce(t *testing.T) {
	p, h, _, _ := settingPoller(t)
	var log bytes.Buffer
	p.Log = &log
	h.files[sha1+":"+cfgPath] = "schedule:\n  gone.yml: [\"7 * * * *\"]\n  here.yml: [\"7 * * * *\"]\n"
	h.files[sha1+":.github/workflows/here.yml"] = prOnlyWF
	for range 3 {
		poll(t, p)
	}
	if strings.Count(log.String(), "no workflow gone.yml") != 1 || strings.Contains(log.String(), "no workflow here.yml") || h.listed != 1 {
		t.Fatalf("listed %d times:\n%s", h.listed, log.String())
	}
}

// The setting stands in for the on.schedule trigger, at the commit that runs and only there.
func TestRunRefScheduleNamedByTheSettingRuns(t *testing.T) {
	needBash(t)
	o := newOrigin(t)
	without := commitWorkflowT(t, o, "develop", "fast-gate.yml", gateWF(dispatchOnlyOn))
	writeT(t, o.work, ".github/local-ci.yml", "schedule:\n  fast-gate.yml: [\"0 3 * * *\"]\n")
	named := commitT(t, o.work, "schedule setting")
	gitT(t, o.work, "push", "-q", "origin", "develop")

	ro := refOpts(o, "develop", named, "fast-gate.yml", "schedule")
	ro.Store = newStore(t)
	if res, err := RunRef(context.Background(), ro); err != nil || res.Run.Conclusion != "success" {
		t.Fatalf("%v %+v", err, res)
	}
	ro = refOpts(o, "develop", without, "fast-gate.yml", "schedule")
	ro.Store = newStore(t)
	if _, err := RunRef(context.Background(), ro); err == nil || !strings.Contains(err.Error(), "does not run on schedule") {
		t.Fatalf("err = %v", err)
	}
}
