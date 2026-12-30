package capture

// Backlog: BL-823, BL-824.

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// netPayload builds the user data of a Kernel-Network byte event as Windows lays it out for IPv4 TCP: PID, size, then two addresses,
// two ports and more. Only the first eight bytes may ever be read.
func netPayload(pid, size uint32) []byte {
	b := make([]byte, 8, 36)
	binary.LittleEndian.PutUint32(b[0:], pid)
	binary.LittleEndian.PutUint32(b[4:], size)
	b = append(b, 10, 20, 30, 40, 192, 168, 7, 9) // daddr, saddr
	b = append(b, 0x01, 0xBB, 0xC0, 0x01)         // dport 443, sport
	return append(b, make([]byte, 16)...)
}

func TestDecodeNetEvent(t *testing.T) {
	cases := []struct {
		id              uint16
		sent, udp, ipv6 bool
	}{{10, true, false, false}, {11, false, false, false}, {26, true, false, true}, {27, false, false, true},
		{42, true, true, false}, {43, false, true, false}, {58, true, true, true}, {59, false, true, true}}
	for _, c := range cases {
		ev, err := DecodeNetEvent(c.id, netPayload(4321, 1500))
		if err != nil || ev.PID != 4321 || ev.Size != 1500 || ev.Sent != c.sent || ev.UDP != c.udp || ev.IPv6 != c.ipv6 {
			t.Errorf("id %d: got %+v, %v", c.id, ev, err)
		}
	}
	// Connects, disconnects, retransmits and unknown ids carry no bytes.
	for _, id := range []uint16{0, 12, 13, 14, 15, 17, 18, 28, 49, 65, 9999} {
		if _, err := DecodeNetEvent(id, netPayload(1, 1)); !errors.Is(err, ErrNotBytes) {
			t.Errorf("id %d: want ErrNotBytes, got %v", id, err)
		}
	}
	// Truncated payloads: every length under eight bytes, and none at all.
	for n := 0; n < 8; n++ {
		if _, err := DecodeNetEvent(10, netPayload(1, 1)[:n]); !errors.Is(err, ErrShort) {
			t.Errorf("length %d: want ErrShort, got %v", n, err)
		}
	}
	if _, err := DecodeNetEvent(11, nil); !errors.Is(err, ErrShort) {
		t.Errorf("nil payload: %v", err)
	}
	// Exactly eight bytes is enough: nothing after them is needed.
	if ev, err := DecodeNetEvent(43, netPayload(7, 0xFFFFFFFF)[:8]); err != nil || ev.Size != 0xFFFFFFFF {
		t.Errorf("eight bytes: %+v %v", ev, err)
	}
}

// eventInfo builds a TRACE_EVENT_INFO buffer with the given top-level properties (name, in-type, flags).
type prop struct {
	name   string
	inType uint16
	flags  uint32
}

func eventInfo(props []prop) []byte {
	buf := make([]byte, teiProperties+len(props)*epiSize)
	binary.LittleEndian.PutUint32(buf[teiPropertyCount:], uint32(len(props))) //nolint:gosec // a handful
	binary.LittleEndian.PutUint32(buf[teiTopLevelCount:], uint32(len(props))) //nolint:gosec // a handful
	for i, p := range props {
		e := buf[teiProperties+i*epiSize:]
		binary.LittleEndian.PutUint32(e[epiFlags:], p.flags)
		binary.LittleEndian.PutUint32(e[epiNameOffset:], uint32(len(buf))) //nolint:gosec // small
		binary.LittleEndian.PutUint16(e[epiInType:], p.inType)
		for _, c := range utf16.Encode([]rune(p.name)) {
			buf = binary.LittleEndian.AppendUint16(buf, c)
		}
		buf = append(buf, 0, 0)
	}
	return buf
}

