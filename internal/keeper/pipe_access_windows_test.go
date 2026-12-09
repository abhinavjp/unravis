//go:build windows

package keeper

import (
	"regexp"
	"strconv"

	"api-audit-explorer/internal/keeperwire"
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

// TestClientAccessFitsTheInteractiveEntry holds on every machine (the test above passes anywhere the account is elevated or in session 0):
// whatever the dialer asks for must be inside what the INTERACTIVE entry of the production pipe grants.
func TestClientAccessFitsTheInteractiveEntry(t *testing.T) {
	sddl, err := pipeSDDL()
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`\(A;;(0x[0-9a-fA-F]+);;;IU\)`).FindStringSubmatch(sddl)
	if m == nil {
		t.Fatalf("no INTERACTIVE entry in %q", sddl)
	}
	mask, err := strconv.ParseUint(m[1], 0, 32)
	if err != nil {
		t.Fatal(err)
	}
	if extra := uint32(keeperwire.ClientPipeAccess) &^ uint32(mask); extra != 0 {
		t.Fatalf("the dialer asks for %#x that the INTERACTIVE entry (%#x) does not grant", extra, mask)
	}
	if uint32(mask)&windows.FILE_APPEND_DATA != 0 {
		t.Fatalf("the INTERACTIVE entry %#x must not let a person create a pipe instance", mask)
	}
}
