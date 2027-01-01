package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/restarthandoff"
	"api-audit-explorer/internal/server"
	"api-audit-explorer/internal/sessionproof"
)

var (
	handoffNow    = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	handoffSecret = strings.Repeat("Zy9_", 12)
)

func loopbackListen(port int) (net.Listener, error) {
	return net.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := loopbackListen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

func writeHandoff(t *testing.T, port int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), restarthandoff.FileName)
	if err := restarthandoff.Write(path, port, handoffSecret, handoffNow, nil); err != nil {
		t.Fatal(err)
	}
	return path
}

// noWait is the sleep between listen tries in tests: it does not sleep.
func noWait(time.Duration) {}

func TestRestartAddressKeepsThePortAndSecretOfTheCopyBeforeTheUpdate(t *testing.T) {
	port := freePort(t)
	path := writeHandoff(t, port)
	secret, l := restartAddress(path, true, handoffNow.Add(time.Minute), loopbackListen, noWait)
	defer func() { _ = l.Close() }()
	if secret != handoffSecret || l.Addr().(*net.TCPAddr).Port != port {
		t.Fatalf("secret given=%v port=%v want the old copy's", secret != "", l.Addr())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the record must be consumed")
	}
}

func TestRestartAddressGivesNothingWhenTheOldPortIsTaken(t *testing.T) {
	taken, err := loopbackListen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = taken.Close() }()
	path := writeHandoff(t, taken.Addr().(*net.TCPAddr).Port)
	secret, l := restartAddress(path, true, handoffNow.Add(time.Minute), loopbackListen, noWait)
	if l != nil {
		_ = l.Close()
		t.Fatal("no listener may be returned when the port is taken: the caller listens on a new address")
	}
	if secret != "" {
		t.Fatal("a copy on a new address must not let old pages in: the program on the old port could relay them")
	}
}

func TestRestartAddressIgnoresAnExpiredRecordAndDeletesIt(t *testing.T) {
	path := writeHandoff(t, freePort(t))
	secret, l := restartAddress(path, true, handoffNow.Add(restarthandoff.Life+time.Second), loopbackListen, noWait)
	if l != nil || secret != "" {
		t.Fatalf("an expired record must give a fresh start: secret given=%v listener=%v", secret != "", l)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("an expired record must be deleted")
	}
}

func TestRestartAddressLeavesTheRecordAloneForAStartThePersonConfigured(t *testing.T) {
	path := writeHandoff(t, freePort(t))
	secret, l := restartAddress(path, false, handoffNow, loopbackListen, noWait)
	if l != nil || secret != "" {
		t.Fatalf("got secret given=%v listener=%v", secret != "", l)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("a start that is not eligible must not consume the record")
	}
}

func TestRestartAddressDeletesAnExpiredRecordEvenWhenTheStartIsNotEligible(t *testing.T) {
	path := writeHandoff(t, freePort(t))
	secret, l := restartAddress(path, false, handoffNow.Add(restarthandoff.Life+time.Second), loopbackListen, noWait)
	if l != nil || secret != "" {
		t.Fatalf("got secret given=%v listener=%v", secret != "", l)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("an expired record must be deleted even when this start is not eligible")
	}
}

func TestRestartAddressKeepsAStillValidRecordWhenTheStartIsNotEligible(t *testing.T) {
	path := writeHandoff(t, freePort(t))
	restartAddress(path, false, handoffNow.Add(time.Minute), loopbackListen, noWait)
	if _, err := os.Stat(path); err != nil {
		t.Fatal("a still-valid record must stay for the copy that can use it")
	}
}