func TestCheckNetLayout(t *testing.T) {
	good := eventInfo([]prop{{"PID", 8, 0}, {"size", 8, 0}, {"daddr", 8, 0}, {"saddr", 8, 0}, {"dport", 6, 0}, {"sport", 6, 0}})
	if err := CheckNetLayout(good); err != nil {
		t.Fatalf("good layout refused: %v", err)
	}
	bad := map[string][]byte{
		"empty":            nil,
		"header only":      good[:teiProperties],
		"cut in the array": good[:teiProperties+epiSize+3],
		"names cut off":    good[:teiProperties+6*epiSize+4],
		"one property":     eventInfo([]prop{{"PID", 8, 0}}),
		"wrong order":      eventInfo([]prop{{"size", 8, 0}, {"PID", 8, 0}}),
		"other names":      eventInfo([]prop{{"ProcessId", 8, 0}, {"Length", 8, 0}}),
		"64-bit size":      eventInfo([]prop{{"PID", 8, 0}, {"size", 10, 0}}),
		"struct property":  eventInfo([]prop{{"PID", 8, 1}, {"size", 8, 0}}),
	}
	for name, buf := range bad {
		if err := CheckNetLayout(buf); !errors.Is(err, ErrLayout) {
			t.Errorf("%s: want ErrLayout, got %v", name, err)
		}
	}
	// A count that claims more properties than the buffer holds, and a name offset past the end, must not read out of bounds.
	lie := append([]byte(nil), good...)
	binary.LittleEndian.PutUint32(lie[teiPropertyCount:], 0xFFFFFFFF)
	binary.LittleEndian.PutUint32(lie[teiTopLevelCount:], 0xFFFFFFFF)
	if err := CheckNetLayout(lie); !errors.Is(err, ErrLayout) {
		t.Errorf("lying count: %v", err)
	}
	far := append([]byte(nil), good...)
	binary.LittleEndian.PutUint32(far[teiProperties+epiNameOffset:], 0xFFFFFFF0)
	if err := CheckNetLayout(far); !errors.Is(err, ErrLayout) {
		t.Errorf("far name offset: %v", err)
	}
}

func FuzzDecode(f *testing.F) {
	f.Add(uint16(10), netPayload(1, 2))
	f.Add(uint16(59), []byte{1, 2, 3})
	f.Fuzz(func(t *testing.T, id uint16, data []byte) {
		_, _ = DecodeNetEvent(id, data)
		_ = CheckNetLayout(data)
	})
}

type fakeProc struct {
	name  string
	start int64
}

type fakeIdentity struct {
	procs   map[uint32]fakeProc
	lookups int
}

func (f *fakeIdentity) Lookup(pid uint32) (string, int64, bool) {
	f.lookups++
	p, ok := f.procs[pid]
	return p.name, p.start, ok
}

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func program(n *NetworkBytes, name string) ProgramBytes {
	for _, p := range n.Programs {
		if p.Name == name {
			return p
		}
	}
	return ProgramBytes{}
}

func TestAggregatorNamesExitAndPidReuse(t *testing.T) {
	id := &fakeIdentity{procs: map[uint32]fakeProc{
		100: {`C:\inetpub\Site of Jane Doe\w3wp.exe`, 11},
		200: {`C:\ProgramBytes Files\Redis\redis-server.exe`, 22},
	}}
	clock := &fakeClock{t: time.Unix(1_800_000_000, 0)}
	a := NewAggregator(id, clock.now)
	for i := 0; i < 1000; i++ {
		a.Feed(10, netPayload(100, 1000))
	}
	a.Feed(11, netPayload(100, 500))
	a.Feed(42, netPayload(200, 64))
	a.Feed(59, netPayload(200, 36))
	if id.lookups != 2 {
		t.Errorf("a process id is asked about once within a second, got %d lookups", id.lookups)
	}
	// The process ends: events still on their way keep its name.
	delete(id.procs, 100)
	clock.t = clock.t.Add(2 * time.Second)
	a.Feed(11, netPayload(100, 500))
	// A new process gets the same id.
	id.procs[100] = fakeProc{`D:\tools\robocopy.exe`, 99}
	clock.t = clock.t.Add(2 * time.Second)
	a.Feed(10, netPayload(100, 7))
	// A process that ended before it was ever named.
	a.Feed(10, netPayload(555, 3))
	// Cut-short events and a connect.
	a.Feed(10, []byte{1, 2, 3})
	a.Feed(12, netPayload(100, 1))

	n, why := a.Network()
	if w := program(n, "w3wp.exe"); w.SentBytes != 1_000_000 || w.ReceivedBytes != 1000 || w.TCPBytes != 1_001_000 || w.Events != 1002 {
		t.Errorf("w3wp.exe: %+v", w)
	}
	if r := program(n, "redis-server.exe"); r.UDPBytes != 100 || r.IPv6Bytes != 36 || r.SentBytes != 64 || r.ReceivedBytes != 36 {
		t.Errorf("redis-server.exe: %+v", r)
	}
	if program(n, "robocopy.exe").SentBytes != 7 || program(n, NameExited).SentBytes != 3 {
		t.Errorf("reuse or exit rows wrong: %+v", n.Programs)
	}
	if n.PidReuses != 1 || n.NotCounted != 1 || len(why) != 1 || why[0] != WhyMalformed {
		t.Errorf("reuses %d notCounted %d why %v", n.PidReuses, n.NotCounted, why)
	}
	if n.Programs[0].Name != "w3wp.exe" || n.SentBytes != 1_000_000+64+7+3 || n.ReceivedBytes != 1000+36 {
		t.Errorf("order or totals wrong: %+v", n)
	}
	noPrivateText(t, n)
}

