package mcp

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"api-audit-explorer/internal/bbrank"
)

// rankFixture is a ranked answer the ranker itself wrote: the processor rises at 10:30, forty minutes into the window.
func rankFixture(t *testing.T) map[string]any {
	t.Helper()
	raw, err := json.Marshal(bbrank.Ranked{
		Basis:        bbrank.Basis{NormalIs: bbrank.NormalBefore, Rule: "The rule."},
		ChangedFirst: bbrank.List{Items: []bbrank.Item{{Key: "m000", Group: "host", Label: "Processor busy", Unit: "%", Direction: bbrank.DirUp, At: "2026-12-01T10:30:00Z", Normal: 20, Peak: 95, Says: strings.Repeat("A long sentence. ", 20), RecordID: bbTestID + ":line:m000"}}},
		ChangedMost:  bbrank.List{Items: []bbrank.Item{}}, LookedAt: []string{"host"}, NotLookedAt: []string{"single processes"}, Note: "This is order and size, not cause.", Unranked: []bbrank.Unranked{},
	})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func rankServe(f *bbFake, ranked map[string]any) {
	f.seriesFn = func(map[string]any) map[string]any {
		s := f.series()
		if ranked != nil {
			s["ranked"] = ranked
		}
		return s
	}
}

func seriesBody(f *bbFake) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.bodies["POST /api/blackbox/"+bbTestID+"/series"]
}

func TestBL1012MCPSchemaHasRank(t *testing.T) {
	n := 0
	for _, tool := range BindingTools() {
		if tool.Name != "blackbox_get_series" && tool.Name != "ops_blackbox" {
			continue
		}
		n++
		raw, _ := json.Marshal(tool)
		for _, want := range []string{`"rank":{`, `"compareFrom":{`, `"compareTo":{`, "not cause"} {
			if !strings.Contains(string(raw), want) {
				t.Errorf("%s lacks %s", tool.Name, want)
			}
		}
	}
	if n != 2 {
		t.Errorf("%d tools checked", n)
	}
}

// TestBL1012MCPNoArgWhenFalse: without rank the app and the reader are asked exactly what they were asked before.
func TestBL1012MCPNoArgWhenFalse(t *testing.T) {
	f := newBBFake(t)
	b := f.bridge()
	plain, err := opCall(b, "blackbox_get_series", string(bbSeriesArgs(nil)))
	if err != nil {
		t.Fatal(err)
	}
	body := seriesBody(f)
	off, err := opCall(b, "blackbox_get_series", string(bbSeriesArgs(map[string]any{"rank": false})))
	if err != nil || seriesBody(f) != body || strings.Contains(body, "rank") || strings.Contains(body, "compare") {
		t.Errorf("%v: asked %s, then %s", err, body, seriesBody(f))
	}
	if x, y := bl1012JSON(plain), bl1012JSON(off); x != y || strings.Contains(x, `"ranked"`) {
		t.Errorf("rank false changed the answer:\n%s\n%s", x, y)
	}

	o := newOpFake(t)
	o.out = opOK("ops.blackbox", `{}`, "")
	win := `"from":"` + opTestFrom + `","to":"` + opTestTo + `"`
	base := []string{"ops", "blackbox", "--from", opTestFrom, "--to", opTestTo}
	for args, extra := range map[string][]string{
		win: nil, win + `,"rank":false`: nil, win + `,"rank":true`: {"--rank"},
		win + `,"rank":true,"compareFrom":"2026-12-05T09:00:00Z","compareTo":"2026-12-05T10:00:00Z"`: {"--rank", "--compare-from", "2026-12-05T09:00:00Z", "--compare-to", "2026-12-05T10:00:00Z"},
	} {
		if _, err := opCall(o.bridge(), "ops_blackbox", `{`+args+`}`); err != nil {
			t.Errorf("%s: %v", args, err)
			continue
		}
		if want := append(append(append([]string(nil), base...), extra...), opTail...); !reflect.DeepEqual(o.last(), want) {
			t.Errorf("%s: argv %q, want %q", args, o.last(), want)
		}
	}
}

