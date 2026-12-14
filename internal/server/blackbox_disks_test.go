package server

import (
	"net/http"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"api-audit-explorer/internal/blackbox"
)

// FID-22: which drives and shares the Disk space card watches. The recorder side has its own tests (internal/blackbox/diskdrives_test.go);
// these are the routes: get, plan, apply, the path test, and the parity pins.

const (
	disksPath    = "/api/blackbox/this-pc/disks"
	disksPlan    = disksPath + "/plan"
	disksTestURL = disksPath + "/test"
)

// disksEnv is recordEnv with the recorder's drive rows set and a fixed list of drives for this PC. newer says whether the recorder reports
// capability disk.drives.
func disksEnv(t *testing.T, newer bool) *bbEnv {
	t.Helper()
	free, total := uint64(10), uint64(100)
	bbDrivesFake(t, []bbDriveInfo{
		{Letter: "C", Label: "Windows", Type: "fixed", System: true, FreeBytes: &free, TotalBytes: &total},
		{Letter: "E", Label: "Data", Type: "fixed", FreeBytes: &free, TotalBytes: &total},
		{Letter: "F", Type: "removable"},
	})
	b := recordEnv(t, false, nil)
	st := b.world.get(b.pc.loopback()).status
	if newer {
		st.Capabilities = blackbox.RecorderCapabilities()
		pct, fb, tb := 43.9, uint64(439), uint64(1000)
		st.Disks = &blackbox.DiskStatus{Mode: "recording", Rows: []blackbox.DiskRow{
			{Letter: "D", Type: blackbox.DiskTypeFixed, Recording: true, State: blackbox.DiskOK, FreePercent: &pct, FreeBytes: &fb, TotalBytes: &tb},
		}}
	}
	return b
}

func disksCall(t *testing.T, b *bbEnv, path, body string) (int, map[string]any) {
	t.Helper()
	return recordCall(t, b, path, body)
}

func problemsOf(t *testing.T, out map[string]any) []map[string]any {
	t.Helper()
	list, _ := out["problems"].([]any)
	var res []map[string]any
	for _, p := range list {
		res = append(res, p.(map[string]any))
	}
	return res
}

func TestFID22DisksGetDefaultsToRecordingAndShowsTheRows(t *testing.T) {
	b := disksEnv(t, true)
	code, got := disksCall(t, b, disksPath, "")
	if code != http.StatusOK || got["saved"] != false || got["recorderTakesIt"] != true {
		t.Fatalf("get = %d %v", code, got)
	}
	sel, _ := got["selection"].(map[string]any)
	if sel["mode"] != "recording" || len(idsIn(t, sel["letters"])) != 0 || len(idsIn(t, sel["shares"])) != 0 {
		t.Fatalf("an absent choice must read as recording with empty lists, got %v", sel)
	}
	if got["tooOld"] != nil && got["tooOld"] != "" {
		t.Fatalf("tooOld = %v", got["tooOld"])
	}
	drives, _ := got["drives"].([]any)
	if len(drives) != 3 {
		t.Fatalf("drives = %v", got["drives"])
	}
	removable := drives[2].(map[string]any)
	if removable["pickable"] != false || removable["note"] == "" {
		t.Fatalf("a removable drive is listed but not pickable: %v", removable)
	}
	disks, _ := got["disks"].(map[string]any)
	if rows, _ := disks["rows"].([]any); len(rows) != 1 || rows[0].(map[string]any)["state"] != "ok" {
		t.Fatalf("the recorder's rows were not passed on: %v", got["disks"])
	}
}

func TestFID22DisksGetOnATooOldRecorder(t *testing.T) {
	b := disksEnv(t, false)
	code, got := disksCall(t, b, disksPath, "")
	if code != http.StatusOK || got["recorderTakesIt"] != false || got["tooOld"] != disksTooOld {
		t.Fatalf("get = %d %v", code, got)
	}
	if _, has := got["disks"]; has {
		t.Fatalf("a recorder without the capability has no rows: %v", got["disks"])
	}
}