func TestAggregatorCapsProgramsAndRows(t *testing.T) {
	id := &fakeIdentity{procs: map[uint32]fakeProc{}}
	for i := uint32(1); i <= maxPrograms+40; i++ {
		id.procs[i] = fakeProc{fmt.Sprintf("prog%04d.exe", i), int64(i)}
	}
	a := NewAggregator(id, time.Now)
	var total uint64
	for i := uint32(1); i <= maxPrograms+40; i++ {
		a.Feed(10, netPayload(i, i))
		total += uint64(i)
	}
	n, why := a.Network()
	if len(n.Programs) != maxResultRows+1 || n.Programs[maxResultRows].Name != NameOther {
		t.Fatalf("want %d rows and the other row, got %d (last %q)", maxResultRows, len(n.Programs), n.Programs[len(n.Programs)-1].Name)
	}
	var sum uint64
	for _, p := range n.Programs {
		sum += p.SentBytes
	}
	if sum != total || n.SentBytes != total {
		t.Errorf("folding lost bytes: rows %d, total %d, want %d", sum, n.SentBytes, total)
	}
	if len(why) != 1 || why[0] != WhyProgramCap {
		t.Errorf("why = %v", why)
	}
}

type fakeSession struct {
	stats  SessionStats
	err    error
	events int
	block  bool
	setup  time.Duration // how long it takes before recording begins
}

func (f fakeSession) Run(ctx context.Context, started func(), event func(uint16, []byte), _ func(string)) (SessionStats, error) {
	if f.err != nil {
		return SessionStats{}, f.err
	}
	time.Sleep(f.setup)
	begun := time.Now()
	started()
	for i := 0; i < f.events; i++ {
		event(10, netPayload(100, 1000))
	}
	if f.block {
		<-ctx.Done()
		f.stats.Recorded = time.Since(begun)
	}
	return f.stats, nil
}

func TestBL824RunNetworkStates(t *testing.T) {
	id := &fakeIdentity{procs: map[uint32]fakeProc{100: {"sqlservr.exe", 1}}}
	run := func(s Session, stop context.Context) SavedCapture { return RunNetwork(stop, s, id, 5, time.Now, nil) }
	bg := context.Background()

	ok := run(fakeSession{events: 3, stats: SessionStats{LayoutVerified: true}}, bg)
	if ok.State != StateOK || ok.Network.Layout != "verified" || ok.Network.SentBytes != 3000 || !ValidID(ok.ID) || len(ok.Incomplete) != 0 {
		t.Errorf("ok: %+v %+v", ok, ok.Network)
	}
	empty := run(fakeSession{}, bg)
	if empty.State != StateOK || len(empty.Network.Programs) != 0 || empty.Network.Layout != "documented" {
		t.Errorf("empty but healthy: %+v", empty)
	}
	lost := run(fakeSession{events: 1, stats: SessionStats{LostEvents: 12, LostBuffers: 1, OrphanStopped: true}}, bg)
	if lost.State != StateIncomplete || *lost.Network.LostEvents != 12 || !lost.Network.OrphanStopped || lost.Incomplete[0] != WhyLostEvents ||
		!strings.Contains(lost.Say, "lower bound") {
		t.Errorf("lost: %+v", lost)
	}
	for err, want := range map[error]string{ErrNoAdmin: StateNoAdmin, ErrBusy: StateBusy, ErrUnsupported: StateUnsupported} {
		if r := run(fakeSession{err: err}, bg); r.State != want || r.Network != nil {
			t.Errorf("%v: %+v", err, r)
		}
	}
	// A failure's text never reaches the result: only its one word does.
	failed := run(fakeSession{err: &ReasonError{Word: "start-session", Err: errors.New(`C:\Users\jane\secret 10.1.2.3`)}}, bg)
	if failed.State != StateFailed || failed.Reason != "start-session" {
		t.Errorf("failed: %+v", failed)
	}
	noPrivateText(t, failed)
	odd := run(fakeSession{err: errors.New("anything at all")}, bg)
	if odd.Reason != "other" {
		t.Errorf("odd: %+v", odd)
	}
	// Stopped by the person before its time.
	stop, cancel := context.WithCancel(bg)
	cancel()
	early := run(fakeSession{events: 1, block: true}, stop)
	if early.State != StateIncomplete || early.Incomplete[0] != WhyStoppedEarly {
		t.Errorf("early: %+v", early)
	}
}

