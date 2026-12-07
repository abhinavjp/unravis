package blackbox

import (
	"errors"
	"fmt"
)

// errPDHAbsent marks a PDH failure that means "this host has no such object or
// counter" (for example no VMware Tools performance library). It is not a
// failure of the reader: a group may treat it as "not applicable on this host".
var errPDHAbsent = errors.New("PDH object or counter is not present on this host")

// errPDHMissing is the narrower "no such object (0xC0000BB8) or no such counter
// (0xC0000BB9)". A bad counter name (0xC0000BC0) or counter name (0xC0000BBF) is
// NOT in it: those can be a typo in our own path, which must stay a visible
// error, not a quiet "not applicable". The ASP.NET and CLR groups use this one.
var errPDHMissing = errors.New("PDH object or counter is missing on this host")

// errPDHNoInstances means a wildcard counter object exists but has no instance
// right now (PDH_CSTATUS_NO_INSTANCE 0x800007D1, or an expansion that returned
// nothing). It is not an absent object: instances can appear later, so a
// tolerant open keeps the wildcard for a refresh instead of failing.
var errPDHNoInstances = errors.New("PDH wildcard has no instances right now")

// pdhNoInstanceStatus is PDH_CSTATUS_NO_INSTANCE from pdhmsg.h (header only,
// not confirmed on a live host).
func pdhNoInstanceStatus(code uint32) bool { return code == 0x800007D1 }

// pdhMissingStatus reports the two statuses that mean the object or counter is
// not there. 0xC0000BB8 also appears when this account cannot read the provider.
func pdhMissingStatus(code uint32) bool { return code == 0xC0000BB8 || code == 0xC0000BB9 }

// pdhAbsentStatus reports the PDH statuses that mean "no such object or
// counter": 0xC0000BB8 PDH_CSTATUS_NO_OBJECT, 0xC0000BB9 PDH_CSTATUS_NO_COUNTER,
// 0xC0000BBF PDH_CSTATUS_NO_COUNTERNAME, 0xC0000BC0 PDH_CSTATUS_BAD_COUNTERNAME.
// The four values match pdhmsg.h. Only the one status that a missing VM Memory
// object returns on a hosted Windows runner is confirmed on a real PDH (by
// TestRealVMNotApplicableOnHostedRunner); the other three are from the header
// alone. The set is deliberately small. Any other status stays a real failure.
func pdhAbsentStatus(code uint32) bool {
	switch code {
	case 0xC0000BB8, 0xC0000BB9, 0xC0000BBF, 0xC0000BC0:
		return true
	}
	return false
}

// pdhStatusErr is a PDH call that returned a non-zero status. Error() keeps the
// text the code used before this type existed ("PdhAddEnglishCounter %q: 0x%x"),
// and the status stays readable through errors.Is(err, errPDHAbsent).
type pdhStatusErr struct {
	call string
	path string
	code uint32
}

func (e *pdhStatusErr) Error() string {
	return fmt.Sprintf("%s %q: 0x%x", e.call, e.path, e.code)
}

// Is makes errors.Is(err, errPDHAbsent) true when the status is an absent one.
func (e *pdhStatusErr) Is(target error) bool {
	switch target {
	case errPDHAbsent:
		return pdhAbsentStatus(e.code)
	case errPDHMissing:
		return pdhMissingStatus(e.code)
	case errPDHNoInstances:
		return pdhNoInstanceStatus(e.code)
	}
	return false
}
