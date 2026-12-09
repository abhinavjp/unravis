package cmdtree

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"api-audit-explorer/internal/clicore"
	"api-audit-explorer/internal/clisrv"
	"api-audit-explorer/internal/mcp"
)

// BL-1002 P-03: the command line reaches the same iisLog lines as the AI tool, with the site selector, and says what the group holds.

// bbToolRecorder passes every call to the real MCP backend and keeps the tool name and the arguments exactly as they arrived.
type bbToolRecorder struct {
	inner clisrv.Backend
	mu    sync.Mutex
	tools []string
	args  []string
}

func (r *bbToolRecorder) Call(ctx context.Context, tool string, args json.RawMessage) (any, *clicore.Error) {
	r.mu.Lock()
	r.tools, r.args = append(r.tools, tool), append(r.args, string(args))
	r.mu.Unlock()
	return r.inner.Call(ctx, tool, args)
}

// iisLine is one line of the dashboard's series answer for a site (or, with a site of "", for the group itself).
func iisLine(site, suffix string, value float64) map[string]any {
	key := "iisLog." + suffix
	if site != "" {
		key = "iisLog." + site + "." + suffix
	}
	return map[string]any{"key": key, "group": "iisLog", "label": key, "unit": "count", "points": [][]float64{{1.7e12, value, value, value}}}
}

func TestBlackboxSeriesCLIRunsTheTool(t *testing.T) {
	d := newBBDash()
	d.serie["lines"] = []any{
		iisLine("W3SVC1", "requests", 10), iisLine("W3SVC1", "status5xx", 2), iisLine("W3SVC1", "flagReset", 1),
		iisLine("W3SVC2", "requests", 20), iisLine("W3SVC12", "requests", 30),
		iisLine("", "coverSec", 15),
		map[string]any{"key": "cpu", "group": "host", "label": "CPU", "unit": "%", "points": [][]float64{{1.7e12, 10, 5, 20}}},
	}
	d.serie["groups"] = []any{map[string]any{"group": "iisLog", "read": 120, "missing": 0}, map[string]any{"group": "host", "read": 120, "missing": 0}}
	rec := &bbToolRecorder{inner: clisrv.MCPBackend(mcp.NewLocal(d, ownerToken, mcp.WithIdentifiers(true), mcp.WithClock(bbClock.now)))}
	o := newOwner(t, rec)
	series := func(group string, extra ...string) result {
		return o.run(append([]string{"blackbox", "series", "--id", bbCLIID, "--start", bbStart, "--end", bbEnd, "--group", group}, extra...)...)
	}
	keysOf := func(j map[string]any) []string {
		var keys []string
		lines, _ := j["lines"].([]any)
		for _, l := range lines {
			keys = append(keys, l.(map[string]any)["key"].(string))
		}
		return keys
	}

	// The operation runs the tool blackbox_get_series, and the group text arrives unchanged.
	j := data(t, series("iisLog.W3SVC1", "-o", "json"))
	if len(rec.tools) != 1 || rec.tools[0] != "blackbox_get_series" {
		t.Fatalf("tools %v", rec.tools)
	}
	var sent struct {
		Groups []string `json:"groups"`
	}
	if err := json.Unmarshal([]byte(rec.args[0]), &sent); err != nil || len(sent.Groups) != 1 || sent.Groups[0] != "iisLog.W3SVC1" {
		t.Errorf("the tool was given %s", rec.args[0])
	}
	// One site: its own lines and the group's own lines, no other site, no other group; W3SVC1 is not the same as W3SVC12.
	if got, want := strings.Join(keysOf(j), ","), "iisLog.W3SVC1.requests,iisLog.W3SVC1.status5xx,iisLog.W3SVC1.flagReset,iisLog.coverSec"; got != want {
		t.Errorf("lines %s, want %s", got, want)
	}
	// The whole group is still read with plain iisLog.
	if got := strings.Join(keysOf(data(t, series("iisLog", "-o", "json"))), ","); !strings.Contains(got, "iisLog.W3SVC12.requests") || !strings.Contains(got, "iisLog.W3SVC2.requests") || strings.Contains(got, "cpu") {
		t.Errorf("iisLog lines %s", got)
	}

	// A site name is refused before any read, in one plain sentence, without repeating the name.
	before := d.hitCount()
	r := series("iisLog.Default Web Site", "--json")
	if r.code != 2 || errCode(t, r) != "INVALID_ARGUMENT" || !strings.Contains(r.err, "Give a site as its W3SVC folder number, for example iisLog.W3SVC1. Site names are not accepted.") {
		t.Errorf("site name: %+v", r)
	}
	if strings.Contains(r.err, "Default Web Site") {
		t.Errorf("the refusal repeats the site name: %s", r.err)
	}
	if d.hitCount() != before {
		t.Errorf("a refused site name reached the dashboard")
	}
	// A site with no line in the window is refused after the read, naming ids only.
	r = series("iisLog.W3SVC9", "--json")
	if r.code != 2 || errCode(t, r) != "INVALID_ARGUMENT" || !strings.Contains(r.err, "No site W3SVC9 has readings in this window. Sites with readings: W3SVC1, W3SVC2, W3SVC12.") {
		t.Errorf("unknown site: %+v", r)
	}
	// Something that is neither a group nor an iisLog. selector is still refused as before.
	if r = series("nope", "--json"); r.code != 2 || errCode(t, r) != "INVALID_ARGUMENT" {
		t.Errorf("nope: %+v", r)
	}
}

func TestBlackboxIISLogHelp(t *testing.T) {
	long := blackboxSeriesSpec.command(&state{}).Long
	for _, want := range []string{
		"iisLog.W3SVC1",           // the selector
		"flagReset", "flagBehind", // the flag lines
		"a point means it happened",
		"exact 500, 502, 503 and 504", // exact 5xx
		"Counts are per reading",
		"A site name is not accepted",
		"one set of lines per app pool", // http
	} {
		if !strings.Contains(long, want) {
			t.Errorf("the long help lacks %q", want)
		}
	}
	var group string
	for _, f := range blackboxSeriesSpec.flags {
		if f.name == "group" {
			group = f.usage
		}
	}
	if !strings.Contains(group, "iisLog.W3SVC1") {
		t.Errorf("the --group hint lacks the site selector: %q", group)
	}
}