// The deadline is the capture's own: a session that blocks until its context ends comes back at the asked time without any caller.
func TestRunNetworkStopsOnTime(t *testing.T) {
	// MinSeconds would make the test slow; RunNetwork takes whole seconds, so one second is asked here.
	start := time.Now()
	res := RunNetwork(context.Background(), fakeSession{block: true}, &fakeIdentity{}, 1, time.Now, nil)
	if d := time.Since(start); d < 900*time.Millisecond || d > 5*time.Second || res.State != StateOK {
		t.Errorf("ran %v, state %s", d, res.State)
	}
}

// A slow setup does not eat into the asked time, and a recording much shorter than asked is never called complete.
func TestRunNetworkTimeStartsWithTheRecording(t *testing.T) {
	slow := RunNetwork(context.Background(), fakeSession{block: true, setup: 1200 * time.Millisecond}, &fakeIdentity{}, 1, time.Now, nil)
	if slow.State != StateOK || slow.MeasuredMs < 1000 {
		t.Errorf("slow setup: state %s, recorded %d ms", slow.State, slow.MeasuredMs)
	}
	short := RunNetwork(context.Background(), fakeSession{stats: SessionStats{Recorded: time.Millisecond}}, &fakeIdentity{}, 5, time.Now, nil)
	if short.State != StateIncomplete || len(short.Incomplete) != 1 || short.Incomplete[0] != WhyStoppedEarly {
		t.Errorf("short: %+v", short)
	}
}

// stampRe matches the times and time-made ids of a result. Their digits change with the clock, so 23:44:30 would read as port 443.
var stampRe = regexp.MustCompile(`\d{4}-?\d\d-?\d\dT\d\d:?\d\d:?\d\d(\.\d+)?Z`)

func TestStampReLeavesPortsAlone(t *testing.T) {
	got := stampRe.ReplaceAllString(`"id":"network-20261229T234430Z","at":"2026-12-29T23:44:30.443Z","port":443`, "")
	if got != `"id":"network-","at":"","port":443` {
		t.Errorf("got %s", got)
	}
}

// noPrivateText fails when the JSON of v holds anything a result may never hold: a path, an address, a port, a user name.
func noPrivateText(t *testing.T, v any) {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{`\\`, `C:`, `D:`, "Users", "jane", "Jane", "Doe", "10.1.2.3", "192.168", "inetpub", "secret", "payroll", "443"} {
		if strings.Contains(stampRe.ReplaceAllString(string(data), ""), bad) {
			t.Errorf("the result holds %q: %s", bad, data)
		}
	}
}

