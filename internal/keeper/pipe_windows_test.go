//go:build windows

package keeper

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"api-audit-explorer/internal/keeperwire"
)

func testPipeName(t *testing.T) string {
	t.Helper()
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf(`\\.\pipe\UnravisKeeperTest-%d-%s`, os.Getpid(), hex.EncodeToString(b))
}

// personOwnedPipe is the production pipe security with the test's own account named as the pipe's owner. Without it a pipe made by an
// elevated administrator is owned by the Administrators group (the default owner of an elevated token), which the keeper's dialer trusts
// by design, so the "a person's account owns it" precondition of TestRealPipe would not hold on an administrator's PC or CI runner.
func personOwnedPipe(t *testing.T, u *windows.Tokenuser) PipeListenOptions {
	t.Helper()
	sddl, err := pipeSDDL()
	if err != nil {
		t.Fatal(err)
	}
	return PipeListenOptions{SDDL: "O:" + u.User.Sid.String() + sddl}
}

// TestRealPipe runs the keeper protocol over a real named pipe owned by this test process (no service, no elevation, nothing installed).
func TestRealPipe(t *testing.T) {
	name := testPipeName(t)
	tok := windows.GetCurrentProcessToken()
	u, err := tok.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	l, err := ListenPipe(name, personOwnedPipe(t, u))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ListenPipe(name, PipeListenOptions{}); err == nil {
		t.Fatal("a second keeper on the same pipe name must fail")
	}

	// Read the pipe's real owner before anything connects (the listener's pending instance is the one handle).
	pipeOwnerSID, err := keeperwire.PipeOwner(l.(*pipeListener).pending)
	if err != nil {
		t.Fatal(err)
	}
	ownerIsPerson := !trustedPipeOwner(pipeOwnerSID, nil)

	var seen Caller
	var mu sync.Mutex
	// Sixteen callers at once below all come from this one Windows session, which the default server (8 per session) would answer
	// "busy" from the ninth on whenever they overlap. This test is about concurrency working, not about that cap, so give it room.
	s := NewServer(ServerOptions{Log: NewAuditWriter(&syncBuffer{}), MaxConns: 64, MaxPerSession: 32})
	// This process may itself be a service in session 0 (a CI runner): the keeper serves such a caller only ping and status (OPS-R4a), so let
	// the test operation through the allow-list for that case. The assertions below do not depend on it.
	var ownSession uint32
	if err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &ownSession); err != nil {
		t.Fatal(err)
	}
	if ownSession == 0 {
		systemOps["test.whoami"] = true
		t.Cleanup(func() { delete(systemOps, "test.whoami") })
	}
	s.Handle("test.whoami", classRead, 5*time.Second, func(_ context.Context, c *Call) (any, error) {
		mu.Lock()
		seen = c.Caller
		mu.Unlock()
		return c.Caller.SID, nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, l) }()

	c := NewClient(PipeDialer{Name: name})
	if err := c.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	var sid string
	if err := c.Call(context.Background(), "test.whoami", nil, &sid); err != nil {
		t.Fatal(err)
	}
	if want := u.User.Sid.String(); sid != want {
		t.Fatalf("caller SID %q, want %q", sid, want)
	}
	mu.Lock()
	if seen.PID != uint32(os.Getpid()) || seen.Name == "" {
		t.Fatalf("caller: %+v", seen)
	}
	// The session comes from the pipe itself (GetNamedPipeClientSessionId), and it is this process's own.
	if seen.Session != ownSession {
		t.Fatalf("caller session %d, want %d", seen.Session, ownSession)
	}
	mu.Unlock()

	// Many callers at once.
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- c.Ping(context.Background())
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent ping: %v", err)
		}
	}

	// This test process is not a service, so a dialer that insists on session 0 refuses it.
	var session uint32
	if err := windows.ProcessIdToSessionId(uint32(os.Getpid()), &session); err == nil && session != 0 {
		if err := NewClient(PipeDialer{Name: name, RequireSession0: true}).Ping(context.Background()); !errors.Is(err, ErrImpostor) {
			t.Fatalf("want ErrImpostor, got %v", err)
		}
	}

	// The pipe is owned by this test's own account, which a standard user also has: the production owner check refuses it, the same
	// check trusting this account accepts it. (The pipe is created with this account as its owner on purpose: an elevated administrator
	// would otherwise own it through the Administrators group, which production trusts. If Windows still did not give that owner, the
	// precondition is false and only this one assertion is skipped.)
	if ownerIsPerson {
		if err := NewClient(PipeDialer{Name: name, RequireKeeperOwner: true}).Ping(context.Background()); !errors.Is(err, ErrImpostor) {
			t.Fatalf("a pipe owned by a person's account: want ErrImpostor, got %v", err)
		}
	} else {
		t.Logf("skipped: the pipe is owned by %s, which the production check trusts (the test process is an elevated administrator)", pipeOwnerSID)
	}
	if err := NewClient(PipeDialer{Name: name, RequireKeeperOwner: true, ExtraOwners: []string{u.User.Sid.String()}}).Ping(context.Background()); err != nil {
		t.Fatalf("owner check trusting this account: %v", err)
	}
	mu.Lock()
	wantElevated := tok.IsElevated()
	if seen.Elevated != wantElevated {
		t.Fatalf("unmodified client: Elevated=%v, this process's token says %v", seen.Elevated, wantElevated)
	}
	mu.Unlock()

	// BL-751: a client whose token carries the elevation flag but runs below High integrity is not elevated. A copy of this process's
	// own token is lowered to Medium (lowering needs no privilege) and the client connects as it. On a non-elevated run the copy is
	// not elevated at all, which is the plain "non-elevated client reports Elevated=false" case.
	lowered := NewClient(mediumIntegrityDialer{inner: PipeDialer{Name: name, RequireKeeperOwner: true, ExtraOwners: []string{u.User.Sid.String()}}})
	if err := lowered.Call(context.Background(), "test.whoami", nil, &sid); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if seen.Elevated {
		t.Fatalf("a client at Medium integrity read as elevated: %+v", seen)
	}
	mu.Unlock()

	if p := NewPipeDialer(name); !p.RequireSession0 || !p.RequireKeeperOwner {
		t.Fatalf("production dialer must check session and owner: %+v", p)
	}

	if err := NewClient(PipeDialer{Name: name + "-absent"}).Ping(context.Background()); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("absent pipe: %v", err)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not stop")
	}
	if err := c.Ping(context.Background()); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("after stop: %v", err)
	}
}

