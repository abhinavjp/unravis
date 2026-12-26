package blackbox

import (
	"encoding/binary"
	"encoding/json"
	"sync"
	"time"
)

// BL-818: the dynamic (ephemeral) port range and how many closed connections still wait on a port inside it. Off until
// "collectors": {"host.tcpports": {"on": true}}. It rides in the tcp group: the IPv4 count comes from the table that group
// already reads, the IPv6 count from one more bounded table read.
//
// What the share is NOT: it is not "ports used" and it never proves port exhaustion. Windows needs a free local port per
// remote address and port, so one dynamic port can hold several TIME_WAIT connections to different remotes and the share
// can pass 100 with ports still free, while a single busy remote can run out of ports at a share well under 100. It is
// also blind to open connections and to bound ports, and it counts a service that listens on a port inside the range (as
// RPC does). It says how much closed-connection churn sits on the range, no more.

// dynamicPortsID is the catalogue id that switches the reading on.
const dynamicPortsID = "host.tcpports"

// TCPDynamicPorts is one reading of the dynamic port range, per address family.
type TCPDynamicPorts struct {
	V4 *DynamicPortUse `json:"v4,omitempty"`
	V6 *DynamicPortUse `json:"v6,omitempty"`
}

// DynamicPortUse is one address family. A figure that was not read is absent, never 0 and never a Windows default.
type DynamicPortUse struct {
	// RangeStart and RangePorts are the first port and the number of ports. NoRange is a fixed word when they are absent.
	RangeStart *uint32 `json:"rangeStart,omitempty"`
	RangePorts *uint32 `json:"rangePorts,omitempty"`
	NoRange    string  `json:"noRange,omitempty"`
	// TimeWait counts the TIME_WAIT connections, TimeWaitInRange those whose local port is inside the range. NoCount is a
	// fixed word when the connection table was not read completely.
	TimeWait        *uint32 `json:"timeWait,omitempty"`
	TimeWaitInRange *uint32 `json:"timeWaitInRange,omitempty"`
	NoCount         string  `json:"noCount,omitempty"`
	// TimeWaitOfRangePct is TimeWaitInRange per 100 ports of the range. The recorder never writes it: it is worked out when
	// a sample is read (UnmarshalJSON), so every door shows the same figure. It can pass 100 (see the top of this file).
	TimeWaitOfRangePct *float64 `json:"timeWaitOfRangePct,omitempty"`
}

// UnmarshalJSON decodes the recorded figures and works out the share from them. A share in the input is ignored.
func (u *DynamicPortUse) UnmarshalJSON(b []byte) error {
	type plain DynamicPortUse
	var p plain
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*u = DynamicPortUse(p)
	u.TimeWaitOfRangePct = nil
	if u.TimeWaitInRange != nil && u.RangePorts != nil && *u.RangePorts > 0 {
		v := 100 * float64(*u.TimeWaitInRange) / float64(*u.RangePorts)
		u.TimeWaitOfRangePct = &v
	}
	return nil
}

// Fixed words for a range that is absent (NoRange) and a count that is absent (NoCount). Never provider text.
const (
	noRangePending     = "not-read-yet"
	noRangeTimeout     = "read-timed-out"
	noRangeDenied      = "access-denied"
	noRangeWMIDown     = "wmi-unavailable"
	noRangeUnsupported = "not-supported"
	noRangeEmpty       = "no-value"
	noRangeMixed       = "settings-disagree"
	noRangeFailed      = "read-failed"
	// noRangeV6: MSFT_NetTCPSetting documents one range with no address family, while netsh keeps one per family. The value
	// is recorded for IPv4, where a Windows test compares it with netsh; nothing documents it as the IPv6 range.
	noRangeV6 = "ipv6-range-not-published"

	noCountUnread    = "table-unreadable"
	noCountTruncated = "table-too-large"
)

// portRange is a dynamic port range. The zero value holds no port.
type portRange struct{ start, ports uint32 }