func TestProgramName(t *testing.T) {
	for in, want := range map[string]string{
		`C:\ProgramBytes Files\App\w3wp.exe`: "w3wp.exe", `\\server\share\x.exe`: "x.exe", "/usr/bin/redis": "redis", "plain.exe": "plain.exe",
		`C:\dir\`: "dir", "": "", `\`: "", "a\x00b\n.exe": "ab.exe", `C:evil.exe`: "Cevil.exe",
		strings.Repeat("x", 300): strings.Repeat("x", 64),
	} {
		if got := ProgramName(in); got != want {
			t.Errorf("ProgramName(%q) = %q, want %q", in, got, want)
		}
	}
}

type fakeDefender struct {
	svc    string
	svcErr error
	out    string
	recErr error
	ran    *bool
}

func (f fakeDefender) Service() (string, error) { return f.svc, f.svcErr }
func (f fakeDefender) Record(context.Context, int, func()) ([]byte, error) {
	if f.ran != nil {
		*f.ran = true
	}
	return []byte(f.out), f.recErr
}

const defenderGood = `WARNING: something PowerShell says first
{"stage":"done","cap":1000,"runningMode":"Normal","serviceEnabled":true,"antivirusEnabled":true,"realTimeEnabled":true,"scans":3,
"processes":[{"name":"w3wp.exe","count":40,"totalMs":812.5},{"name":"C:\\Users\\jane\\payroll\\tool.exe","count":2,"totalMs":10},{"name":"w3wp.exe","count":1,"totalMs":0.5}],
"extensions":[{"name":".DLL","count":30,"totalMs":700},{"name":"","count":4,"totalMs":1},{"name":".jane-doe-payroll-2026-final","count":1,"totalMs":5},{"name":"log","count":2,"totalMs":3}],
"scanTypes":[{"name":"RealTimeScan","count":41,"totalMs":800},{"name":"C:\\secret","count":1,"totalMs":1}]}`

func TestBL823RunDefenderStates(t *testing.T) {
	bg := context.Background()
	ran := false
	absent := RunDefender(bg, fakeDefender{svc: ServiceAbsent, ran: &ran}, 5, time.Now, nil)
	if absent.State != StateAbsent || !strings.Contains(absent.Say, "not installed") || ran {
		t.Errorf("absent: %+v (process started: %v)", absent, ran)
	}
	off := RunDefender(bg, fakeDefender{svc: ServiceStopped, ran: &ran}, 5, time.Now, nil)
	if off.State != StateOff || !strings.Contains(off.Say, "another antivirus product") || ran {
		t.Errorf("off: %+v (process started: %v)", off, ran)
	}
	if r := RunDefender(bg, fakeDefender{svcErr: ErrNoAdmin}, 5, time.Now, nil); r.State != StateNoAdmin {
		t.Errorf("no admin: %+v", r)
	}

	good := RunDefender(bg, fakeDefender{svc: ServiceRunning, out: strings.ReplaceAll(defenderGood, "\n\"", "\"")}, 5, time.Now, nil)
	if good.State != StateOK || good.Defender == nil {
		t.Fatalf("good: %+v", good)
	}
	d := good.Defender
	if d.Processes[0].Name != "w3wp.exe" || d.Processes[0].Count != 41 || *d.Processes[0].TotalMs != 813 || d.Processes[1].Name != "tool.exe" {
		t.Errorf("processes: %+v", d.Processes)
	}
	ext := map[string]int64{}
	for _, e := range d.Extensions {
		ext[e.Name] = e.Count
	}
	if ext[".dll"] != 30 || ext["(none)"] != 4 || ext[NameOtherX] != 1 || ext[".log"] != 2 {
		t.Errorf("extensions: %+v", d.Extensions)
	}
	if d.ScanTypes[0].Name != "RealTimeScan" || d.ScanTypes[1].Name != NameOtherX || *d.Scans != 3 {
		t.Errorf("scan types: %+v", d.ScanTypes)
	}
	noPrivateText(t, good)
	if txt := FormatText(good); !strings.Contains(txt, "By file extension") || strings.Contains(txt, `\`) {
		t.Errorf("text: %s", txt)
	}

	for name, c := range map[string]struct{ out, state, word string }{
		"turned off":     {`{"stage":"status","serviceEnabled":true,"antivirusEnabled":false,"runningMode":"Not running"}`, StateOff, ""},
		"passive":        {`{"stage":"done","cap":1000,"runningMode":"Passive Mode","serviceEnabled":true,"antivirusEnabled":true,"realTimeEnabled":false,"scans":0,"processes":[],"extensions":[],"scanTypes":[]}`, StateIncomplete, WhyPassive},
		"scan cap":       {`{"stage":"done","cap":1000,"runningMode":"Normal","scans":1000,"scanTypes":[{"name":"OnDemandScan","count":20000,"totalMs":1}]}`, StateIncomplete, WhyScanCap},
		"no unit":        {`{"stage":"done","cap":1000,"runningMode":"Normal","scans":1,"processes":[{"name":"a.exe","count":1,"totalMs":null}]}`, StateIncomplete, WhyDurationUnit},
		"cmdlets absent": {`{"stage":"status","failed":true,"errorId":"CommandNotFoundException"}`, StateFailed, "status-unreadable"},
		"too old":        {`{"stage":"record","failed":true,"errorId":"NamedParameterNotFound,New-MpPerformanceRecording"}`, StateFailed, "defender-too-old"},
		"cmdlets old":    {`{"stage":"cmdlets","failed":true,"errorId":"CommandNotFoundException,GetCommandCommand"}`, StateFailed, "defender-too-old"},
		"no recorder":    {`{"stage":"record","failed":true,"errorId":"CommandNotFoundException"}`, StateFailed, "recorder-missing"},
		"report failed":  {`{"stage":"report","failed":true,"errorId":"x"}`, StateFailed, "report-failed"},
		"scans unread":   {`{"stage":"done","cap":1000,"runningMode":"Normal","scansFailed":true,"processes":[{"name":"a.exe","count":1,"totalMs":1}]}`, StateIncomplete, WhyScansUnread},
		"record failed":  {`{"stage":"record","failed":true,"errorId":"C:\\Users\\jane\\x"}`, StateFailed, "record-failed"},
		"cut short":      {`{"stage":"done","processes":[{"name":"a.e`, StateFailed, "no-answer"},
		"nothing":        {``, StateFailed, "no-answer"},
		"not json":       {"Access is denied C:\\Users\\jane", StateFailed, "no-answer"},
		"half way":       {`{"stage":"report","serviceEnabled":true,"antivirusEnabled":true}`, StateFailed, "no-answer"},
		"too large":      {"{" + strings.Repeat(" ", maxDefenderOutput), StateFailed, "output-too-large"},
	} {
		r := RunDefender(bg, fakeDefender{svc: ServiceRunning, out: c.out}, 5, time.Now, nil)
		got := r.Reason
		if r.State == StateIncomplete && len(r.Incomplete) > 0 {
			got = r.Incomplete[0]
		}
		if r.State != c.state || got != c.word {
			t.Errorf("%s: state %s word %q, want %s %q", name, r.State, got, c.state, c.word)
		}
		noPrivateText(t, r)
	}
	// Passive mode is said in plain words, and so is a recording that timed out.
	passive := ParseDefender(SavedCapture{}, []byte(`{"stage":"done","runningMode":"SxS Passive Mode","realTimeEnabled":true}`))
	if !strings.Contains(passive.Say, "another antivirus product is the active one") {
		t.Errorf("passive say: %s", passive.Say)
	}
	timeout := RunDefender(bg, fakeDefender{svc: ServiceRunning, recErr: &ReasonError{Word: "timeout", Err: ErrDefenderTimeout}}, 5, time.Now, nil)
	if timeout.State != StateFailed || timeout.Reason != "timeout" {
		t.Errorf("timeout: %+v", timeout)
	}
}

// The script is a constant with no place for a person's text, it names the two documented cmdlets, and it never prints a path.
func TestDefenderScriptIsFixed(t *testing.T) {
	for _, want := range []string{"New-MpPerformanceRecording -RecordTo $etl -Seconds $seconds", "Get-MpPerformanceReport -Path $etl",
		"cap = " + strconv.Itoa(DefenderScanCap), "[int]$env:UNRAVIS_CAPTURE_SECONDS", "$modules = $PSHOME + ", "$env:PSModulePath = $modules", `$modules + '\Defender\Defender.psd1'`,
		"-TopProcesses " + strconv.Itoa(maxResultRows+1) + " -TopExtensions " + strconv.Itoa(maxResultRows+1) + "\n", "WriteLine('" + recordingMark + "')", "Remove-Item -LiteralPath $etl", "[IO.Path]::GetFileName"} {
		if !strings.Contains(DefenderScript, want) {
			t.Errorf("the script lacks %q", want)
		}
	}
	for _, bad := range []string{"%", "Invoke-Expression", "iex ", "-TopFiles", "TopScansPerFile", ".Path;", "$_.Path", "CommandLine", `"`} {
		if strings.Contains(DefenderScript, bad) {
			t.Errorf("the script holds %q", bad)
		}
	}
}

func TestStoreRetentionAndReading(t *testing.T) {
	dir := t.TempDir()
	s := Store{Dir: dir}
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	mk := func(kind string, at time.Time) SavedCapture {
		return SavedCapture{Schema: 1, Kind: kind, ID: NewID(kind, at), StartedUTC: at.Format(time.RFC3339), Seconds: 30, State: StateOK, Say: "x"}
	}
	if got := FormatList(s.List()); !strings.Contains(got, "No capture has been saved") || !strings.Contains(got, "unravis-blackbox capture network") {
		t.Errorf("empty list: %s", got)
	}
	if _, err := s.Read("latest"); !errors.Is(err, ErrNotFound) {
		t.Errorf("latest of nothing: %v", err)
	}
	// One result older than the retention, then more of one kind than are kept.
	if err := s.Save(mk(KindDefender, now.Add(-KeepFor-time.Hour)), now.Add(-KeepFor-time.Hour)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < KeepPerKind+5; i++ {
		at := now.Add(time.Duration(i-40) * time.Minute)
		if err := s.Save(mk(KindNetwork, at), at); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(s.path(NewID(KindNetwork, now))+".tmp-0011223344556677", []byte("{"), 0o600)
	last := mk(KindDefender, now)
	if err := s.Save(last, now); err != nil {
		t.Fatal(err)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp-*")); len(left) != 0 {
		t.Errorf("a cut-short write was left behind: %v", left)
	}
	list := s.List()
	if len(list) != KeepPerKind+1 || list[0].ID != last.ID {
		t.Fatalf("want %d results with the newest first, got %d (first %s)", KeepPerKind+1, len(list), list[0].ID)
	}
	files, _ := os.ReadDir(dir)
	if len(files) != KeepPerKind+1 {
		t.Errorf("%d files left on disk", len(files))
	}
	if r, err := s.Read("latest-network"); err != nil || r.Kind != KindNetwork || r.ID != list[1].ID {
		t.Errorf("latest-network: %+v %v", r, err)
	}
	if r, err := s.Read(last.ID); err != nil || r.ID != last.ID {
		t.Errorf("by id: %v", err)
	}
	// Ids that are not ids never reach the disk.
	for _, id := range []string{"", "..", `..\..\this-pc`, "network-2026", "network-20261226T120000Z/../x", "latest-../x", "other-20261226T120000Z"} {
		if _, err := s.Read(id); !errors.Is(err, ErrNotFound) {
			t.Errorf("id %q: %v", id, err)
		}
	}
	// A damaged file, a file whose content names another id, an oversized file and a stranger's file are not shown.
	damaged := NewID(KindNetwork, now.Add(time.Hour))
	_ = os.WriteFile(s.path(damaged), []byte(`{"id":"`+damaged+`","kind":"netw`), 0o600)
	lying := NewID(KindNetwork, now.Add(2*time.Hour))
	_ = os.WriteFile(s.path(lying), []byte(`{"id":"`+last.ID+`","kind":"defender"}`), 0o600)
	huge := NewID(KindNetwork, now.Add(3*time.Hour))
	_ = os.WriteFile(s.path(huge), []byte(`{"id":"`+huge+`","kind":"network","say":"`+strings.Repeat("x", maxResultSize)+`"}`), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "this-pc.json"), []byte(`{}`), 0o600)
	for _, id := range []string{damaged, lying, huge} {
		if _, err := s.Read(id); err == nil {
			t.Errorf("%s was read", id)
		}
	}
	if got := len(s.List()); got != KeepPerKind+1 {
		t.Errorf("list shows %d after the bad files", got)
	}
	// A file the administrators did not write is refused.
	untrusted := Store{Dir: dir, Trust: func(string) error { return errors.New("owned by somebody else") }}
	if _, err := untrusted.Read(last.ID); err == nil || len(untrusted.List()) != 0 {
		t.Errorf("an untrusted result was shown: %v", err)
	}
	if err := (Store{}).Save(last, now); !errors.Is(err, ErrNoStore) {
		t.Errorf("no folder: %v", err)
	}
}

func TestValidSeconds(t *testing.T) {
	for n, ok := range map[int]bool{-1: false, 0: false, 4: false, 5: true, 30: true, 300: true, 301: false, 1 << 30: false} {
		if (ValidSeconds(n) == nil) != ok {
			t.Errorf("ValidSeconds(%d) ok = %v", n, !ok)
		}
	}
}

// BenchmarkFeed measures the cost of one event in the reader: decode, name lookup from memory, add.
func BenchmarkFeed(b *testing.B) {
	id := &fakeIdentity{procs: map[uint32]fakeProc{}}
	for i := uint32(1); i <= 200; i++ {
		id.procs[i] = fakeProc{fmt.Sprintf("prog%04d.exe", i), int64(i)}
	}
	a := NewAggregator(id, time.Now)
	payloads := make([][]byte, 200)
	for i := range payloads {
		payloads[i] = netPayload(uint32(i+1), 1460)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.Feed(10, payloads[i%200])
	}
}
