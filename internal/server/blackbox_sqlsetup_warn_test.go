package server

import (
	"context"
	"encoding/json"
	"net/http"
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
			Text: `BG-SRV-UK-01\btlsupport1 can change this folder; it is an administrator, so this changes nothing. (` + folder + `)`},
		{Code: "sql-settings-access", Kind: "warning", Path: folder, Account: `BUILTIN\Users`,
			Text: `BUILTIN\Users can change the program the SQL service runs; only administrators should be able to. (` + folder + `)`},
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
