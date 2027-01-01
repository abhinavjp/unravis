package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

type fixFakePC struct {
	mu                    sync.Mutex
	startCalls            int
	applyCalls            []blackbox.Config
	applyKeepCalls        []blackbox.Config
	updateCalls           int
	setupCalls            int
	setupWin              bool
	setupEnable           bool
	enableSQLCalls        int
	repairServiceCalls    int
	repairSQLServiceCalls int

	startErr            error
	applyErr            error
	updateErr           error
	setupErr            error
	enableSQLErr        error
	repairServiceErr    error
	repairSQLServiceErr error

	updateOut           blackbox.UpdateOutcome
	repairServiceOut    blackbox.RepairOutcome
	repairSQLServiceOut blackbox.RepairOutcome

	startEntered chan struct{}
	startGate    chan struct{}
}

func (f *fixFakePC) Install(context.Context, blackbox.Config) (blackbox.InstallOutcome, error) {
	return blackbox.InstallOutcome{}, nil
}

func (f *fixFakePC) Start(context.Context) error {
	if f.startEntered != nil {
		close(f.startEntered)
	}
	if f.startGate != nil {
		<-f.startGate
	}
	f.mu.Lock()
	f.startCalls++
	f.mu.Unlock()
	return f.startErr
}

func (f *fixFakePC) Stop(context.Context) error { return nil }

func (f *fixFakePC) Apply(_ context.Context, cfg blackbox.Config) (blackbox.ApplyOutcome, error) {
	f.mu.Lock()
	f.applyCalls = append(f.applyCalls, cfg)
	f.mu.Unlock()
	return blackbox.ApplyOutcome{Restarted: true}, f.applyErr
}

func (f *fixFakePC) ApplyKeep(_ context.Context, cfg blackbox.Config) (blackbox.ApplyOutcome, error) {
	f.mu.Lock()
	f.applyKeepCalls = append(f.applyKeepCalls, cfg)
	f.mu.Unlock()
	return blackbox.ApplyOutcome{Restarted: true}, f.applyErr
}

func (f *fixFakePC) Remove(context.Context, string, bool, string) (blackbox.RemoveOutcome, error) {
	return blackbox.RemoveOutcome{}, nil
}

func (f *fixFakePC) Snapshot(context.Context) (blackbox.SnapshotOutcome, error) {
	return blackbox.SnapshotOutcome{}, nil
}

func (f *fixFakePC) Bundle(context.Context) (blackbox.BundleOutcome, error) {
	return blackbox.BundleOutcome{}, nil
}

func (f *fixFakePC) Update(context.Context) (blackbox.UpdateOutcome, error) {
	f.mu.Lock()
	f.updateCalls++
	f.mu.Unlock()
	return f.updateOut, f.updateErr
}

func (f *fixFakePC) SetupSQL(_ context.Context, _, _ string, windows, enable bool) (blackbox.SQLSetupOutcome, error) {
	f.mu.Lock()
	f.setupCalls++
	f.setupWin = windows
	f.setupEnable = enable
	f.mu.Unlock()
	return blackbox.SQLSetupOutcome{Installed: true}, f.setupErr
}

func (f *fixFakePC) EnableSQL(context.Context) (blackbox.SQLSetupOutcome, error) {
	f.mu.Lock()
	f.enableSQLCalls++
	f.mu.Unlock()
	return blackbox.SQLSetupOutcome{Started: true}, f.enableSQLErr
}

func (f *fixFakePC) RepairService(context.Context) (blackbox.RepairOutcome, error) {
	f.mu.Lock()
	f.repairServiceCalls++
	f.mu.Unlock()
	return f.repairServiceOut, f.repairServiceErr
}

func (f *fixFakePC) RepairSQLService(context.Context) (blackbox.RepairOutcome, error) {
	f.mu.Lock()
	f.repairSQLServiceCalls++
	f.mu.Unlock()
	return f.repairSQLServiceOut, f.repairSQLServiceErr
}

func (f *fixFakePC) ClearSQLLogin(context.Context) error { return nil }

func (f *fixFakePC) SetupSQLHandover(context.Context, string, string, bool) (blackbox.SQLSetupOutcome, error) {
	return blackbox.SQLSetupOutcome{}, nil
}

func (f *fixFakePC) SetRedisPassword(context.Context, string, string, blackbox.RedisTLS) error {
	return nil
}

func (f *fixFakePC) ClearRedisPassword(context.Context) error { return nil }

func (f *fixFakePC) RunMongoCredential(context.Context, blackbox.HelperRequest) (blackbox.HelperAnswer, error) {
	return blackbox.HelperAnswer{}, nil
}

func (f *fixFakePC) ClearMongoCredentials(context.Context) error { return nil }

func (f *fixFakePC) SetRedisPasswordPipe(context.Context, string, string, blackbox.RedisTLS) (bool, error) {
	return false, nil
}

func newFixTestHandler(deps BlackboxDeps) *handler {
	return &handler{bb: newBlackboxHub(deps)}
}

func postFixRequest(h *handler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/blackbox/this-pc/doctor/fix", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.bbDoctorFix(rec, req)
	return rec
}