func TestFID22DisksGetShowsTheSavedChoice(t *testing.T) {
	b := disksEnv(t, true)
	b.pc.cfg.DiskDrives = &blackbox.DiskDrivesSettings{Mode: "selected", Letters: []string{"E"}, Shares: []string{`\\fileserver\backups`}}
	_, got := disksCall(t, b, disksPath, "")
	sel, _ := got["selection"].(map[string]any)
	if got["saved"] != true || sel["mode"] != "selected" || strings.Join(idsIn(t, sel["letters"]), ",") != "E" || strings.Join(idsIn(t, sel["shares"]), ",") != `\\fileserver\backups` {
		t.Fatalf("get = %v", got)
	}
}

func TestFID22DisksNeedAnInstalledBlackbox(t *testing.T) {
	b := newBBEnv(t, nil)
	bbFail(t, b.e.get(disksPath), http.StatusUnprocessableEntity, blackbox.ReasonNotInstall)
	bbFail(t, b.post(disksPlan, `{"mode":"recording"}`), http.StatusUnprocessableEntity, blackbox.ReasonNotInstall)
	bbFail(t, b.post(disksPath, `{"mode":"recording"}`), http.StatusUnprocessableEntity, blackbox.ReasonNotInstall)
}

func TestFID22DisksPlanSaysWhatChangesAndWritesNothing(t *testing.T) {
	b := disksEnv(t, true)
	before := b.pc.cfg
	code, plan := disksCall(t, b, disksPlan, `{"mode":"selected","letters":["e"],"shares":["\\\\fileserver\\backups\\.","d:\\Archive"]}`)
	if code != http.StatusOK || plan["changed"] != true || plan["saved"] != false {
		t.Fatalf("plan = %d %v", code, plan)
	}
	after, _ := plan["after"].(map[string]any)
	if strings.Join(idsIn(t, after["letters"]), ",") != "E" || strings.Join(idsIn(t, after["shares"]), ",") != `\\fileserver\backups,D:\Archive` {
		t.Fatalf("the choice is stored in one spelling: %v", after)
	}
	if strings.Join(idsIn(t, plan["addedShares"]), ",") != `\\fileserver\backups,D:\Archive` || strings.Join(idsIn(t, plan["addedLetters"]), ",") != "E" {
		t.Fatalf("plan = %v", plan)
	}
	watching := 3 // E and two paths, plus the recording drive if it is a different letter.
	if rec := blackbox.RecordingLetter(before.Folder); rec != "" && rec != "E" {
		watching++
	}
	if plan["watching"] != float64(watching) {
		t.Fatalf("watching = %v", plan["watching"])
	}
	if s, _ := plan["settings"].(map[string]any); s["diskDrives"] == nil {
		t.Fatalf("settings = %v", plan["settings"])
	}
	if _, has := plan["paths"]; has {
		t.Fatalf("a plan reads no share unless asked: %v", plan["paths"])
	}
	// A plan writes nothing: not the settings, not a restart.
	if b.pc.cfg.DiskDrives != nil || b.pc.cfg.Folder != before.Folder {
		t.Fatalf("a plan changed the saved settings: %+v", b.pc.cfg.DiskDrives)
	}
	for _, c := range b.pc.calls {
		if c == "apply" {
			t.Fatal("a plan applied the settings")
		}
	}
}

func TestFID22DisksPlanChoosingWhatIsSavedChangesNothing(t *testing.T) {
	b := disksEnv(t, true)
	b.pc.cfg.DiskDrives = &blackbox.DiskDrivesSettings{Mode: "all"}
	code, plan := disksCall(t, b, disksPlan, `{"mode":"all"}`)
	if code != http.StatusOK || plan["changed"] != false {
		t.Fatalf("plan = %d %v", code, plan)
	}
	// Choosing "recording" on a file with no choice at all IS a change: the sample line gets filtered.
	b2 := disksEnv(t, true)
	if _, plan = disksCall(t, b2, disksPlan, `{"mode":"recording"}`); plan["changed"] != true {
		t.Fatalf("recording on an absent choice must be a change: %v", plan)
	}
}

