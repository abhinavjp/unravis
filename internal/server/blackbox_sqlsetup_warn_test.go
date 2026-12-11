package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"api-audit-explorer/internal/blackbox"
)

// warnSetupPC is the pretend PC whose SQL set-up finishes with the owner's
// incident as warnings: an extra administrator on the program folder (a notice)
// and an extra non-administrator (a loud warning). The real helper carries the
// same list from the recorder's answer.
type warnSetupPC struct{ *simPC }

func sqlSetupWarningsFixture() []blackbox.SetupWarning {
	folder := `C:\Program Files\Unravis Blackbox`
	return []blackbox.SetupWarning{
		{Code: "sql-settings-access", Kind: "administrator", Path: folder, Account: `BG-SRV-UK-01\btlsupport1`,
			Text: `BG-SRV-UK-01\btlsupport1 is an administrator and can change this; any program that account starts without elevation can too. Nothing was changed.`},
		{Code: "sql-settings-access", Kind: "warning", Path: folder, Account: `BUILTIN\Users`,
			Text: `BUILTIN\Users can replace or edit what the recorder runs. Nothing was changed.`},
	}
}

func (p warnSetupPC) SetupSQL(ctx context.Context, loginFile, loginSHA string, windows, enable bool) (blackbox.SQLSetupOutcome, error) {
	out, err := p.simPC.SetupSQL(ctx, loginFile, loginSHA, windows, enable)
	out.Warnings = sqlSetupWarningsFixture()
	return out, err
}

// The web page's answer carries the recorder's warnings, with code, text and
// kind, and still says ok: a warning never turns the set-up into a failure.
func TestSQLSetupAnswerCarriesTheRecorderWarnings(t *testing.T) {
	for _, body := range []string{`{"mode":"windows"}`, `{"mode":"windows","enable":true}`} {
		b := newBBEnv(t, func(d *BlackboxDeps) {
			if sp, ok := d.ThisPC.(*simPC); ok {
				d.ThisPC = warnSetupPC{simPC: sp}
			}
		})
		res := b.post(sqlSetupPath, body)
		if res.Code != http.StatusOK {
			t.Fatalf("%s: setup = %d %s", body, res.Code, res.Body)
		}
		var got struct {
			OK       bool `json:"ok"`
			Warnings []struct {
				Code string `json:"code"`
				Text string `json:"text"`
				Kind string `json:"kind"`
			} `json:"warnings"`
		}
		if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
			t.Fatalf("%s: not JSON: %v: %s", body, err, res.Body)
		}
		want := sqlSetupWarningsFixture()
		if !got.OK || len(got.Warnings) != len(want) {
			t.Fatalf("%s: answer dropped the warnings: %s", body, res.Body)
		}
		for i, w := range got.Warnings {
			if w.Code != want[i].Code || w.Text != want[i].Text || w.Kind != want[i].Kind {
				t.Fatalf("%s: warning %d = %+v, want %+v", body, i, w, want[i])
			}
		}
		// The warnings the page shows never advise stripping a permission.
		for _, w := range got.Warnings {
			text := strings.ToLower(w.Text)
			for _, word := range []string{"icacls", "remove", "revoke", "delete", "reset", "/grant", "/deny"} {
				if strings.Contains(text, word) {
					t.Fatalf("%s: warning text advises stripping a permission (%q): %s", body, word, w.Text)
				}
			}
		}
	}
}

type manyWarningsPC struct{ *simPC }

func (p manyWarningsPC) SetupSQL(ctx context.Context, loginFile, loginSHA string, windows, enable bool) (blackbox.SQLSetupOutcome, error) {
	out, err := p.simPC.SetupSQL(ctx, loginFile, loginSHA, windows, enable)
	for i := 0; i < 500; i++ {
		out.Warnings = append(out.Warnings, blackbox.SetupWarning{Code: "permissions-left-as-is", Kind: "notice",
			Path:    `C:\ProgramData\Some Long Folder Name\` + strings.Repeat("x", 120),
			Account: `BG-SRV-UK-01\account` + strings.Repeat("y", 40),
			Text:    "Existing permissions for " + strings.Repeat("z", 150) + " were left as they were."})
	}
	return out, err
}

// A set-up that succeeded with 500 warnings is still a 200 ok: the list is cut to 20 plus one "more" notice, well under the 16 KiB cap.
func TestSQLSetupAnswerWithManyWarningsStaysOK(t *testing.T) {
	b := newBBEnv(t, func(d *BlackboxDeps) {
		if sp, ok := d.ThisPC.(*simPC); ok {
			d.ThisPC = manyWarningsPC{simPC: sp}
		}
	})
	res := b.post(sqlSetupPath, `{"mode":"windows"}`)
	if res.Code != http.StatusOK || res.Body.Len() >= 16<<10 {
		t.Fatalf("setup = %d, %d bytes", res.Code, res.Body.Len())
	}
	var got struct {
		OK       bool `json:"ok"`
		Warnings []struct{ Code, Kind, Text string }
	}
	if err := json.Unmarshal(res.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.OK || len(got.Warnings) != 21 || got.Warnings[20].Code != "more-warnings" || got.Warnings[20].Text != "and 480 more similar entries" {
		t.Fatalf("warnings = %d, last %+v", len(got.Warnings), got.Warnings[len(got.Warnings)-1])
	}
}

// The failure answer keeps the contract bbPCFailure always had: "error" is the helper's own message, "what" and "reason" are unchanged,
// and only "next" (and the new "stage") carry the stage sentence. No stage, no change at all.
func TestSQLSetupFailureKeepsTheJSONContract(t *testing.T) {
	decode := func(err error) (int, bbFailure) {
		rec := httptest.NewRecorder()
		bbSQLSetupFailure(rec, err)
		var f bbFailure
		if e := json.Unmarshal(rec.Body.Bytes(), &f); e != nil {
			t.Fatalf("not JSON: %s", rec.Body)
		}
		return rec.Code, f
	}
	generic := func(err error) (int, bbFailure) {
		rec := httptest.NewRecorder()
		bbPCFailure(rec, err)
		var f bbFailure
		_ = json.Unmarshal(rec.Body.Bytes(), &f)
		return rec.Code, f
	}

	// ReasonOther without a stage: exactly the old generic answer, no stage, not "helper-result".
	plain := &blackbox.ThisPCError{Reason: "other", Message: "Windows could not start the Blackbox program: file not found."}
	code, got := decode(plain)
	wantCode, want := generic(plain)
	if code != wantCode || got != want || got.Stage != "" || got.Error != plain.Message {
		t.Fatalf("plain other changed: %d %+v, want %d %+v", code, got, wantCode, want)
	}

	// A staged failure: error keeps the message, next is the stage sentence, what and reason are as before.
	staged := &blackbox.ThisPCError{Reason: "other", Stage: "grant", Message: "raw helper message"}
	code, got = decode(staged)
	wantCode, want = generic(staged)
	sentence, _ := blackbox.SQLStageWords("grant")
	if code != wantCode || got.Error != "raw helper message" || got.Next != sentence || got.Stage != "grant" || got.Reason != "other" || got.What != want.What {
		t.Fatalf("staged answer = %d %+v (generic %+v)", code, got, want)
	}

	// Reasons that map to a stage by themselves keep their error message too.
	for _, reason := range []string{"not-admin", "not-installed", "invalid-config"} {
		code, got = decode(&blackbox.ThisPCError{Reason: reason, Message: "own message"})
		if got.Error != "own message" || got.Reason != reason || got.Next == "" || got.Stage == "" || code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: %d %+v", reason, code, got)
		}
	}
}