func TestBBDoctorFixesCatalogue(t *testing.T) {
	h := newFixTestHandler(BlackboxDeps{})
	req := httptest.NewRequest(http.MethodGet, "/api/blackbox/this-pc/doctor/fixes", nil)
	rec := httptest.NewRecorder()
	h.bbDoctorFixes(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control=%q, want no-store", rec.Header().Get("Cache-Control"))
	}
	var out struct {
		Fixes []bbDoctorFixSpec `json:"fixes"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Fixes) != 8 {
		t.Fatalf("len(fixes)=%d, want 8", len(out.Fixes))
	}
	wantOrder := []blackbox.FixAction{
		blackbox.FixStartRecorder,
		blackbox.FixInstallSQL,
		blackbox.FixSetSQLPort,
		blackbox.FixUpdateRecorder,
		blackbox.FixApplySettings,
		blackbox.FixEnableSQL,
		blackbox.FixRepairService,
		blackbox.FixRepairSQLService,
	}
	for i, want := range wantOrder {
		if out.Fixes[i].Action != want {
			t.Errorf("fixes[%d].action=%q, want %q", i, out.Fixes[i].Action, want)
		}
	}
	for _, f := range out.Fixes {
		if f.Consent == "" {
			t.Errorf("%s: empty consent", f.Action)
		}
		if len(f.Manual) == 0 {
			t.Errorf("%s: empty manual", f.Action)
		}
	}
}

func TestBBDoctorFixValidationErrors(t *testing.T) {
	pc := &fixFakePC{}
	h := newFixTestHandler(BlackboxDeps{ThisPC: pc})

	t.Run("unknown-action", func(t *testing.T) {
		rec := postFixRequest(h, `{"action":"nope"}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d, want 400", rec.Code)
		}
		var fail bbFailure
		if err := json.Unmarshal(rec.Body.Bytes(), &fail); err != nil {
			t.Fatal(err)
		}
		if fail.Reason != "unknown-action" {
			t.Fatalf("reason=%q, want unknown-action", fail.Reason)
		}
	})

	t.Run("bad-json", func(t *testing.T) {
		rec := postFixRequest(h, `{broken`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d, want 400", rec.Code)
		}
	})

	t.Run("unknown-field", func(t *testing.T) {
		rec := postFixRequest(h, `{"action":"start-recorder","extra":1}`)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status=%d, want 400", rec.Code)
		}
	})
}

func TestBBDoctorFixStartVerifyDoneAndPartial(t *testing.T) {
	t.Run("done-even-when-recording-fails", func(t *testing.T) {
		pc := &fixFakePC{}
		h := newFixTestHandler(BlackboxDeps{
			ThisPC: pc,
			Doctor: func(context.Context) ([]byte, error) {
				return []byte(`{"version":"1","verdict":"degraded","checks":[{"id":"host-service","state":"ok","say":"Running."},{"id":"recording","state":"fail","say":"No samples yet."}]}`), nil
			},
		})
		rec := postFixRequest(h, `{"action":"start-recorder"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
		}
		var ans bbDoctorFixAnswer
		if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
			t.Fatal(err)
		}
		if ans.Result.Outcome != blackbox.FixDone || len(ans.Result.Manual) != 0 {
			t.Fatalf("unexpected result: %+v", ans.Result)
		}
		if len(ans.Verify) != 2 || ans.Verify[0].ID != "host-service" || ans.Verify[0].State != "ok" || ans.Verify[1].ID != "recording" || ans.Verify[1].State != "fail" {
			t.Fatalf("unexpected verify: %+v", ans.Verify)
		}
	})

	t.Run("partial-when-host-service-fails", func(t *testing.T) {
		pc := &fixFakePC{}
		h := newFixTestHandler(BlackboxDeps{
			ThisPC: pc,
			Doctor: func(context.Context) ([]byte, error) {
				return []byte(`{"version":"1","verdict":"failing","checks":[{"id":"host-service","state":"fail","say":"Service is stopped."},{"id":"recording","state":"fail","say":"No samples."}]}`), nil
			},
		})
		rec := postFixRequest(h, `{"action":"start-recorder"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
		}
		var ans bbDoctorFixAnswer
		if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
			t.Fatal(err)
		}
		if ans.Result.Outcome != blackbox.FixPartial {
			t.Fatalf("outcome=%q, want partial", ans.Result.Outcome)
		}
		if !strings.Contains(ans.Result.Say, "host-service") || !strings.Contains(ans.Result.Say, "Service is stopped.") {
			t.Fatalf("unexpected say: %q", ans.Result.Say)
		}
	})
}

func TestBBDoctorFixOutcomesPassThroughWithManual(t *testing.T) {
	cases := []struct {
		name        string
		err         error
		wantOutcome blackbox.FixOutcome
	}{
		{"cancelled", blackbox.ErrDeclined, blackbox.FixCancelled},
		{"timed-out", context.DeadlineExceeded, blackbox.FixTimedOut},
		{"failed", errors.New("boom"), blackbox.FixFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pc := &fixFakePC{startErr: tc.err}
			h := newFixTestHandler(BlackboxDeps{ThisPC: pc})
			rec := postFixRequest(h, `{"action":"start-recorder"}`)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d, want 200", rec.Code)
			}
			var ans bbDoctorFixAnswer
			if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
				t.Fatal(err)
			}
			if ans.Result.Outcome != tc.wantOutcome || len(ans.Result.Manual) == 0 {
				t.Fatalf("unexpected result: %+v", ans.Result)
			}
		})
	}
}

