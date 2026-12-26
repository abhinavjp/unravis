//go:build windows

package main

import (
	"errors"
	"testing"
	"time"

	"golang.org/x/sys/windows/svc"

	"api-audit-explorer/internal/datadir"
	"api-audit-explorer/internal/keeper"
)

// BL-1552: setup takes "running" as success, so a keeper that cannot open its pipe must end with an error without ever saying it,
// and one that is still opening must not say it yet.
func TestBL1552KeeperServiceSaysRunningOnlyWhenItAnswers(t *testing.T) {
	for _, broken := range []bool{true, false} {
		dir := t.TempDir()
		opening, open := make(chan struct{}), make(chan struct{})
		d := testDeps(nil)
		d.getenv = func(k string) string {
			if k == datadir.EnvKeeperDir {
				return dir
			}
			return ""
		}
		d.listen = func(string) (keeper.Listener, error) {
			close(opening)
			<-open
			if broken {
				return nil, errors.New("the pipe name is taken")
			}
			return keeper.NewMemoryListener(), nil
		}
		req, status := make(chan svc.ChangeRequest), make(chan svc.Status, 8)
		code := make(chan uint32, 1)
		go func() { _, c := (&handler{d: d}).Execute(nil, req, status); code <- c }()
		if st := <-status; st.State != svc.StartPending {
			t.Fatalf("first state %v", st.State)
		}
		<-opening
		select {
		case st := <-status:
			t.Fatalf("state %v before the pipe is open", st.State)
		case <-time.After(200 * time.Millisecond):
		}
		close(open)
		if !broken {
			if st := <-status; st.State != svc.Running || st.Accepts&svc.AcceptStop == 0 {
				t.Fatalf("state after opening: %+v", st)
			}
			req <- svc.ChangeRequest{Cmd: svc.Stop}
			if st := <-status; st.State != svc.StopPending {
				t.Fatalf("state after stop: %v", st.State)
			}
		}
		select {
		case c := <-code:
			if (c != 0) != broken {
				t.Fatalf("broken=%v: exit code %d", broken, c)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("the service did not end")
		}
		if broken && len(status) != 0 {
			t.Fatalf("a broken keeper said %v", (<-status).State)
		}
	}
}
