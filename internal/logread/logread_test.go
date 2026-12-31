package logread

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, dir, name, body string) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func envWith(dirs map[Kind]string) Env {
	return Env{Dirs: dirs, Now: func() time.Time { return time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC) }}
}

func slog(i int, level, msg string) string {
	return fmt.Sprintf("time=2026-12-09T10:%02d:00+04:00 level=%s msg=%s\n", i%60, level, msg)
}

func TestTailReturnsNewestLinesOldestFirst(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	for i := 0; i < 50; i++ {
		b.WriteString(slog(i, "INFO", fmt.Sprintf("line%02d", i)))
	}
	write(t, dir, "unravis.log", b.String())
	res, err := Tail(envWith(map[Kind]string{KindApp: dir}), RouteUser, Request{Kind: KindApp, Lines: 5}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Lines) != 5 || !strings.Contains(res.Lines[0].Text, "line45") || !strings.Contains(res.Lines[4].Text, "line49") {
		t.Fatalf("lines = %+v", res.Lines)
	}
	for _, l := range res.Lines {
		if !l.Untrusted || l.Level != "info" || l.Time == "" {
			t.Fatalf("line not marked or parsed: %+v", l)
		}
	}
}

func TestPlantedSecretsNeverComeOut(t *testing.T) {
	dir := t.TempDir()
	code := "Wpiej0gqouEbKuZLDk9Xk5Szx8NkFtjG"
	body := "Open Unravis with this one-time link: http://127.0.0.1:18765/launch?c=" + code + "\n" +
		slog(1, "INFO", "login password=Hunter2SECRET") +
		slog(2, "INFO", "conn mongodb://admin:Hunter3SECRET@host/db") +
		"DB_PASSWORD=\nHunter4SECRET\n" + // the value is on the next line
		"filler\n"
	write(t, dir, "unravis.log", body)
	env := envWith(map[Kind]string{KindApp: dir})
	for _, fn := range []func() (*Result, error){
		func() (*Result, error) { return Tail(env, RouteUser, Request{Kind: KindApp}, Options{}) },
		func() (*Result, error) {
			return Search(env, RouteUser, Request{Kind: KindApp, Text: "SECRET"}, Options{})
		},
		func() (*Result, error) {
			return Search(env, RouteUser, Request{Kind: KindApp, Text: "launch"}, Options{})
		},
		func() (*Result, error) { return Tail(env, RouteUser, Request{Kind: KindApp, Lines: 2}, Options{}) }, // the key is above the window
	} {
		res, err := fn()
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(res)
		for _, secret := range []string{code, "Hunter2SECRET", "Hunter3SECRET", "Hunter4SECRET"} {
			if strings.Contains(string(raw), secret) {
				t.Fatalf("secret %q came out: %s", secret, raw)
			}
		}
	}
}

func TestCarryReachesAboveTheWindowOfALargeFile(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	for i := 0; i < 5000; i++ {
		b.WriteString(slog(i, "INFO", "filler filler filler filler filler filler filler filler"))
	}
	b.WriteString("DB_PASSWORD=\nHunter9SECRET\n")
	b.WriteString(slog(1, "INFO", "after"))
	write(t, dir, "unravis.log", b.String())
	res, err := Tail(envWith(map[Kind]string{KindApp: dir}), RouteUser, Request{Kind: KindApp, Lines: 2}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw), "Hunter9SECRET") {
		t.Fatalf("a value whose key is above the window came out: %s", raw)
	}
}

func TestHugeLineIsWithheldNotCut(t *testing.T) {
	dir := t.TempDir()
	huge := "password=" + strings.Repeat("A", MaxRawLine+10)
	write(t, dir, "unravis.log", slog(1, "INFO", "before")+huge+"\n"+slog(2, "INFO", "after"))
	res, err := Tail(envWith(map[Kind]string{KindApp: dir}), RouteUser, Request{Kind: KindApp}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw), "AAAAAAAA") {
		t.Fatalf("a part of a huge line came out")
	}
	if !strings.Contains(string(raw), "[withheld]") || !strings.Contains(string(raw), "after") {
		t.Fatalf("expected the withheld marker and the next line: %s", raw)
	}
}

func TestLongLineIsCutAfterScrubbingAndMarked(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "unravis.log", slog(1, "INFO", strings.Repeat("x", 5000)))
	res, _ := Tail(envWith(map[Kind]string{KindApp: dir}), RouteUser, Request{Kind: KindApp}, Options{})
	if len(res.Lines) != 1 || !res.Lines[0].Cut || len(res.Lines[0].Text) > MaxLineBytes+16 {
		t.Fatalf("line = %+v", res.Lines)
	}
}

