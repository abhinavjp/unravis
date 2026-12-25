//go:build windows

package blackbox

import (
	"errors"
	"testing"
)

// BL-1008 review: a name Windows cannot take (a NUL in it) is unreadable for the round, not "does not exist", which
// would make every round list the installed names again. The name is refused before any handle is used.
func TestBL1008ServicesStatusBadNameIsUnreadable(t *testing.T) {
	m := &winServiceManager{name16: map[string]*uint16{}}
	_, err := m.Status("W3SVC\x00x", serviceQueryStatus)
	if err == nil || errors.Is(err, errServiceAbsent) || errors.Is(err, errServiceDenied) || errors.Is(err, errServiceManagerLost) {
		t.Fatalf("Status of a name with a NUL: %v; want a plain failed read (unreadable)", err)
	}
}