func TestRestartHandoffEligibleOnlyForAnInteractiveStartNobodyConfigured(t *testing.T) {
	none := func(string) string { return "" }
	withToken := func(k string) string {
		if k == "AUDIT_SESSION_TOKEN" {
			return handoffSecret
		}
		return ""
	}
	cases := []struct {
		name        string
		f           runFlags
		interactive bool
		getenv      func(string) string
		want        bool
	}{
		{"plain interactive start", runFlags{port: defaultPort}, true, none, true},
		{"not interactive (no-browser, pipe)", runFlags{port: defaultPort}, false, none, false},
		{"demo", runFlags{port: defaultPort, demo: true}, true, none, false},
		{"token chosen", runFlags{port: defaultPort}, true, withToken, false},
		{"port chosen", runFlags{port: 8123, portSet: true}, true, none, false},
		{"port 0 chosen", runFlags{port: 0, portSet: true}, true, none, false},
	}
	for _, c := range cases {
		if got := restartHandoffEligible(c.f, c.interactive, c.getenv); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func testDeps(logf func(string, ...any), after func(time.Duration, func())) handoffDeps {
	return handoffDeps{now: func() time.Time { return handoffNow }, logf: logf, after: after}
}

func TestWithRestartHandoffWritesTheRecordBeforeTheSetupStartsAndRemovesItWhenTheStartFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), restarthandoff.FileName)
	var seenAtLaunch bool
	launch := func(string, string, string) error {
		_, err := os.Stat(path)
		seenAtLaunch = err == nil
		return nil
	}
	logf := func(string, ...any) {}
	wrapped := withRestartHandoff(launch, path, 51234, handoffSecret, testDeps(logf, nil))
	if err := wrapped("setup.exe", "abc", "1.3.0"); err != nil {
		t.Fatal(err)
	}
	if !seenAtLaunch {
		t.Fatal("the record must exist when the setup program starts: it can restart the app at once")
	}
	rec, ok := restarthandoff.Take(path, handoffNow.Add(time.Second))
	if !ok || rec.Port != 51234 || rec.Secret != handoffSecret {
		t.Fatalf("record = %+v, %v", rec, ok)
	}

	failing := withRestartHandoff(func(string, string, string) error { return errors.New("blocked") }, path, 51234, handoffSecret, testDeps(logf, nil))
	if err := failing("setup.exe", "abc", "1.3.0"); err == nil {
		t.Fatal("the launch error must come through")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("a setup that did not start must leave no record behind")
	}
}

func TestWithRestartHandoffStillLaunchesWhenTheRecordCannotBeWritten(t *testing.T) {
	var logged int
	launched := false
	wrapped := withRestartHandoff(func(string, string, string) error { launched = true; return nil }, filepath.Join(t.TempDir(), restarthandoff.FileName), 0, handoffSecret, testDeps(func(string, ...any) { logged++ }, nil))
	if err := wrapped("setup.exe", "abc", "1.3.0"); err != nil || !launched {
		t.Fatalf("launched=%v err=%v: an update must not fail because the address could not be kept", launched, err)
	}
	if logged != 1 {
		t.Fatalf("logged %d lines, want 1", logged)
	}
}

func TestOpenUnlessReturnedOpensNoSecondPageWhenTheOldPageComesBack(t *testing.T) {
	returned := make(chan struct{})
	grace := make(chan time.Time, 1)
	opened := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		openUnlessReturned(context.Background(), returned, grace, func() { opened <- struct{}{} })
		close(done)
	}()
	close(returned)
	<-done
	grace <- time.Now()
	select {
	case <-opened:
		t.Fatal("a page opened although the old page came back")
	default:
	}
}

func TestOpenUnlessReturnedOpensOnePageWhenNoOldPageComesBack(t *testing.T) {
	grace := make(chan time.Time, 1)
	grace <- time.Now()
	opens := 0
	openUnlessReturned(context.Background(), make(chan struct{}), grace, func() { opens++ })
	if opens != 1 {
		t.Fatalf("opened %d times, want 1", opens)
	}
}

func TestOpenUnlessReturnedPrefersTheReturnedPageWhenBothAreReady(t *testing.T) {
	returned := make(chan struct{})
	close(returned)
	grace := make(chan time.Time, 1)
	grace <- time.Now()
	for i := 0; i < 50; i++ {
		openUnlessReturned(context.Background(), returned, grace, func() { t.Fatal("opened although the page had returned") })
		select {
		case grace <- time.Now():
		default: // a refused open leaves the tick unread
		}
	}
}

func TestOpenUnlessReturnedOpensNothingWhenTheAppIsShuttingDown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	grace := make(chan time.Time, 1)
	grace <- time.Now()
	for i := 0; i < 50; i++ {
		openUnlessReturned(ctx, make(chan struct{}), grace, func() { t.Fatal("opened during shutdown") })
		select {
		case grace <- time.Now():
		default: // a refused open leaves the tick unread
		}
	}
}