func TestFID22DisksPlanOnATooOldRecorderIsRefusedInPlainWords(t *testing.T) {
	b := disksEnv(t, false)
	for _, path := range []string{disksPlan, disksPath} {
		f := bbFail(t, b.post(path, `{"mode":"all"}`), http.StatusConflict, bbReasonTooOld)
		if f.What != disksTooOld || f.Error != disksTooOld {
			t.Fatalf("%s: words = %q", path, f.What)
		}
	}
	if b.pc.cfg.DiskDrives != nil {
		t.Fatal("a too old recorder was given the setting it would refuse to start with")
	}
}

// The six messages of the prototype's path rules (and the list rules), each reaching the caller as the plain sentence, with the entry that
// is wrong.
func TestFID22DisksPlanRefusesBadInputsWithTheProtoypesWords(t *testing.T) {
	b := disksEnv(t, true)
	cases := []struct{ name, body, field, want string }{
		{"empty", `{"mode":"recording","shares":["  "]}`, "shares", `Type a path, such as \\fileserver\backups.`},
		{"script", `{"mode":"recording","shares":["rm -rf x"]}`, "shares", "That looks like a script, not a path."},
		{"slashes", `{"mode":"recording","shares":["//fileserver/backups"]}`, "shares", `Use backslashes (\), not slashes (/). For example \\fileserver\backups.`},
		{"one backslash", `{"mode":"recording","shares":["\\fileserver\\backups"]}`, "shares", `Use a full path such as \\fileserver\backups or D:\Archive. Yours starts with one backslash. A server name starts with two.`},
		{"relative", `{"mode":"recording","shares":["..\\backups"]}`, "shares", `Use a full path such as \\fileserver\backups or D:\Archive. Yours is a relative path, so it does not say which drive or server it is on.`},
		{"no share name", `{"mode":"recording","shares":["\\\\fileserver"]}`, "shares", `Use a full path such as \\fileserver\backups or D:\Archive. Yours has a server name but no share name. Add one, such as \\fileserver\backups.`},
		{"forbidden characters", `{"mode":"recording","shares":["\\\\fileserver\\back?ups"]}`, "shares", `A path cannot contain any of these characters: * ? " < > | : Remove them and try again.`},
		{"above its share", `{"mode":"recording","shares":["\\\\fileserver\\backups\\..\\.."]}`, "shares", "That path goes above its share. Check the .. parts."},
		{"too long", `{"mode":"recording","shares":["D:\\` + strings.Repeat("a", 300) + `"]}`, "shares", "A path can have up to 260 characters."},
		{"twice", `{"mode":"recording","shares":["D:\\Archive","d:\\Archive\\"]}`, "shares", "That path is already in the list."},
		{"listed drive", `{"mode":"selected","letters":["E"],"shares":["E:\\"]}`, "shares", "That drive is already in the list."},
		{"bad letter", `{"mode":"selected","letters":["EE"]}`, "letters", "A drive letter is one letter from A to Z, such as E."},
		{"same letter twice", `{"mode":"selected","letters":["E","e:"]}`, "letters", "That drive is already in the list."},
		{"letters need selected", `{"mode":"all","letters":["E"]}`, "letters", "Drive letters can be chosen only when the mode is selected."},
		{"bad mode", `{"mode":"some"}`, "mode", "Mode must be recording, all or selected."},
		{"no mode", `{}`, "mode", "Mode must be recording, all or selected."},
	}
	for _, c := range cases {
		code, out := disksCall(t, b, disksPlan, c.body)
		if code != http.StatusUnprocessableEntity || out["reason"] != bbReasonBadDisks {
			t.Errorf("%s: %d %v", c.name, code, out)
			continue
		}
		ps := problemsOf(t, out)
		if len(ps) == 0 || ps[0]["field"] != c.field || ps[0]["message"] != c.want || out["error"] != c.want || out["what"] != c.want {
			t.Errorf("%s: problems %v, want %q on %s", c.name, ps, c.want, c.field)
		}
	}
	if b.pc.cfg.DiskDrives != nil {
		t.Fatal("a refused plan changed the settings")
	}
}

func TestFID22DisksPlanNamesTheEntryThatIsWrong(t *testing.T) {
	b := disksEnv(t, true)
	_, out := disksCall(t, b, disksPlan, `{"mode":"recording","shares":["D:\\Archive","nope","\\\\fileserver"]}`)
	ps := problemsOf(t, out)
	if len(ps) != 2 || ps[0]["index"] != float64(1) || ps[1]["index"] != float64(2) {
		t.Fatalf("every wrong entry is named by its position: %v", ps)
	}
}

