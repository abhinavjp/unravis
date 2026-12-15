package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// statusFolder writes a real recording folder with the package's own store: 3 samples and one gap.
func statusFolder(t *testing.T) (string, time.Time) {
	t.Helper()
	dir := t.TempDir()
	t0 := time.Date(2026, 10, 27, 11, 0, 0, 0, time.UTC)
	clock := t0
	s, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "v-test", Host: "H1", IntervalSeconds: 5, RunID: "run1", Now: func() time.Time { return clock }})
	if err != nil {
		t.Fatal(err)
	}
	last := t0
	for i, off := range []time.Duration{0, 5 * time.Second, 10 * time.Minute} {
		clock = t0.Add(off)
		last = clock
		if err := s.Append(blackbox.Sample{V: 1, Run: "run1", Seq: uint64(i + 1), T: clock}, ""); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close("test"); err != nil {
		t.Fatal(err)
	}
	return dir, last
}

func statusRig(t *testing.T, now time.Time) *rig {
	t.Helper()
	r := newRig(t)
	r.d.now = func() time.Time { return now.Add(3 * time.Second) }
	return r
}

func TestStatusJSONOverARecordingFolder(t *testing.T) {
	dir, last := statusFolder(t)
	r := statusRig(t, last)
	code, out, errs := r.do("status", "--json", "--folder", dir)
	if code != 0 {
		t.Fatalf("code %d out %q err %q", code, out, errs)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not one JSON line: %q", out)
	}
	var keys []string
	for k := range got {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := "bytes,files,firstSample,freePercent,gaps,intervalSeconds,lastSample,next,ok,recorderVersion,samples,service,sql,state,version"
	if strings.Join(keys, ",") != want {
		t.Fatalf("fields:\n got %s\nwant %s", strings.Join(keys, ","), want)
	}
	if got["ok"] != true || got["samples"].(float64) != 3 || got["files"].(float64) != 1 || got["gaps"].(float64) != 1 {
		t.Fatalf("answer = %v", got)
	}
	if got["freePercent"].(float64) != 50 || got["recorderVersion"] != "v-test" || got["version"] != version {
		t.Fatalf("answer = %v", got)
	}
	if got["firstSample"] != "2026-10-27T11:00:00Z" || got["lastSample"] != "2026-10-27T11:10:00Z" {
		t.Fatalf("sample times = %v %v", got["firstSample"], got["lastSample"])
	}
	// No service is installed on the test rig, and no SQL service manager is wired.
	if got["state"] != "not-installed" || got["service"] != "not installed" {
		t.Fatalf("service words = %v %v", got["state"], got["service"])
	}
	sql := got["sql"].(map[string]any)
	if sql["state"] == "" || sql["state"] == nil {
		t.Fatalf("sql = %v", sql)
	}
	assertNoPersonal(t, out, dir)
}

func TestStatusTextIsAShortList(t *testing.T) {
	dir, last := statusFolder(t)
	code, out, errs := statusRig(t, last).do("status", "--folder", dir)
	if code != 0 || errs != "" {
		t.Fatalf("code %d err %q", code, errs)
	}
	for _, must := range []string{"Samples: 3 in 1 files", "1 gaps", "Last sample: 2026-10-27T11:10:00Z", "Free space on the recordings drive: 50%", "SQL: "} {
		if !strings.Contains(out, must) {
			t.Errorf("status text lacks %q:\n%s", must, out)
		}
	}
	assertNoPersonal(t, out, dir)
}

func TestStatusEmptyFolderGivesAFixedReason(t *testing.T) {
	dir := t.TempDir()
	r := statusRig(t, time.Now())
	code, out, errs := r.do("status", "--json", "--folder", dir)
	if code == 0 {
		t.Fatalf("an empty folder must not answer ok: %s", out)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %q %q", out, errs)
	}
	if got["ok"] != false || got["reason"] != "not-found" || got["message"] != statusReasonSentences["not-found"] {
		t.Fatalf("answer = %v", got)
	}
	assertNoPersonal(t, out+errs, dir)
	code, out, errs = r.do("status", "--folder", dir)
	if code == 0 || out != "" || strings.TrimSpace(errs) != statusReasonSentences["not-found"] {
		t.Fatalf("text failure: code %d out %q err %q", code, out, errs)
	}
	assertNoPersonal(t, errs, dir)
}

func TestStatusWithoutAFolderOrSettingsSaysSo(t *testing.T) {
	code, out, _ := newRig(t).do("status", "--json")
	var got map[string]any
	if code == 0 || json.Unmarshal([]byte(out), &got) != nil || got["reason"] != "invalid-config" {
		t.Fatalf("code %d out %q", code, out)
	}
}

func assertNoPersonal(t *testing.T, text, dir string) {
	t.Helper()
	if strings.Contains(text, dir) || strings.Contains(text, os.TempDir()) {
		t.Errorf("a path leaked into %q", text)
	}
	for _, p := range []string{dir, os.TempDir()} {
		if strings.Contains(text, strings.ReplaceAll(p, `\`, `\\`)) {
			t.Errorf("a JSON-escaped path leaked into %q", text)
		}
	}
	if u := os.Getenv("USERNAME"); len(u) > 2 && strings.Contains(strings.ToLower(text), strings.ToLower(u)) {
		t.Errorf("the user name leaked into %q", text)
	}
}

func TestHelpPerVerb(t *testing.T) {
	r := newRig(t)
	for _, verb := range []string{"status", "config"} {
		code, out, errs := r.do("help", verb)
		if code != 0 || errs != "" || strings.TrimSpace(out) != strings.TrimSpace(verbHelp[verb]) || !strings.Contains(out, "Read-only") {
			t.Fatalf("help %s: code %d out %q err %q", verb, code, out, errs)
		}
	}
	code, out, _ := r.do("help", "config")
	if code != 0 || !strings.Contains(out, "config rollback") {
		t.Fatalf("help config must cover every config word: %q", out)
	}
	if code, out2, _ := r.do("status", "--help"); code != 0 || out2 != verbHelp["status"]+"\n" {
		t.Fatalf("status --help: %d %q", code, out2)
	}
	if code, out2, _ := r.do("config", "set", "--help"); code != 0 || !strings.Contains(out2, "config show") {
		t.Fatalf("config set --help: %d %q", code, out2)
	}
	code, out, errs := r.do("help", "nonsense")
	if code == 0 || out != "" || !strings.Contains(errs, "status") || !strings.Contains(errs, "sql-status") || !strings.Contains(errs, "nonsense") {
		t.Fatalf("help nonsense: code %d out %q err %q", code, out, errs)
	}
}

func TestFullUsageStillListsStatusAndEveryVerb(t *testing.T) {
	r := newRig(t)
	code, _, errs := r.do()
	if code != exitUsage || !strings.Contains(errs, "Usage: unravis-blackbox <command> [options]") || !strings.Contains(errs, "  status      Read-only") {
		t.Fatalf("usage: %d %q", code, errs)
	}
	if code, _, errs := r.do("help"); code != 0 || !strings.Contains(errs, "Options for every command:") {
		t.Fatalf("help: %d %q", code, errs)
	}
}

// Every verb the dispatcher knows must have a help paragraph, and every paragraph must show in the full usage.
func TestEveryVerbHasHelp(t *testing.T) {
	src, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	internal := map[string]bool{"sql-service": true}
	caseRe := regexp.MustCompile(`(?m)^\s*case ((?:"[a-z-]+"(?:, )?)+):`)
	quoted := regexp.MustCompile(`"([a-z-]+)"`)
	found := 0
	for _, m := range caseRe.FindAllStringSubmatch(string(src), -1) {
		for _, q := range quoted.FindAllStringSubmatch(m[1], -1) {
			verb := q[1]
			if internal[verb] || strings.HasPrefix(verb, "config-") || verb == "on" || verb == "off" {
				continue
			}
			found++
			if _, ok := verbHelp[verb]; !ok {
				t.Errorf("verb %q is in the dispatch switch but has no help paragraph", verb)
			}
		}
	}
	if found < 20 {
		t.Fatalf("only %d verbs read from the switch; the pattern needs a look", found)
	}
	usage := usageText
	for verb, text := range verbHelp {
		if !strings.Contains(usage, text) {
			t.Errorf("the help of %q is not part of usageText", verb)
		}
	}
	inGroups := map[string]bool{}
	for _, g := range helpGroups {
		for _, v := range g.verbs {
			inGroups[v] = true
		}
	}
	for verb := range verbHelp {
		if !inGroups[verb] {
			t.Errorf("verb %q has help but is in no usage group", verb)
		}
	}
}

func TestCleanVersionCapsAndRefusesHostileText(t *testing.T) {
	long := strings.Repeat("a", 40)
	for in, want := range map[string]string{
		"v1.2.3": "v1.2.3", "": "unknown", long: long, long + "a": "unknown",
		"v1\nSecret": "unknown", "v\x1b[31m": "unknown", "v\u00e9": "unknown", `C:\Users\x` + "\x00": "unknown",
	} {
		if got := cleanVersion(in); got != want {
			t.Errorf("cleanVersion(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStatusFailsWithEveryFixedSentence(t *testing.T) {
	for reason, msg := range statusReasonSentences {
		var out, errb strings.Builder
		if code := failStatus(answer{out: &out, err: &errb, asJSON: true}, reason); code != exitFail {
			t.Fatalf("%s: code %d", reason, code)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(out.String()), &got); err != nil || got["ok"] != false || got["reason"] != reason || got["message"] != msg {
			t.Errorf("%s: json %q %v", reason, out.String(), err)
		}
		out.Reset()
		errb.Reset()
		failStatus(answer{out: &out, err: &errb}, reason)
		if out.String() != "" || strings.TrimSpace(errb.String()) != msg {
			t.Errorf("%s: text out %q err %q", reason, out.String(), errb.String())
		}
	}
	for _, reason := range []string{"made-up", string(blackbox.ReadKeyRefused), string(blackbox.ReadThrottled), string(blackbox.ReadBusy)} {
		var out, errb strings.Builder
		failStatus(answer{out: &out, err: &errb, asJSON: true}, reason)
		if !strings.Contains(out.String(), `"reason":"other"`) {
			t.Errorf("%s must become other: %q", reason, out.String())
		}
	}
}

func TestStatusReasonOfErrors(t *testing.T) {
	for _, kind := range []blackbox.ReadKind{blackbox.ReadNotFound, blackbox.ReadUnreachable, blackbox.ReadBadData, blackbox.ReadNewerFormat} {
		if got := statusReason(&blackbox.ReadError{Kind: kind}); got != string(kind) || statusReasonSentences[got] == "" {
			t.Errorf("%s -> %q", kind, got)
		}
	}
	if got := statusReason(blackbox.ErrNewerFormat); got != string(blackbox.ReadNewerFormat) {
		t.Errorf("newer format -> %q", got)
	}
	if got := statusReason(os.ErrInvalid); got != "other" {
		t.Errorf("plain error -> %q", got)
	}
}

func TestRecorderStateWords(t *testing.T) {
	now := time.Date(2026, 10, 27, 11, 0, 0, 0, time.UTC)
	fresh, old := now.Add(-5*time.Second), now.Add(-time.Hour)
	for _, c := range []struct {
		st   blackbox.SvcState
		err  error
		last *time.Time
		want string
	}{
		{blackbox.SvcRunning, nil, &fresh, blackbox.StateRunning},
		{blackbox.SvcRunning, nil, &old, blackbox.StateRunningLate},
		{blackbox.SvcRunning, nil, nil, blackbox.StateRunning},
		{blackbox.SvcStopped, nil, &old, "stopped"},
		{blackbox.SvcNotInstalled, nil, &old, "not-installed"},
		{blackbox.SvcRunning, os.ErrInvalid, &fresh, "unknown"},
	} {
		if got := recorderState(c.st, c.err, c.last, now, 5); got != c.want {
			t.Errorf("%v %v: got %q want %q", c.st, c.err, got, c.want)
		}
	}
}

func TestStatusRecorderVersionIsCleanedInOutput(t *testing.T) {
	dir, last := statusFolder(t)
	path := filepath.Join(dir, "manifest.json")
	b, err := os.ReadFile(path) //nolint:gosec // the test's own temp folder
	if err != nil {
		t.Fatal(err)
	}
	hostile := strings.Replace(string(b), `"v-test"`, `"v\u001b[31m `+strings.Repeat("x", 50)+`"`, 1)
	if hostile == string(b) {
		t.Fatal("the manifest has no version field to replace")
	}
	if err := os.WriteFile(path, []byte(hostile), 0o600); err != nil { //nolint:gosec // the test's own temp folder
		t.Fatal(err)
	}
	_, out, _ := statusRig(t, last).do("status", "--json", "--folder", dir)
	if !strings.Contains(out, `"recorderVersion":"unknown"`) {
		t.Fatalf("recorderVersion not cleaned: %s", out)
	}
}

// BL-1111: status of a stopped or deleted recorder says what to do next.
func TestBL1111StatusStoppedNext(t *testing.T) {
	const wantNext = `start it with "unravis-blackbox start" from an administrator PowerShell, or use "Ask Windows, then run it" on the "Start the recorder" step in Check this PC in Unravis.`
	dir, last := statusFolder(t)
	r := statusRig(t, last)
	r.svc.state = blackbox.SvcStopped

	code, out, errs := r.do("status", "--folder", dir)
	if code != 0 || errs != "" {
		t.Fatalf("text: code %d out %q err %q", code, out, errs)
	}
	if !strings.HasSuffix(strings.TrimSpace(out), wantNext) || !strings.Contains(out, "Next: It stopped at ") {
		t.Fatalf("stopped status text lacks Next line at end:\n%s", out)
	}

	code, out, errs = r.do("status", "--json", "--folder", dir)
	if code != 0 || errs != "" {
		t.Fatalf("json: code %d out %q err %q", code, out, errs)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %q", out)
	}
	wantFullNext := "It stopped at " + last.Local().Format("2006-01-02 15:04") + ". " + wantNext
	if got["state"] != "stopped" || got["next"] != wantFullNext {
		t.Fatalf("stopped json = state %v next %q, want %q", got["state"], got["next"], wantFullNext)
	}

	// Running recorder must have no Next line and no next field.
	r.svc.state = blackbox.SvcRunning
	code, out, errs = r.do("status", "--folder", dir)
	if code != 0 || errs != "" || strings.Contains(out, "Next:") {
		t.Fatalf("running text: code %d err %q out:\n%s", code, errs, out)
	}
	code, out, errs = r.do("status", "--json", "--folder", dir)
	if code != 0 || errs != "" {
		t.Fatalf("running json: code %d out %q err %q", code, out, errs)
	}
	got = nil
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %q", out)
	}
	if got["state"] != blackbox.StateRunning {
		t.Fatalf("running state = %v", got["state"])
	}
	if _, has := got["next"]; has {
		t.Fatalf("running json must not have next field: %v", got)
	}

	// Start-pending recorder must have no Next line and no next field.
	r.svc.state = blackbox.SvcStartPending
	code, out, errs = r.do("status", "--folder", dir)
	if code != 0 || errs != "" || strings.Contains(out, "Next:") {
		t.Fatalf("start-pending text: code %d err %q out:\n%s", code, errs, out)
	}
	code, out, errs = r.do("status", "--json", "--folder", dir)
	if code != 0 || errs != "" {
		t.Fatalf("start-pending json: code %d out %q err %q", code, out, errs)
	}
	got = nil
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %q", out)
	}
	if _, has := got["next"]; has {
		t.Fatalf("start-pending json must not have next field: %v", got)
	}
}

func TestBL1111StatusNotInstalledNext(t *testing.T) {
	const wantNext = `install it with "unravis-blackbox install" from an administrator PowerShell, or from the This PC page in Unravis.`
	dir, last := statusFolder(t)
	r := statusRig(t, last)
	r.svc.state = blackbox.SvcNotInstalled

	code, out, errs := r.do("status", "--folder", dir)
	if code != 0 || errs != "" {
		t.Fatalf("text: code %d out %q err %q", code, out, errs)
	}
	if !strings.HasSuffix(strings.TrimSpace(out), "Next: "+wantNext) {
		t.Fatalf("not-installed status text lacks Next line at end:\n%s", out)
	}

	code, out, errs = r.do("status", "--json", "--folder", dir)
	if code != 0 || errs != "" {
		t.Fatalf("json: code %d out %q err %q", code, out, errs)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %q", out)
	}
	if got["state"] != "not-installed" || got["next"] != wantNext {
		t.Fatalf("not-installed json = state %v next %q, want %q", got["state"], got["next"], wantNext)
	}

	// Running recorder must have no Next line and no next field.
	r.svc.state = blackbox.SvcRunning
	code, out, errs = r.do("status", "--folder", dir)
	if code != 0 || errs != "" || strings.Contains(out, "Next:") {
		t.Fatalf("running text: code %d err %q out:\n%s", code, errs, out)
	}
	code, out, errs = r.do("status", "--json", "--folder", dir)
	if code != 0 || errs != "" {
		t.Fatalf("running json: code %d out %q err %q", code, out, errs)
	}
	got = nil
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %q", out)
	}
	if _, has := got["next"]; has {
		t.Fatalf("running json must not have next field: %v", got)
	}
}

// statusFolderWithRun creates a recording folder whose latest run has the given
// close reason (or stays open when closeStore is false).
func statusFolderWithRun(t *testing.T, stopTime time.Time, closeStore bool, closeReason string) string {
	t.Helper()
	dir := t.TempDir()
	start := stopTime.Add(-10 * time.Minute)
	clock := start
	s, err := blackbox.OpenStore(dir, blackbox.StoreOptions{Name: "box", Version: "v-test", Host: "H1", IntervalSeconds: 5, RunID: "run1", Now: func() time.Time { return clock }})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Append(blackbox.Sample{V: 1, Run: "run1", Seq: 1, T: clock}, ""); err != nil {
		t.Fatal(err)
	}
	if !closeStore {
		// keep the file handle from blocking TempDir cleanup on Windows
		t.Cleanup(func() { _ = s.Close("stopped") })
	}
	if closeStore {
		clock = stopTime
		if err := s.Close(closeReason); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// TestBL1116StatusStoppedAtAndReason covers BL-1103 / BL-1116: when the recorder
// service is stopped and the manifest records when the latest run ended, status
// emits stoppedAt, stoppedReason, and a plain Next sentence naming the local time.
func TestBL1116StatusStoppedAtAndReason(t *testing.T) {
	const advice = `start it with "unravis-blackbox start" from an administrator PowerShell, or use "Ask Windows, then run it" on the "Start the recorder" step in Check this PC in Unravis.`
	stopTime := time.Date(2026, 12, 13, 9, 41, 0, 0, time.UTC)
	localStr := stopTime.Local().Format("2006-01-02 15:04")

	t.Run("clean stop", func(t *testing.T) {
		dir := statusFolderWithRun(t, stopTime, true, "stopped")
		r := statusRig(t, stopTime)
		r.svc.state = blackbox.SvcStopped

		code, out, errs := r.do("status", "--json", "--folder", dir)
		if code != 0 || errs != "" {
			t.Fatalf("json: code %d out %q err %q", code, out, errs)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("not JSON: %q", out)
		}
		var keys []string
		for k := range got {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		wantKeys := "bytes,files,firstSample,freePercent,gaps,intervalSeconds,lastSample,next,ok,recorderVersion,samples,service,sql,state,stoppedAt,stoppedReason,version"
		if strings.Join(keys, ",") != wantKeys {
			t.Fatalf("fields:\n got %s\nwant %s", strings.Join(keys, ","), wantKeys)
		}
		wantNext := "It stopped cleanly at " + localStr + " (a person or Windows asked it to stop), and Windows does not restart a clean stop on its own. " + advice
		if got["stoppedAt"] != "2026-12-13T09:41:00Z" || got["stoppedReason"] != "stopped" {
			t.Fatalf("stopped fields = %v %v", got["stoppedAt"], got["stoppedReason"])
		}
		if got["next"] != wantNext {
			t.Fatalf("next = %q, want %q", got["next"], wantNext)
		}
	})

	t.Run("crash stop", func(t *testing.T) {
		dir := statusFolderWithRun(t, stopTime, true, "crash")
		r := statusRig(t, stopTime)
		r.svc.state = blackbox.SvcStopped

		code, out, errs := r.do("status", "--json", "--folder", dir)
		if code != 0 || errs != "" {
			t.Fatalf("json: code %d out %q err %q", code, out, errs)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("not JSON: %q", out)
		}
		wantNext := "It stopped at " + localStr + " after a crash. " + advice
		if got["stoppedAt"] != "2026-12-13T09:41:00Z" || got["stoppedReason"] != "crash" {
			t.Fatalf("stopped fields = %v %v", got["stoppedAt"], got["stoppedReason"])
		}
		if got["next"] != wantNext {
			t.Fatalf("next = %q, want %q", got["next"], wantNext)
		}
	})

	t.Run("unknown reason", func(t *testing.T) {
		dir := statusFolderWithRun(t, stopTime, true, "mystery")
		r := statusRig(t, stopTime)
		r.svc.state = blackbox.SvcStopped

		code, out, errs := r.do("status", "--json", "--folder", dir)
		if code != 0 || errs != "" {
			t.Fatalf("json: code %d out %q err %q", code, out, errs)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("not JSON: %q", out)
		}
		wantNext := "It stopped at " + localStr + ". " + advice
		if got["stoppedAt"] != "2026-12-13T09:41:00Z" || got["stoppedReason"] != "mystery" {
			t.Fatalf("stopped fields = %v %v", got["stoppedAt"], got["stoppedReason"])
		}
		if got["next"] != wantNext {
			t.Fatalf("next = %q, want %q", got["next"], wantNext)
		}
	})

	t.Run("open run has no stoppedAt or stopped sentence", func(t *testing.T) {
		dir := statusFolderWithRun(t, stopTime, false, "")
		r := statusRig(t, stopTime)
		r.svc.state = blackbox.SvcStopped

		code, out, errs := r.do("status", "--json", "--folder", dir)
		if code != 0 || errs != "" {
			t.Fatalf("json: code %d out %q err %q", code, out, errs)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("not JSON: %q", out)
		}
		if _, has := got["stoppedAt"]; has {
			t.Fatalf("unexpected stoppedAt: %v", got)
		}
		if _, has := got["stoppedReason"]; has {
			t.Fatalf("unexpected stoppedReason: %v", got)
		}
		if got["next"] != advice {
			t.Fatalf("next = %q, want %q", got["next"], advice)
		}
	})

	t.Run("running service unchanged", func(t *testing.T) {
		dir := statusFolderWithRun(t, stopTime, true, "stopped")
		r := statusRig(t, stopTime)
		r.svc.state = blackbox.SvcRunning

		code, out, errs := r.do("status", "--json", "--folder", dir)
		if code != 0 || errs != "" {
			t.Fatalf("json: code %d out %q err %q", code, out, errs)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("not JSON: %q", out)
		}
		for _, k := range []string{"stoppedAt", "stoppedReason", "next"} {
			if _, has := got[k]; has {
				t.Fatalf("running json must not have %s: %v", k, got)
			}
		}
	})
}

type fm014DetailSvc struct {
	*memSvc
	detail blackbox.ServiceDetail
	err    error
}

func (s *fm014DetailSvc) ServiceDetail(string) (blackbox.ServiceDetail, error) {
	return s.detail, s.err
}

// FM-014: running service marked for deletion keeps state=running, sets markedForDelete=true,
// and prints a Next line telling the operator to net stop and install.
func TestFM014StatusMarkedForDelete(t *testing.T) {
	const wantNext = `Windows is removing the recorder's service and it is still running: stop it with "net stop UnravisBlackbox" from an administrator PowerShell, then run "unravis-blackbox install".`
	dir, last := statusFolder(t)
	r := statusRig(t, last)
	r.svc.state = blackbox.SvcRunning
	r.d.mgr.Svc = &fm014DetailSvc{
		memSvc: r.svc,
		detail: blackbox.ServiceDetail{MarkedForDelete: true},
	}

	code, out, errs := r.do("status", "--folder", dir)
	if code != 0 || errs != "" {
		t.Fatalf("text: code %d out %q err %q", code, out, errs)
	}
	if !strings.HasSuffix(strings.TrimSpace(out), "Next: "+wantNext) {
		t.Fatalf("marked-for-delete status text lacks Next line at end:\n%s", out)
	}

	code, out, errs = r.do("status", "--json", "--folder", dir)
	if code != 0 || errs != "" {
		t.Fatalf("json: code %d out %q err %q", code, out, errs)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("not JSON: %q", out)
	}
	var keys []string
	for k := range got {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	wantKeys := "bytes,files,firstSample,freePercent,gaps,intervalSeconds,lastSample,markedForDelete,next,ok,recorderVersion,samples,service,sql,state,version"
	if strings.Join(keys, ",") != wantKeys {
		t.Fatalf("fields:\n got %s\nwant %s", strings.Join(keys, ","), wantKeys)
	}
	if got["state"] != "running" {
		t.Fatalf("state = %v, want running", got["state"])
	}
	if got["markedForDelete"] != true {
		t.Fatalf("markedForDelete = %v, want true", got["markedForDelete"])
	}
	if got["next"] != wantNext {
		t.Fatalf("next = %q, want %q", got["next"], wantNext)
	}
}