func TestLevelAndTimeFiltersAndSearch(t *testing.T) {
	dir := t.TempDir()
	body := slog(1, "DEBUG", "d") + slog(2, "INFO", "i") + slog(3, "WARN", "w-needle") + slog(4, "ERROR", "e-needle") + slog(5, "INFO", "i2")
	write(t, dir, "unravis.log", body)
	env := envWith(map[Kind]string{KindApp: dir})
	res, err := Tail(env, RouteUser, Request{Kind: KindApp, Level: "warn"}, Options{})
	if err != nil || len(res.Lines) != 2 {
		t.Fatalf("warn and above: %v %+v", err, res.Lines)
	}
	since := time.Date(2026, 12, 9, 6, 3, 30, 0, time.UTC) // 10:03:30+04:00 = 06:03:30Z
	res, _ = Tail(env, RouteUser, Request{Kind: KindApp, Since: since}, Options{})
	if len(res.Lines) != 2 {
		t.Fatalf("since: %+v", res.Lines)
	}
	res, _ = Search(env, RouteUser, Request{Kind: KindApp, Text: "NEEDLE"}, Options{})
	if len(res.Lines) != 2 {
		t.Fatalf("search is case-insensitive: %+v", res.Lines)
	}
	if _, err := Search(env, RouteUser, Request{Kind: KindApp, Text: "a"}, Options{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("one-character search: %v", err)
	}
	if _, err := Search(env, RouteUser, Request{Kind: KindApp, Text: "ab\ncd"}, Options{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("line break in search: %v", err)
	}
	cdir := t.TempDir()
	write(t, cdir, "crash-20261208T130308Z-1-go.txt", "boom\n")
	if _, err := Tail(envWith(map[Kind]string{KindCrash: cdir}), RouteUser, Request{Kind: KindCrash, Level: "error"}, Options{}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("level on a log with no level must be refused, got %v", err)
	}
}

func TestRotatedFilesAreFollowedAndPickedByNumber(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "unravis.log", slog(3, "INFO", "new1")+slog(4, "INFO", "new2"))
	write(t, dir, "unravis.log.1", slog(1, "INFO", "old1")+slog(2, "INFO", "old2"))
	env := envWith(map[Kind]string{KindApp: dir})
	res, err := Tail(env, RouteUser, Request{Kind: KindApp, Lines: 3}, Options{})
	if err != nil || len(res.Lines) != 3 || !strings.Contains(res.Lines[0].Text, "old2") || res.Lines[0].File != 1 {
		t.Fatalf("%v %+v", err, res.Lines)
	}
	res, _ = Tail(env, RouteUser, Request{Kind: KindApp, File: 1, Lines: 10}, Options{})
	if len(res.Lines) != 2 || strings.Contains(res.Lines[0].Text, "new") {
		t.Fatalf("file 1: %+v", res.Lines)
	}
	if _, err := Tail(env, RouteUser, Request{Kind: KindApp, File: 7}, Options{}); !errors.Is(err, ErrNoSuchLog) {
		t.Fatalf("file out of range: %v", err)
	}
}

func TestAdminKindsDoNotExistOnTheUserRoute(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "audit.log", `{"time":"2026-12-09T10:00:00Z","sid":"S-1-5-18","op":"ping","outcome":"ok"}`+"\n")
	env := envWith(map[Kind]string{KindKeeperAudit: dir, KindOpsAudit: dir})
	for _, k := range []Kind{KindKeeperAudit, KindOpsAudit} {
		if _, err := Tail(env, RouteUser, Request{Kind: k}, Options{}); !errors.Is(err, ErrNoSuchLog) {
			t.Fatalf("%s on the user route: %v", k, err)
		}
		if _, err := ParseKind(RouteUser, string(k)); !errors.Is(err, ErrNoSuchLog) {
			t.Fatalf("ParseKind %s: %v", k, err)
		}
	}
	if _, err := ParseKind(RouteUser, "nope"); err != ErrNoSuchLog {
		t.Fatalf("unknown kind: %v", err)
	}
	for _, c := range Catalogue(RouteUser) {
		if c.AdminOnly {
			t.Fatalf("the user catalogue lists %s", c.Kind)
		}
	}
	list, err := List(env, RouteUser, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, ks := range list {
		if ks.AdminOnly {
			t.Fatalf("the user list holds %s", ks.Kind)
		}
	}
}

func keysOf(m map[string]any) []string {
	var k []string
	for key := range m {
		k = append(k, key)
	}
	sort.Strings(k)
	return k
}

func TestKeeperAuditExposureIsExactlyTheAllowList(t *testing.T) {
	dir := t.TempDir()
	line := `{"time":"2026-12-09T10:00:00Z","sid":"S-1-5-21-1-2-3-1001","name":"alice","pid":4242,"session":2,"op":"ops.read","record":"rec-secret-id","outcome":"refused","repeated":3,"reqId":"ops-abcd","reason":"check 2 image C:\\Users\\alice\\x.exe hash=abc gen=7"}` + "\n"
	write(t, dir, "audit.log", line)
	env := envWith(map[Kind]string{KindKeeperAudit: dir})
	res, err := Tail(env, RouteOps, Request{Kind: KindKeeperAudit}, Options{})
	if err != nil || len(res.Lines) != 1 {
		t.Fatalf("%v %+v", err, res)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(res.Lines[0].Text), &got); err != nil {
		t.Fatalf("not json: %q", res.Lines[0].Text)
	}
	want := []string{"caller", "op", "outcome", "reqId", "repeated", "time"}
	sort.Strings(want)
	if fmt.Sprint(keysOf(got)) != fmt.Sprint(want) {
		t.Fatalf("keys = %v, want %v", keysOf(got), want)
	}
	for _, leak := range []string{"alice", "4242", "rec-secret-id", "x.exe", "S-1-5-21", "check 2"} {
		if strings.Contains(res.Lines[0].Text, leak) {
			t.Fatalf("leaked %q: %s", leak, res.Lines[0].Text)
		}
	}
	if got["caller"] != "account" || res.Lines[0].Time == "" {
		t.Fatalf("caller/time: %v %q", got["caller"], res.Lines[0].Time)
	}
}

func TestOpsAuditExposureIsExactlyTheAllowList(t *testing.T) {
	dir := t.TempDir()
	line := `{"seq":5,"time":"2026-12-09T10:00:00Z","verb":"blackbox","args":"groups=cpu text=hunter","from":"a","to":"b","callerSid":"S-1-5-18","parentImage":"C:\\Users\\alice\\bin\\salt-minion.exe","rows":3,"bytesOut":10,"bytesRead":20,"caps":["rows"],"outcome":"ok","code":"","durationMs":9,"guard":"g","prev":"p","hash":"h"}` + "\n"
	write(t, dir, "ops-audit-20261209.jsonl", line)
	env := envWith(map[Kind]string{KindOpsAudit: dir})
	res, err := Tail(env, RouteOps, Request{Kind: KindOpsAudit}, Options{})
	if err != nil || len(res.Lines) != 1 {
		t.Fatalf("%v %+v", err, res)
	}
	var got map[string]any
	_ = json.Unmarshal([]byte(res.Lines[0].Text), &got)
	for _, banned := range []string{"args", "callerSid", "parentImage", "prev", "hash"} {
		if _, ok := got[banned]; ok {
			t.Fatalf("%s is shown: %s", banned, res.Lines[0].Text)
		}
	}
	if got["caller"] != "system" || got["parent"] != "salt-minion.exe" || strings.Contains(res.Lines[0].Text, "alice") || strings.Contains(res.Lines[0].Text, "hunter") {
		t.Fatalf("exposure = %s", res.Lines[0].Text)
	}
}

func TestStructuredLogsDropATornLastLineAndBadLines(t *testing.T) {
	dir := t.TempDir()
	good := `{"time":"2026-12-09T10:00:00Z","sid":"S-1-5-18","op":"ping","outcome":"ok"}` + "\n"
	write(t, dir, "audit.log", good+"not json at all\n"+`{"time":"2026-12-09T10:01:00Z","sid":"S-1-5-18","op":"half`)
	res, err := Tail(envWith(map[Kind]string{KindKeeperAudit: dir}), RouteOps, Request{Kind: KindKeeperAudit}, Options{})
	if err != nil || len(res.Lines) != 1 || !strings.Contains(res.Lines[0].Text, `"op":"ping"`) {
		t.Fatalf("%v %+v", err, res.Lines)
	}
}

func TestPerUserKindsAreRefusedToASystemCaller(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "unravis.log", slog(1, "INFO", "x"))
	env := envWith(map[Kind]string{KindApp: dir})
	env.CallerSystem = true
	if _, err := Tail(env, RouteOps, Request{Kind: KindApp}, Options{}); !errors.Is(err, ErrDenied) {
		t.Fatalf("got %v", err)
	}
}

