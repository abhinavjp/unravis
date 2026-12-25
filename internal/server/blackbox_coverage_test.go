package server

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox/coverage"
)

// The route reads the recording itself: minutes with records are recorded, the minutes before the recording began are listed
// as missing and never counted, and a kind the recorder never wrote is "not recorded", never zero and never healthy.
func TestBL1005CoverageWindowRouteReadsTheRecording(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("blackbox.ParseLocation only accepts Windows folder paths")
	}
	b := newBBEnv(t, nil)
	folder := filepath.Join(t.TempDir(), "rec-a")
	b.world.put(folder, bbRec("web-a", nil))
	res := b.add(folder, "")
	if res.Code != http.StatusOK && res.Code != http.StatusCreated {
		t.Fatalf("add = %d %s", res.Code, res.Body)
	}
	id := b.list().Items[0].ID
	read := func(body string) (bbCoverageWindowAnswer, string) {
		t.Helper()
		res := b.post("/api/blackbox/"+id+"/coverage-window", body)
		if res.Code != http.StatusOK {
			t.Fatalf("%d %s", res.Code, res.Body)
		}
		var out bbCoverageWindowAnswer
		text := res.Body.String()
		decodeBody(t, res, &out)
		return out, text
	}
	from, to := invT0.Add(-time.Hour), invT0.Add(time.Hour) // the recording starts at invT0 - 30 min
	out, text := read(jb(map[string]any{"from": from, "to": to, "compareFrom": from.Add(-time.Hour), "compareTo": from}))
	if out.Problem != nil || out.Investigation == nil || out.Comparison == nil {
		t.Fatalf("%s", text)
	}
	kinds := map[string]coverage.WindowKind{}
	for _, k := range out.Investigation.Kinds {
		kinds[k.Type] = k
	}
	host := kinds[coverage.TypeHost]
	if host.State != coverage.WindowPartly || host.RecordedMinutes < 89 || host.RecordedMinutes > 90 || len(host.Missing) == 0 || !host.Missing[0].From.Equal(from) {
		t.Errorf("host %+v", host)
	}
	if s := kinds[coverage.TypeServices]; s.State != coverage.WindowNotRecorded || s.RecordedMinutes != 0 {
		t.Errorf("services %+v", s)
	}
	// H3: the kinds beyond the seven are judged from the same recording. The fixture writes diskCpu in every sample and no Redis, MongoDB,
	// facts, files list or extra counters: the first is recorded for the part of the window the recording covers, the rest were off.
	if d := kinds[coverage.TypeDiskCpu]; d.State != coverage.WindowPartly || d.RecordedMinutes < 89 || d.RecordedMinutes > 90 {
		t.Errorf("disk_cpu %+v", d)
	}
	for _, typ := range []string{coverage.TypeRedis, coverage.TypeMongo, coverage.TypeHostConfig, coverage.TypePaths, coverage.TypeExtraCounters} {
		k, ok := kinds[typ]
		if !ok || k.State != coverage.WindowNotRecorded || k.Reason != coverage.ReasonCollectorOff || len(k.Missing) != 1 || k.Missing[0].Why != coverage.ReasonCollectorOff {
			t.Errorf("%s %+v", typ, k)
		}
	}
	if !strings.Contains(out.ComparisonMissing, "no earlier time to compare with") {
		t.Errorf("comparison: %q", out.ComparisonMissing)
	}
	for _, secret := range []string{"rec-a", bbKeyB, "w3wp"} {
		if strings.Contains(text, secret) {
			t.Errorf("the answer holds %q", secret)
		}
	}
	long, _ := read(jb(map[string]any{"from": to.Add(-40 * 24 * time.Hour), "to": to}))
	if long.Problem == nil || long.Problem.Code != coverage.WindowTooLong || long.Investigation != nil {
		t.Errorf("too long: %+v", long)
	}
}

func TestBL1005CoverageWindowRouteRefusesWhatItCannotRead(t *testing.T) {
	b := newBBEnv(t, nil)
	if res := b.post("/api/blackbox/bb-000000000000000000000000/coverage-window", jb(map[string]any{"from": invT0, "to": invT0.Add(time.Minute)})); res.Code == http.StatusOK {
		t.Errorf("%s unknown id = %d %s", http.MethodPost, res.Code, res.Body)
	}
	if res := b.post("/api/blackbox/bb-000000000000000000000000/coverage-window", `{"compareFrom":"2026-12-01T00:00:00Z"}`); res.Code != http.StatusBadRequest {
		t.Errorf("half a comparison period = %d", res.Code)
	}
}

// The Coverage screen's route runs the tool hung on the mount with the recording's id, answers 503 until something is hung there,
// and words a refusal with its own status.
func TestBL1005CoverageScreenRoute(t *testing.T) {
	mount := NewCoverageScreenMount()
	b := newBBEnvWith(t, nil, WithCoverageScreen(mount))
	path := "/api/blackbox/bb-000000000000000000000000/coverage"
	if res := b.post(path, "{}"); res.Code != http.StatusServiceUnavailable {
		t.Errorf("%s nothing mounted = %d %s", http.MethodPost, res.Code, res.Body)
	}
	var got string
	mount.Set(func(_ context.Context, args json.RawMessage) (any, error) {
		got = string(args)
		if strings.Contains(got, "compareFrom") {
			return nil, &CoverageRefusal{Status: http.StatusConflict, Reason: "busy", Message: "Try again."}
		}
		return map[string]string{"ok": "yes"}, nil
	})
	if res := b.post(path, "{}"); res.Code != http.StatusOK || !strings.Contains(got, "bb-000000000000000000000000") {
		t.Errorf("answer = %d %s, args %s", res.Code, res.Body, got)
	}
	if res := b.post(path, `{"compareFrom":"2026-12-01T00:00:00Z"}`); res.Code != http.StatusConflict {
		t.Errorf("refusal = %d %s", res.Code, res.Body)
	}
	if res := b.post(path, `{"other":1}`); res.Code != http.StatusBadRequest {
		t.Errorf("unknown field = %d", res.Code)
	}
}