// mediumIntegrityDialer connects as an impersonation copy of this process's token lowered to Medium integrity. The pipe takes the
// connecting thread's token, so the dial runs on one locked thread that reverts before it returns.
type mediumIntegrityDialer struct {
	inner PipeDialer
}

func (d mediumIntegrityDialer) Dial(ctx context.Context) (ClientConn, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var own windows.Token // GetCurrentProcessToken is a pseudo-handle that cannot be duplicated
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY, &own); err != nil {
		return nil, err
	}
	defer func() { _ = own.Close() }()
	var dup windows.Token
	if err := windows.DuplicateTokenEx(own, windows.MAXIMUM_ALLOWED, nil, windows.SecurityImpersonation, windows.TokenImpersonation, &dup); err != nil {
		return nil, err
	}
	defer func() { _ = dup.Close() }()
	sid, err := windows.StringToSid("S-1-16-8192")
	if err != nil {
		return nil, err
	}
	label := windows.Tokenmandatorylabel{Label: windows.SIDAndAttributes{Sid: sid, Attributes: windows.SE_GROUP_INTEGRITY}}
	if err := windows.SetTokenInformation(dup, windows.TokenIntegrityLevel, (*byte)(unsafe.Pointer(&label)), label.Size()); err != nil { //nolint:gosec // G103: label outlives the call
		return nil, err
	}
	if err := windows.SetThreadToken(nil, dup); err != nil {
		return nil, err
	}
	conn, derr := d.inner.Dial(ctx)
	if rerr := windows.RevertToSelf(); rerr != nil {
		// The thread is still impersonating: never hand it back to the pool.
		if conn != nil {
			_ = conn.Close()
		}
		panic("revert failed: " + rerr.Error())
	}
	return conn, derr
}
