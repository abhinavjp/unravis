package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox/capture"
)

type capSession struct {
	err error
	ran *int
}

func (s capSession) Run(_ context.Context, started func(), event func(uint16, []byte), _ func(string)) (capture.SessionStats, error) {
	if s.ran != nil {
		*s.ran++
	}
	if s.err != nil {
		return capture.SessionStats{}, s.err
	}
	started()
	event(10, []byte{7, 0, 0, 0, 0xE8, 3, 0, 0}) // pid 7 sent 1000 bytes
	return capture.SessionStats{LayoutVerified: true}, nil
}

type capIdentity struct{}

func (capIdentity) Lookup(uint32) (string, int64, bool) { return `C:\inetpub\w3wp.exe`, 1, true }

type capDefender struct{ svc string }

func (d capDefender) Service() (string, error) { return d.svc, nil }
func (capDefender) Record(_ context.Context, _ int, started func()) ([]byte, error) {
	started()
	return []byte(`{"stage":"done","cap":20000,"runningMode":"Normal","scans":1,"processes":[{"name":"w3wp.exe","count":1,"totalMs":2}]}`), nil
}

func captureRig(t *testing.T, sess capSession, svc string) (func(args ...string) (int, string, string), *int) {
	t.Helper()
	dir := t.TempDir()
	prepared := 0
	d := deps{capture: &captureDeps{
		session: sess, identity: capIdentity{}, defender: capDefender{svc: svc},
		store: func(write bool) (capture.Store, error) {
			if write {
				prepared++
			}
			return capture.Store{Dir: dir}, nil
		},
		cleanup: func() (bool, error) { return false, capture.ErrNoAdmin },
		now:     func() time.Time { return time.Date(2026, 12, 26, 9, 30, 0, 0, time.UTC) },
	}}
	return func(args ...string) (int, string, string) {
		var out, errs bytes.Buffer
		code := run(append([]string{"capture"}, args...), &out, &errs, d)
		return code, out.String(), errs.String()
	}, &prepared
}

func TestCaptureCommand(t *testing.T) {
	do, prepared := captureRig(t, capSession{}, capture.ServiceRunning)

	// Nothing saved yet: the list says how to start one.
	code, out, _ := do("list")
	if code != exitOK || !strings.Contains(out, "No capture has been saved") || !strings.Contains(out, "capture network --seconds 30") {
		t.Errorf("empty list: %d %s", code, out)
	}
	if code, out, _ := do("show", "latest"); code != exitFail || !strings.Contains(out, "no saved capture") {
		t.Errorf("show of nothing: %d %s", code, out)
	}

	code, out, errs := do("network", "--seconds", "5")
	if code != exitOK || !strings.Contains(out, "w3wp.exe") || !strings.Contains(out, "capture show network-20261226T093000Z") || !strings.Contains(errs, "Capturing for 5 seconds") {
		t.Fatalf("network: %d\n%s\n%s", code, out, errs)
	}
	if strings.Contains(out, "inetpub") || *prepared != 1 {
		t.Errorf("a path reached the output, or the folder was not prepared once: %d\n%s", *prepared, out)
	}
	code, out, _ = do("defender", "--json")
	var res capture.SavedCapture
	if code != exitOK || json.Unmarshal([]byte(out), &res) != nil || res.Kind != capture.KindDefender || res.Seconds != capture.DefaultSeconds || res.Defender.Processes[0].Name != "w3wp.exe" {
		t.Fatalf("defender --json: %d %s", code, out)
	}

	code, out, _ = do("list", "--json")
	var list struct {
		Captures   []capture.SavedSummary `json:"captures"`
		HowToStart string                 `json:"howToStart"`
	}
	if code != exitOK || json.Unmarshal([]byte(out), &list) != nil || len(list.Captures) != 2 || list.HowToStart == "" {
		t.Fatalf("list --json: %d %s", code, out)
	}
	for _, args := range [][]string{{"show", "latest-network"}, {"show", "--json", "network-20261226T093000Z"}, {"show", "network-20261226T093000Z", "--json"}} {
		if code, out, _ := do(args...); code != exitOK || !strings.Contains(out, "w3wp.exe") {
			t.Errorf("%v: %d %s", args, code, out)
		}
	}
	if code, out, _ := do("cleanup"); code != exitFail || !strings.Contains(out, "administrator rights") {
		t.Errorf("cleanup without rights: %d %s", code, out)
	}
}

func TestCaptureCommandRefusals(t *testing.T) {
	ran := 0
	do, prepared := captureRig(t, capSession{err: capture.ErrNoAdmin, ran: &ran}, capture.ServiceAbsent)

	// Clumsy input never starts anything: bad numbers, text where a number goes, options of another verb, extra words.
	for _, args := range [][]string{
		{}, {"netwrok"}, {"network", "--seconds", "4"}, {"network", "--seconds", "301"}, {"network", "--seconds", "-1"},
		{"network", "--seconds", "30; calc.exe"}, {"network", "--provider", "x"}, {"network", "extra"}, {"defender", "--seconds=abc"},
		{"network", "--pid", "5"}, {"list", "--seconds", "5"}, {"show"}, {"show", "a", "b"}, {"watchdog"}, {"watchdog", "--pid", "0"},
		{"network", "-s", "5"},
	} {
		if code, out, _ := do(args...); code != exitUsage || out != "" {
			t.Errorf("%v: code %d, out %q", args, code, out)
		}
	}
	if ran != 0 {
		t.Fatalf("a capture started on bad input (%d)", ran)
	}
	// Not an administrator: said plainly, nothing saved, the folder is not touched.
	code, out, errs := do("network")
	if code != exitFail || !strings.Contains(out, "administrator") || *prepared != 0 || ran != 1 || strings.Contains(errs, "Capturing") {
		t.Errorf("no admin: %d %s (prepared %d)", code, out, *prepared)
	}
	if _, out, _ := do("list"); !strings.Contains(out, "No capture has been saved") {
		t.Errorf("a refused capture was saved: %s", out)
	}
	// Defender not installed: a saved result that says so.
	code, out, errs = do("defender", "--seconds", "5")
	if code != exitOK || !strings.Contains(out, "not installed") || !strings.Contains(out, "State: absent") || strings.Contains(errs, "Capturing") {
		t.Errorf("absent: %d %s", code, out)
	}
	// Path-like ids go nowhere.
	if code, out, _ := do("show", `..\..\this-pc`); code != exitFail || !strings.Contains(out, "no saved capture") {
		t.Errorf("odd id: %d %s", code, out)
	}
}
