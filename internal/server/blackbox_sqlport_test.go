package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

func TestBBSQLPort(t *testing.T) {
	orig := detectSQLPortsFn
	t.Cleanup(func() { detectSQLPortsFn = orig })

	tests := []struct {
		name      string
		setup     func() ([]blackbox.SQLPortCandidate, error)
		wantFound bool
		wantSay   string
		wantCount int
	}{
		{
			name: "found listening",
			setup: func() ([]blackbox.SQLPortCandidate, error) {
				return []blackbox.SQLPortCandidate{
					{Instance: "MSSQLSERVER", Port: 1433, Source: "registry-static", Listening: true},
				}, nil
			},
			wantFound: true,
			wantSay:   "Found SQL Server listening on port 1433 (read from this PC).",
			wantCount: 1,
		},
		{
			name: "found not listening",
			setup: func() ([]blackbox.SQLPortCandidate, error) {
				return []blackbox.SQLPortCandidate{
					{Instance: "SQLEXPRESS", Port: 1435, Source: "registry-static", Listening: false},
				}, nil
			},
			wantFound: true,
			wantSay:   "Found SQL Server set to port 1435, but nothing answers on it right now. Start SQL Server, then use this port.",
			wantCount: 1,
		},
		{
			name: "none found",
			setup: func() ([]blackbox.SQLPortCandidate, error) {
				return nil, nil
			},
			wantFound: false,
			wantSay:   "Could not read the SQL Server port from this PC. Type the port number.",
			wantCount: 0,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			detectSQLPortsFn = tc.setup
			h := &handler{bb: newBlackboxHub(BlackboxDeps{})}
			req := httptest.NewRequest(http.MethodGet, "/api/blackbox/this-pc/doctor/sql-port", nil)
			rec := httptest.NewRecorder()
			h.bbSQLPort(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", got)
			}
			var got bbSQLPortAnswer
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got.Found != tc.wantFound || got.Say != tc.wantSay || len(got.Candidates) != tc.wantCount {
				t.Fatalf("got %+v, want found=%v say=%q count=%d", got, tc.wantFound, tc.wantSay, tc.wantCount)
			}
			if got.Candidates == nil {
				t.Fatal("candidates is nil, want non-nil JSON array")
			}
		})
	}
}

func TestBBSQLPortMethodAndRateLimit(t *testing.T) {
	orig := detectSQLPortsFn
	t.Cleanup(func() { detectSQLPortsFn = orig })
	detectSQLPortsFn = func() ([]blackbox.SQLPortCandidate, error) { return nil, nil }

	h := &handler{bb: newBlackboxHub(BlackboxDeps{})}

	postReq := httptest.NewRequest(http.MethodPost, "/api/blackbox/this-pc/doctor/sql-port", nil)
	postRec := httptest.NewRecorder()
	h.bbSQLPort(postRec, postReq)
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d, want 405", postRec.Code)
	}

	hit429 := false
	for i := 0; i < 100; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/blackbox/this-pc/doctor/sql-port", nil)
		rec := httptest.NewRecorder()
		h.bbSQLPort(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			hit429 = true
			var fail bbFailure
			if err := json.Unmarshal(rec.Body.Bytes(), &fail); err != nil {
				t.Fatalf("unmarshal 429: %v", err)
			}
			if fail.Reason != "rate" {
				t.Fatalf("429 reason = %q, want rate", fail.Reason)
			}
			break
		}
	}
	if !hit429 {
		t.Fatal("expected 429 Too Many Requests after exhausting probe limiter")
	}
}