func TestBBDoctorFixSetSQLPortInvalidPortRefusedWithoutCallingPC(t *testing.T) {
	pc := &fixFakePC{}
	cfg := blackbox.Default()
	cfg.Name = "web-b"
	h := newFixTestHandler(BlackboxDeps{
		ThisPC: pc,
		Scan: func() (blackbox.LocalFound, error) {
			return blackbox.LocalFound{Installed: true, Settings: &cfg}, nil
		},
	})
	rec := postFixRequest(h, `{"action":"set-sql-port","port":0}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	var ans bbDoctorFixAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if ans.Result.Outcome != blackbox.FixRefused || ans.Result.Reason != "invalid-port" {
		t.Fatalf("unexpected result: %+v", ans.Result)
	}
	if len(pc.applyCalls) != 0 {
		t.Fatalf("Apply called %d times, want 0", len(pc.applyCalls))
	}
}

func TestBBDoctorFixConcurrentLockReturns409(t *testing.T) {
	entered := make(chan struct{})
	gate := make(chan struct{})
	pc := &fixFakePC{startEntered: entered, startGate: gate}
	h := newFixTestHandler(BlackboxDeps{ThisPC: pc})

	done := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		done <- postFixRequest(h, `{"action":"start-recorder"}`)
	}()

	<-entered
	rec2 := postFixRequest(h, `{"action":"start-recorder"}`)
	close(gate)
	rec1 := <-done

	if rec1.Code != http.StatusOK {
		t.Fatalf("first status=%d, want 200", rec1.Code)
	}
	if rec2.Code != http.StatusConflict {
		t.Fatalf("second status=%d, want 409", rec2.Code)
	}
}

func TestBBDoctorFixVerifyDoesNotConsumeProbeRateLimitTokens(t *testing.T) {
	pc := &fixFakePC{}
	h := newFixTestHandler(BlackboxDeps{
		ThisPC: pc,
		Doctor: func(context.Context) ([]byte, error) {
			return []byte(`{"version":"1","verdict":"healthy","checks":[{"id":"host-service","state":"ok","say":"Running."}]}`), nil
		},
	})

	// Run enough verified fixes to exceed any probe rate limit; none should be rate-limited
	// and probes.allow() must remain unaffected.
	for i := 0; i < 20; i++ {
		rec := postFixRequest(h, `{"action":"start-recorder"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("call %d status=%d, want 200", i, rec.Code)
		}
	}
	if !h.bb.probes.allow() {
		t.Fatal("probe rate limiter was consumed by fix verification")
	}
}

func installSQLDoctor(reason, state string) func(context.Context) ([]byte, error) {
	return func(context.Context) ([]byte, error) {
		return []byte(`{"version":"1","verdict":"degraded","checks":[{"id":"sql-service","state":"` + state + `","reason":"` + reason + `","say":"x"}]}`), nil
	}
}

func runInstallSQLFix(t *testing.T, deps BlackboxDeps) (*fixFakePC, bbDoctorFixAnswer) {
	t.Helper()
	pc := &fixFakePC{}
	deps.ThisPC = pc
	h := newFixTestHandler(deps)
	rec := postFixRequest(h, `{"action":"install-sql"}`)
	var ans bbDoctorFixAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	return pc, ans
}

// install-sql runs only when a fresh doctor read says no SQL reader service exists. Every other answer, including no answer, refuses before the prompt.
func TestBBDoctorFixInstallSQLFailsClosed(t *testing.T) {
	cases := []struct {
		name   string
		deps   BlackboxDeps
		reason string
	}{
		{"no-doctor", BlackboxDeps{}, "sql-state-unknown"},
		{"doctor-error", BlackboxDeps{Doctor: func(context.Context) ([]byte, error) { return nil, errors.New("down") }}, "sql-state-unknown"},
		{"doctor-garbage", BlackboxDeps{Doctor: func(context.Context) ([]byte, error) { return []byte("nope"), nil }}, "sql-state-unknown"},
		{"no-sql-check", BlackboxDeps{Doctor: func(context.Context) ([]byte, error) {
			return []byte(`{"version":"1","verdict":"healthy","checks":[{"id":"recording","state":"ok","say":"x"}]}`), nil
		}}, "sql-state-unknown"},
		{"already-installed-and-working", BlackboxDeps{Doctor: installSQLDoctor("", "ok")}, "sql-already-installed"},
		{"already-installed-stopped", BlackboxDeps{Doctor: installSQLDoctor("stopped", "fail")}, "sql-already-installed"},
		{"login-saved", BlackboxDeps{
			Doctor: installSQLDoctor("not-installed", "fail"),
			SQLStatus: func(context.Context) ([]byte, error) {
				return []byte(`{"ok":true,"sql":{"state":"ok","signIn":"sql"}}`), nil
			},
		}, "sql-login-saved"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pc, ans := runInstallSQLFix(t, tc.deps)
			if ans.Result.Outcome != blackbox.FixRefused || ans.Result.Reason != tc.reason {
				t.Fatalf("want refused/%s, got %+v", tc.reason, ans.Result)
			}
			if pc.setupCalls != 0 {
				t.Fatalf("the PC was asked to set up SQL %d times", pc.setupCalls)
			}
		})
	}
}

