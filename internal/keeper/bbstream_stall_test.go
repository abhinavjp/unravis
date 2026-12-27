package keeper

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"api-audit-explorer/internal/bbsaved"
	"api-audit-explorer/internal/blackbox"
)

// A recording that keeps arriving through the keeper is not cut by the operation's time, and one that goes silent still ends (BL-814).
func TestSlowStreamThroughTheKeeperIsNotCut(t *testing.T) {
	was := blackbox.StallTimeout
	blackbox.StallTimeout = time.Second
	t.Cleanup(func() { blackbox.StallTimeout = was })
	const pieces = 15
	for _, silent := range []bool{false, true} {
		h := newHarness(t, nil)
		h.server.HandleStream(OpBBHTTP, classBlob, 700*time.Millisecond, h.backend.bbHTTP)
		stop := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			for range pieces {
				_, _ = io.WriteString(w, "x")
				_ = http.NewResponseController(w).Flush()
				if silent {
					<-stop
					return
				}
				time.Sleep(100 * time.Millisecond)
			}
		}))
		h.backend.HTTP = srv.Client()
		loc, err := blackbox.ParseLocation(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		bb := NewBBStore(h.client)
		e, err := bb.Add(bbsaved.AddInput{Name: "Box", Location: loc, Key: bbSecret})
		if err != nil {
			t.Fatal(err)
		}
		rc, err := bb.KeyedSource(e.ID, loc).OpenFile(context.Background(), bbFile)
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(rc)
		_ = rc.Close()
		close(stop)
		srv.Close()
		if silent && err == nil {
			t.Error("a silent recorder was not given up")
		}
		if !silent && (err != nil || len(got) != pieces) {
			t.Errorf("a slow stream was cut: %d of %d bytes, %v", len(got), pieces, err)
		}
	}
}

// Both ends of the keeper connection give each piece its own time, and a side that stops ends it.
func TestStreamPiecesHaveTheirOwnTime(t *testing.T) {
	a, b := net.Pipe()
	defer func() { _ = a.Close(); _ = b.Close() }()
	_ = b.SetDeadline(time.Now().Add(200 * time.Millisecond)) // the old total for the whole stream
	go func() {
		for range 5 {
			time.Sleep(100 * time.Millisecond)
			_ = WriteFrame(a, []byte{chunkData, 'x'})
		}
	}()
	s := &streamReader{conn: b, stop: func() {}, ctx: context.Background(), idle: 500 * time.Millisecond}
	got, err := io.ReadAll(s)
	var ne net.Error
	if len(got) != 5 || !errors.As(err, &ne) || !ne.Timeout() {
		t.Fatalf("got %d pieces, then %v; want 5, then a time limit once nothing comes", len(got), err)
	}
}