func (r portRange) holds(port uint32) bool { return port >= r.start && port-r.start < r.ports }

// valid says whether the range is one Windows can have. A provider value outside this is not recorded.
func (r portRange) valid() bool {
	return r.start >= 1 && r.ports >= 1 && r.start <= 65535 && r.ports <= 65536-r.start
}

// agreedRange reduces the TCP setting templates to the one range they share. A template without a range is left out.
func agreedRange(rows []portRange) (portRange, string) {
	var got portRange
	for _, r := range rows {
		switch {
		case r == portRange{}:
			continue
		case !r.valid():
			return portRange{}, noRangeFailed
		case got == portRange{}:
			got = r
		case got != r:
			return portRange{}, noRangeMixed
		}
	}
	if (got == portRange{}) {
		return portRange{}, noRangeEmpty
	}
	return got, ""
}

const (
	portRangeEvery = time.Hour
	portRangeRetry = 10 * time.Minute
	// portRangeKeep is how old a range may get while newer reads fail before it is dropped.
	portRangeKeep = 2*portRangeEvery + portRangeRetry
	// portRangeSlow is when a read still in flight is reported as timed out.
	portRangeSlow = 30 * time.Second
)

// portRangeReader reads the range in the background, so a hung WMI service never holds a sample. At most ONE read is in
// flight for the life of the process: while one hangs no other starts, so repeated hangs cannot pile up goroutines,
// threads or COM apartments.
type portRangeReader struct {
	read func() (portRange, string)

	mu       sync.Mutex
	inFlight bool
	started  time.Time // of the last read
	next     time.Time // earliest next read
	have     bool
	rng      portRange
	readAt   time.Time
	why      string // of the last read, when it gave no range
}

// hostPortRange is shared by every tcp group of the process, so a rebuilt group cannot start a second read.
var hostPortRange = &portRangeReader{read: readDynamicPortRange}

// current returns the last good range, or why there is none, and starts a read when one is due. It never waits.
func (r *portRangeReader) current(now time.Time) (portRange, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	clockBack := now.Before(r.started)
	if !r.inFlight && (clockBack || !now.Before(r.next)) {
		r.inFlight, r.started = true, now
		go r.run(now)
	}
	if age := now.Sub(r.readAt); r.have && age >= 0 && age <= portRangeKeep {
		return r.rng, ""
	}
	switch {
	case r.inFlight && now.Sub(r.started) >= portRangeSlow:
		return portRange{}, noRangeTimeout
	case r.why != "":
		return portRange{}, r.why
	default:
		return portRange{}, noRangePending
	}
}

func (r *portRangeReader) run(at time.Time) {
	rng, why := portRange{}, noRangeFailed
	defer func() {
		_ = recover() // a panic in the read is a failed read, never the end of the recorder
		r.mu.Lock()
		defer r.mu.Unlock()
		r.inFlight, r.why, r.next = false, why, at.Add(portRangeRetry)
		if why == "" {
			r.have, r.rng, r.readAt, r.next = true, rng, at, at.Add(portRangeEvery)
		}
	}()
	rng, why = r.read()
}

// dynamicPorts is the optional part of the tcp group; nil when switched off.
type dynamicPorts struct {
	rng    *portRangeReader
	counts func(portRange) (tcpStates, error)        // the IPv4 table, read once for the group and for this
	v6     func() (count uint32, full bool, _ error) // TIME_WAIT rows of the IPv6 table
}

func newDynamicPorts(c Config) *dynamicPorts {
	if !c.CollectorOn(dynamicPortsID) {
		return nil
	}
	return &dynamicPorts{rng: hostPortRange, counts: tcpTableCountsIn, v6: tcp6TimeWaitCount}
}

