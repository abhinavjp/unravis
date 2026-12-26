package blackbox

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type portRow struct {
	state uint32
	port  uint16
}

func tcp4Table(rows ...portRow) []byte {
	buf := make([]byte, 4+len(rows)*tcpRowStride)
	binary.LittleEndian.PutUint32(buf, uint32(len(rows))) //nolint:gosec // a few rows
	for i, r := range rows {
		row := buf[4+i*tcpRowStride:]
		binary.LittleEndian.PutUint32(row, r.state)
		binary.LittleEndian.PutUint32(row[4:], 0x0A141E28) // local address
		binary.BigEndian.PutUint16(row[tcpLocalPortOffset:], r.port)
		binary.LittleEndian.PutUint32(row[12:], 0x0B151F29) // remote address
		binary.BigEndian.PutUint16(row[16:], 54321)         // remote port: must never be taken for the local one
	}
	return buf
}

func tcp6Table(states ...uint32) []byte {
	buf := make([]byte, 4+len(states)*tcp6RowStride)
	binary.LittleEndian.PutUint32(buf, uint32(len(states))) //nolint:gosec // a few rows
	for i, s := range states {
		binary.LittleEndian.PutUint32(buf[4+i*tcp6RowStride+tcp6StateOffset:], s)
	}
	return buf
}

func tableSeams(buf []byte) (func() (uint32, error), func([]byte) (uint32, error)) {
	return func() (uint32, error) { return uint32(len(buf)), nil }, //nolint:gosec // a small test table
		func(b []byte) (uint32, error) { return uint32(copy(b, buf)), nil } //nolint:gosec // a small test table
}

// settledRange is a reader that already holds an answer, so no test depends on a goroutine.
func settledRange(rng portRange, why string) *portRangeReader {
	r := &portRangeReader{read: func() (portRange, string) { return rng, why }}
	r.started = time.Unix(1000, 0)
	r.inFlight = true
	r.run(r.started)
	return r
}

func portsOver(buf []byte, r *portRangeReader, v6 []byte) *dynamicPorts {
	return &dynamicPorts{rng: r,
		counts: func(rng portRange) (tcpStates, error) {
			a, b := tableSeams(buf)
			return tcpTableSnapshotIn(a, b, rng)
		},
		v6: func() (uint32, bool, error) { a, b := tableSeams(v6); return tcp6TimeWait(a, b) },
	}
}

func TestBL818CountsOnlyTimeWaitOnRangePorts(t *testing.T) {
	buf := tcp4Table(
		portRow{tcpStateTimeWait, 49151}, portRow{tcpStateTimeWait, 49152}, portRow{tcpStateTimeWait, 65535},
		portRow{tcpStateTimeWait, 443}, portRow{tcpStateEstablished, 50000})
	p := portsOver(buf, settledRange(portRange{49152, 16384}, ""), tcp6Table(tcpStateTimeWait, tcpStateEstablished, tcpStateTimeWait))
	st, got, err := p.collect(time.Unix(1015, 0))
	if err != nil || len(st.counts) != 2 {
		t.Fatalf("the group's own states changed: %+v %v", st, err)
	}
	raw, _ := json.Marshal(got)
	want := `{"v4":{"rangeStart":49152,"rangePorts":16384,"timeWait":4,"timeWaitInRange":2},"v6":{"noRange":"ipv6-range-not-published","timeWait":2}}`
	if string(raw) != want {
		t.Fatalf("recorded\n%s\nwant\n%s", raw, want)
	}
	var back TCPDynamicPorts
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if v := back.V4.TimeWaitPctOfRange; v == nil || *v != 100*2.0/16384 {
		t.Fatalf("share at read time = %v", v)
	}
	if back.V6.TimeWaitPctOfRange != nil {
		t.Fatal("a share for IPv6 without a range")
	}
}

func TestBL818ShareIsOnlyWorkedOutFromWhatWasRead(t *testing.T) {
	for in, want := range map[string]string{
		`{"noRange":"access-denied","timeWait":9,"timeWaitPctOfRange":5}`:             "absent",
		`{"rangeStart":1025,"rangePorts":255,"noCount":"table-too-large"}`:            "absent",
		`{"rangeStart":1025,"rangePorts":0,"timeWaitInRange":3}`:                      "absent",
		`{"rangeStart":1025,"rangePorts":255,"timeWaitInRange":0}`:                    "0",
		`{"rangeStart":1025,"rangePorts":255,"timeWaitInRange":510}`:                  "200", // several remotes per port: not clamped
		`{"rangeStart":1,"rangePorts":4,"timeWaitInRange":1,"timeWaitPctOfRange":99}`: "25",
	} {
		var u DynamicPortUse
		if err := json.Unmarshal([]byte(in), &u); err != nil {
			t.Fatal(err)
		}
		got := "absent"
		if u.TimeWaitPctOfRange != nil {
			b, _ := json.Marshal(*u.TimeWaitPctOfRange)
			got = string(b)
		}
		if got != want {
			t.Errorf("%s: share %s, want %s", in, got, want)
		}
	}
	if json.Unmarshal([]byte(`{"timeWait":"x"}`), &DynamicPortUse{}) == nil {
		t.Error("malformed input was accepted")
	}
}

