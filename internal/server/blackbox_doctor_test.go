package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

func newDoctorTestHandler(fn func(context.Context) ([]byte, error)) *handler {
	return &handler{bb: newBlackboxHub(BlackboxDeps{Doctor: fn})}
}

func runDoctorRequest(h *handler) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, "/api/blackbox/this-pc/doctor", nil)
	rec := httptest.NewRecorder()
	h.bbDoctor(rec, req)
	return rec
}

func TestBBDoctorNilHubReturns503(t *testing.T) {
	rec := runDoctorRequest(&handler{})
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want 503", rec.Code)
	}
}

func TestBBDoctorNilDoctorDepReturns503(t *testing.T) {
	rec := runDoctorRequest(newDoctorTestHandler(nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d, want 503", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control=%q, want no-store", rec.Header().Get("Cache-Control"))
	}
	var fail bbFailure
	if err := json.Unmarshal(rec.Body.Bytes(), &fail); err != nil {
		t.Fatal(err)
	}
	if fail.Reason != "unavailable" || fail.Error == "" || fail.Next == "" {
		t.Fatalf("unexpected failure: %+v", fail)
	}
}

func TestBBDoctorUnsupportedReturns200SupportedFalse(t *testing.T) {
	h := newDoctorTestHandler(func(context.Context) ([]byte, error) {
		return nil, blackbox.ErrDoctorUnsupported
	})
	rec := runDoctorRequest(h)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control=%q, want no-store", rec.Header().Get("Cache-Control"))
	}
	var ans bbDoctorAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if ans.Supported || ans.Say == "" {
		t.Fatalf("unexpected answer: %+v", ans)
	}
}

func TestBBDoctorValidReportReturns200AndDropsUnknownFields(t *testing.T) {
	doc := `{"version":"1.2.3","at":"2026-12-11T10:00:00Z","verdict":"degraded","elevated":false,"checks":[{"id":"elevation","state":"warn","reason":"not-elevated","say":"Not running as administrator.","fix":["Run as administrator"],"facts":{"secret":"drop-me"}}]}`
	h := newDoctorTestHandler(func(context.Context) ([]byte, error) {
		return []byte(doc), nil
	})
	rec := runDoctorRequest(h)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control=%q, want no-store", rec.Header().Get("Cache-Control"))
	}
	if strings.Contains(rec.Body.String(), "drop-me") || strings.Contains(rec.Body.String(), "facts") {
		t.Fatalf("facts must be dropped by allow-list: %s", rec.Body.String())
	}
	var ans bbDoctorAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if !ans.Supported || ans.Verdict != blackbox.VerdictDegraded || len(ans.Checks) != 1 {
		t.Fatalf("unexpected answer: %+v", ans)
	}
	if ans.Checks[0].ID != "elevation" || ans.Checks[0].State != string(blackbox.DoctorWarn) {
		t.Fatalf("unexpected check: %+v", ans.Checks[0])
	}
}

func TestBBDoctorRejectsUnknownVerdictAndStateAndErrors(t *testing.T) {
	cases := map[string]func(context.Context) ([]byte, error){
		"asker error": func(context.Context) ([]byte, error) {
			return nil, errors.New("C:\\Users\\alice\\secret.exe failed")
		},
		"invalid json": func(context.Context) ([]byte, error) {
			return []byte("not-json"), nil
		},
		"unknown verdict": func(context.Context) ([]byte, error) {
			return []byte(`{"version":"1","verdict":"broken","checks":[]}`), nil
		},
		"unknown state": func(context.Context) ([]byte, error) {
			return []byte(`{"version":"1","verdict":"healthy","checks":[{"id":"elevation","state":"weird","say":"ok"}]}`), nil
		},
		"empty id": func(context.Context) ([]byte, error) {
			return []byte(`{"version":"1","verdict":"healthy","checks":[{"id":"","state":"ok","say":"ok"}]}`), nil
		},
		"bad at": func(context.Context) ([]byte, error) {
			return []byte(`{"version":"1","at":"not-a-time","verdict":"healthy","checks":[]}`), nil
		},
	}
	for name, fn := range cases {
		rec := runDoctorRequest(newDoctorTestHandler(fn))
		if rec.Code != http.StatusBadGateway {
			t.Errorf("%s: status=%d, want 502", name, rec.Code)
		}
		var fail bbFailure
		if err := json.Unmarshal(rec.Body.Bytes(), &fail); err != nil {
			t.Errorf("%s: invalid failure json: %v", name, err)
			continue
		}
		if fail.Reason != "doctor-unreadable" || fail.Error == "" || fail.Next == "" {
			t.Errorf("%s: unexpected failure: %+v", name, fail)
		}
		if strings.Contains(rec.Body.String(), "alice") || strings.Contains(rec.Body.String(), "secret.exe") {
			t.Errorf("%s: error text leaked path or username: %s", name, rec.Body.String())
		}
	}
}

