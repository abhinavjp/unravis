//go:build windows

package keeper

import (
	"context"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// A person who is signed in but is neither an elevated administrator nor the keeper's service account reaches the pipe only through the
// INTERACTIVE entry (0x120183). The dialer's access must fit inside that entry, or Windows answers "Access is denied" and the Blackbox list
// and every saved connection stay shut on an all-users PC.
func TestInteractiveEntryIsEnoughToOpenThePipe(t *testing.T) {
	tok := windows.GetCurrentProcessToken()
	u, err := tok.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	// The production list without this account's own full-access entry, so only the INTERACTIVE entry (and BA when elevated) can open it.
	sddl := "O:" + u.User.Sid.String() + "D:P(D;;GA;;;NU)(A;;GA;;;SY)(A;;0x120183;;;IU)"
	name := testPipeName(t)
	l, err := ListenPipe(name, PipeListenOptions{SDDL: sddl})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := (PipeDialer{Name: name}).Dial(ctx)
	if err != nil {
		t.Fatalf("a signed-in person cannot open the keeper pipe: %v", err)
	}
	_ = c.Close()
}