func TestFID22DisksPlanRefusesMoreThanSixteen(t *testing.T) {
	b := disksEnv(t, true)
	maxShares := 16
	if blackbox.RecordingLetter(b.pc.cfg.Folder) != "" {
		maxShares--
	}
	var shares []string
	for i := 0; i <= maxShares; i++ {
		shares = append(shares, `"\\\\server\\share`+string(rune('a'+i))+`"`)
	}
	code, out := disksCall(t, b, disksPlan, `{"mode":"recording","shares":[`+strings.Join(shares, ",")+`]}`)
	if ps := problemsOf(t, out); code != http.StatusUnprocessableEntity || len(ps) != 1 || ps[0]["message"] != disksListFull {
		t.Fatalf("%d paths = %d %v", maxShares+1, code, out)
	}
	if code, out = disksCall(t, b, disksPlan, `{"mode":"recording","shares":[`+strings.Join(shares[:maxShares], ",")+`]}`); code != http.StatusOK || out["watching"] != float64(16) {
		t.Fatalf("%d paths = %d %v", maxShares, code, out)
	}
}

func TestFID22DisksApplySavesAndRestarts(t *testing.T) {
	b := disksEnv(t, true)
	body := `{"mode":"selected","letters":["E"],"shares":["\\\\fileserver\\backups"]}`
	code, got := disksCall(t, b, disksPath, body)
	if code != http.StatusOK || got["ok"] != true || got["wrote"] != true || got["changed"] != true {
		t.Fatalf("apply = %d %v", code, got)
	}
	d := b.pc.cfg.DiskDrives
	if d == nil || d.Mode != "selected" || strings.Join(d.Letters, ",") != "E" || strings.Join(d.Shares, ",") != `\\fileserver\backups` {
		t.Fatalf("saved = %+v", d)
	}
	if err := b.pc.cfg.Validate(); err != nil {
		t.Fatalf("what was saved does not validate: %v", err)
	}
	// The same again changes nothing: the file is left as it is.
	n := len(b.pc.calls)
	if code, got = disksCall(t, b, disksPath, body); code != http.StatusOK || got["wrote"] != false || got["changed"] != false {
		t.Fatalf("second apply = %d %v", code, got)
	}
	if len(b.pc.calls) != n {
		t.Fatalf("an unchanged choice was applied again: %v", b.pc.calls[n:])
	}
}

func TestFID22DisksApplyRefusesBadInputsAndKeepsTheSettings(t *testing.T) {
	b := disksEnv(t, true)
	if code, out := disksCall(t, b, disksPath, `{"mode":"selected","letters":["E"],"shares":["nope"]}`); code != http.StatusUnprocessableEntity || out["reason"] != bbReasonBadDisks {
		t.Fatalf("apply = %d %v", code, out)
	}
	if b.pc.cfg.DiskDrives != nil {
		t.Fatal("a refused apply changed the settings")
	}
}

/* --------------------------------------------------------------- the path test */

// blockingReader is a share that does not answer until release is closed.
type blockingReader struct {
	release chan struct{}
	started atomic.Int32
	info    blackbox.DiskInfo
	err     error
}

func (r *blockingReader) Read(string) (blackbox.DiskInfo, error) {
	r.started.Add(1)
	<-r.release
	return r.info, r.err
}

func fakePathReader(t *testing.T, r blackbox.ShareReader) {
	t.Helper()
	old := bbPathReader
	bbPathReader = r
	bbPaths.reset()
	t.Cleanup(func() { bbPathReader = old; bbPaths.reset() })
}

// answersWithin runs f and fails the test when it does not return in time: the proof that a slow share never holds a request.
func answersWithin(t *testing.T, d time.Duration, f func() (int, map[string]any)) (int, map[string]any) {
	t.Helper()
	type answer struct {
		code int
		out  map[string]any
	}
	done := make(chan answer, 1)
	go func() {
		c, o := f()
		done <- answer{c, o}
	}()
	select {
	case a := <-done:
		return a.code, a.out
	case <-time.After(d):
		t.Fatal("the request was held by a share that does not answer")
		return 0, nil
	}
}

