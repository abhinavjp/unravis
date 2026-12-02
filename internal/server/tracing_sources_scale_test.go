package server

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/casestore"
)

// The owner's case (2 Dec 2026, rc.77): about 200 IIS files imported, plus tags the
// wizard saved before any file was imported, and the Timeline showed "not imported"
// and "not read" for sources whose files were in the case. These tests build such a
// case through the real import route, the real pairing and the real tracing route.

const scaleFiles = 195

// scaleW3C is one IIS log shaped like a real one pulled from a server (no s-computername
// field, so the import names the host): two rows, one hour after the file's index.
func scaleW3C(i int) string {
	at := time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Hour)
	var b strings.Builder
	b.WriteString("#Software: Microsoft Internet Information Services 10.0\n#Version: 1.0\n")
	fmt.Fprintf(&b, "#Date: %s\n", at.Format("2006-01-02 15:04:05"))
	b.WriteString("#Fields: date time s-ip cs-method cs-uri-stem cs-uri-query s-port cs-username c-ip cs(User-Agent) cs(Referer) sc-status sc-substatus sc-win32-status sc-bytes cs-bytes time-taken\n")
	for k := 0; k < 2; k++ {
		t := at.Add(time.Duration(k+1) * time.Minute)
		fmt.Fprintf(&b, "%s 192.0.2.10 GET /page%d - 80 - 192.0.2.1 Mozilla/5.0 - 200 0 0 904 436 %d\n", t.Format("2006-01-02 15:04:05"), i, 20+k)
	}
	return b.String()
}

// scaleName is the file name of file i: one per hour, named by the day and hour.
func scaleName(i int) string {
	at := time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Hour)
	return "u_ex" + at.Format("060102") + fmt.Sprintf("_%02d.log", at.Hour())
}

// realIISLog copies the real log pulled from a server on this PC into a temp dir (the
// original is never opened for writing) and returns its text, or "" when this PC has none.
func realIISLog(t *testing.T) string {
	t.Helper()
	root := os.Getenv("LOCALAPPDATA")
	if root == "" {
		return ""
	}
	matches, _ := filepath.Glob(filepath.Join(root, "APIAuditExplorer", "pulled", "*", "*", "u_ex*.log"))
	if len(matches) == 0 {
		return ""
	}
	b, err := os.ReadFile(matches[0])
	if err != nil || len(b) == 0 || len(b) > 1<<20 {
		return ""
	}
	dir := t.TempDir()
	copyPath := filepath.Join(dir, "real.log")
	if err := os.WriteFile(copyPath, b, 0o600); err != nil {
		t.Fatal(err)
	}
	back, err := os.ReadFile(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(back), "\r\n", "\n")
}

type scaleCase struct {
	e      *caseEnv
	id     string
	tags   map[string]casestore.SourceTag
	failed string
}

func tracingAt(t *testing.T, e *caseEnv, id, body string) tracingResponse {
	t.Helper()
	res := e.json(http.MethodPost, tracingPath(id), body)
	if res.Code != http.StatusOK {
		t.Fatalf("tracing = %d %s", res.Code, res.Body)
	}
	var out tracingResponse
	decodeBody(t, res, &out)
	return out
}

// newScaleCase imports scaleFiles IIS files by the real route, and a Redis log with no
// zone that is refused, then saves the tags the wizard saves (all with import 0).
func newScaleCase(t *testing.T, files int) *scaleCase {
	t.Helper()
	e := newIntEnv(t, intRepo()).caseEnv
	store := e.store
	id := e.newCase("Sandbox")
	sc := &scaleCase{e: e, id: id, tags: map[string]casestore.SourceTag{}}
	real := realIISLog(t)
	for i := 0; i < files; i++ {
		body, name := scaleW3C(i), scaleName(i)
		if i == 0 && real != "" {
			body, name = real, "u_ex261125.log"
		}
		res := e.upload("/api/cases/"+id+"/imports?importer=iis-w3c&host=web-a", ackFields, &upload{name, body})
		if res.Code != http.StatusCreated {
			t.Fatalf("import %d (%s) = %d %s", i, name, res.Code, res.Body)
		}
	}
	redis := "1234:M 25 Nov 2026 14:02:30.120 * Background saving started by pid 1240\n1234:M 25 Nov 2026 14:02:31.900 * DB saved on disk\n"
	res := e.upload("/api/cases/"+id+"/imports?importer=redis-log", ackFields, &upload{"server_log.txt", redis})
	if res.Code == http.StatusCreated {
		t.Fatalf("a Redis log with no time zone was imported: %s", res.Body)
	}
	sc.failed = res.Body.String()
	// The wizard keeps what failed in the case's retry list, by the source's label.
	put := e.json(http.MethodPut, "/api/cases/"+id+"/retries",
		`{"items":[{"kind":"import","key":"app-log:redis","label":"Redis (server_log.txt)","reason":"unknown-host"}]}`)
	if put.Code != http.StatusOK {
		t.Fatalf("put retries = %d %s", put.Code, put.Body)
	}
	add := func(key, kind, label string) {
		sc.tags[key] = seedTracingTag(t, store, id, casestore.SourceTag{Kind: kind, Label: label})
	}
	add("group", "discover", "W3SVC2 (u_ex261125.log and 194 more)")
	add("iislogs", "iis-w3c", "IIS W3SVC2")
	add("app", "win-events", "Application")
	add("sys", "win-events", "System")
	add("sched", "win-events", "TaskScheduler")
	add("redis", "app-log", "Redis (server_log.txt)")
	add("redisnet", "redis", "192.168.4.2:6379")
	add("mongo", "discover", "MongoDB")
	add("sql", "sql-server", "192.168.4.2:1655")
	return sc
}