func TestBBDoctorFixInstallSQLRunsOnlyWhenNothingIsInstalled(t *testing.T) {
	for _, reason := range []string{"not-installed", "not-configured"} {
		t.Run(reason, func(t *testing.T) {
			pc, ans := runInstallSQLFix(t, BlackboxDeps{
				Doctor: installSQLDoctor(reason, "fail"),
				SQLStatus: func(context.Context) ([]byte, error) {
					return []byte(`{"ok":true,"sql":{"state":"unknown","signIn":"none"}}`), nil
				},
			})
			if ans.Result.Outcome != blackbox.FixDone && ans.Result.Outcome != blackbox.FixPartial {
				t.Fatalf("unexpected result: %+v", ans.Result)
			}
			if pc.setupCalls != 1 || !pc.setupWin || pc.setupEnable {
				t.Fatalf("setup calls=%d win=%v enable=%v, want 1 windows no-enable", pc.setupCalls, pc.setupWin, pc.setupEnable)
			}
		})
	}
}

func enableSQLDoctor(svcState, svcReason, readerState, readerReason string) func(context.Context) ([]byte, error) {
	return func(context.Context) ([]byte, error) {
		return []byte(`{"version":"1","verdict":"degraded","checks":[{"id":"sql-service","state":"` + svcState + `","reason":"` + svcReason + `","say":"x"},{"id":"sql-reader","state":"` + readerState + `","reason":"` + readerReason + `","say":"y"}]}`), nil
	}
}

