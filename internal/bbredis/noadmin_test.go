package bbredis

import (
	"errors"
	"testing"
	"time"
)

// BL-1520: without administrator rights the owner is proved from the process list and the service list only.
func TestBL1520ListedOwnerMustBeAnInstalledServiceOlderThanItsSocket(t *testing.T) {
	dial := time.Unix(2000, 0)
	old := filetimeOf(time.Unix(1000, 0))
	sock := filetimeOf(time.Unix(1500, 0))
	services := func() (map[uint32]bool, error) { return map[uint32]bool{100: true}, nil }
	noServices := func() (map[uint32]bool, error) { return nil, errors.New("denied") }
	at := func(created uint64, running bool, err error) func(uint32) (uint64, bool, error) {
		return func(uint32) (uint64, bool, error) { return created, running, err }
	}
	reads := 0
	reused := func(uint32) (uint64, bool, error) {
		reads++
		return old + uint64(reads), true, nil //nolint:gosec // G115: a small positive count
	}
	cases := []struct {
		name     string
		pid      uint32
		listed   func(uint32) (uint64, bool, error)
		services func() (map[uint32]bool, error)
		want     bool
	}{
		{"an installed service", 100, at(old, true, nil), services, true},
		{"a user's own program", 200, at(old, true, nil), services, false},
		{"the service list cannot be read", 100, at(old, true, nil), noServices, false},
		{"not in the process list", 100, at(0, false, errProcessGone), services, false},
		{"exited", 100, at(old, false, nil), services, false},
		{"younger than the socket", 100, at(sock+1, true, nil), services, false},
		{"no creation time", 100, at(0, true, nil), services, false},
		{"the PID changed hands while the services were read", 100, reused, services, false},
	}
	for _, c := range cases {
		if got := listedTrusted(c.pid, sock, dial, c.listed, c.services); got != c.want {
			t.Errorf("%s: trusted = %v, want %v", c.name, got, c.want)
		}
	}
}
