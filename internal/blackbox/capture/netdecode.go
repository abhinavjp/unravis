package capture

import (
	"encoding/binary"
	"errors"
)

// The provider Microsoft-Windows-Kernel-Network, {7DD42A49-5329-4832-8DFD-43D979153A88}, in the byte order of a Windows GUID.
var KernelNetworkGUID = [16]byte{0x49, 0x2A, 0xD4, 0x7D, 0x29, 0x53, 0x32, 0x48, 0x8D, 0xFD, 0x43, 0xD9, 0x79, 0x15, 0x3A, 0x88}

// KernelNetworkKeywords asks for the IPv4 and IPv6 events (KERNEL_NETWORK_KEYWORD_IPV4 0x10, _IPV6 0x20).
const KernelNetworkKeywords = 0x30

// NetEvent is what one event adds: a process id and a byte count. Nothing else of the event is read.
type NetEvent struct {
	PID, Size uint32
	Sent      bool
	UDP, IPv6 bool
}

// netEventKinds are the event ids that carry bytes. Every one of them starts with two 32-bit numbers, PID and size; the addresses and
// ports that follow are never read.
var netEventKinds = map[uint16]NetEvent{
	10: {Sent: true},                        // TCP data sent, IPv4
	11: {},                                  // TCP data received, IPv4
	26: {Sent: true, IPv6: true},            // TCP data sent, IPv6
	27: {IPv6: true},                        // TCP data received, IPv6
	42: {Sent: true, UDP: true},             // UDP data sent, IPv4
	43: {UDP: true},                         // UDP data received, IPv4
	58: {Sent: true, UDP: true, IPv6: true}, // UDP data sent, IPv6
	59: {UDP: true, IPv6: true},             // UDP data received, IPv6
}

// ErrNotBytes is an event that carries no bytes (a connect, a disconnect, a retransmit): skipped, not an error of the capture.
// ErrShort is an event too short to hold its two numbers.
var (
	ErrNotBytes = errors.New("not a byte event")
	ErrShort    = errors.New("event payload too short")
)

// CountsBytes reports whether events with this id carry bytes.
func CountsBytes(id uint16) bool { _, ok := netEventKinds[id]; return ok }

// DecodeNetEvent reads the first eight bytes of a byte event's payload.
func DecodeNetEvent(id uint16, payload []byte) (NetEvent, error) {
	ev, ok := netEventKinds[id]
	if !ok {
		return NetEvent{}, ErrNotBytes
	}
	if len(payload) < 8 {
		return NetEvent{}, ErrShort
	}
	ev.PID = binary.LittleEndian.Uint32(payload[0:4])
	ev.Size = binary.LittleEndian.Uint32(payload[4:8])
	return ev, nil
}

// Offsets in TRACE_EVENT_INFO and EVENT_PROPERTY_INFO (tdh.h), the description of an event that TdhGetEventInformation returns.
const (
	teiPropertyCount = 100
	teiTopLevelCount = 104
	teiProperties    = 112
	epiSize          = 24
	epiFlags         = 0
	epiNameOffset    = 4
	epiInType        = 8
	tdhInTypeUint32  = 8
	// propertyStruct, propertyParamLength, propertyParamCount: a property that is not one plain value.
	epiNotPlain = 0x1 | 0x2 | 0x4
)

// ErrLayout is an event description that is cut short or does not start with the two numbers this capture reads.
var ErrLayout = errors.New("the event does not have the expected layout")

// CheckNetLayout checks a TRACE_EVENT_INFO buffer: the event's first two properties must be the 32-bit numbers "PID" and "size".
func CheckNetLayout(info []byte) error {
	if len(info) < teiProperties {
		return ErrLayout
	}
	top := binary.LittleEndian.Uint32(info[teiTopLevelCount:])
	all := binary.LittleEndian.Uint32(info[teiPropertyCount:])
	if top < 2 || all < top || uint64(teiProperties)+uint64(all)*epiSize > uint64(len(info)) {
		return ErrLayout
	}
	for i, want := range []string{"PID", "size"} {
		p := info[teiProperties+i*epiSize:]
		if binary.LittleEndian.Uint32(p[epiFlags:])&epiNotPlain != 0 || binary.LittleEndian.Uint16(p[epiInType:]) != tdhInTypeUint32 {
			return ErrLayout
		}
		if got, ok := utf16At(info, binary.LittleEndian.Uint32(p[epiNameOffset:])); !ok || got != want {
			return ErrLayout
		}
	}
	return nil
}

// utf16At reads a NUL-terminated ASCII-range UTF-16 string of at most 64 characters at off.
func utf16At(buf []byte, off uint32) (string, bool) {
	out := make([]byte, 0, 8)
	for i := uint64(off); i+1 < uint64(len(buf)); i += 2 {
		c := binary.LittleEndian.Uint16(buf[i:])
		if c == 0 {
			return string(out), true
		}
		if c > 0x7e || len(out) >= 64 {
			return "", false
		}
		out = append(out, byte(c))
	}
	return "", false
}
