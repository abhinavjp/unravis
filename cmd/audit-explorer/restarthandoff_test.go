package main

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"api-audit-explorer/internal/restarthandoff"
)

var (
	handoffNow   = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	handoffToken = strings.Repeat("Zy9_", 12)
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
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func writeHandoff(t *testing.T, port int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), restarthandoff.FileName)
	if err := restarthandoff.Write(path, port, handoffToken, handoffNow, nil); err != nil {
		t.Fatal(err)
	}
	return path
}

func mintOther() (string, error) { return strings.Repeat("Qw3-", 12), nil }

func TestRestartSessionKeepsThePortAndSessionOfTheCopyBeforeTheUpdate(t *testing.T) {
	port := freePort(t)
	path := writeHandoff(t, port)
	token, l, err := restartSession(path, true, handoffNow.Add(time.Minute), loopbackListen, mintOther)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if token != handoffToken || l.Addr().(*net.TCPAddr).Port != port {
		t.Fatalf("token kept=%v port=%v want the old copy's", token == handoffToken, l.Addr())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("the record must be consumed")
	}
}

func TestRestartSessionFallsBackToANewSessionWhenTheOldPortIsTaken(t *testing.T) {
	taken, err := loopbackListen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer taken.Close()
	path := writeHandoff(t, taken.Addr().(*net.TCPAddr).Port)
	token, l, err := restartSession(path, true, handoffNow.Add(time.Minute), loopbackListen, mintOther)
	if err != nil {
		t.Fatal(err)
	}
	if l != nil {
		l.Close()
		t.Fatal("no listener may be returned when the port is taken: the caller listens on a new address")
	}
	if token == handoffToken {
		t.Fatal("a copy on a new address must not keep the old session")
	}
}

func TestRestartSessionIgnoresAnExpiredRecordAndDeletesIt(t *testing.T) {
	path := writeHandoff(t, freePort(t))
	token, l, err := restartSession(path, true, handoffNow.Add(restarthandoff.Life+time.Second), loopbackListen, mintOther)
	if err != nil || l != nil || token == handoffToken {
		t.Fatalf("an expired record must give a fresh start: token kept=%v listener=%v err=%v", token == handoffToken, l, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("an expired record must be deleted")
	}
}

func TestRestartSessionLeavesTheRecordAloneForAStartThePersonConfigured(t *testing.T) {
	path := writeHandoff(t, freePort(t))
	token, l, err := restartSession(path, false, handoffNow, loopbackListen, mintOther)
	if err != nil || l != nil || token == handoffToken {
		t.Fatalf("got token kept=%v listener=%v err=%v", token == handoffToken, l, err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("a start that is not eligible must not consume the record")
	}
}

func TestRestartSessionReportsAMintFailure(t *testing.T) {
	_, _, err := restartSession("", true, handoffNow, loopbackListen, func() (string, error) { return "", errors.New("no entropy") })
	if err == nil {
		t.Fatal("a failed mint must be an error")
	}
}

func TestRestartHandoffEligibleOnlyForAnInteractiveStartNobodyConfigured(t *testing.T) {
	none := func(string) string { return "" }
	withToken := func(k string) string {
		if k == "AUDIT_SESSION_TOKEN" {
			return handoffToken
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

func TestWithRestartHandoffWritesTheRecordBeforeTheSetupStartsAndRemovesItWhenTheStartFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), restarthandoff.FileName)
	var seenAtLaunch bool
	launch := func(string, string, string) error {
		_, err := os.Stat(path)
		seenAtLaunch = err == nil
		return nil
	}
	logf := func(string, ...any) {}
	wrapped := withRestartHandoff(launch, path, 51234, handoffToken, func() time.Time { return handoffNow }, nil, logf)
	if err := wrapped("setup.exe", "abc", "1.3.0"); err != nil {
		t.Fatal(err)
	}
	if !seenAtLaunch {
		t.Fatal("the record must exist when the setup program starts: it can restart the app at once")
	}
	rec, ok := restarthandoff.Take(path, handoffNow.Add(time.Second))
	if !ok || rec.Port != 51234 || rec.Token != handoffToken {
		t.Fatalf("record = %+v, %v", rec, ok)
	}

	failing := withRestartHandoff(func(string, string, string) error { return errors.New("blocked") }, path, 51234, handoffToken, func() time.Time { return handoffNow }, nil, logf)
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
	wrapped := withRestartHandoff(func(string, string, string) error { launched = true; return nil }, filepath.Join(t.TempDir(), restarthandoff.FileName), 0, handoffToken, func() time.Time { return handoffNow }, nil, func(string, ...any) { logged++ })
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