func TestWithRestartHandoffRemovesAStaleRecordWhenTheNewOneCannotBeWritten(t *testing.T) {
	path := writeHandoff(t, 40000)
	launched := false
	wrapped := withRestartHandoff(func(string, string, string) error { launched = true; return nil }, path, 0, handoffSecret, testDeps(func(string, ...any) {}, nil))
	if err := wrapped("setup.exe", "abc", "1.3.0"); err != nil || !launched {
		t.Fatalf("launched=%v err=%v", launched, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("an older record must not stay for the new copy to adopt when this one could not be written")
	}
}

func TestWithRestartHandoffClearsTheRecordOnceItsLifeIsOverAndTheAppIsStillRunning(t *testing.T) {
	path := filepath.Join(t.TempDir(), restarthandoff.FileName)
	clock := handoffNow
	var delay time.Duration
	var cleanup func()
	deps := testDeps(func(string, ...any) {}, func(d time.Duration, fn func()) { delay, cleanup = d, fn })
	deps.now = func() time.Time { return clock }
	wrapped := withRestartHandoff(func(string, string, string) error { return nil }, path, 51234, handoffSecret, deps)
	if err := wrapped("setup.exe", "abc", "1.3.0"); err != nil {
		t.Fatal(err)
	}
	if delay <= restarthandoff.Life || cleanup == nil {
		t.Fatalf("the cleanup must wait out the record's life: delay=%v", delay)
	}
	cleanup() // too early: the setup may still be working
	if _, err := os.Stat(path); err != nil {
		t.Fatal("a record still in its life must stay")
	}
	clock = handoffNow.Add(delay) // the setup was cancelled: this app is still running when the cleanup fires
	cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("a record left by a cancelled setup must be gone after its life")
	}
}

func TestRestartAddressWaitsAFewSecondsForTheOldPortBeforeStartingOnANewOne(t *testing.T) {
	path := writeHandoff(t, 51999)
	var tries int
	var waited time.Duration
	secret, l := restartAddress(path, true, handoffNow.Add(time.Second),
		func(int) (net.Listener, error) { tries++; return nil, errors.New("address already in use") },
		func(d time.Duration) { waited += d })
	if l != nil || secret != "" {
		t.Fatalf("secret given=%v listener=%v", secret != "", l)
	}
	if waited < 3*time.Second || waited > 5*time.Second {
		t.Fatalf("waited %v, want about 3 to 5 seconds", waited)
	}
	if tries < 2 {
		t.Fatalf("listened %d times: a taken port must be asked for again", tries)
	}
}

func TestRestartAddressKeepsTheAddressWhenTheOldPortFreesUpAfterAFewTries(t *testing.T) {
	port := freePort(t)
	path := writeHandoff(t, port)
	var tries int
	listen := func(p int) (net.Listener, error) {
		tries++
		if tries < 4 {
			return nil, errors.New("only one usage of each socket address is normally permitted")
		}
		return loopbackListen(p)
	}
	secret, l := restartAddress(path, true, handoffNow.Add(time.Second), listen, noWait)
	if l == nil {
		t.Fatalf("no listener")
	}
	defer func() { _ = l.Close() }()
	if secret != handoffSecret || tries != 4 {
		t.Fatalf("secret given=%v tries=%d", secret != "", tries)
	}
}

func TestPipeModeIsNeverInteractiveSoItNeverWritesOrTakesARecord(t *testing.T) {
	cases := []struct {
		name string
		f    runFlags
		goos string
		want bool
	}{
		{"plain Windows start", runFlags{port: defaultPort}, "windows", true},
		{"background start still has the tray", runFlags{port: defaultPort, background: true}, "windows", true},
		{"pipe server", runFlags{port: defaultPort, pipeServer: true}, "windows", false},
		{"pipe server with loopback", runFlags{port: defaultPort, pipeServer: true, loopback: true}, "windows", false},
		{"pipe only", runFlags{port: defaultPort, pipeOnly: true}, "windows", false},
		{"no browser", runFlags{port: defaultPort, noBrowser: true}, "windows", false},
		{"not Windows", runFlags{port: defaultPort}, "linux", false},
	}
	main, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(main), `interactive := !f.noBrowser && hostOS == "windows" && !pipeMode`) {
		t.Error("main.go interactive rule drifted from startIsInteractive")
	}
	for _, c := range cases {
		got := startIsInteractive(c.f, c.goos)
		if got != c.want {
			t.Errorf("%s: interactive=%v, want %v", c.name, got, c.want)
		}
		if got && !restartHandoffEligible(c.f, got, func(string) string { return "" }) && c.name == "plain Windows start" {
			t.Errorf("%s: should be eligible", c.name)
		}
		if !got && restartHandoffEligible(c.f, got, func(string) string { return "" }) {
			t.Errorf("%s: a start that is not interactive must not be eligible", c.name)
		}
	}
}

