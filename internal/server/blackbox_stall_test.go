package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
	"api-audit-explorer/internal/investigate"
)

// slowRecorder answers the manifest in pieces for about 1.2 s; silent stops after the first piece.
func slowRecorder(t *testing.T, silent bool) blackbox.Location {
	t.Helper()
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/manifest" {
			_, _ = io.WriteString(w, `{"format":1}`)
			return
		}
		doc := `{"format":1,"manifest":{"format":1}}`
		for i := 0; i < len(doc); i += 3 {
			_, _ = io.WriteString(w, doc[i:min(i+3, len(doc))])
			_ = http.NewResponseController(w).Flush()
			if silent {
				<-stop
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(stop) })
	loc, err := blackbox.ParseLocation(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// A Blackbox that keeps sending is read to the end however long it takes; one that goes silent is given up (BL-814).
func TestSlowBlackboxIsReadAndASilentOneIsGivenUp(t *testing.T) {
	probe, read := bbProbeTimeout, bbReadTimeout
	bbProbeTimeout, bbReadTimeout = 600*time.Millisecond, 600*time.Millisecond
	t.Cleanup(func() { bbProbeTimeout, bbReadTimeout = probe, read })
	hub := newBlackboxHub(BlackboxDeps{})
	win := investigate.Window{Start: invT0, End: invT0.Add(time.Hour)}
	for _, silent := range []bool{false, true} {
		loc := slowRecorder(t, silent)
		hub.deps.Open = func(blackbox.Location, string) blackbox.Source { return blackbox.NewHTTPSource(loc, "k", nil) }
		if l := hub.lookAt(t.Context(), hub.open(loc, "k"), true); (l.Err != nil) != silent {
			t.Errorf("silent=%v: look gave %v", silent, l.Err)
		}
		e := bbsaved.Entry{Kind: blackbox.LocFolder, Location: `C:\Recordings\Box`}
		if _, _, _, err := hub.readSamples(t.Context(), e, win); (err != nil) != silent {
			t.Errorf("silent=%v: readSamples gave %v", silent, err)
		}
		if _, _, _, err := hub.readPacked(t.Context(), e, win); (err != nil) != silent {
			t.Errorf("silent=%v: readPacked gave %v", silent, err)
		}
		if silent {
			continue
		}
		// The facts read ends early by itself, so it keeps a total time.
		if _, _, _, err := hub.readSamplesWith(t.Context(), e, bbFactsReadOptions(), win); err == nil {
			t.Error("the facts read lost its total time")
		}
	}
}

// An answer that took longer to read than the server's write timeout is still sent.
func TestLateAnswerIsStillSent(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(500 * time.Millisecond)
		writeJSON(lateAnswer{w}, http.StatusOK, "done", 100)
	}))
	srv.Config.WriteTimeout = 200 * time.Millisecond
	srv.Start()
	defer srv.Close()
	resp, err := http.Get(srv.URL) //nolint:noctx // the test server answers at once
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if b, err := io.ReadAll(resp.Body); err != nil || string(b) != "\"done\"\n" {
		t.Fatalf("got %q, %v", b, err)
	}
}
