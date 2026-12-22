package cmdtree

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"api-audit-explorer/internal/clicore"
)

// The sources list table carries the MongoDB line the app's Sources list shows under each MongoDB source (BL-AUD-061 offer screen),
// and the same-driver notice under the table, so the command line says what the screen says.
func TestSourcesListShowsTheMongoLineAndNotice(t *testing.T) {
	o := newOwner(t, fakeBackend(func(_ context.Context, tool string, _ json.RawMessage) (any, *clicore.Error) {
		return map[string]any{"sources": []map[string]any{
			{"id": "s1", "label": "Orders", "database": "audit", "collection": "events",
				"mongo": map[string]any{"generation": "8.0", "driver": "main driver", "notice": "MongoDB on Orders changed from 7.0 to 8.0. Unravis reads it the same way as before."}},
			{"id": "s2", "label": "Old file", "database": "", "collection": ""},
		}}, nil
	}))
	r := o.run("sources", "list")
	if r.code != 0 {
		t.Fatalf("%+v", r)
	}
	lines := strings.Split(strings.TrimRight(r.out, "\n"), "\n")
	if len(lines) != 4 || !strings.Contains(lines[0], "MONGODB") || !strings.Contains(lines[1], "MongoDB 8.0, main driver") ||
		strings.Contains(lines[2], "MongoDB") || lines[3] != "s1: MongoDB on Orders changed from 7.0 to 8.0. Unravis reads it the same way as before." {
		t.Errorf("table:\n%s", r.out)
	}
	// a control character in a notice from the app never reaches the terminal
	o = newOwner(t, fakeBackend(func(context.Context, string, json.RawMessage) (any, *clicore.Error) {
		return map[string]any{"sources": []map[string]any{{"id": "s1", "label": "x", "mongo": map[string]any{"generation": "8.0", "driver": "main driver", "notice": "a\x1b[31mb"}}}}, nil
	}))
	if r := o.run("sources", "list"); strings.Contains(r.out, "\x1b") {
		t.Errorf("a control character reached the terminal: %q", r.out)
	}
}

// FID-24 parity: blackbox status says how the recorder signs in to SQL Server, and with a SQL login points to the grant that names it.
func TestFID24StatusSaysTheSQLSignIn(t *testing.T) {
	if got := bbSQLSignInLine("sql", "blackbox_reader"); got != "SQL Server sign-in: the SQL login blackbox_reader (its grant: unravis blackbox fix-script sql --login NAME)." {
		t.Error(got)
	}
	if got := bbSQLSignInLine("windows", `NT SERVICE\UnravisBlackboxSQL`); got != "SQL Server sign-in: the recorder's Windows account." {
		t.Error(got)
	}
	if bbSQLSignInLine("", "") != "" || bbSQLSignInLine("none", "") != "" || strings.Contains(bbSQLSignInLine("sql", "a\x1bb"), "\x1b") {
		t.Error("an empty or unsafe sign-in")
	}
}

// BL-AUD-083 parity: pull-status says what the app's copy step says about time: about N min left once a speed is known, estimating time
// while a running copy has none, nothing about time while it is quiet, and copy may be stuck from 180 s without news.
func TestBLAUD083PullStatusSaysTimeLeft(t *testing.T) {
	job := func(rate float64, quiet int) pullJobWire {
		var j pullJobWire
		raw := `{"state":"running","progress":{"filesDone":1,"filesTotal":4,"planBytes":10485760,"bytesDone":4194304,"bytesPerSec":` +
			strconv.FormatFloat(rate, 'f', -1, 64) + `,"quietSeconds":` + strconv.Itoa(quiet) + `}}`
		if err := json.Unmarshal([]byte(raw), &j); err != nil {
			t.Fatal(err)
		}
		return j
	}
	for _, c := range []struct {
		rate      float64
		quiet     int
		want, not string
	}{
		{50 << 10, 0, ", about 3 min left", "estimating"},
		{0, 0, ", estimating time", "min left"},
		{50 << 10, 45, ", nothing received for 45 s", "min left"},
		{0, 200, ", copy may be stuck, nothing received for 200 s", "estimating"},
	} {
		got := job(c.rate, c.quiet).progressText()
		if !strings.Contains(got, c.want) || strings.Contains(got, c.not) {
			t.Errorf("%v %d: %q", c.rate, c.quiet, got)
		}
	}
}

// BL-AUD-081 parity: blackbox events says what the app's What happened says about each marker.
func TestBLAUD081EventsMarkerMeaning(t *testing.T) {
	for _, c := range []struct {
		kind, restart, held, group string
		every                      int
		want                       string
	}{
		{"restart", "after-stop", "", "", 0, "Clean stop and restart"},
		{"restart", "after-crash", "", "", 0, "Restart after the earlier run did not stop cleanly"},
		{"restart", "", "", "", 0, ""},
		{"throttled", "", "own-cpu", "sqlDmv", 0, "Held back: sqlDmv (recorder at its processor limit)"},
		{"throttled", "", "failing", "", 0, "Reading held back (skipped after three failures, will retry)"},
		{"throttled", "", "made-up", "sqlDmv", 0, ""},
		{"scheduled", "", "", "sqlDmv", 300, "sqlDmv is read every 300 s, by design"},
	} {
		if got := bbMarkerMeaning(c.kind, c.restart, c.held, c.group, c.every); got != c.want {
			t.Errorf("%+v: %q", c, got)
		}
	}
}