func runEnableSQLFix(t *testing.T, deps BlackboxDeps, err error) (*fixFakePC, bbDoctorFixAnswer) {
	t.Helper()
	pc := &fixFakePC{enableSQLErr: err}
	deps.ThisPC = pc
	h := newFixTestHandler(deps)
	rec := postFixRequest(h, `{"action":"enable-sql"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
	}
	var ans bbDoctorFixAnswer
	if uerr := json.Unmarshal(rec.Body.Bytes(), &ans); uerr != nil {
		t.Fatal(uerr)
	}
	return pc, ans
}

func TestBBDoctorFixEnableSQLRefusals(t *testing.T) {
	cases := []struct {
		name   string
		deps   BlackboxDeps
		reason string
	}{
		{"no-doctor", BlackboxDeps{}, "sql-state-unknown"},
		{"doctor-error", BlackboxDeps{Doctor: func(context.Context) ([]byte, error) { return nil, errors.New("down") }}, "sql-state-unknown"},
		{"doctor-garbage", BlackboxDeps{Doctor: func(context.Context) ([]byte, error) { return []byte("nope"), nil }}, "sql-state-unknown"},
		{"no-sql-check", BlackboxDeps{Doctor: func(context.Context) ([]byte, error) {
			return []byte(`{"version":"1","verdict":"healthy","checks":[{"id":"recording","state":"ok","say":"x"}]}`), nil
		}}, "sql-state-unknown"},
		{"state-unreadable", BlackboxDeps{Doctor: enableSQLDoctor("skipped", blackbox.DoctorReasonStateUnreadable, "skipped", "needs-admin")}, "sql-state-unknown"},
		{"timed-out", BlackboxDeps{Doctor: enableSQLDoctor("skipped", blackbox.DoctorReasonTimedOut, "skipped", "timed-out")}, "sql-state-unknown"},
		{"not-installed", BlackboxDeps{Doctor: enableSQLDoctor("fail", blackbox.DoctorReasonNotInstalled, "skipped", "not-installed")}, "sql-not-installed"},
		{"not-configured", BlackboxDeps{Doctor: enableSQLDoctor("skipped", blackbox.DoctorReasonNotConfigured, "skipped", "not-configured")}, "sql-not-installed"},
		{"already-running-ok", BlackboxDeps{Doctor: enableSQLDoctor("ok", "", "ok", "")}, "sql-already-running"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pc, ans := runEnableSQLFix(t, tc.deps, nil)
			if ans.Result.Outcome != blackbox.FixRefused || ans.Result.Reason != tc.reason {
				t.Fatalf("want refused/%s, got %+v", tc.reason, ans.Result)
			}
			if pc.enableSQLCalls != 0 || pc.setupCalls != 0 {
				t.Fatalf("helper called: enable=%d setup=%d", pc.enableSQLCalls, pc.setupCalls)
			}
		})
	}
}

func TestBBDoctorFixEnableSQLAllowedAndOutcomes(t *testing.T) {
	t.Run("stopped-service-done", func(t *testing.T) {
		pc, ans := runEnableSQLFix(t, BlackboxDeps{Doctor: enableSQLDoctor("fail", "stopped", "skipped", "stopped")}, nil)
		if ans.Result.Outcome != blackbox.FixPartial && ans.Result.Outcome != blackbox.FixDone {
			t.Fatalf("unexpected result: %+v", ans.Result)
		}
		if pc.enableSQLCalls != 1 || pc.setupCalls != 0 {
			t.Fatalf("enable=%d setup=%d, want 1 and 0", pc.enableSQLCalls, pc.setupCalls)
		}
	})
	t.Run("service-ok-reader-turned-off-allowed", func(t *testing.T) {
		pc, ans := runEnableSQLFix(t, BlackboxDeps{Doctor: enableSQLDoctor("ok", "", "fail", blackbox.DoctorReasonTurnedOff)}, nil)
		if ans.Result.Outcome != blackbox.FixPartial && ans.Result.Outcome != blackbox.FixDone {
			t.Fatalf("unexpected result: %+v", ans.Result)
		}
		if pc.enableSQLCalls != 1 || pc.setupCalls != 0 {
			t.Fatalf("enable=%d setup=%d, want 1 and 0", pc.enableSQLCalls, pc.setupCalls)
		}
	})

	cases := []struct {
		name        string
		err         error
		wantOutcome blackbox.FixOutcome
	}{
		{"cancelled", blackbox.ErrDeclined, blackbox.FixCancelled},
		{"not-permitted", &blackbox.ThisPCError{Reason: string(blackbox.ReasonNoAdmin), Message: "not admin"}, blackbox.FixNotPermitted},
		{"timed-out", context.DeadlineExceeded, blackbox.FixTimedOut},
		{"failed", errors.New("boom"), blackbox.FixFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pc, ans := runEnableSQLFix(t, BlackboxDeps{Doctor: enableSQLDoctor("fail", "stopped", "skipped", "stopped")}, tc.err)
			if ans.Result.Outcome != tc.wantOutcome || len(ans.Result.Manual) == 0 {
				t.Fatalf("want %s with manual, got %+v", tc.wantOutcome, ans.Result)
			}
			if pc.enableSQLCalls != 1 || pc.setupCalls != 0 {
				t.Fatalf("enable=%d setup=%d, want 1 and 0", pc.enableSQLCalls, pc.setupCalls)
			}
		})
	}
}

// The route table entry is the contract the matrix and the parity checks read: one POST route, no other verb.
func TestBBDoctorFixRouteAcceptsOnlyPost(t *testing.T) {
	var found *route
	for i := range routes {
		if routes[i].pattern == "/api/blackbox/this-pc/doctor/fix" {
			found = &routes[i]
		}
	}
	if found == nil {
		t.Fatal("POST /api/blackbox/this-pc/doctor/fix is not registered")
	}
	if len(found.methods) != 1 || found.methods[http.MethodPost] == nil {
		t.Fatalf("methods = %v, want POST only", found.methods)
	}
	h := newFixTestHandler(BlackboxDeps{ThisPC: &fixFakePC{}})
	req := httptest.NewRequest(http.MethodPost, "/api/blackbox/this-pc/doctor/fix", strings.NewReader(`{"action":"nope"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.bbDoctorFix(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d, want 400 for an unknown action", rec.Code)
	}
}

func hostServiceDoctor(reason, state string) func(context.Context) ([]byte, error) {
	return func(context.Context) ([]byte, error) {
		return []byte(`{"version":"1","verdict":"degraded","checks":[{"id":"host-service","state":"` + state + `","reason":"` + reason + `","say":"x"}]}`), nil
	}
}

func TestBBDoctorFixUpdateRecorderAndApplySettings(t *testing.T) {
	t.Run("update-recorder-refused-when-not-installed", func(t *testing.T) {
		pc := &fixFakePC{}
		h := newFixTestHandler(BlackboxDeps{
			ThisPC: pc,
			Doctor: hostServiceDoctor(blackbox.DoctorReasonNotInstalled, "fail"),
		})
		rec := postFixRequest(h, `{"action":"update-recorder"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
		}
		var ans bbDoctorFixAnswer
		if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
			t.Fatal(err)
		}
		if ans.Result.Outcome != blackbox.FixRefused || ans.Result.Reason != "not-installed" {
			t.Fatalf("unexpected result: %+v", ans.Result)
		}
		if pc.updateCalls != 0 {
			t.Fatalf("Update called %d times, want 0", pc.updateCalls)
		}
	})

	t.Run("apply-settings-passes-scan-settings-unchanged", func(t *testing.T) {
		pc := &fixFakePC{}
		cfg := blackbox.Default()
		cfg.Folder = t.TempDir()
		cfg.LogPaths = []string{t.TempDir()}
		cfg.Name = "web-a"
		cfg.Probe.Port = 1655
		cfg.Probe.Instance = ""
		h := newFixTestHandler(BlackboxDeps{
			ThisPC: pc,
			Doctor: hostServiceDoctor("", "ok"),
			Scan: func() (blackbox.LocalFound, error) {
				c := cfg
				return blackbox.LocalFound{Installed: true, Settings: &c}, nil
			},
		})
		rec := postFixRequest(h, `{"action":"apply-settings"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
		}
		var ans bbDoctorFixAnswer
		if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
			t.Fatal(err)
		}
		if ans.Result.Outcome != blackbox.FixDone {
			t.Fatalf("unexpected result: %+v", ans.Result)
		}
		if len(pc.applyKeepCalls) != 1 {
			t.Fatalf("ApplyKeep calls = %d, want 1", len(pc.applyKeepCalls))
		}
		if !reflect.DeepEqual(pc.applyKeepCalls[0], cfg) {
			t.Fatalf("ApplyKeep got %+v, want %+v", pc.applyKeepCalls[0], cfg)
		}
		if len(pc.applyCalls) != 0 {
			t.Fatalf("Apply called %d times, want 0", len(pc.applyCalls))
		}
		if pc.updateCalls != 0 {
			t.Fatalf("Update called %d times, want 0", pc.updateCalls)
		}
	})

	for _, action := range []string{"update-recorder", "apply-settings"} {
		for _, tc := range []struct {
			name   string
			doctor func(context.Context) ([]byte, error)
		}{
			{"nil-doctor", nil},
			{"doctor-error", func(context.Context) ([]byte, error) { return nil, errors.New("down") }},
			{"doctor-garbage", func(context.Context) ([]byte, error) { return []byte("nope"), nil }},
			{"missing-host-service", func(context.Context) ([]byte, error) {
				return []byte(`{"version":"1","verdict":"healthy","checks":[{"id":"recording","state":"ok","say":"x"}]}`), nil
			}},
			{"host-service-state-unreadable", hostServiceDoctor(blackbox.DoctorReasonStateUnreadable, "skipped")},
			{"host-service-timed-out", hostServiceDoctor(blackbox.DoctorReasonTimedOut, "skipped")},
		} {
			t.Run(action+"/"+tc.name, func(t *testing.T) {
				pc := &fixFakePC{}
				cfg := blackbox.Default()
				cfg.Name = "web-a"
				h := newFixTestHandler(BlackboxDeps{
					ThisPC: pc,
					Doctor: tc.doctor,
					Scan: func() (blackbox.LocalFound, error) {
						c := cfg
						return blackbox.LocalFound{Installed: true, Settings: &c}, nil
					},
				})
				rec := postFixRequest(h, `{"action":"`+action+`"}`)
				var ans bbDoctorFixAnswer
				if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
					t.Fatal(err)
				}
				if ans.Result.Outcome != blackbox.FixRefused || ans.Result.Reason != "state-unknown" {
					t.Fatalf("want refused/state-unknown, got %+v", ans.Result)
				}
				if pc.updateCalls != 0 || len(pc.applyCalls) != 0 || len(pc.applyKeepCalls) != 0 {
					t.Fatalf("helper called: update=%d apply=%d applyKeep=%d", pc.updateCalls, len(pc.applyCalls), len(pc.applyKeepCalls))
				}
			})
		}
	}
	for _, reason := range []string{
		blackbox.DoctorReasonMissing,
		blackbox.DoctorReasonInvalid,
		blackbox.DoctorReasonUnreadable,
		blackbox.DoctorReasonNewerFormat,
	} {
		t.Run("apply-settings/settings-"+reason, func(t *testing.T) {
			pc := &fixFakePC{}
			cfg := blackbox.Default()
			cfg.Name = "web-a"
			h := newFixTestHandler(BlackboxDeps{
				ThisPC: pc,
				Doctor: func(context.Context) ([]byte, error) {
					return []byte(`{"version":"1","verdict":"failing","checks":[{"id":"host-service","state":"ok","say":"x"},{"id":"settings","state":"fail","reason":"` + reason + `","say":"bad"}]}`), nil
				},
				Scan: func() (blackbox.LocalFound, error) {
					c := cfg
					return blackbox.LocalFound{Installed: true, Settings: &c}, nil
				},
			})
			rec := postFixRequest(h, `{"action":"apply-settings"}`)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
			}
			var ans bbDoctorFixAnswer
			if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
				t.Fatal(err)
			}
			if ans.Result.Outcome != blackbox.FixRefused || ans.Result.Reason != "settings-unreadable" {
				t.Fatalf("want refused/settings-unreadable, got %+v", ans.Result)
			}
			if ans.Result.Say != "The installed settings are missing or cannot be read, so Unravis will not save them again." {
				t.Fatalf("Say=%q", ans.Result.Say)
			}
			if ans.Result.Next != "Restore the settings file (or reinstall the recorder), then try again." {
				t.Fatalf("Next=%q", ans.Result.Next)
			}
			if len(ans.Result.Manual) == 0 {
				t.Fatal("Manual must be non-empty")
			}
			if len(pc.applyCalls) != 0 || len(pc.applyKeepCalls) != 0 {
				t.Fatalf("helper called: apply=%d applyKeep=%d", len(pc.applyCalls), len(pc.applyKeepCalls))
			}
		})
	}
	t.Run("apply-settings/settings-timed-out", func(t *testing.T) {
		pc := &fixFakePC{}
		cfg := blackbox.Default()
		cfg.Name = "web-a"
		h := newFixTestHandler(BlackboxDeps{
			ThisPC: pc,
			Doctor: func(context.Context) ([]byte, error) {
				return []byte(`{"version":"1","verdict":"degraded","checks":[{"id":"host-service","state":"ok","say":"x"},{"id":"settings","state":"skipped","reason":"` + blackbox.DoctorReasonTimedOut + `","say":"timed out"}]}`), nil
			},
			Scan: func() (blackbox.LocalFound, error) {
				c := cfg
				return blackbox.LocalFound{Installed: true, Settings: &c}, nil
			},
		})
		rec := postFixRequest(h, `{"action":"apply-settings"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
		}
		var ans bbDoctorFixAnswer
		if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
			t.Fatal(err)
		}
		if ans.Result.Outcome != blackbox.FixRefused || ans.Result.Reason != "state-unknown" {
			t.Fatalf("want refused/state-unknown, got %+v", ans.Result)
		}
		if len(pc.applyCalls) != 0 || len(pc.applyKeepCalls) != 0 {
			t.Fatalf("helper called: apply=%d applyKeep=%d", len(pc.applyCalls), len(pc.applyKeepCalls))
		}
	})

	t.Run("update-recorder-ignores-unreadable-settings", func(t *testing.T) {
		pc := &fixFakePC{}
		h := newFixTestHandler(BlackboxDeps{
			ThisPC: pc,
			Doctor: func(context.Context) ([]byte, error) {
				return []byte(`{"version":"1","verdict":"failing","checks":[{"id":"host-service","state":"ok","say":"x"},{"id":"settings","state":"fail","reason":"` + blackbox.DoctorReasonUnreadable + `","say":"bad"}]}`), nil
			},
		})
		rec := postFixRequest(h, `{"action":"update-recorder"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
		}
		var ans bbDoctorFixAnswer
		if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
			t.Fatal(err)
		}
		if ans.Result.Outcome == blackbox.FixRefused {
			t.Fatalf("update-recorder must keep installedBlock and not refuse on settings-unreadable: %+v", ans.Result)
		}
		if pc.updateCalls != 1 {
			t.Fatalf("Update called %d times, want 1", pc.updateCalls)
		}
	})
}