const (
	scaleCoverBody = `{"incident":{"start":"2026-11-25T00:00:00Z","end":"2026-12-04T00:00:00Z"}}`
	scaleMissBody  = `{"incident":{"start":"2026-12-10T00:00:00Z","end":"2026-12-10T01:00:00Z"}}`
)

// stateOf finds the state line of the source with this label.
func stateOf(t *testing.T, out tracingResponse, label string) tracingSourceState {
	t.Helper()
	for _, ref := range out.Sources {
		if ref.Label != label {
			continue
		}
		for _, st := range out.SourceStates {
			if st.SourceID == ref.SourceID {
				return st
			}
		}
	}
	t.Fatalf("no state for %q in %+v", label, out.SourceStates)
	return tracingSourceState{}
}

func scaleLane(out tracingResponse, key string) *tracingLane {
	for i := range out.Lanes {
		if out.Lanes[i].Key == key {
			return &out.Lanes[i]
		}
	}
	return nil
}

// A window that covers the files: every IIS file is read, nothing is capped or called
// "no file", and the IIS lane shows events.
func TestScaleCaseCoveringWindowReadsTheIISFiles(t *testing.T) {
	sc := newScaleCase(t, scaleFiles)
	out := tracingAt(t, sc.e, sc.id, scaleCoverBody)
	// Sources with no file may be listed past the cap (they read nothing either way), but
	// no source that has a file is left unread, and the IIS source is never "no file".
	for _, st := range out.SourceStates {
		if st.State == tracingStateNotRead {
			t.Fatalf("a source with files is not read: %+v", st)
		}
	}
	for _, ref := range out.Sources {
		if ref.NoFile && ref.Label == "IIS W3SVC2" {
			t.Fatalf("the IIS source is called no-file: %+v", ref)
		}
	}
	for _, w := range out.Warnings {
		if strings.Contains(w, "cannot be tied") {
			t.Fatalf("unexpected warning: %q", w)
		}
	}
	if lane := scaleLane(out, "iis"); lane == nil || lane.State != "events" || len(lane.Events) == 0 {
		t.Fatalf("the IIS lane is empty: %+v", lane)
	}
	iis := stateOf(t, out, "IIS W3SVC2")
	if iis.State != tracingStateInWindow || iis.Files != scaleFiles || iis.Importer != "iis-w3c" || iis.From == nil || iis.To == nil {
		t.Fatalf("IIS state = %+v", iis)
	}
}

// A window that holds none of the files: each source says so with the range it does hold.
func TestScaleCaseWindowOutsideTheFilesSaysSo(t *testing.T) {
	sc := newScaleCase(t, 12)
	out := tracingAt(t, sc.e, sc.id, scaleMissBody)
	iis := stateOf(t, out, "IIS W3SVC2")
	if iis.State != tracingStateOutside || iis.From == nil || iis.To == nil || !iis.To.After(*iis.From) {
		t.Fatalf("IIS state = %+v, want outside with a range", iis)
	}
	if iis.From.Before(time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC)) || iis.To.After(time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("range %v to %v is not the imported range", iis.From, iis.To)
	}
	if lane := scaleLane(out, "iis"); lane != nil && len(lane.Events) != 0 {
		t.Fatalf("the IIS lane holds events outside its range: %+v", lane)
	}
}

// Each other source tells the truth about why it shows nothing.
func TestScaleCaseEverySourceHasItsOwnState(t *testing.T) {
	sc := newScaleCase(t, 12)
	out := tracingAt(t, sc.e, sc.id, scaleCoverBody)
	want := map[string]string{
		"W3SVC2 (u_ex261125.log and 194 more)": tracingStateUnmatched,
		"Application":                          tracingStateNotImported,
		"System":                               tracingStateNotImported,
		"TaskScheduler":                        tracingStateNotImported,
		"MongoDB":                              tracingStateUnmatched,
		"192.168.4.2:1655":                     tracingStateConnection,
		"192.168.4.2:6379":                     tracingStateConnection,
	}
	for label, state := range want {
		if got := stateOf(t, out, label); got.State != state {
			t.Errorf("%q = %+v, want %s", label, got, state)
		}
	}
	redis := stateOf(t, out, "Redis (server_log.txt)")
	if redis.State != tracingStateFailed || redis.Reason != "unknown-host" || redis.FileName != "server_log.txt" {
		t.Fatalf("redis = %+v, want failed unknown-host naming server_log.txt", redis)
	}
}

// A source past the cap is listed as not read, even though its file is in the case, and
// it still reports the files it stands for.
func TestScaleCaseCappedSourceSaysNotRead(t *testing.T) {
	sc := newScaleCase(t, 12)
	c, err := sc.e.store.Open(context.Background(), casestore.CaseID(sc.id))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	imports, err := c.Imports(context.Background())
	if err != nil || len(imports) == 0 {
		t.Fatalf("imports = %v, %v", len(imports), err)
	}
	sel := tracingSelection{
		ImportOf: map[string]int64{}, KindOf: map[string]string{}, Group: map[string][]int64{},
		CappedImport: map[string]int64{"imp_1": imports[0].ID}, CappedGroup: map[string][]int64{},
		Capped: []tracingRef{{SourceID: "imp_1", Label: imports[0].FileName, Capped: true}},
	}
	axis := newTracingAxis(time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	got := tracingSourceStates(context.Background(), unwrapCase(c), sel, axis)
	if len(got) != 1 || got[0].State != tracingStateNotRead || got[0].Files != 1 || got[0].Importer != "iis-w3c" {
		t.Fatalf("states = %+v", got)
	}
}
