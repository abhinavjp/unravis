package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

type fixFakePC struct {
	mu          sync.Mutex
	startCalls  int
	applyCalls  []blackbox.Config
	setupCalls  int
	setupWin    bool
	setupEnable bool

	startErr error
	applyErr error
	setupErr error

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

func (f *fixFakePC) Remove(context.Context, string, bool, string) (blackbox.RemoveOutcome, error) {
	return blackbox.RemoveOutcome{}, nil
}

func (f *fixFakePC) Snapshot(context.Context) (blackbox.SnapshotOutcome, error) {
	return blackbox.SnapshotOutcome{}, nil
}

func (f *fixFakePC) Update(context.Context) (blackbox.UpdateOutcome, error) {
	return blackbox.UpdateOutcome{}, nil
}

func (f *fixFakePC) SetupSQL(_ context.Context, _, _ string, windows, enable bool) (blackbox.SQLSetupOutcome, error) {
	f.mu.Lock()
	f.setupCalls++
	f.setupWin = windows
	f.setupEnable = enable
	f.mu.Unlock()
	return blackbox.SQLSetupOutcome{Installed: true}, f.setupErr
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
	if len(out.Fixes) != 3 {
		t.Fatalf("len(fixes)=%d, want 3", len(out.Fixes))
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

// Documents TODO(BL-fix-sqlsaved): SQLLoginSaved is currently passed as false so
// install-sql proceeds with Windows sign-in and enable=false.
func TestBBDoctorFixInstallSQLDocumentsSQLLoginSavedFalse(t *testing.T) {
	pc := &fixFakePC{}
	h := newFixTestHandler(BlackboxDeps{ThisPC: pc})
	rec := postFixRequest(h, `{"action":"install-sql"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	var ans bbDoctorFixAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if ans.Result.Outcome != blackbox.FixDone {
		t.Fatalf("unexpected result: %+v", ans.Result)
	}
	if pc.setupCalls != 1 || !pc.setupWin || pc.setupEnable {
		t.Fatalf("unexpected setup calls: count=%d win=%v enable=%v", pc.setupCalls, pc.setupWin, pc.setupEnable)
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

func TestBBDoctorFixInstallSQLRefusedWhenASQLLoginIsSaved(t *testing.T) {
	pc := &fixFakePC{}
	h := newFixTestHandler(BlackboxDeps{
		ThisPC: pc,
		SQLStatus: func(context.Context) ([]byte, error) {
			return []byte(`{"ok":true,"sql":{"state":"ok","signIn":"sql"}}`), nil
		},
	})
	rec := postFixRequest(h, `{"action":"install-sql"}`)
	var ans bbDoctorFixAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if ans.Result.Outcome != blackbox.FixRefused || ans.Result.Reason != "sql-login-saved" {
		t.Fatalf("a saved SQL login must stop install-sql: %+v", ans.Result)
	}
	if pc.setupCalls != 0 {
		t.Fatalf("the PC was asked to set up SQL %d times over a saved login", pc.setupCalls)
	}
}

func TestBBDoctorFixInstallSQLRunsWhenSignInIsWindows(t *testing.T) {
	pc := &fixFakePC{}
	h := newFixTestHandler(BlackboxDeps{
		ThisPC: pc,
		SQLStatus: func(context.Context) ([]byte, error) {
			return []byte(`{"ok":true,"sql":{"state":"ok","signIn":"windows"}}`), nil
		},
	})
	postFixRequest(h, `{"action":"install-sql"}`)
	if pc.setupCalls != 1 {
		t.Fatalf("setupCalls=%d, want 1", pc.setupCalls)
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