func TestBBDoctorFixCooldownAfterCancel(t *testing.T) {
	now := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	pc := &fixFakePC{startErr: blackbox.ErrDeclined}
	h := newFixTestHandler(BlackboxDeps{ThisPC: pc})
	h.bb.fixNow = func() time.Time { return now }

	rec1 := postFixRequest(h, `{"action":"start-recorder"}`)
	if rec1.Code != http.StatusOK {
		t.Fatalf("first status=%d, want 200", rec1.Code)
	}
	var ans1 bbDoctorFixAnswer
	if err := json.Unmarshal(rec1.Body.Bytes(), &ans1); err != nil {
		t.Fatal(err)
	}
	if ans1.Result.Outcome != blackbox.FixCancelled {
		t.Fatalf("first outcome=%q, want cancelled", ans1.Result.Outcome)
	}
	if pc.startCalls != 1 {
		t.Fatalf("first startCalls=%d, want 1", pc.startCalls)
	}

	// Immediate second call is refused with cooldown without calling the PC.
	rec2 := postFixRequest(h, `{"action":"start-recorder"}`)
	if rec2.Code != http.StatusOK {
		t.Fatalf("second status=%d, want 200", rec2.Code)
	}
	var ans2 bbDoctorFixAnswer
	if err := json.Unmarshal(rec2.Body.Bytes(), &ans2); err != nil {
		t.Fatal(err)
	}
	if ans2.Result.Outcome != blackbox.FixRefused || ans2.Result.Reason != "cooldown" {
		t.Fatalf("second result=%+v, want refused/cooldown", ans2.Result)
	}
	if len(ans2.Verify) != 0 || ans2.Verify == nil {
		t.Fatalf("second verify=%#v, want empty slice", ans2.Verify)
	}
	if pc.startCalls != 1 {
		t.Fatalf("second call hit PC: startCalls=%d, want 1", pc.startCalls)
	}

	// After 31 seconds the second call runs again.
	now = now.Add(31 * time.Second)
	pc.startErr = nil
	rec3 := postFixRequest(h, `{"action":"start-recorder"}`)
	if rec3.Code != http.StatusOK {
		t.Fatalf("third status=%d, want 200", rec3.Code)
	}
	var ans3 bbDoctorFixAnswer
	if err := json.Unmarshal(rec3.Body.Bytes(), &ans3); err != nil {
		t.Fatal(err)
	}
	if ans3.Result.Outcome != blackbox.FixDone {
		t.Fatalf("third outcome=%q, want done", ans3.Result.Outcome)
	}
	if pc.startCalls != 2 {
		t.Fatalf("third startCalls=%d, want 2", pc.startCalls)
	}
}