func TestByteBudgetStopsTheReadAndSaysPartial(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	for i := 0; i < 20000; i++ {
		b.WriteString(slog(i, "INFO", "filler filler filler filler filler filler filler"))
	}
	write(t, dir, "unravis.log", b.String())
	res, err := Search(envWith(map[Kind]string{KindApp: dir}), RouteUser, Request{Kind: KindApp, Text: "never-there"}, Options{MaxBytesRead: 300 << 10})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Partial || len(res.Truncated) == 0 || res.Truncated[0] != CapBytesRead || res.BytesRead > 300<<10 {
		t.Fatalf("partial=%v caps=%v read=%d", res.Partial, res.Truncated, res.BytesRead)
	}
	n := 0
	res, _ = Search(envWith(map[Kind]string{KindApp: dir}), RouteUser, Request{Kind: KindApp, Text: "never-there"},
		Options{Done: func() bool { n++; return n > 2 }})
	if !res.Partial || res.Truncated[0] != CapWall {
		t.Fatalf("wall: %v %v", res.Partial, res.Truncated)
	}
}

func TestHostileFilesAreNotRead(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "crash-20261208T130308Z-1-go.pending", "RAW SECRET password=abc\n")
	write(t, dir, "crash-20261208T130308Z-1-go.dmp", "MZ")
	write(t, dir, "crash-20261208T130308Z-1-go.txt", "panic: boom\n")
	if err := os.Mkdir(filepath.Join(dir, "crash-dir.txt"), 0o750); err != nil {
		t.Fatal(err)
	}
	res, err := Tail(envWith(map[Kind]string{KindCrash: dir}), RouteUser, Request{Kind: KindCrash}, Options{})
	if err != nil || len(res.Files) != 1 || res.Files[0].Name != "crash-20261208T130308Z-1-go.txt" {
		t.Fatalf("%v %+v", err, res.Files)
	}
	raw, _ := json.Marshal(res)
	if strings.Contains(string(raw), "RAW SECRET") {
		t.Fatal("a .pending file was read")
	}
}

