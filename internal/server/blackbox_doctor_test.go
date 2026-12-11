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
	h := newDoctorTestHandler(func(context.Context) ([]byte, error) {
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
	var fail bbFailure
	if err := json.Unmarshal(rec.Body.Bytes(), &fail); err != nil {
		t.Fatal(err)
	}
	if fail.Reason != "rate" || fail.Error == "" || fail.Next == "" {
		t.Fatalf("unexpected rate failure: %+v", fail)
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
	var ans bbDoctorAnswer
	decodeBody(t, rec, &ans)
	if !ans.Supported || ans.Verdict != blackbox.VerdictHealthy || len(ans.Checks) != 1 {
		t.Fatalf("unexpected route answer: %+v", ans)
	}
}