func TestBBDoctorFixRepairServices(t *testing.T) {
	for _, svc := range []struct {
		action  string
		checkID string
		doctor  func(reason, state string) func(context.Context) ([]byte, error)
		calls   func(*fixFakePC) int
	}{
		{
			action:  "repair-service",
			checkID: blackbox.CheckHostService,
			doctor:  hostServiceDoctor,
			calls:   func(pc *fixFakePC) int { return pc.repairServiceCalls },
		},
		{
			action:  "repair-sql-service",
			checkID: blackbox.CheckSQLService,
			doctor:  installSQLDoctor,
			calls:   func(pc *fixFakePC) int { return pc.repairSQLServiceCalls },
		},
	} {
		for _, reason := range []string{blackbox.DoctorReasonStartDisabled, blackbox.DoctorReasonNoRestartOnFailure} {
			t.Run(svc.action+"/allowed-"+reason, func(t *testing.T) {
				pc := &fixFakePC{
					repairServiceOut:    blackbox.RepairOutcome{StartChanged: true, RecoveryChanged: true},
					repairSQLServiceOut: blackbox.RepairOutcome{StartChanged: true, RecoveryChanged: true},
				}
				h := newFixTestHandler(BlackboxDeps{
					ThisPC: pc,
					Doctor: svc.doctor(reason, "fail"),
				})
				rec := postFixRequest(h, `{"action":"`+svc.action+`"}`)
				if rec.Code != http.StatusOK {
					t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
				}
				var ans bbDoctorFixAnswer
				if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
					t.Fatal(err)
				}
				if ans.Result.Outcome != blackbox.FixDone && ans.Result.Outcome != blackbox.FixPartial {
					t.Fatalf("unexpected result: %+v", ans.Result)
				}
				if svc.calls(pc) != 1 {
					t.Fatalf("repair calls = %d, want 1", svc.calls(pc))
				}
			})
		}

		for _, tc := range []struct {
			name       string
			doctor     func(context.Context) ([]byte, error)
			wantReason string
		}{
			{"nil-doctor", nil, "state-unknown"},
			{"doctor-error", func(context.Context) ([]byte, error) { return nil, errors.New("down") }, "state-unknown"},
			{"doctor-garbage", func(context.Context) ([]byte, error) { return []byte("nope"), nil }, "state-unknown"},
			{"missing-check", func(context.Context) ([]byte, error) {
				return []byte(`{"version":"1","verdict":"healthy","checks":[{"id":"recording","state":"ok","say":"x"}]}`), nil
			}, "state-unknown"},
			{"state-unreadable", svc.doctor(blackbox.DoctorReasonStateUnreadable, "skipped"), "state-unknown"},
			{"timed-out", svc.doctor(blackbox.DoctorReasonTimedOut, "skipped"), "state-unknown"},
			{"not-installed", svc.doctor(blackbox.DoctorReasonNotInstalled, "fail"), "not-installed"},
			{"healthy", svc.doctor("", "ok"), "already-fine"},
			{"stopped", svc.doctor(blackbox.DoctorReasonStopped, "fail"), "already-fine"},
		} {
			t.Run(svc.action+"/refused-"+tc.name, func(t *testing.T) {
				pc := &fixFakePC{}
				h := newFixTestHandler(BlackboxDeps{ThisPC: pc, Doctor: tc.doctor})
				rec := postFixRequest(h, `{"action":"`+svc.action+`"}`)
				var ans bbDoctorFixAnswer
				if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
					t.Fatal(err)
				}
				if ans.Result.Outcome != blackbox.FixRefused || ans.Result.Reason != tc.wantReason {
					t.Fatalf("want refused/%s, got %+v", tc.wantReason, ans.Result)
				}
				if pc.repairServiceCalls != 0 || pc.repairSQLServiceCalls != 0 {
					t.Fatalf("helper called on refusal: host=%d sql=%d", pc.repairServiceCalls, pc.repairSQLServiceCalls)
				}
			})
		}
	}
}

