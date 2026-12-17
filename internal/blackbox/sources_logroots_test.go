package blackbox

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"
)

func TestMergeLogRoots(t *testing.T) {
	cases := []struct {
		name       string
		conf, find []string
		want       []string
	}{
		{"adds a new folder", []string{`C:\a`}, []string{`E:\Logs\B\W3SVC2`}, []string{`C:\a`, `E:\Logs\B\W3SVC2`}},                                          // winok: pure string logic and an in-memory fake machine, no real path is touched
		{"same folder, other case and slash", []string{`C:\Logs\`}, []string{`c:\logs`}, []string{`C:\Logs\`}},                                               // winok: pure string logic and an in-memory fake machine, no real path is touched
		{"below a configured root", []string{`C:\inetpub\logs\LogFiles`}, []string{`C:\inetpub\logs\LogFiles\W3SVC1`}, []string{`C:\inetpub\logs\LogFiles`}}, // winok: pure string logic and an in-memory fake machine, no real path is touched
		{"a longer name is not below", []string{`C:\Logs`}, []string{`C:\Logs2\W3SVC1`}, []string{`C:\Logs`, `C:\Logs2\W3SVC1`}},                             // winok: pure string logic and an in-memory fake machine, no real path is touched
		{"blank skipped, repeated found added once", nil, []string{"", `D:\x`, `D:\X`}, []string{`D:\x`}},
	}
	for _, c := range cases {
		got := MergeLogRoots(c.conf, c.find)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestMergeLogRootsCapAndNoMutation(t *testing.T) {
	conf := make([]string, 0, maxLogPaths+5)
	for i := 0; i < maxLogPaths-1; i++ {
		conf = append(conf, fmt.Sprintf(`C:\c%d`, i))
	}
	got := MergeLogRoots(conf, []string{`E:\one`, `E:\two`, `E:\three`}) // winok: pure string logic and an in-memory fake machine, no real path is touched
	if len(got) != maxLogPaths || got[len(got)-1] != `E:\one` {          // winok: pure string logic and an in-memory fake machine, no real path is touched
		t.Fatalf("cap: %d %v", len(got), got[len(got)-3:])
	}
	if len(conf) != maxLogPaths-1 || conf[:cap(conf)][maxLogPaths-1] != "" {
		t.Fatalf("configured slice was touched")
	}
}

func TestKeeperLogRootsIISOnly(t *testing.T) {
	m := newMachine()
	m.iis(iisXML(``, `<site name="A" id="1"/><site name="B" id="2"><logFile directory="E:\Logs\B"/></site><site name="C" id="3"/>`, ``)) // winok: pure string logic and an in-memory fake machine, no real path is touched
	m.addDir(`C:\inetpub\logs\LogFiles\W3SVC1`, fFile("u_ex1.log", 1, 1))                                                                // winok: pure string logic and an in-memory fake machine, no real path is touched
	m.addDir(`E:\Logs\B\W3SVC2`, fFile("u_ex2.log", 1, 1))                                                                               // winok: pure string logic and an in-memory fake machine, no real path is touched
	// Site 3's folder is missing; HTTPERR exists but is not an IIS site.
	m.addDir(`C:\Windows\System32\LogFiles\HTTPERR`, fFile("httperr1.log", 1, 1))                                                             // winok: pure string logic and an in-memory fake machine, no real path is touched
	k := NewSourcesKeeper(t.TempDir(), Config{Folder: `D:\UnravisBlackbox`}, m.env(), "HOST1", "1", func() time.Time { return testNow }, nil) // winok: pure string logic and an in-memory fake machine, no real path is touched
	if got := k.LogRoots(); got != nil {
		t.Fatalf("before the first look: %v", got)
	}
	k.Refresh()
	want := []string{`C:\inetpub\logs\LogFiles\W3SVC1`, `E:\Logs\B\W3SVC2`} // winok: pure string logic and an in-memory fake machine, no real path is touched
	if got := k.LogRoots(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// SWP-1129-1 review: the logs walk now calls ExtraLogRoots (SourcesKeeper.LogRoots) on its own goroutine while the
// keeper refreshes on another. The keeper publishes a whole new document under its lock and LogRoots builds a new
// slice, so the two never share memory being written. This drives the real path (Recorder.Tick starts the walk,
// the walk calls logRoots and MergeLogRoots and then LogRoots) against concurrent Refresh calls; run it under -race.
// The scan is stubbed so the fake machine's folders are never opened on the real disk.
func TestKeeperLogRootsIsSafeFromTheWalkGoroutine(t *testing.T) {
	m := newMachine()
	m.iis(iisXML(``, `<site name="A" id="1"/><site name="B" id="2"><logFile directory="E:\Logs\B"/></site>`, ``))                             // winok: pure string logic and an in-memory fake machine, no real path is touched
	m.addDir(`C:\inetpub\logs\LogFiles\W3SVC1`, fFile("u_ex1.log", 1, 1))                                                                     // winok: pure string logic and an in-memory fake machine, no real path is touched
	m.addDir(`E:\Logs\B\W3SVC2`, fFile("u_ex2.log", 1, 1))                                                                                    // winok: pure string logic and an in-memory fake machine, no real path is touched
	k := NewSourcesKeeper(t.TempDir(), Config{Folder: `D:\UnravisBlackbox`}, m.env(), "HOST1", "1", func() time.Time { return testNow }, nil) // winok: pure string logic and an in-memory fake machine, no real path is touched

	conf := t.TempDir()
	g := newRig(t, func(c *Config) { c.Record.LogsCatalogue = true; c.LogPaths = []string{conf} })
	g.r.o.ExtraLogRoots = k.LogRoots
	var mu sync.Mutex
	var last []string
	g.r.walk.scan = func(roots []string, _ <-chan struct{}) ([]LogEntry, LogScanStatus, bool) {
		mu.Lock()
		last = roots
		mu.Unlock()
		return nil, LogScanStatus{}, true
	}
	t.Cleanup(func() {
		g.r.walk.close()
		if !g.r.walk.idle(30 * time.Second) {
			t.Error("a logs walk was left running")
		}
	})

	refreshed := make(chan struct{})
	go func() {
		defer close(refreshed)
		for i := 0; i < 50; i++ {
			k.Refresh()
		}
	}()
	walks := 0
	for done := false; !done; {
		select {
		case <-refreshed:
			done = true
		default:
		}
		g.tick(5 * time.Minute) // due every time: starts a walk that reads the keeper's roots
		if !g.r.walk.idle(30 * time.Second) {
			t.Fatal("a logs walk never finished")
		}
		walks++
	}
	if _, _, seq := g.r.walk.snapshot(); seq != uint64(walks) {
		t.Fatalf("completed walks %d, want %d", seq, walks)
	}
	// After the last refresh the walk reads the configured folder plus both IIS folders.
	g.tick(5 * time.Minute)
	if !g.r.walk.idle(30 * time.Second) {
		t.Fatal("the last logs walk never finished")
	}
	mu.Lock()
	got := last
	mu.Unlock()
	want := []string{conf, `C:\inetpub\logs\LogFiles\W3SVC1`, `E:\Logs\B\W3SVC2`} // winok: pure string logic and an in-memory fake machine, no real path is touched
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the walk read %v, want %v", got, want)
	}
}
