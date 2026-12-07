//go:build windows

package blackbox

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// dialTestPipe opens the pipe the way the helper does.
func dialTestPipe(name string) (windows.Handle, error) {
	namep, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return 0, err
	}
	return windows.CreateFile(namep, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
}

func readAllHandle(h windows.Handle) string {
	f := os.NewFile(uintptr(h), "pipe")
	b, _ := io.ReadAll(f)
	_ = f.Close()
	return string(b)
}

func TestRealHandoverPipeServesTheRightProcessOnceAndIsGoneAfterwards(t *testing.T) {
	p, err := newHandoverPipe(hoTestNonce, HandoverLogin{Kind: HandoverRedis, Password: hoTestSecret})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if !handoverNameOK(p.Name()) {
		t.Fatalf("name %q", p.Name())
	}
	done := make(chan error, 1)
	go func() { done <- p.Serve(t.Context(), uint32(os.Getpid())) }()
	h, err := dialTestPipe(p.Name())
	for i := 0; err != nil && errors.Is(err, windows.ERROR_PIPE_BUSY) && i < 100; i++ {
		time.Sleep(20 * time.Millisecond)
		h, err = dialTestPipe(p.Name())
	}
	if err != nil {
		t.Fatal(err)
	}
	var n uint32
	if err := windows.WriteFile(h, []byte(hoTestNonce+"\n"), &n, nil); err != nil {
		t.Fatal(err)
	}
	if got := readAllHandle(h); !strings.Contains(got, hoTestSecret) {
		t.Fatalf("the client read %q", got)
	}
	if err := <-done; err != nil || !p.Delivered() {
		t.Fatalf("serve: %v delivered %v", err, p.Delivered())
	}
	if h2, err := dialTestPipe(p.Name()); err == nil {
		_ = windows.CloseHandle(h2)
		t.Error("the pipe could be opened a second time")
	}
}

func TestRealHandoverPipeWritesNothingToAWrongProcessOrAWrongWord(t *testing.T) {
	p, err := newHandoverPipe(hoTestNonce, HandoverLogin{Kind: HandoverRedis, Password: hoTestSecret})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 700*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- p.Serve(ctx, uint32(os.Getpid())+1) }() // not this process
	h, err := dialTestPipe(p.Name())
	if err != nil {
		t.Fatal(err)
	}
	var n uint32
	_ = windows.WriteFile(h, []byte(hoTestNonce+"\n"), &n, nil)
	if got := readAllHandle(h); got != "" {
		t.Errorf("a process that is not the helper was sent %q", got)
	}
	if err := <-done; err == nil || p.Delivered() {
		t.Errorf("serve %v delivered %v", err, p.Delivered())
	}

	q, err := newHandoverPipe(hoTestNonce, HandoverLogin{Kind: HandoverRedis, Password: hoTestSecret})
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	done = make(chan error, 1)
	go func() { done <- q.Serve(t.Context(), uint32(os.Getpid())) }()
	h, err = dialTestPipe(q.Name())
	if err != nil {
		t.Fatal(err)
	}
	_ = windows.WriteFile(h, []byte(strings.Repeat("0", 32)+"\n"), &n, nil)
	if got := readAllHandle(h); got != "" {
		t.Errorf("a wrong word was answered with %q", got)
	}
	if err := <-done; err == nil || q.Delivered() {
		t.Errorf("serve %v delivered %v", err, q.Delivered())
	}
}

func TestRealHandoverPipeNamesAreRandomAndTheAccessListIsTheThreeAccounts(t *testing.T) {
	a, err := newHandoverPipe(hoTestNonce, HandoverLogin{Kind: HandoverRedis, Password: "x"})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := newHandoverPipe(hoTestNonce, HandoverLogin{Kind: HandoverRedis, Password: "x"})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if a.Name() == b.Name() {
		t.Error("two pipes got one name")
	}
	// A second instance of a taken name is refused (the first-instance flag).
	if _, err := createHandoverPipe(a.Name(), "S-1-5-18"); err == nil {
		t.Error("a second pipe was made under a taken name")
	}
	h := a.(*winHandoverPipe).h
	sd, err := windows.GetSecurityInfo(h, windows.SE_KERNEL_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	s := sd.String()
	tu, _ := windows.GetCurrentProcessToken().GetTokenUser()
	// Windows prints the built-in administrator account (RID 500, the CI runner's user) as the alias LA.
	me := ";;;" + tu.User.Sid.String() + ")"
	if strings.HasSuffix(tu.User.Sid.String(), "-500") {
		me = ";;;LA)"
	}
	if strings.Count(s, "(A;") != 3 || !strings.Contains(s, me) || !strings.Contains(s, ";;;BA)") || !strings.Contains(s, ";;;SY)") || !strings.HasPrefix(s, "D:P") {
		t.Errorf("access list %s", s)
	}
}
