package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"api-audit-explorer/internal/casestore"
	"api-audit-explorer/internal/importer"
)

func TestCopyOldCasesAnswersWhatItDid(t *testing.T) {
	calls := 0
	o := &OldCases{
		Left: func() int { return 2 },
		Copy: func(context.Context) (OldCasesCopy, error) {
			calls++
			return OldCasesCopy{Copied: 1, Skipped: 1, Cases: []OldCaseLine{{Title: "A", Status: "copied"}, {Title: "B", Status: "skipped", Reason: "no key"}}}, nil
		},
	}
	h := New(&fakeRepository{}, testAssets(), testToken, false, WithCases(casestore.NewMemory(), nil, importer.NewRegistry()), WithOldCases(o))
	res := request(h, http.MethodPost, "/api/cases/copy-old", ``, true)
	if res.Code != http.StatusOK {
		t.Fatalf("copy-old = %d %s", res.Code, res.Body)
	}
	var got OldCasesCopy
	decodeBody(t, res, &got)
	if calls != 1 || got.Copied != 1 || got.Skipped != 1 || len(got.Cases) != 2 || got.Cases[1].Reason != "no key" {
		t.Fatalf("got %+v after %d calls", got, calls)
	}
	// Without the token it is refused like every other write.
	if res := request(h, http.MethodPost, "/api/cases/copy-old", ``, false); res.Code == http.StatusOK {
		t.Fatalf("copy-old without the token = %d", res.Code)
	}
	// The list reports what is left to copy.
	res = request(h, http.MethodGet, "/api/cases", ``, true)
	var list struct {
		OldCases int `json:"oldCases"`
	}
	decodeBody(t, res, &list)
	if list.OldCases != 2 {
		t.Fatalf("oldCases = %d", list.OldCases)
	}
}

func TestCopyOldCasesWhenNothingIsWired(t *testing.T) {
	h := New(&fakeRepository{}, testAssets(), testToken, false, WithCases(casestore.NewMemory(), nil, importer.NewRegistry()))
	if res := request(h, http.MethodPost, "/api/cases/copy-old", ``, true); res.Code != http.StatusNotFound {
		t.Fatalf("copy-old with nothing to copy = %d %s", res.Code, res.Body)
	}
}

func TestCopyOldCasesFailureIsOnePlainSentence(t *testing.T) {
	o := &OldCases{Copy: func(context.Context) (OldCasesCopy, error) {
		return OldCasesCopy{}, errors.New(`secret C:\Users\x\path`)
	}}
	h := New(&fakeRepository{}, testAssets(), testToken, false, WithCases(casestore.NewMemory(), nil, importer.NewRegistry()), WithOldCases(o))
	res := request(h, http.MethodPost, "/api/cases/copy-old", ``, true)
	if res.Code != http.StatusInternalServerError {
		t.Fatalf("copy-old = %d", res.Code)
	}
	if body := res.Body.String(); !strings.Contains(body, "unchanged") || strings.Contains(body, "secret") {
		t.Fatalf("body %s", body)
	}
}
