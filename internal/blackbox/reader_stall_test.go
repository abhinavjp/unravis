package blackbox

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func shortStall(t *testing.T, d time.Duration) {
	t.Helper()
	was := StallTimeout
	StallTimeout = d
	t.Cleanup(func() { StallTimeout = was })
}

// A file that keeps arriving, slower in total than the stall limit, is read in full (BL-814).
func TestSlowButMovingReadIsNotCut(t *testing.T) {
	shortStall(t, 500*time.Millisecond)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		f, ok := w.(http.Flusher)
		if !ok {
			return
		}
		for range 8 {
			_, _ = w.Write([]byte("x"))
			f.Flush()
			time.Sleep(100 * time.Millisecond)
		}
	}))
	defer srv.Close()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := DoGuarded(&http.Client{}, req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil || len(b) != 8 {
		t.Fatalf("got %d bytes, err %v", len(b), err)
	}
}

// A recorder that stops sending is still given up on, before and after the headers.
func TestSilentRecorderIsGivenUp(t *testing.T) {
	shortStall(t, 200*time.Millisecond)
	for _, headersFirst := range []bool{false, true} {
		release := make(chan struct{})
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if f, ok := w.(http.Flusher); ok && headersFirst {
				_, _ = w.Write([]byte("x"))
				f.Flush()
			}
			<-release
		}))
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, srv.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := DoGuarded(&http.Client{}, req)
		if err == nil {
			_, err = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
		}
		close(release)
		srv.Close()
		if err == nil || !errors.Is(err, ErrStalled) {
			t.Fatalf("headersFirst=%v: want a stall, got %v", headersFirst, err)
		}
	}
}
