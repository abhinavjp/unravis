package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

type fakePlainPC struct {
	BlackboxPC
}

type fakeFullDoctorPC struct {
	BlackboxPC
	raw []byte
	err error
}

func (f *fakeFullDoctorPC) RunDoctorElevated(context.Context) ([]byte, error) {
	return f.raw, f.err
}

func TestBBDoctorFullDone(t *testing.T) {
	raw := []byte(`{"version":"1","verdict":"healthy","checks":[{"id":"elevation","state":"ok","say":"Running as administrator."}]}`)
	h := &handler{bb: newBlackboxHub(BlackboxDeps{ThisPC: &fakeFullDoctorPC{raw: raw}})}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/blackbox/this-pc/doctor/full-check", nil)
	h.bbDoctorFull(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	var ans bbDoctorFullAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ans.Outcome != blackbox.FixDone || !ans.Elevated || ans.Report == nil {
		t.Fatalf("unexpected answer: %+v", ans)
	}
	if !ans.Report.Supported || ans.Report.Verdict != blackbox.VerdictHealthy || len(ans.Report.Checks) != 1 {
		t.Fatalf("unexpected report: %+v", ans.Report)
	}
}

func TestBBDoctorFullErrorOutcomes(t *testing.T) {
	cases := []struct {
		name        string
		err         error
		wantOutcome blackbox.FixOutcome
	}{
		{"cancelled", blackbox.ErrDeclined, blackbox.FixCancelled},
		{"timed-out", context.DeadlineExceeded, blackbox.FixTimedOut},
		{"not-permitted", &blackbox.ThisPCError{Reason: string(blackbox.ReasonNoAdmin), Message: "no admin"}, blackbox.FixNotPermitted},
		{"failed", errors.New("boom"), blackbox.FixFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := &handler{bb: newBlackboxHub(BlackboxDeps{ThisPC: &fakeFullDoctorPC{err: tc.err}})}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/blackbox/this-pc/doctor/full-check", nil)
			h.bbDoctorFull(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			var ans bbDoctorFullAnswer
			if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if ans.Outcome != tc.wantOutcome {
				t.Fatalf("outcome = %q, want %q", ans.Outcome, tc.wantOutcome)
			}
			if ans.Report != nil || ans.Elevated {
				t.Fatalf("unexpected report/elevated on error: %+v", ans)
			}
			if len(ans.Manual) != 1 || ans.Manual[0] != bbDoctorFullManualCmd {
				t.Fatalf("unexpected manual: %v", ans.Manual)
			}
		})
	}
}

func TestBBDoctorFullUnavailableWithoutMethod(t *testing.T) {
	h := &handler{bb: newBlackboxHub(BlackboxDeps{ThisPC: &fakePlainPC{}})}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/blackbox/this-pc/doctor/full-check", nil)
	h.bbDoctorFull(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var ans bbDoctorFullAnswer
	if err := json.Unmarshal(rec.Body.Bytes(), &ans); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if ans.Outcome != blackbox.FixRefused || ans.Reason != "unavailable" {
		t.Fatalf("unexpected answer: %+v", ans)
	}
	if len(ans.Manual) != 1 || ans.Manual[0] != bbDoctorFullManualCmd {
		t.Fatalf("unexpected manual: %v", ans.Manual)
	}
}

func TestBBDoctorFullConflictWhenLocked(t *testing.T) {
	h := &handler{bb: newBlackboxHub(BlackboxDeps{ThisPC: &fakeFullDoctorPC{}})}
	h.bb.pcMu.Lock()
	defer h.bb.pcMu.Unlock()

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/blackbox/this-pc/doctor/full-check", nil)
	h.bbDoctorFull(rec, req)

	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}

func TestBBDoctorFullNotReady(t *testing.T) {
	h := &handler{}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/blackbox/this-pc/doctor/full-check", nil)
	h.bbDoctorFull(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}

func TestBBDoctorFullRejectsOversizedBody(t *testing.T) {
	h := &handler{bb: newBlackboxHub(BlackboxDeps{ThisPC: &fakeFullDoctorPC{}})}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/blackbox/this-pc/doctor/full-check", strings.NewReader(strings.Repeat("a", bbDoctorFullMaxBody+1)))
	h.bbDoctorFull(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}