// collect reads the IPv4 table for the tcp group and returns it with the dynamic port figures.
func (p *dynamicPorts) collect(now time.Time) (tcpStates, *TCPDynamicPorts, error) {
	rng, why := p.rng.current(now)
	st, err := p.counts(rng)
	v4 := &DynamicPortUse{NoRange: why}
	if why == "" {
		v4.RangeStart, v4.RangePorts = &rng.start, &rng.ports
	}
	switch {
	case err != nil:
		v4.NoCount = noCountUnread
	case st.truncated:
		v4.NoCount = noCountTruncated
	default:
		var tw uint32
		for _, c := range st.counts {
			if c.State == tcpStateTimeWait {
				tw = c.Count
			}
		}
		v4.TimeWait = &tw
		if why == "" {
			in := st.timeWaitInRange
			v4.TimeWaitInRange = &in
		}
	}
	v6 := &DynamicPortUse{NoRange: noRangeV6}
	switch n, full, err := p.v6(); {
	case err != nil:
		v6.NoCount = noCountUnread
	case !full:
		v6.NoCount = noCountTruncated
	default:
		v6.TimeWait = &n
	}
	return st, &TCPDynamicPorts{V4: v4, V6: v6}, err
}

// obtained says whether any count or range was read (not only the reasons why one is absent).
func (d *TCPDynamicPorts) obtained() bool {
	if d == nil {
		return false
	}
	for _, u := range []*DynamicPortUse{d.V4, d.V6} {
		if u != nil && (u.TimeWait != nil || u.TimeWaitInRange != nil || u.RangeStart != nil) {
			return true
		}
	}
	return false
}

// MIB_TCPROW2 keeps the local port at offset 8, in network byte order, in the low 16 bits.
const tcpLocalPortOffset = 8

// timeWaitInRange counts the TIME_WAIT rows of a MIB_TCPTABLE2 whose local port is inside rng. The port is only compared:
// it is never kept. It has the same row bounds as tcpStateCountsFromTable.
func timeWaitInRange(buf []byte, rng portRange) uint32 {
	if rng.ports == 0 || len(buf) < 4 {
		return 0
	}
	n := min(int(binary.LittleEndian.Uint32(buf)), maxTCPStateRows, (len(buf)-4)/tcpRowStride)
	var in uint32
	for i := 0; i < n; i++ {
		row := buf[4+i*tcpRowStride:][:tcpRowStride] //nolint:gosec // G602: n was cut to the whole rows of buf above
		if binary.LittleEndian.Uint32(row) == tcpStateTimeWait &&
			rng.holds(uint32(binary.BigEndian.Uint16(row[tcpLocalPortOffset:]))) { //nolint:gosec // G602: row is one whole row
			in++
		}
	}
	return in
}

// MIB_TCP6ROW2: local address (16) and scope, local port, remote address (16) and scope, remote port, state at 48, owner,
// offload state. Only the state is read.
const (
	tcp6RowStride     = 60
	tcp6StateOffset   = 48
	maxTCP6TableBytes = 4 + maxTCPStateRows*tcp6RowStride
)

// tcp6TimeWait counts the TIME_WAIT rows of the IPv6 table through the same bounded read as the IPv4 one. full is false
// when the table was over the ceiling, kept growing or was cut short.
func tcp6TimeWait(sizeOf func() (uint32, error), readInto func([]byte) (uint32, error)) (uint32, bool, error) {
	buf, truncated, err := readTCPTable(sizeOf, readInto, maxTCP6TableBytes)
	if err != nil || truncated {
		return 0, false, err
	}
	if len(buf) < 4 {
		return 0, true, nil // empty table
	}
	claimed, fit := int(binary.LittleEndian.Uint32(buf)), (len(buf)-4)/tcp6RowStride
	if claimed > fit {
		return 0, false, nil
	}
	var n uint32
	for i := 0; i < claimed; i++ {
		if binary.LittleEndian.Uint32(buf[4+i*tcp6RowStride+tcp6StateOffset:]) == tcpStateTimeWait {
			n++
		}
	}
	return n, true, nil
}