func pollPath(t *testing.T, b *bbEnv, body, want string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, out := disksCall(t, b, disksTestURL, body)
		if out["state"] == want {
			return out
		}
		if time.Now().After(deadline) {
			t.Fatalf("state never became %q: %v", want, out)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFID22PathTestOfABlockingShareAnswersWaitingAtOnce(t *testing.T) {
	r := &blockingReader{release: make(chan struct{}), info: blackbox.DiskInfo{Free: 439, Total: 1000}}
	fakePathReader(t, r)
	t.Cleanup(func() {
		select {
		case <-r.release:
		default:
			close(r.release)
		}
	})
	b := disksEnv(t, true)
	body := `{"path":"\\\\slow\\share"}`
	for i := 0; i < 3; i++ {
		code, out := answersWithin(t, 2*time.Second, func() (int, map[string]any) { return disksCall(t, b, disksTestURL, body) })
		if code != http.StatusOK || out["state"] != "waiting" || out["type"] != "share" || out["path"] != `\\slow\share` {
			t.Fatalf("ask %d = %d %v", i, code, out)
		}
	}
	// Asking again while the read runs starts nothing: at most one outstanding read per path (the spelling does not matter).
	disksCall(t, b, disksTestURL, `{"path":"\\\\SLOW\\share\\"}`)
	deadline := time.Now().Add(2 * time.Second)
	for r.started.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if n := r.started.Load(); n != 1 {
		t.Fatalf("%d reads started for one path", n)
	}
	// A slow share is not an error and has no timeout: when Windows finally answers, the same route says so.
	close(r.release)
	out := pollPath(t, b, body, "ok")
	if out["freePercent"] != 43.9 || out["freeBytes"] != float64(439) || out["totalBytes"] != float64(1000) {
		t.Fatalf("answer = %v", out)
	}
}

func TestFID22PathTestSaysUnreachableOnlyWhenWindowsSaysSo(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		state  string
		reason string
	}{
		{"path not found", syscall.Errno(3), "unreachable", "notFound"},
		{"bad net path", syscall.Errno(53), "unreachable", "notFound"},
		{"access denied", syscall.Errno(5), "unreachable", "accessDenied"},
		{"network unavailable", syscall.Errno(1222), "unreachable", "unavailable"},
		{"not ready", syscall.Errno(21), "unreachable", "notReady"},
		{"an error that is not an answer", syscall.Errno(995), "waiting", ""},
		{"a timeout", slowTimeoutErr{}, "waiting", ""},
	} {
		r := &blockingReader{release: make(chan struct{}), err: tc.err}
		close(r.release)
		fakePathReader(t, r)
		b := disksEnv(t, true)
		const body = `{"path":"\\\\fileserver\\backups"}`
		disksCall(t, b, disksTestURL, body)
		var out map[string]any
		if tc.state == "waiting" {
			// Windows gave no answer: the read ends, and the row still says waiting, never an error.
			for deadline := time.Now().Add(2 * time.Second); r.started.Load() == 0 && time.Now().Before(deadline); {
				time.Sleep(5 * time.Millisecond)
			}
			time.Sleep(100 * time.Millisecond)
			_, out = disksCall(t, b, disksTestURL, body)
		} else {
			out = pollPath(t, b, body, tc.state)
		}
		if out["state"] != tc.state || (tc.reason != "" && out["reason"] != tc.reason) || (tc.reason == "" && out["reason"] != nil) {
			t.Errorf("%s: %v", tc.name, out)
		}
	}
}

// slowTimeoutErr is an error that is not a Windows answer.
type slowTimeoutErr struct{}

func (slowTimeoutErr) Error() string { return "i/o timeout" }

func TestFID22PathTestRefusesABadPathWithoutReading(t *testing.T) {
	r := &blockingReader{release: make(chan struct{})}
	close(r.release)
	fakePathReader(t, r)
	b := disksEnv(t, true)
	code, out := disksCall(t, b, disksTestURL, `{"path":"fileserver/backups"}`)
	if code != http.StatusUnprocessableEntity || out["reason"] != bbReasonBadDisks {
		t.Fatalf("test = %d %v", code, out)
	}
	if ps := problemsOf(t, out); len(ps) != 1 || ps[0]["field"] != "path" {
		t.Fatalf("problems = %v", ps)
	}
	time.Sleep(20 * time.Millisecond)
	if r.started.Load() != 0 {
		t.Fatal("a bad path was read")
	}
}

func TestFID22PlanWithCheckStartsReadsThatNeverWait(t *testing.T) {
	r := &blockingReader{release: make(chan struct{})}
	fakePathReader(t, r)
	t.Cleanup(func() {
		select {
		case <-r.release:
		default:
			close(r.release)
		}
	})
	b := disksEnv(t, true)
	b.pc.cfg.DiskDrives = &blackbox.DiskDrivesSettings{Mode: "recording", Shares: []string{`\\saved\one`}}
	code, plan := answersWithin(t, 2*time.Second, func() (int, map[string]any) {
		return disksCall(t, b, disksPlan, `{"mode":"recording","shares":["\\\\saved\\one","\\\\slow\\two"],"check":true}`)
	})
	if code != http.StatusOK {
		t.Fatalf("plan = %d %v", code, plan)
	}
	paths, _ := plan["paths"].([]any)
	if len(paths) != 1 {
		t.Fatalf("only the new share is read, the saved one is the recorder's: %v", plan["paths"])
	}
	if p := paths[0].(map[string]any); p["path"] != `\\slow\two` || p["state"] != "waiting" {
		t.Fatalf("path = %v", p)
	}
	if b.pc.cfg.DiskDrives == nil || len(b.pc.cfg.DiskDrives.Shares) != 1 {
		t.Fatalf("a plan with a check changed the settings: %+v", b.pc.cfg.DiskDrives)
	}
}

func TestFID22ApplyNeverStartsReads(t *testing.T) {
	r := &blockingReader{release: make(chan struct{})}
	close(r.release)
	fakePathReader(t, r)
	b := disksEnv(t, true)
	disksCall(t, b, disksPath, `{"mode":"recording","shares":["\\\\fileserver\\backups"],"check":true}`)
	time.Sleep(30 * time.Millisecond)
	if r.started.Load() != 0 {
		t.Fatal("a save read a share")
	}
}

func TestFID22DisksRoutesAnswerOnlyTheirMethods(t *testing.T) {
	b := disksEnv(t, true)
	if res := b.post(disksTestURL+"x", `{}`); res.Code != http.StatusNotFound && res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("unknown route = %d", res.Code)
	}
	if res := b.e.get(disksPlan); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET plan = %d", res.Code)
	}
	if res := b.e.get(disksTestURL); res.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET test = %d", res.Code)
	}
}