func TestSymlinkedLogIsNotFollowed(t *testing.T) {
	dir := t.TempDir()
	target := write(t, t.TempDir(), "elsewhere.txt", "outside the log folder\n")
	if err := os.Symlink(target, filepath.Join(dir, "unravis.log")); err != nil {
		t.Skip("cannot make a symlink here:", err)
	}
	res, err := Tail(envWith(map[Kind]string{KindApp: dir}), RouteUser, Request{Kind: KindApp}, Options{})
	if err == nil && len(res.Lines) > 0 {
		t.Fatalf("a link was followed: %+v", res.Lines)
	}
}

func TestMissingKindIsNotFoundAndNamesNothing(t *testing.T) {
	env := envWith(map[Kind]string{KindApp: filepath.Join(t.TempDir(), "nope", "deeper")})
	_, err := Tail(env, RouteUser, Request{Kind: KindApp}, Options{})
	if !errors.Is(err, ErrNotFound) || strings.ContainsAny(err.Error(), `\/`) {
		t.Fatalf("err = %v", err)
	}
}

// BL-1298: a folder that is there with nothing written yet (no crash reports) is healthy: an empty answer, not NOT_FOUND.
func TestBL1298EmptyLogFolderIsAnEmptyAnswer(t *testing.T) {
	env := envWith(map[Kind]string{KindCrash: t.TempDir()})
	res, err := Tail(env, RouteUser, Request{Kind: KindCrash}, Options{})
	if err != nil || len(res.Lines) != 0 || len(res.Files) != 0 {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
}

func TestListShowsKindsAndReadability(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "unravis.log", slog(1, "INFO", "x"))
	write(t, dir, "unravis.log.1", slog(0, "INFO", "y"))
	env := envWith(map[Kind]string{KindApp: dir, KindCrash: filepath.Join(dir, "none"), KindSetup: filepath.Join(dir, "none"), KindBlackbox: filepath.Join(dir, "none"), KindFactory: filepath.Join(dir, "none")})
	list, err := List(env, RouteUser, "")
	if err != nil || len(list) != 5 {
		t.Fatalf("%v %d", err, len(list))
	}
	if !list[0].Available || !list[0].Readable || len(list[0].Files) != 2 || list[1].Available || list[1].Reason == "" {
		t.Fatalf("list = %+v", list)
	}
	if _, err := List(env, RouteUser, KindOpsAudit); !errors.Is(err, ErrNoSuchLog) {
		t.Fatalf("admin kind listed alone on the user route: %v", err)
	}
}

func TestAFileCanBeRenamedAndDeletedWhileTheReaderHoldsIt(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("share flags are a Windows matter")
	}
	dir := t.TempDir()
	p := write(t, dir, "unravis.log", slog(1, "INFO", "x"))
	f, _, err := openShared(p, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if err := os.Rename(p, p+".1"); err != nil {
		t.Fatalf("rename while open: %v", err)
	}
	if err := os.Remove(p + ".1"); err != nil {
		t.Fatalf("delete while open: %v", err)
	}
}

