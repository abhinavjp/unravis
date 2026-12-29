//go:build windows

package wintoken

import (
	"encoding/binary"
	"errors"
	"fmt"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Layout of a SID: revision (1 byte), sub-authority count (1), identifier authority (6), then the 4-byte sub-authorities.
const (
	sidHeader          = 8
	sidRevision        = 1
	sidMaxSubAuthority = 15
)

// mandatoryLabelAuthority is the identifier authority of every integrity SID (S-1-16-...).
var mandatoryLabelAuthority = [6]byte{0, 0, 0, 0, 0, 16}

// IntegrityRID returns the integrity level of tok (the last sub-authority of its integrity SID, 0x3000 for High). Any answer that
// is not a well formed integrity SID is an error; the caller decides which way an error fails.
func IntegrityRID(tok windows.Token) (uint32, error) {
	var n uint32
	if err := windows.GetTokenInformation(tok, windows.TokenIntegrityLevel, nil, 0, &n); !errors.Is(err, windows.ERROR_INSUFFICIENT_BUFFER) {
		if err == nil {
			err = windows.ERROR_INVALID_DATA
		}
		return 0, fmt.Errorf("integrity level size: %w", err)
	}
	if n < uint32(unsafe.Sizeof(windows.Tokenmandatorylabel{})) {
		return 0, fmt.Errorf("integrity level size %d: %w", n, windows.ERROR_INVALID_DATA)
	}
	buf := make([]byte, n)
	// Pinned: Windows writes an address inside buf into buf, so buf must not move (unpinned, a buffer this small could be on the stack).
	var pin runtime.Pinner
	pin.Pin(&buf[0])
	defer pin.Unpin()
	if err := windows.GetTokenInformation(tok, windows.TokenIntegrityLevel, &buf[0], n, &n); err != nil {
		return 0, fmt.Errorf("integrity level: %w", err)
	}
	// The label points at the SID, which Windows writes into the same buffer. Only the address is used: the bytes are read through
	// buf, so a SID outside it is refused. (SID.SubAuthority makes a Go pointer from an address Windows returns, which the race
	// check's pointer checks stop the program for when that address is in Go memory.)
	sid := uintptr(unsafe.Pointer((*windows.Tokenmandatorylabel)(unsafe.Pointer(&buf[0])).Label.Sid)) //nolint:gosec // G103: buf holds a TOKEN_MANDATORY_LABEL the OS just wrote
	base := uintptr(unsafe.Pointer(&buf[0]))                                                          //nolint:gosec // G103: only compared with sid
	return ridAt(buf, sid, base)
}

// ridAt reads the integrity level from the SID at address sid inside buf, whose first byte is at address base.
func ridAt(buf []byte, sid, base uintptr) (uint32, error) {
	if sid < base || sid-base > uintptr(len(buf)) {
		return 0, errors.New("the integrity SID is outside the answer")
	}
	b := buf[sid-base:]
	if len(b) < sidHeader {
		return 0, errors.New("the integrity SID is cut short")
	}
	count := int(b[1])
	switch {
	case b[0] != sidRevision:
		return 0, fmt.Errorf("the integrity SID has revision %d", b[0])
	case [6]byte(b[2:sidHeader]) != mandatoryLabelAuthority:
		return 0, errors.New("the SID is not an integrity SID")
	case count == 0 || count > sidMaxSubAuthority:
		return 0, fmt.Errorf("the integrity SID has %d sub-authorities", count)
	case len(b) < sidHeader+4*count:
		return 0, errors.New("the integrity SID is cut short")
	}
	return binary.LittleEndian.Uint32(b[sidHeader+4*(count-1):]), nil
}