func TestTheLaunchCodeOutlivesTheWaitForTheOldPageAndTheFallbackLink(t *testing.T) {
	if got := launchCodeLife(true, true); got < restartReturnGrace+restartListenWait+time.Minute {
		t.Fatalf("after an update restart the code lives %v, which is too short for the wait plus a printed link", got)
	}
	if launchCodeLife(true, false) != launchCodeLifeBrowser {
		t.Fatal("an ordinary start keeps the short life: the browser opens at once")
	}
	if launchCodeLife(false, false) != launchCodeLifeManual {
		t.Fatal("a printed link keeps the long life")
	}
}

func TestARestartPageThatCannotBeOpenedStillPrintsTheLinkToTheConsoleButNeverToTheLog(t *testing.T) {
	lines := startupLines("http://127.0.0.1:8765", "one-time-code-123", launchCodeLifeManual, false, false)
	var console, log bytes.Buffer
	openRestartPage(func() error { return errors.New("no browser") }, lines, &console, func(s string) { log.WriteString(s + "\n") })
	if !strings.Contains(console.String(), "one-time-code-123") {
		t.Fatalf("the console must carry the link: %q", console.String())
	}
	if strings.Contains(log.String(), "one-time-code-123") || !strings.Contains(log.String(), "could not open your browser") {
		t.Fatalf("the log gets a note and never a working code: %q", log.String())
	}
	console.Reset()
	log.Reset()
	openRestartPage(func() error { return nil }, lines, &console, func(s string) { log.WriteString(s) })
	if console.Len() != 0 || log.Len() != 0 {
		t.Fatalf("a page that opened prints nothing: console=%q log=%q", console.String(), log.String())
	}
}

// The High finding of the security review: a program that had the freed port may know the old session token. The new copy must not know it.
func TestEveryCopyMakesItsOwnSessionWhateverTheRecordHolds(t *testing.T) {
	main, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(main)
	if strings.Count(src, "token, err := sessionToken(getenv)") != 1 || strings.Contains(src, "token = ") {
		t.Error("the session token of a start must come from sessionToken and nowhere else")
	}
	if !strings.Contains(src, "restartHandoffPath(getenv), listenerPort(listener), returnSecret, deps)") {
		t.Error("the record must carry the return secret, never the session token")
	}
	a, err1 := newReturnSecret()
	b, err2 := newReturnSecret()
	if err1 != nil || err2 != nil || a == b || len(a) < 32 {
		t.Fatal("each copy has a return secret of its own")
	}
}

// The app is never served on the address of the copy before the update: a program that had it for a moment may have left a service worker,
// cached files or open connections there.
func TestTheOldAddressOnlySendsThePageOn(t *testing.T) {
	l, err := loopbackListen(0)
	if err != nil {
		t.Fatal(err)
	}
	app := server.New(nil, nil, handoffSecret, true, server.WithReturningPages(handoffSecret, time.Now().Add(time.Minute), nil))
	stop := serveOldAddress(l, app, 49999, time.Minute)
	base := "http://" + l.Addr().String()
	for _, path := range []string{"/", "/launch?c=x", "/api/version", "/assets/index.js"} {
		res, err := http.Get(base + path) //nolint:noctx,gosec // a loopback test server
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusNotFound || !strings.Contains(res.Header.Get("Clear-Site-Data"), "storage") {
			t.Errorf("%s: %d %q", path, res.StatusCode, res.Header.Get("Clear-Site-Data"))
		}
	}
	nonce := strings.Repeat("ab", 32)
	port := l.Addr().(*net.TCPAddr).Port
	res, err := http.Post(base+"/api/ui/returned", "application/json", strings.NewReader(`{"nonce":"`+nonce+`","proof":"`+sessionproof.ReturnClientProof(handoffSecret, port, nonce)+`"}`)) //nolint:noctx,gosec // a loopback test server
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("a page with the secret got %d", res.StatusCode)
	}
	stop()
	again, err := loopbackListen(port)
	if err != nil {
		t.Fatalf("the old address must be given up: %v", err)
	}
	_ = again.Close()

	main, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(main), "listener = handoffListener") || !strings.Contains(string(main), "defer serveOldAddress(handoffListener, served, listenerPort(listener), restartReturnLife)()") {
		t.Error("the app must listen on a port of its own and use the old one only to send pages on")
	}
}