func TestOptionErrorsNameTheOption(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "unravis.log", slog(1, "INFO", "x"))
	env := envWith(map[Kind]string{KindApp: dir})
	for _, req := range []Request{
		{Kind: KindApp, Lines: 501}, {Kind: KindApp, Lines: -1}, {Kind: KindApp, File: -1}, {Kind: KindApp, Text: "x"},
		{Kind: KindApp, Since: time.Now(), Until: time.Now().Add(-time.Hour)},
	} {
		if _, err := Tail(env, RouteUser, req, Options{}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%+v: %v", req, err)
		}
	}
	if _, err := ParseLevel("loud"); !errors.Is(err, ErrInvalid) {
		t.Fatal("ParseLevel accepted loud")
	}
}

func TestOutputCapKeepsNewestLinesAndSaysSo(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	for i := 0; i < 200; i++ {
		b.WriteString(slog(i, "INFO", fmt.Sprintf("row%03d-%s", i, strings.Repeat("x", 100))))
	}
	write(t, dir, "unravis.log", b.String())
	res, err := Tail(envWith(map[Kind]string{KindApp: dir}), RouteUser, Request{Kind: KindApp, Lines: 200}, Options{MaxOutBytes: 4096})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Lines) == 0 || len(res.Lines) >= 200 {
		t.Fatalf("lines = %d, want some but not all", len(res.Lines))
	}
	if !strings.Contains(res.Lines[len(res.Lines)-1].Text, "row199") {
		t.Fatalf("newest line missing: %q", res.Lines[len(res.Lines)-1].Text)
	}
	var size int64
	for _, l := range res.Lines {
		size += lineSize(l)
	}
	if size > 4096 {
		t.Fatalf("answer is %d bytes over the 4096 cap", size)
	}
	found := false
	for _, c := range res.Truncated {
		if c == CapBytesOut {
			found = true
		}
	}
	if !found {
		t.Fatalf("truncated = %v, want %s", res.Truncated, CapBytesOut)
	}
}

func TestListedFileNamesCarryNoHiddenCharacters(t *testing.T) {
	dir := t.TempDir()
	hidden := "crash-" + string(rune(0xE0049)) + string(rune(0x200B)) + "x.txt"
	write(t, dir, hidden, "boom\n")
	st, err := List(envWith(map[Kind]string{KindCrash: dir}), RouteUser, KindCrash)
	if err != nil || len(st) != 1 || len(st[0].Files) != 1 {
		t.Fatalf("list = %+v, %v", st, err)
	}
	if n := st[0].Files[0].Name; strings.ContainsRune(n, 0xE0049) || strings.ContainsRune(n, 0x200B) {
		t.Fatalf("hidden character in the shown name: %q", n)
	}
}

// WO14-F03: a read the budget refuses is not counted in bytesRead (the torn-tail look-back of a structured log used to
// count its bytes before the charge said no).
func TestRefusedTailLookBackIsNotCountedAsRead(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "audit.log", `{"time":"2026-12-09T10:00:00Z","op":"get"}`+"\n"+`{"time":"2026-12-09T10:00:01Z","op":"to`)
	s, _ := specOf(KindKeeperAudit)
	files, err := listFiles(s, dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("listFiles: %v %v", files, err)
	}
	sc := &scanner{s: s, route: RouteOps, files: files, charge: func(int64) bool { return false }}
	if err := sc.backward(0, func(scanLine) bool { return false }); err != nil {
		t.Fatal(err)
	}
	if sc.bytesRead != 0 || !sc.partial {
		t.Fatalf("bytesRead = %d, partial = %v; want 0 and true", sc.bytesRead, sc.partial)
	}
}

// BL-1024: the factory task logs are one more log, one file per task; index.json and the rotated copy are not files of it.
func TestFactoryLogIsReadablePerTask(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"factory-watchdog.log": "=== run ===\npassword=hunter2secret\nexit=0\n", "index.json": "{}", "old.log.1": "x\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	env := Env{Dirs: map[Kind]string{KindFactory: dir}}
	res, err := Tail(env, RouteUser, Request{Kind: KindFactory}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Files) != 1 || res.Files[0].Name != "factory-watchdog.log" {
		t.Fatalf("files: %+v", res.Files)
	}
	for _, l := range res.Lines {
		if strings.Contains(l.Text, "hunter2secret") {
			t.Fatalf("secret not scrubbed: %q", l.Text)
		}
	}
	if len(res.Lines) == 0 {
		t.Fatal("no lines")
	}
}
