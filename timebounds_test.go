package explorer

import (
	"io/fs"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// A test that says "this took longer than N seconds" with a small literal N fails on a busy runner, above all under -race,
// and it fails when a release is being published (rc.113 was refused by a 3s bound that took 3.6s). New tests must use a
// bound of at least 10s, or a named limit that is longer under -race (see internal/secretscrub/race_on_test.go).
// The counts below are the tight bounds that already existed. They may only go down.
var literalTimeBound = regexp.MustCompile(`(?:time\.Since\([^()]*\)|\btook|\belapsed)\s*>=?\s*(?:(\d+)\s*\*\s*)?time\.(Millisecond|Second)\b`)

func tightTimeBounds(source string) (n int) {
	for _, m := range literalTimeBound.FindAllStringSubmatch(source, -1) {
		count := 1
		if m[1] != "" {
			count, _ = strconv.Atoi(m[1])
		}
		if m[2] == "Millisecond" || count < 10 {
			n++
		}
	}
	return n
}

func TestNoNewTightTimeBounds(t *testing.T) {
	for source, want := range map[string]int{
		"if time.Since(start) > 3*time.Second {":             1,
		"if d := time.Since(start); d > hostileInputLimit {": 0,
		"if took > time.Second {":                            1,
		"if elapsed >= 200*time.Millisecond {":               1,
		"if time.Since(start) > 10*time.Second {":            0,
	} {
		if got := tightTimeBounds(source); got != want {
			t.Errorf("tightTimeBounds(%q) = %d, want %d", source, got, want)
		}
	}
	allowed := map[string]int{}
	for _, line := range strings.Fields(knownTightTimeBounds) {
		name, count, _ := strings.Cut(line, "=")
		allowed[name], _ = strconv.Atoi(count)
	}
	for _, root := range []string{"cmd", "internal", "tools"} {
		tree := os.DirFS(root)
		err := fs.WalkDir(tree, ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, "_test.go") {
				return err
			}
			data, err := fs.ReadFile(tree, path)
			if err != nil {
				return err
			}
			name := root + "/" + path
			if got := tightTimeBounds(string(data)); got > allowed[name] {
				t.Errorf("%s: %d time bounds under 10s, at most %d allowed. Use 10s or more, or a race-aware limit", name, got, allowed[name])
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

const knownTightTimeBounds = `
cmd/audit-explorer/shutdown_test.go=1
cmd/audit-explorer/shutdown_windows_test.go=1
internal/audit/dailyseries_budget_test.go=1
internal/bbhistory/review_test.go=1
internal/bbsql/conn_test.go=1
internal/bbsql/sqlcontrol_conn_test.go=3
internal/bbsql/sqlresidual_test.go=1
internal/blackbox/bl622_test.go=3
internal/blackbox/doctor_test.go=1
internal/blackbox/dynports_test.go=1
internal/casestore/sqlite/buckets_test.go=1
internal/casestore/sqlite/coderuns_hardening_test.go=1
internal/casestore/sqlite/p2_test.go=2
internal/casestore/sqlite/readonly_db_test.go=1
internal/casestore/sqlite/timeline_failure_test.go=1
internal/casestore/sqlite/transient_test.go=1
internal/clicore/cmdtree/appctl_test.go=3
internal/codeapi/codeapi_test.go=1
internal/dbcheck/redis_test.go=1
internal/dbhealth/lane_fix18_test.go=1
internal/discover/discover_test.go=1
internal/dotnetdiag/probe_hostile_test.go=1
internal/keeper/audit_budget_test.go=1
internal/keeper/opsread_test.go=1
internal/localci/agent_test.go=1
internal/localci/msysanchor_test.go=1
internal/mcp/sdk_bounds_test.go=1
internal/querytext/querytext_test.go=1
internal/remote/sshdirect/sshdirect_test.go=3
internal/secretscrub/scrub_test.go=1
internal/server/blackbox_check_test.go=1
internal/server/discover_locate_test.go=1
internal/server/probe_test.go=2
internal/server/reconnect_test.go=1
internal/store/analyze_test.go=1
internal/store/mongo_options_test.go=1
internal/update/download_test.go=1
`