func TestBL818AbsentIsNamedNeverDefaulted(t *testing.T) {
	boom := errors.New("boom")
	p := &dynamicPorts{rng: settledRange(portRange{}, noRangeDenied),
		counts: func(portRange) (tcpStates, error) { return tcpStates{}, boom },
		v6:     func() (uint32, bool, error) { return 0, false, boom }}
	_, got, err := p.collect(time.Unix(1015, 0))
	raw, _ := json.Marshal(got)
	if err == nil || string(raw) != `{"v4":{"noRange":"access-denied","noCount":"table-unreadable"},"v6":{"noRange":"ipv6-range-not-published","noCount":"table-unreadable"}}` {
		t.Fatalf("got %s, %v", raw, err)
	}
	p.counts = func(portRange) (tcpStates, error) { return tcpStates{truncated: true}, nil }
	p.v6 = func() (uint32, bool, error) { return 0, false, nil }
	_, got, _ = p.collect(time.Unix(1015, 0))
	if got.V4.NoCount != noCountTruncated || got.V6.NoCount != noCountTruncated || got.V4.TimeWait != nil || got.V6.TimeWait != nil {
		t.Fatalf("an incomplete table gave a count: %+v %+v", got.V4, got.V6)
	}
	// Empty but healthy: a real zero.
	p = portsOver(tcp4Table(), settledRange(portRange{1025, 255}, ""), nil)
	_, got, _ = p.collect(time.Unix(1015, 0))
	if got.V4.TimeWaitInRange == nil || *got.V4.TimeWaitInRange != 0 || got.V6.TimeWait == nil || *got.V6.TimeWait != 0 {
		t.Fatalf("an empty table is a zero, got %+v %+v", got.V4, got.V6)
	}
}

func TestBL818TemplatesMustAgree(t *testing.T) {
	a, b := portRange{49152, 16384}, portRange{10000, 1000}
	for _, c := range []struct {
		rows []portRange
		want portRange
		why  string
	}{
		{[]portRange{a, {}, a}, a, ""},
		{[]portRange{a, b}, portRange{}, noRangeMixed},
		{nil, portRange{}, noRangeEmpty},
		{[]portRange{{}}, portRange{}, noRangeEmpty},
		{[]portRange{{65000, 5000}}, portRange{}, noRangeFailed},
		{[]portRange{{0, 100}}, portRange{}, noRangeFailed},
		{[]portRange{{1, 65535}}, portRange{1, 65535}, ""},
	} {
		if got, why := agreedRange(c.rows); got != c.want || why != c.why {
			t.Errorf("%v: %v %q, want %v %q", c.rows, got, why, c.want, c.why)
		}
	}
}