// The path Test must give the recorder's own reason for every Windows error the recorder treats as an answer (classifyDiskErr in
// internal/blackbox/diskrows.go), or a share the card calls unreachable stays "waiting" in the picker for ever (WO18-F01).
func TestFID22PathTestReasonsMatchTheRecordersTable(t *testing.T) {
	want := map[syscall.Errno]string{
		2: "notFound", 3: "notFound", 53: "notFound", 67: "notFound", 123: "notFound", 161: "notFound", 206: "notFound",
		5: "accessDenied", 65: "accessDenied", 1219: "accessDenied", 1260: "accessDenied", 1326: "accessDenied", 1909: "accessDenied",
		21: "notReady",
		51: "unavailable", 55: "unavailable", 59: "unavailable", 64: "unavailable", 1201: "unavailable", 1203: "unavailable",
		1222: "unavailable", 1231: "unavailable", 1232: "unavailable",
	}
	for no, reason := range want {
		got, definite := bbDiskReason(no)
		if !definite || got != reason {
			t.Errorf("errno %d: got %q definite=%v, want %q", int(no), got, definite, reason)
		}
	}
	for _, no := range []syscall.Errno{0, 1, 995, 1460} {
		if got, definite := bbDiskReason(no); definite {
			t.Errorf("errno %d is not an answer but gave %q", int(no), got)
		}
	}
}