func bl1012JSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// TestBL1012MCPHostileRefused: a bad value reaches neither the app nor the reader, and is not repeated.
func TestBL1012MCPHostileRefused(t *testing.T) {
	f, o := newBBFake(t), newOpFake(t)
	o.out = opOK("ops.blackbox", `{}`, "")
	win := map[string]string{"blackbox_get_series": `"id":"` + bbTestID + `","start":"` + opTestFrom + `","end":"` + opTestTo + `","groups":["host"]`, "ops_blackbox": `"from":"` + opTestFrom + `","to":"` + opTestTo + `"`}
	for _, bad := range []string{
		`"rank":"planted & calc"`, `"rank":1`, `"rank":true,"compareFrom":"planted"`, `"rank":true,"compareFrom":"planted","compareTo":"--output-file"`,
		`"compareFrom":"2026-12-05T09:00:00Z","compareTo":"2026-12-05T10:00:00Z"`,                            // no rank
		`"rank":true,"compareFrom":"` + opTestFrom + `","compareTo":"` + opTestTo + `"`,                      // the window itself
		`"rank":true,"compareFrom":"2026-12-05T09:00:00Z","compareTo":"2026-12-05T09:05:00Z"`,                // too short
		`"rank":true,"compareFrom":"2026-12-05T09:00:00Z"`, `"rank":true,"compareTo":"2026-12-05T09:00:00Z"`, // one end
	} {
		for tool, w := range win {
			b := f.bridge()
			if tool == "ops_blackbox" {
				b = o.bridge()
			}
			_, err := opCall(b, tool, `{`+w+`,`+bad+`}`)
			if err == nil || Code(err) != CodeInvalidArguments || strings.Contains(err.Error(), "planted") || strings.Contains(err.Error(), "output-file") {
				t.Errorf("%s %s: %v", tool, bad, err)
			}
		}
	}
	if seriesBody(f) != "" || o.count() != 0 {
		t.Errorf("a refused call went out: %q, %d", seriesBody(f), o.count())
	}
}

// TestBL1012MCPPassThrough: what the app ranked comes out as it is, hostile text in it is cleaned, and an app that does not rank is an
// error, not an answer in which nothing changed.
func TestBL1012MCPPassThrough(t *testing.T) {
	f := newBBFake(t)
	want := rankFixture(t)
	rankServe(f, want)
	call := func() (map[string]any, error) {
		res, err := opCall(f.bridge(), "blackbox_get_series", string(bbSeriesArgs(map[string]any{"rank": true})))
		var out map[string]any
		_ = json.Unmarshal([]byte(bl1012JSON(res)), &out)
		return out, err
	}
	out, err := call()
	if err != nil {
		t.Fatal(err)
	}
	if got := bl1012JSON(out["ranked"]); got != bl1012JSON(want) {
		t.Errorf("got  %s\nwant %s", got, bl1012JSON(want))
	}
	// An item is cited by the record id of its own line in the same answer (REQ-009).
	item := out["ranked"].(map[string]any)["changedFirst"].(map[string]any)["items"].([]any)[0].(map[string]any)
	if line := out["lines"].([]any)[0].(map[string]any); line["key"] != item["key"] || line["recordId"] != item["recordId"] {
		t.Errorf("item %v, line %v", item["recordId"], line["recordId"])
	}
	bad := rankFixture(t)
	bad["note"] = "a\u202eb\x07c"
	rankServe(f, bad)
	if out, err = call(); err != nil || out["ranked"].(map[string]any)["note"] != "abc" {
		t.Errorf("control characters: %v %v", err, out["ranked"])
	}
	rankServe(f, nil)
	if _, err = call(); err == nil {
		t.Error("an app without rank gave an answer")
	}
}