func waitIdle(t *testing.T, r *portRangeReader) {
	t.Helper()
	for i := 0; i < 2000; i++ {
		r.mu.Lock()
		busy := r.inFlight
		r.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("the read never ended")
}

// TestBL818HungReadNeverStallsNorPilesUp: a WMI service that hangs for a day costs one read in flight, no waiting tick.
func TestBL818HungReadNeverStallsNorPilesUp(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	r := &portRangeReader{read: func() (portRange, string) { calls.Add(1); <-release; return portRange{1025, 255}, "" }}
	start := time.Unix(100000, 0)
	if _, why := r.current(start); why != noRangePending {
		t.Fatalf("first answer %q", why)
	}
	began := time.Now()
	for s := 15; s <= 86400; s += 15 {
		if _, why := r.current(start.Add(time.Duration(s) * time.Second)); s >= 30 && why != noRangeTimeout {
			t.Fatalf("after %d s: %q", s, why)
		}
	}
	if took := time.Since(began); took > 5*time.Second {
		t.Fatalf("a hung read held the ticks for %s", took)
	}
	close(release)
	waitIdle(t, r)
	if n := calls.Load(); n != 1 {
		t.Fatalf("%d reads were started while one hung, want 1", n)
	}
	// The next due read starts again and recovers.
	now := start.Add(25 * time.Hour)
	r.current(now)
	waitIdle(t, r)
	if rng, why := r.current(now.Add(time.Second)); why != "" || rng.ports != 255 {
		t.Fatalf("no recovery: %v %q", rng, why)
	}
}

func TestBL818HourlyRetryStaleAndPanic(t *testing.T) {
	var calls int
	answer := func() (portRange, string) { return portRange{1025, 255}, "" }
	r := &portRangeReader{read: func() (portRange, string) { calls++; return answer() }}
	t0 := time.Unix(100000, 0)
	at := func(d time.Duration) (portRange, string) {
		r.current(t0.Add(d))
		waitIdle(t, r)
		return r.current(t0.Add(d))
	}
	if _, why := at(0); why != "" || calls != 1 {
		t.Fatalf("first: %q, %d reads", why, calls)
	}
	if at(59 * time.Minute); calls != 1 {
		t.Fatalf("read again inside the hour (%d)", calls)
	}
	answer = func() (portRange, string) { panic("provider") }
	if rng, why := at(time.Hour); calls != 2 || why != "" || rng.ports != 255 {
		t.Fatalf("a failed refresh must keep the last range: %v %q, %d reads", rng, why, calls)
	}
	if at(time.Hour + 9*time.Minute); calls != 2 {
		t.Fatalf("retried too soon (%d)", calls)
	}
	if at(time.Hour + 10*time.Minute); calls != 3 {
		t.Fatalf("no retry (%d)", calls)
	}
	if _, why := at(3 * time.Hour); why != noRangeFailed {
		t.Fatalf("a stale range is still shown: %q", why)
	}
	// A clock set back a day does not silence the reading until it catches up.
	answer = func() (portRange, string) { return portRange{2000, 300}, "" }
	if rng, why := at(-24 * time.Hour); why != "" || rng.start != 2000 {
		t.Fatalf("clock set back: %v %q", rng, why)
	}
}

func TestBL818OffByDefaultAndSwitchedOn(t *testing.T) {
	on, off := true, false
	for name, c := range map[string]struct {
		cfg  Config
		want bool
	}{
		"nothing said": {Config{}, false},
		"off":          {Config{Collectors: map[string]CollectorSetting{dynamicPortsID: {On: &off}}}, false},
		"on unset":     {Config{Collectors: map[string]CollectorSetting{dynamicPortsID: {}}}, false},
		"on":           {Config{Collectors: map[string]CollectorSetting{dynamicPortsID: {On: &on}}}, true},
	} {
		if got := newDynamicPorts(c.cfg) != nil; got != c.want {
			t.Errorf("%s: on = %v, want %v", name, got, c.want)
		}
	}
	src := &memPressureFakeSource{}
	g := &tcpGroup{src: src, eng: NewEngine(nil, 1), counts: tcpOKCounts}
	v, err := g.Collect(time.Unix(1000, 0), 15)
	raw, _ := json.Marshal(v)
	if err != nil || strings.Contains(string(raw), "dynamicPorts") {
		t.Fatalf("switched off, yet %s %v", raw, err)
	}
	g.ports = portsOver(tcp4Table(portRow{tcpStateTimeWait, 1100}), settledRange(portRange{1025, 255}, ""), tcp6Table())
	v, err = g.Collect(time.Unix(1015, 0), 15)
	if err != nil {
		t.Fatal(err)
	}
	grp := v.(*TCPGroup)
	if len(grp.States) != 1 || grp.DynamicPorts == nil || *grp.DynamicPorts.V4.TimeWaitInRange != 1 {
		t.Fatalf("switched on: %+v", grp)
	}
	// No address and no single port in the recording.
	raw, _ = json.Marshal(grp)
	for _, s := range []string{"1100", "54321", "10.20.30.40", "40.30.20.10", "169090600"} {
		if strings.Contains(string(raw), s) {
			t.Errorf("%s is in the recording: %s", s, raw)
		}
	}
}

func TestBL818TablesAreBoundedAndCutShortSafely(t *testing.T) {
	read := func([]byte) (uint32, error) { t.Fatal("read past the ceiling"); return 0, nil }
	if n, full, err := tcp6TimeWait(func() (uint32, error) { return maxTCP6TableBytes + 1, nil }, read); n != 0 || full || err != nil {
		t.Fatalf("over the ceiling: %d %v %v", n, full, err)
	}
	cut := tcp6Table(tcpStateTimeWait, tcpStateTimeWait)[:4+tcp6RowStride+10]
	a, b := tableSeams(cut)
	if n, full, _ := tcp6TimeWait(a, b); n != 0 || full {
		t.Fatalf("a cut table gave a complete count: %d", n)
	}
	v4 := tcp4Table(portRow{tcpStateTimeWait, 1100}, portRow{tcpStateTimeWait, 1100})
	if got := timeWaitInRange(v4[:len(v4)-3], portRange{1025, 255}); got != 1 {
		t.Fatalf("cut IPv4 table: %d", got)
	}
	if got := timeWaitInRange([]byte{1}, portRange{1025, 255}); got != 0 {
		t.Fatalf("short buffer: %d", got)
	}
	grew := func([]byte) (uint32, error) { return 0, errTCPTableGrew }
	if _, full, err := tcp6TimeWait(func() (uint32, error) { return 64, nil }, grew); full || err != nil {
		t.Fatalf("a table that keeps growing: %v %v", full, err)
	}
}

func BenchmarkBL818TimeWaitInRange(b *testing.B) {
	rows := make([]portRow, maxTCPStateRows)
	for i := range rows {
		rows[i] = portRow{tcpStateTimeWait, uint16(i)} //nolint:gosec // every port once
	}
	buf := tcp4Table(rows...)
	b.ReportAllocs()
	for b.Loop() {
		if timeWaitInRange(buf, portRange{49152, 16384}) != 16384 {
			b.Fatal("count")
		}
	}
}