// FM-014: doctor fix block checks refuse update-recorder, apply-settings, install-sql,
// enable-sql, repair-service and repair-sql-service when the service is marked for deletion.
func TestFM014BlocksApplyUpdateEnableWhenMarkedForDelete(t *testing.T) {
	hostMarked := func(context.Context) ([]byte, error) {
		return []byte(`{"version":"1","verdict":"degraded","checks":[{"id":"host-service","state":"warn","reason":"marked-for-delete","say":"marked"}]}`), nil
	}
	sqlMarked := func(context.Context) ([]byte, error) {
		return []byte(`{"version":"1","verdict":"degraded","checks":[{"id":"sql-service","state":"warn","reason":"marked-for-delete","say":"marked"},{"id":"sql-reader","state":"warn","reason":"waiting","say":"waiting"}]}`), nil
	}

	cases := []struct {
		name   string
		action string
		doctor func(context.Context) ([]byte, error)
	}{
		{"update-recorder", string(blackbox.FixUpdateRecorder), hostMarked},
		{"apply-settings", string(blackbox.FixApplySettings), hostMarked},
		{"repair-service", string(blackbox.FixRepairService), hostMarked},
		{"install-sql", string(blackbox.FixInstallSQL), sqlMarked},
		{"enable-sql", string(blackbox.FixEnableSQL), sqlMarked},
		{"repair-sql-service", string(blackbox.FixRepairSQLService), sqlMarked},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pc := &fixFakePC{}
			h := newFixTestHandler(BlackboxDeps{ThisPC: pc, Doctor: tc.doctor})
			rec := postFixRequest(h, `{"action":"`+tc.action+`"}`)
			if rec.Code != http.StatusOK {
				t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
			}
			var ans bbDoctorFixAnswer
			if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
				t.Fatal(err)
			}
			if ans.Result.Outcome != blackbox.FixRefused || ans.Result.Reason != "marked-for-delete" {
				t.Fatalf("got %+v, want refused/marked-for-delete", ans.Result)
			}
			if !strings.Contains(strings.ToLower(ans.Result.Say), "removing") || !strings.Contains(strings.ToLower(ans.Result.Say), "stop it first") {
				t.Fatalf("unexpected say: %q", ans.Result.Say)
			}
		})
	}
}