func TestBBDoctorCapsChecksFixesAndStrings(t *testing.T) {
	checks := make([]bbDoctorCheckIn, 26)
	for i := range checks {
		fixes := make([]string, 10)
		for j := range fixes {
			fixes[j] = strings.Repeat("f", 310)
		}
		checks[i] = bbDoctorCheckIn{
			ID:     fmt.Sprintf("check-%02d-%s", i, strings.Repeat("x", 80)),
			State:  string(blackbox.DoctorOK),
			Reason: strings.Repeat("r", 80),
			Say:    strings.Repeat("s", 420),
			Fix:    fixes,
		}
	}
	raw, err := json.Marshal(bbDoctorIn{
		Version: "1.0",
		At:      time.Now().UTC(),
		Verdict: blackbox.VerdictHealthy,
		Checks:  checks,
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := runDoctorRequest(newDoctorTestHandler(func(context.Context) ([]byte, error) {
		return raw, nil
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	var ans bbDoctorAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if len(ans.Checks) != bbDoctorMaxChecks {
		t.Fatalf("checks=%d, want %d", len(ans.Checks), bbDoctorMaxChecks)
	}
	c := ans.Checks[0]
	if len([]rune(c.ID)) != bbDoctorMaxIDRunes || len([]rune(c.Reason)) != bbDoctorMaxIDRunes || len([]rune(c.Say)) != bbDoctorMaxSay {
		t.Fatalf("string caps not applied: id=%d reason=%d say=%d", len([]rune(c.ID)), len([]rune(c.Reason)), len([]rune(c.Say)))
	}
	if len(c.Fix) != bbDoctorMaxFix {
		t.Fatalf("fix steps=%d, want %d", len(c.Fix), bbDoctorMaxFix)
	}
	if len([]rune(c.Fix[0])) != bbDoctorMaxFixStep {
		t.Fatalf("fix step len=%d, want %d", len([]rune(c.Fix[0])), bbDoctorMaxFixStep)
	}
}

func TestBBDoctorRateLimitsAfterBudget(t *testing.T) {
	calls := 0
	h := newDoctorTestHandler(func(context.Context) ([]byte, error) {
		calls++
		return []byte(`{"version":"1","verdict":"healthy","checks":[]}`), nil
	})
	for i := 0; i < 30; i++ {
		if rec := runDoctorRequest(h); rec.Code != http.StatusOK {
			t.Fatalf("call %d: status=%d, want 200", i, rec.Code)
		}
	}
	rec := runDoctorRequest(h)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("31st call: status=%d, want 429", rec.Code)
	}
	if calls != 30 {
		t.Fatalf("calls=%d, want 30 (rate-limited call must not invoke asker)", calls)
	}
	var fail bbFailure
	if err := json.Unmarshal(rec.Body.Bytes(), &fail); err != nil {
		t.Fatal(err)
	}
	if fail.Reason != "rate" || fail.Error == "" || fail.Next == "" {
		t.Fatalf("unexpected rate failure: %+v", fail)
	}
}

func TestBBDoctorTimeoutReturns504(t *testing.T) {
	h := newDoctorTestHandler(func(ctx context.Context) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	req := httptest.NewRequest(http.MethodGet, "/api/blackbox/this-pc/doctor", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.bbDoctor(rec, req)
	if rec.Code != http.StatusGatewayTimeout {
		t.Fatalf("status=%d, want 504: %s", rec.Code, rec.Body.String())
	}
	var fail bbFailure
	if err := json.Unmarshal(rec.Body.Bytes(), &fail); err != nil {
		t.Fatal(err)
	}
	if fail.Reason != "doctor-timeout" || fail.Error == "" || fail.Next == "" {
		t.Fatalf("unexpected timeout failure: %+v", fail)
	}
}

func TestBBDoctorGuardRefusalReturns502Blocked(t *testing.T) {
	h := newDoctorTestHandler(func(context.Context) ([]byte, error) {
		return nil, &blackbox.ErrDoctorGuard{Err: errors.New("C:\\secret\\bad.exe untrusted")}
	})
	rec := runDoctorRequest(h)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status=%d, want 502: %s", rec.Code, rec.Body.String())
	}
	var fail bbFailure
	if err := json.Unmarshal(rec.Body.Bytes(), &fail); err != nil {
		t.Fatal(err)
	}
	if fail.Reason != "doctor-blocked" || fail.Error == "" || fail.Next == "" {
		t.Fatalf("unexpected blocked failure: %+v", fail)
	}
	if strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "untrusted") {
		t.Fatalf("guard error leaked details: %s", rec.Body.String())
	}
}

func TestBBDoctorRejects200KiBOutput(t *testing.T) {
	oversized := []byte(`{"version":"1","verdict":"healthy","checks":[{"id":"elevation","state":"ok","say":"` + strings.Repeat("a", 200<<10) + `"}]}`)
	h := newDoctorTestHandler(func(context.Context) ([]byte, error) {
		return oversized, nil
	})
	rec := runDoctorRequest(h)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status=%d, want 502", rec.Code)
	}
	var fail bbFailure
	if err := json.Unmarshal(rec.Body.Bytes(), &fail); err != nil {
		t.Fatal(err)
	}
	if fail.Reason != "doctor-unreadable" {
		t.Fatalf("reason=%q, want doctor-unreadable", fail.Reason)
	}
}

func TestBBDoctorRaisesVerdictToWorstCheckState(t *testing.T) {
	cases := map[string]struct {
		body string
		want string
	}{
		"fail raises healthy": {
			body: `{"version":"1","verdict":"healthy","checks":[{"id":"elevation","state":"ok","say":"ok"},{"id":"host-service","state":"fail","say":"down"}]}`,
			want: blackbox.VerdictFailing,
		},
		"warn raises healthy": {
			body: `{"version":"1","verdict":"healthy","checks":[{"id":"elevation","state":"warn","say":"warn"}]}`,
			want: blackbox.VerdictDegraded,
		},
		"never better than recorder": {
			body: `{"version":"1","verdict":"failing","checks":[{"id":"elevation","state":"ok","say":"ok"}]}`,
			want: blackbox.VerdictFailing,
		},
	}
	for name, tc := range cases {
		rec := runDoctorRequest(newDoctorTestHandler(func(context.Context) ([]byte, error) {
			return []byte(tc.body), nil
		}))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status=%d, want 200", name, rec.Code)
		}
		var ans bbDoctorAnswer
		if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if ans.Verdict != tc.want {
			t.Errorf("%s: verdict=%q, want %q", name, ans.Verdict, tc.want)
		}
		if ans.Truncated {
			t.Errorf("%s: truncated=true, want false", name)
		}
	}
}

func TestBBDoctorTruncates30ChecksAndKeepsWorstVerdict(t *testing.T) {
	checks := make([]bbDoctorCheckIn, 30)
	for i := range checks {
		checks[i] = bbDoctorCheckIn{
			ID:    fmt.Sprintf("check-%02d", i),
			State: string(blackbox.DoctorOK),
			Say:   "ok",
		}
	}
	checks[28].State = string(blackbox.DoctorFail)
	raw, err := json.Marshal(bbDoctorIn{
		Version: "1.0",
		At:      time.Now().UTC(),
		Verdict: blackbox.VerdictHealthy,
		Checks:  checks,
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := runDoctorRequest(newDoctorTestHandler(func(context.Context) ([]byte, error) {
		return raw, nil
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	var ans bbDoctorAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if !ans.Truncated {
		t.Fatal("truncated=false, want true")
	}
	if len(ans.Checks) != bbDoctorMaxChecks {
		t.Fatalf("checks=%d, want %d", len(ans.Checks), bbDoctorMaxChecks)
	}
	if ans.Verdict != blackbox.VerdictFailing {
		t.Fatalf("verdict=%q, want %q", ans.Verdict, blackbox.VerdictFailing)
	}
}

func TestBBDoctorStripsControlAndANSICharacters(t *testing.T) {
	raw, err := json.Marshal(bbDoctorIn{
		Version: "1.2\x1b[31m\n",
		At:      time.Now().UTC(),
		Verdict: blackbox.VerdictHealthy,
		Checks: []bbDoctorCheckIn{
			{
				ID:     "ele\x00va\ttion\x7f",
				State:  string(blackbox.DoctorOK),
				Reason: "not-\relevated\x1b",
				Say:    "Running\x1b[32m OK\n—done\x7f",
				Fix:    []string{"Run\t as\x00 admin\x1b"},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := runDoctorRequest(newDoctorTestHandler(func(context.Context) ([]byte, error) {
		return raw, nil
	}))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	var ans bbDoctorAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if ans.Version != "1.2[31m" {
		t.Errorf("version=%q, want %q", ans.Version, "1.2[31m")
	}
	c := ans.Checks[0]
	if c.ID != "elevation" || c.Reason != "not-elevated" || c.Say != "Running[32m OK—done" {
		t.Errorf("unexpected cleaned check: %+v", c)
	}
	if len(c.Fix) != 1 || c.Fix[0] != "Run as admin" {
		t.Errorf("unexpected cleaned fix: %+v", c.Fix)
	}
}

func TestBBDoctorRoute(t *testing.T) {
	b := newBBEnv(t, func(d *BlackboxDeps) {
		d.Doctor = func(context.Context) ([]byte, error) {
			return []byte(`{"version":"1","verdict":"healthy","checks":[{"id":"elevation","state":"ok","say":"Running as administrator."}]}`), nil
		}
	})
	rec := b.e.get("/api/blackbox/this-pc/doctor")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control=%q, want no-store", rec.Header().Get("Cache-Control"))
	}
	var ans bbDoctorAnswer
	decodeBody(t, rec, &ans)
	if !ans.Supported || ans.Verdict != blackbox.VerdictHealthy || len(ans.Checks) != 1 {
		t.Fatalf("unexpected route answer: %+v", ans)
	}
}

func runDoctorQuery(h *handler, query string) *httptest.ResponseRecorder {
	target := "/api/blackbox/this-pc/doctor"
	if query != "" {
		target += "?" + query
	}
	req := httptest.NewRequest(http.MethodGet, target, nil)
	rec := httptest.NewRecorder()
	h.bbDoctor(rec, req)
	return rec
}

func TestBBDoctorQuietUsesSeparateLimiterAndDoesNotDrainProbes(t *testing.T) {
	fullCalls := 0
	onlyCalls := 0
	h := &handler{bb: newBlackboxHub(BlackboxDeps{
		Doctor: func(context.Context) ([]byte, error) {
			fullCalls++
			return []byte(`{"version":"1","verdict":"healthy","checks":[{"id":"host-service","state":"ok","say":"ok"}]}`), nil
		},
		DoctorOnly: func(context.Context, []string) ([]byte, error) {
			onlyCalls++
			return []byte(`{"version":"1","verdict":"healthy","partial":true,"checks":[{"id":"host-service","state":"ok","say":"ok"}]}`), nil
		},
	})}

	for i := 0; i < 30; i++ {
		if rec := runDoctorQuery(h, ""); rec.Code != http.StatusOK {
			t.Fatalf("non-quiet call %d: status=%d, want 200", i, rec.Code)
		}
	}
	if rec := runDoctorQuery(h, ""); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("31st non-quiet call: status=%d, want 429", rec.Code)
	}
	if fullCalls != 30 {
		t.Fatalf("fullCalls=%d, want 30", fullCalls)
	}

	for i := 0; i < 12; i++ {
		if rec := runDoctorQuery(h, "quiet=1&only=host-service"); rec.Code != http.StatusOK {
			t.Fatalf("quiet call %d: status=%d, want 200", i, rec.Code)
		}
	}
	if rec := runDoctorQuery(h, "quiet=1&only=host-service"); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("13th quiet call: status=%d, want 429", rec.Code)
	}
	if onlyCalls != 12 {
		t.Fatalf("onlyCalls=%d, want 12", onlyCalls)
	}
}

func TestBBDoctorOnlyValidationAndDedup(t *testing.T) {
	var gotIDs []string
	h := &handler{bb: newBlackboxHub(BlackboxDeps{
		Doctor: func(context.Context) ([]byte, error) {
			return []byte(`{"version":"1","verdict":"healthy","checks":[]}`), nil
		},
		DoctorOnly: func(_ context.Context, ids []string) ([]byte, error) {
			gotIDs = append([]string(nil), ids...)
			return []byte(`{"version":"1","verdict":"healthy","partial":true,"checks":[{"id":"host-service","state":"ok","say":"ok"},{"id":"recording","state":"ok","say":"ok"}]}`), nil
		},
	})}

	badQueries := []string{
		"only=not-a-check",
		"only=host-service,,recording",
		"only=host-service,",
		"only=" + strings.Repeat("host-service,", 12) + "recording",
	}
	for _, q := range badQueries {
		rec := runDoctorQuery(h, q)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%q: status=%d, want 400", q, rec.Code)
		}
		var fail bbFailure
		if err := json.Unmarshal(rec.Body.Bytes(), &fail); err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		if fail.Reason != "bad-only" {
			t.Fatalf("%q: reason=%q, want bad-only", q, fail.Reason)
		}
	}

	rec := runDoctorQuery(h, "only=host-service,%20recording%20,host-service")
	if rec.Code != http.StatusOK {
		t.Fatalf("valid only: status=%d, want 200: %s", rec.Code, rec.Body.String())
	}
	if len(gotIDs) != 2 || gotIDs[0] != "host-service" || gotIDs[1] != "recording" {
		t.Fatalf("gotIDs=%v, want [host-service recording]", gotIDs)
	}
	var ans bbDoctorAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if !ans.Partial || len(ans.Only) != 2 || ans.Only[0] != "host-service" || ans.Only[1] != "recording" {
		t.Fatalf("unexpected answer: %+v", ans)
	}
}

func TestBBDoctorNilDoctorOnlyFallsBackAndFiltersServerSide(t *testing.T) {
	full := `{"version":"1","verdict":"failing","checks":[` +
		`{"id":"elevation","state":"warn","reason":"not-elevated","say":"Not admin"},` +
		`{"id":"host-service","state":"ok","say":"Running"},` +
		`{"id":"recording","state":"ok","say":"Recording"},` +
		`{"id":"sql-port","state":"fail","reason":"nothing-listening","say":"Port closed"}` +
		`]}`
	h := newDoctorTestHandler(func(context.Context) ([]byte, error) {
		return []byte(full), nil
	})
	rec := runDoctorQuery(h, "quiet=1&only=host-service,recording")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200: %s", rec.Code, rec.Body.String())
	}
	var ans bbDoctorAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if !ans.Partial || ans.Verdict != blackbox.VerdictHealthy {
		t.Fatalf("partial=%v verdict=%q, want true/%q", ans.Partial, ans.Verdict, blackbox.VerdictHealthy)
	}
	if len(ans.Only) != 2 || ans.Only[0] != "host-service" || ans.Only[1] != "recording" {
		t.Fatalf("only=%v, want [host-service recording]", ans.Only)
	}
	if len(ans.Checks) != 2 || ans.Checks[0].ID != "host-service" || ans.Checks[1].ID != "recording" {
		t.Fatalf("checks=%+v, want [host-service recording]", ans.Checks)
	}
}

func TestBBDoctorOnlyUnsupportedFallsBackToDoctor(t *testing.T) {
	full := `{"version":"1","verdict":"degraded","checks":[` +
		`{"id":"elevation","state":"warn","reason":"not-elevated","say":"Not admin"},` +
		`{"id":"host-service","state":"ok","say":"Running"}` +
		`]}`
	h := &handler{bb: newBlackboxHub(BlackboxDeps{
		Doctor: func(context.Context) ([]byte, error) {
			return []byte(full), nil
		},
		DoctorOnly: func(context.Context, []string) ([]byte, error) {
			return nil, blackbox.ErrDoctorOnlyUnsupported
		},
	})}
	rec := runDoctorQuery(h, "only=host-service")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d, want 200", rec.Code)
	}
	var ans bbDoctorAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatal(err)
	}
	if !ans.Partial || ans.Verdict != blackbox.VerdictHealthy || len(ans.Checks) != 1 || ans.Checks[0].ID != "host-service" {
		t.Fatalf("unexpected fallback answer: %+v", ans)
	}
}
